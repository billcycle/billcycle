// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package directory_test

import (
	"cmp"
	"context"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// The usual filter, for a name.
func filterFor(name string) string {
	return strings.ReplaceAll("(&(objectClass=person)(|(sAMAccountName={username})(userPrincipalName={username})(uid={username})))",
		"{username}", name)
}

// at are a server's steps, as far as they went: those after the ones given
// were not reached.
func at(server string, steps ...directory.Step) directory.Trial {
	trial := directory.Trial{{Name: "reach"}, {Name: "bind"}, {Name: "base"}}
	for i := range trial {
		trial[i].Server, trial[i].State = server, directory.NotReached
		if i < len(steps) {
			steps[i].Name, steps[i].Server = trial[i].Name, server
			trial[i] = steps[i]
		}
	}
	return trial
}

// personal are the person's steps, at a server, as far as they went.
func personal(server string, names []string, steps ...directory.Step) directory.Trial {
	var trial directory.Trial
	for i, name := range names {
		step := directory.Step{Name: name, State: directory.NotReached}
		if i < len(steps) {
			step = steps[i]
			step.Name = name
		}
		step.Server = server
		trial = append(trial, step)
	}
	return trial
}

var (
	passed   = directory.Step{State: directory.Passed}
	inAdmins = directory.Step{State: directory.Passed, Detail: "billcycle-admins"}
	all      = []string{"person", "password", "groups"}
	theName  = []string{"person", "groups"}
)

func failed(why directory.Why, detail string) directory.Step {
	return directory.Step{State: directory.Failed, Why: why, Detail: detail}
}

func found(dn string) directory.Step {
	return directory.Step{State: directory.Passed, Detail: dn}
}

// untimed is a trial without how long each step took, which no test knows
// beforehand. It checks that each step that was taken took some time.
func untimed(t *testing.T, trial directory.Trial) directory.Trial {
	t.Helper()
	trial = slices.Clone(trial)
	for i, step := range trial {
		if (step.State == directory.NotReached) != (step.Took == 0) {
			t.Errorf("%s at %s took %v", step.Name, step.Server, step.Took)
		}
		trial[i].Took = 0
	}
	return trial
}

func same(t *testing.T, got, want directory.Trial) {
	t.Helper()
	if got = untimed(t, got); !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestATrialGoesTheWayOfASignIn(t *testing.T) {
	server, backup := ldapserver.Start(t, company()), ldapserver.Start(t, company())
	d := open(t, settings(server, backup))
	one, two := server.Address(), backup.Address()

	trial, person := d.Try(t.Context(), "farah", farahPW)
	same(t, trial, slices.Concat(at(one, passed, passed, passed), at(two, passed, passed, passed),
		personal(one, all, found(farahDN), passed, inAdmins)))
	if !reflect.DeepEqual(person, farah) {
		t.Errorf("found %+v, want %+v", person, farah)
	}
	if stopped, ok := trial.Stopped(); ok {
		t.Errorf("stopped at %+v", stopped)
	}
	if answered := trial.Answered(); !slices.Equal(answered, []string{one, two}) {
		t.Errorf("answered %q", answered)
	}

	t.Run("with a wrong password", func(t *testing.T) {
		trial, person := d.Try(t.Context(), "farah", "wrong")
		wrong := failed(directory.Refused, "invalid credentials (LDAP 49)")
		same(t, trial, slices.Concat(at(one, passed, passed, passed), at(two, passed, passed, passed),
			personal(one, all, found(farahDN), wrong)))
		if stopped, _ := trial.Stopped(); stopped.Name != "password" || stopped.Why != directory.Refused {
			t.Errorf("stopped at %+v", stopped)
		}
		if person.Username != "farah" {
			t.Errorf("found %+v all the same", person)
		}
	})
}

func TestATrialNeedsNoPasswordAndNoName(t *testing.T) {
	server, d := serve(t, company())
	one := server.Address()

	trial, person := d.Try(t.Context(), "farah", "")
	same(t, trial, slices.Concat(at(one, passed, passed, passed), personal(one, theName, found(farahDN), inAdmins)))
	if !reflect.DeepEqual(person, farah) {
		t.Errorf("found %+v", person)
	}
	want := []string{"starttls", "bind " + account, "search " + people, "search " + people, "search " + billing, "search " + billing}
	if !reflect.DeepEqual(server.Asked(), want) {
		t.Errorf("asked %q, want %q", server.Asked(), want)
	}

	trial, person = d.Try(t.Context(), "", "")
	same(t, trial, at(one, passed, passed, passed))
	if !reflect.DeepEqual(person, directory.Person{}) {
		t.Errorf("found %+v without a name", person)
	}
}

func TestATrialSaysWhereItEndedAndWhy(t *testing.T) {
	// secondSearch has the search for somebody, which comes after the one
	// for the base, end in another way.
	secondSearch := func(code int, message string) func(string) (ldapserver.Result, bool) {
		searches := 0
		return func(request string) (ldapserver.Result, bool) {
			if strings.HasPrefix(request, "search") {
				searches++
			}
			return ldapserver.Result{Code: code, Message: message}, searches == 2 && strings.HasPrefix(request, "search")
		}
	}
	for _, tt := range []struct {
		name   string
		config func(*ldapserver.Config)
		change func(*directory.Settings)
		typed  string
		server []directory.Step
		person []directory.Step
	}{
		{
			name:   "it does not take the bind account",
			change: func(s *directory.Settings) { s.BindPassword = "old" },
			server: []directory.Step{passed, failed(directory.Refused, "invalid credentials (LDAP 49)")},
		},
		{
			name:   "there is no such base",
			change: func(s *directory.Settings) { s.Base = "ou=gone," + base },
			server: []directory.Step{passed, passed, failed(directory.Otherwise, "no such object (LDAP 32)")},
		},
		{
			name:   "it cannot encrypt",
			config: func(c *ldapserver.Config) { c.StartTLS = false },
			server: []directory.Step{failed(directory.NotEncrypted, "protocol error (LDAP 2): unsupported extended operation")},
		},
		{
			name:   "it would rather not encrypt",
			config: func(c *ldapserver.Config) { c.Instead = instead("starttls", 53, "") },
			server: []directory.Step{failed(directory.NotEncrypted, "unwilling to perform (LDAP 53)")},
		},
		{
			name:   "it is too busy to encrypt",
			config: func(c *ldapserver.Config) { c.Instead = instead("starttls", 51, "come back later") },
			server: []directory.Step{failed(directory.NotAnswering, "busy (LDAP 51): come back later")},
		},
		{
			name:   "nobody has the name",
			typed:  "(nobody)",
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{failed(directory.Nobody, filterFor(`\28nobody\29`))},
		},
		{
			name:   "nobody can have the name",
			typed:  "farah\x00",
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{failed(directory.Nobody, filterFor(`farah\00`))},
		},
		{
			name:   "several have the name",
			config: func(c *ldapserver.Config) { c.Entries = append(c.Entries, c.Entries[3]) },
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{failed(directory.Several, filterFor("farah"))},
		},
		{
			name:   "it would not look for them",
			config: func(c *ldapserver.Config) { c.Instead = secondSearch(50, "") },
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{failed(directory.Otherwise, "insufficient access rights (LDAP 50)")},
		},
		{
			name:   "it is too busy to look for them",
			config: func(c *ldapserver.Config) { c.Instead = secondSearch(51, "come back later") },
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{failed(directory.NotAnswering, "busy (LDAP 51): come back later")},
		},
		{
			name:   "it is too busy to take the password",
			config: func(c *ldapserver.Config) { c.Instead = instead("bind "+farahDN, 51, "") },
			server: []directory.Step{passed, passed, passed},
			person: []directory.Step{found(farahDN), failed(directory.NotAnswering, "busy (LDAP 51)")},
		},
		{
			name:   "it hangs up",
			change: func(s *directory.Settings) { s.Servers = []string{ldapserver.Say(t, []byte{})} },
			server: []directory.Step{failed(directory.NotAnswering, "StartTLS: EOF")},
		},
		{
			name: "it answers with nonsense",
			config: func(c *ldapserver.Config) {
				c.Answers = [][]byte{[]byte("\x30\x05\x02\x01\x01\x61\x00")}
			},
			server: []directory.Step{passed, failed(directory.NotAnswering, "invalid packet format")},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			if tt.config != nil {
				tt.config(&config)
			}
			s := settings(ldapserver.Start(t, config))
			if tt.change != nil {
				tt.change(&s)
			}
			one, from := s.Servers[0], ""
			if tt.person != nil {
				from = one
			}
			trial, _ := open(t, s).Try(t.Context(), cmp.Or(tt.typed, "farah"), farahPW)
			same(t, trial, slices.Concat(at(one, tt.server...), personal(from, all, tt.person...)))
			last := len(tt.server) - 1
			if len(tt.person) > 0 {
				last = 3 + len(tt.person) - 1
			}
			if stopped, ok := trial.Stopped(); !ok || !reflect.DeepEqual(stopped, trial[last]) {
				t.Errorf("stopped at %+v, want %+v", stopped, trial[last])
			}
		})
	}
}

func TestATrialSaysWhenTheCertificateIsNotTrusted(t *testing.T) {
	server := ldapserver.Start(t, company())
	s := settings(server)
	s.Authority = ""
	trial, _ := open(t, s).Try(t.Context(), "", "")
	if trial[0].Why != directory.NotTrusted || !strings.Contains(trial[0].Detail, "x509: ") {
		t.Fatalf("got %+v", trial[0])
	}

	s.Authority, s.Servers = server.Authority(), []string{strings.Replace(server.Address(), "127.0.0.1", "localhost", 1)}
	trial, _ = open(t, s).Try(t.Context(), "", "")
	if trial[0].Why != directory.NotTrusted || !strings.Contains(trial[0].Detail, "localhost") {
		t.Fatalf("for another name, got %+v", trial[0])
	}
}

func TestATrialTriesTheBackupAsASignInWould(t *testing.T) {
	firstSearchBusy := company()
	searches := 0
	firstSearchBusy.Instead = func(request string) (ldapserver.Result, bool) {
		if strings.HasPrefix(request, "search") {
			searches++
		}
		return ldapserver.Result{Code: 51, Message: "come back later"}, searches == 2
	}
	refusing := company()
	refusing.Instead = instead("bind "+account, 49, "")
	refused := failed(directory.Refused, "invalid credentials (LDAP 49)")

	for _, tt := range []struct {
		name          string
		first, second func(t *testing.T) string
		want          func(one, two string) directory.Trial
		stopped       string // the server of the step that a sign-in would stop at, if any
		answered      []int
	}{
		{
			name:  "the server is not there",
			first: func(*testing.T) string { return "ldap://127.0.0.1:1" },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, failed(directory.NotAnswering, "dial tcp 127.0.0.1:1: connect: connection refused")),
					at(two, passed, passed, passed), personal(two, all, found(farahDN), passed, inAdmins))
			},
			answered: []int{1},
		},
		{
			name:  "the server is too busy to look for them",
			first: func(t *testing.T) string { return ldapserver.Start(t, firstSearchBusy).Address() },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, passed, passed, passed), at(two, passed, passed, passed),
					personal(two, all, found(farahDN), passed, inAdmins))
			},
			answered: []int{0, 1},
		},
		{
			name:  "the server refuses the bind account",
			first: func(t *testing.T) string { return ldapserver.Start(t, refusing).Address() },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, passed, refused), at(two, passed, passed, passed), personal("", all))
			},
			stopped:  "first",
			answered: []int{1},
		},
		{
			name:   "the backup refuses the bind account",
			second: func(t *testing.T) string { return ldapserver.Start(t, refusing).Address() },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, passed, passed, passed), at(two, passed, refused),
					personal(one, all, found(farahDN), passed, inAdmins))
			},
			answered: []int{0},
		},
		{
			name:   "neither is there",
			first:  func(*testing.T) string { return "ldap://127.0.0.1:1" },
			second: func(t *testing.T) string { return ldapserver.Say(t, []byte{}) },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, failed(directory.NotAnswering, "dial tcp 127.0.0.1:1: connect: connection refused")),
					at(two, failed(directory.NotAnswering, "StartTLS: EOF")), personal("", all))
			},
			stopped: "first",
		},
		{
			name:   "the backup is not there and the server refuses",
			first:  func(t *testing.T) string { return ldapserver.Start(t, refusing).Address() },
			second: func(*testing.T) string { return "ldap://127.0.0.1:1" },
			want: func(one, two string) directory.Trial {
				return slices.Concat(at(one, passed, refused),
					at(two, failed(directory.NotAnswering, "dial tcp 127.0.0.1:1: connect: connection refused")), personal("", all))
			},
			stopped: "first",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			searches = 0
			servers := make([]string, 2)
			for i, server := range []func(*testing.T) string{tt.first, tt.second} {
				servers[i] = ldapserver.Start(t, company()).Address()
				if server != nil {
					servers[i] = server(t)
				}
			}
			s := settings(ldapserver.Start(t, company()))
			s.Servers = servers
			trial, _ := open(t, s).Try(t.Context(), "farah", farahPW)
			same(t, trial, tt.want(servers[0], servers[1]))

			stopped, ok := trial.Stopped()
			switch {
			case tt.stopped == "" && ok:
				t.Errorf("stopped at %+v", stopped)
			case tt.stopped != "" && (!ok || stopped.Server != servers[0]):
				t.Errorf("stopped at %+v, want the first server's", stopped)
			}
			var answered []string
			for _, i := range tt.answered {
				answered = append(answered, servers[i])
			}
			if got := trial.Answered(); !slices.Equal(got, answered) {
				t.Errorf("answered %q, want %q", got, answered)
			}
		})
	}
}

func TestATrialSaysInWordsWhatActiveDirectorySaysInCodes(t *testing.T) {
	for _, tt := range []struct {
		code, means string
		why         directory.Why
	}{
		{"525", "525, nobody has that username", directory.Refused},
		{"52e", "52e, the password is wrong", directory.Refused},
		{"530", "530, they may not sign in at this time of day", directory.KeptOut},
		{"531", "531, they may not sign in from this computer", directory.KeptOut},
		{"532", "532, the password has expired", directory.KeptOut},
		{"533", "533, the account is turned off", directory.KeptOut},
		{"701", "701, the account has expired", directory.KeptOut},
		{"773", "773, the password must be changed first", directory.KeptOut},
		{"775", "775, the account is locked", directory.Refused},
		{"999", "80090308: LdapErr: DSID-0C090447, comment: AcceptSecurityContext error, data 999, v4563", directory.Refused},
	} {
		t.Run(tt.code, func(t *testing.T) {
			server, d := serve(t, activeDirectory(tt.code))
			trial, _ := d.Try(t.Context(), "farah", farahPW)
			one := server.Address()
			same(t, trial, slices.Concat(at(one, passed, passed, passed),
				personal(one, all, found(farahDN), failed(tt.why, "invalid credentials (LDAP 49): "+tt.means))))
		})
	}
}

func TestATrialOfADirectoryThatIsGone(t *testing.T) {
	silent := ldapserver.Say(t, nil)
	address, err := url.Parse(silent)
	if err != nil {
		t.Fatal(err)
	}
	s := settings()
	s.Servers = []string{strings.Replace(silent, "ldap:", "ldaps:", 1)}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	trial, _ := open(t, s).Try(ctx, "", "")
	same(t, trial, at(s.Servers[0], failed(directory.NotAnswering, "nothing came back on port "+address.Port()+" in 10 seconds")))
}

func TestATrialStopsWhereASignInWould(t *testing.T) {
	step := func(name, server string, state directory.State, why directory.Why) directory.Step {
		return directory.Step{Name: name, Server: server, State: state, Why: why}
	}
	var (
		reached     = step("reach", "one", directory.Passed, "")
		unreached   = step("reach", "one", directory.Failed, directory.NotAnswering)
		refused     = step("bind", "one", directory.Failed, directory.Refused)
		untrusted   = step("reach", "two", directory.Failed, directory.NotTrusted)
		unencrypted = step("reach", "two", directory.Failed, directory.NotEncrypted)
		hasBase     = step("base", "one", directory.Passed, "")
		gone        = step("bind", "two", directory.Failed, directory.Otherwise)
		nobody      = step("person", "one", directory.Failed, directory.Nobody)
		notYet      = step("person", "", directory.NotReached, "")
	)
	for _, tt := range []struct {
		name    string
		trial   directory.Trial
		stopped *directory.Step
	}{
		{"nothing failed", directory.Trial{reached, hasBase}, nil},
		{"the person failed", directory.Trial{reached, hasBase, nobody}, &nobody},
		{"the server refused", directory.Trial{reached, refused, untrusted, notYet}, &refused},
		{"neither answered", directory.Trial{unreached, untrusted, notYet}, &unreached},
		{"neither answered, as it should", directory.Trial{unreached, unencrypted, notYet}, &unreached},
		{"the backup failed after the server answered", directory.Trial{reached, hasBase, gone}, nil},
		{"the backup refused after the server was passed over", directory.Trial{unreached, gone, notYet}, &gone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stopped, ok := tt.trial.Stopped()
			if (tt.stopped != nil) != ok || ok && !reflect.DeepEqual(stopped, *tt.stopped) {
				t.Fatalf("stopped at %+v, %v", stopped, ok)
			}
		})
	}
}
