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
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

const (
	base    = "dc=example,dc=net"
	people  = "ou=people," + base
	account = "cn=billcycle,ou=service," + base
	bindPW  = "looks people up"
	farahDN = "cn=Farah Nasser," + people
	farahPW = "correct horse battery"
	benDN   = "CN=Ben Weiss," + people
	benPW   = "staple"

	groups   = "ou=groups," + base
	admins   = "cn=billcycle-admins," + groups
	billing  = "cn=billcycle-billing," + groups
	accounts = "cn=accounts," + groups

	wrongPassword = "That username and password do not match. Check both and try again."
	notAnswering  = "The directory is not answering. Try again in a while."
)

type values = map[string][]string

// company is a directory with somebody as OpenLDAP writes them down, and
// somebody as Active Directory does: Farah is in the admins, which her
// memberOf says, and Ben in a group in the group for billing. It encrypts
// when it is asked to, as a directory has to that staff sign in with.
func company() ldapserver.Config {
	return ldapserver.Config{StartTLS: true, Entries: []ldapserver.Entry{
		{DN: base, Attributes: values{"objectClass": {"domain"}}},
		{DN: people, Attributes: values{"objectClass": {"organizationalUnit"}}},
		{DN: account, Password: bindPW},
		{
			DN: farahDN, Password: farahPW,
			Attributes: values{
				"objectClass": {"top", "person", "inetOrgPerson"}, "uid": {"farah"}, "cn": {"Farah Nasser"},
				"displayName": {"Farah N."}, "mail": {"farah@example.net"},
			},
			Hidden: values{"entryUUID": {"5F0C2B1A-6e6b-103f-9d3c-c5b2d4a1e0f7"}, "memberOf": {admins}},
		},
		{
			DN: benDN, Password: benPW,
			Attributes: values{
				"objectClass": {"top", "person", "user"}, "sAMAccountName": {"BWeiss"}, "cn": {"Ben Weiss"},
				"userPrincipalName": {"ben@example.net"}, "uid": {"4711"},
				"objectGUID": {"\x33\x22\x11\x00\x55\x44\x77\x66\x88\x99\xaa\xbb\xcc\xdd\xee\xff"},
			},
		},
		{DN: groups, Attributes: values{"objectClass": {"organizationalUnit"}}},
		{DN: admins, Attributes: values{"objectClass": {"groupOfNames"}, "cn": {"billcycle-admins"}, "member": {farahDN}}},
		{DN: billing, Attributes: values{"objectClass": {"group"}, "cn": {"billcycle-billing"}, "member": {accounts}}},
		{DN: accounts, Attributes: values{"objectClass": {"group"}, "cn": {"accounts"}, "member": {benDN}}},
	}}
}

// Who the two of them are, as the directory has them.
var (
	farah = directory.Person{
		Subject: "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7", DN: farahDN, Username: "farah", Name: "Farah N.",
		Email: "farah@example.net", Role: models.RoleAdmin, Group: admins, Groups: []string{admins},
	}
	ben = directory.Person{
		Subject: "00112233-4455-6677-8899-aabbccddeeff", DN: benDN, Username: "bweiss", Name: "Ben Weiss",
		Role: models.RoleBilling, Group: billing, Groups: []string{billing},
	}
)

// mapped are the groups that give a role.
var mapped = []directory.Group{{Role: models.RoleAdmin, DN: admins}, {Role: models.RoleBilling, DN: billing}}

// settings are those of a directory with these servers, in this order.
func settings(servers ...*ldapserver.Server) directory.Settings {
	s := directory.Settings{BindDN: account, BindPassword: bindPW, Base: people, Groups: mapped}
	for _, server := range servers {
		s.Servers = append(s.Servers, server.Address())
		s.Authority = server.Authority() // which is the same for each of them
	}
	return s
}

func open(t testing.TB, s directory.Settings) *directory.Directory {
	t.Helper()
	d, err := directory.New(s, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return d
}

// openLogged is a directory whose log the test reads.
func openLogged(t testing.TB, s directory.Settings) (*directory.Directory, *bytes.Buffer) {
	t.Helper()
	var log bytes.Buffer
	d, err := directory.New(s, slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return d, &log
}

// serve is a directory, and what asks it.
func serve(t testing.TB, config ldapserver.Config) (*ldapserver.Server, *directory.Directory) {
	t.Helper()
	server := ldapserver.Start(t, config)
	return server, open(t, settings(server))
}

// anybody refuses nobody, for the tests of everything else.
func anybody(context.Context, *directory.Person) error { return nil }

// told checks what a client would be told of an error.
func told(t testing.TB, err error, code apierr.Code, message string) {
	t.Helper()
	said, ok := apierr.As(err)
	if !ok || said.Code != code || message != "" && said.Message != message {
		t.Fatalf("got %v, want %s: %s", err, code, message)
	}
}

// contains checks that an error says something, for the log.
func contains(t testing.TB, err error, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("got %v, want it to say %q", err, part)
		}
	}
}

// instead has one request end in another way.
func instead(prefix string, code int, message string) func(string) (ldapserver.Result, bool) {
	return func(request string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: code, Message: message}, strings.HasPrefix(request, prefix)
	}
}

func TestSomebodySignsInWithTheirDirectoryPassword(t *testing.T) {
	server, d := serve(t, company())
	if asked := server.Asked(); asked != nil {
		t.Fatalf("asked %q before anybody signed in", asked)
	}
	for _, tt := range []struct {
		typed, password string
		want            directory.Person
	}{
		{"farah", farahPW, farah},
		{"BWeiss", benPW, ben},
		{"bweiss", benPW, ben},
		{"ben@example.net", benPW, ben},
		{"4711", benPW, ben},
	} {
		t.Run(tt.typed, func(t *testing.T) {
			got, err := d.SignIn(t.Context(), tt.typed, tt.password, anybody)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
	want := []string{"starttls", "bind " + account, "search " + people, "bind " + farahDN}
	if asked := server.Asked(); !reflect.DeepEqual(asked[:4], want) {
		t.Errorf("asked %q, want %q first", asked, want)
	}
}

// Whoever asks is given whom the directory found, once and before it is
// asked about the password: the same person under each of their names, and
// nobody where it found nobody, or where nobody can have typed that.
func TestWhoeverAsksIsGivenWhomTheDirectoryFound(t *testing.T) {
	server := ldapserver.Start(t, company())
	s := settings(server)
	s.Servers = []string{"ldap://127.0.0.1:1", server.Address()} // the backup answers, which asks nothing twice
	d := open(t, s)
	withoutRole := func(p directory.Person) *directory.Person {
		p.Role, p.Group, p.Groups = "", "", nil
		return &p
	}
	for _, tt := range []struct {
		name, typed, password string
		want                  *directory.Person
	}{
		{"their password", "farah", farahPW, withoutRole(farah)},
		{"another", "farah", "wrong", withoutRole(farah)},
		{"one of their names", "BWeiss", "wrong", withoutRole(ben)},
		{"another of them", "ben@example.net", "wrong", withoutRole(ben)},
		{"a third", "4711", benPW, withoutRole(ben)},
		{"a name that nobody has", "nobody", farahPW, nil},
		{"a name that nobody can have", "farah\x00", farahPW, nil},
		{"a password that nobody can have", "farah", "\x00", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before := len(server.Asked())
			var given []*directory.Person
			_, _ = d.SignIn(t.Context(), tt.typed, tt.password, func(_ context.Context, found *directory.Person) error {
				given = append(given, found)
				for _, request := range server.Asked()[before:] {
					if strings.HasPrefix(request, "bind ") && request != "bind "+account {
						t.Errorf("already asked to %s", request)
					}
				}
				return nil
			})
			if len(given) != 1 || !reflect.DeepEqual(given[0], tt.want) {
				t.Fatalf("given %+v, want %+v alone", given, tt.want)
			}
		})
	}
}

// Whom the caller refuses, the directory is not asked about: it never hears
// of the password, and its own count of wrong ones stays as it is.
func TestTheDirectoryIsNotAskedAboutWhomTheCallerRefuses(t *testing.T) {
	locked := apierr.AccountLocked("Locked here for now.")
	for _, typed := range []string{"farah", "nobody", "farah\x00"} {
		t.Run(typed, func(t *testing.T) {
			server, d := serve(t, company())
			_, err := d.SignIn(t.Context(), typed, farahPW, func(context.Context, *directory.Person) error { return locked })
			if !errors.Is(err, locked) {
				t.Fatalf("got %v, want %v", err, locked)
			}
			for _, request := range server.Asked() {
				if strings.HasPrefix(request, "bind ") && request != "bind "+account {
					t.Errorf("asked to %s", request)
				}
			}
		})
	}
}

func TestACallerThatIsStillDecidingIsNotWaitedForWithoutEnd(t *testing.T) {
	_, d := serve(t, company())
	t.Run("as long as the server is given", func(t *testing.T) {
		_, err := d.SignIn(t.Context(), "farah", farahPW, func(ctx context.Context, _ *directory.Person) error {
			if ends, ok := ctx.Deadline(); !ok || time.Until(ends) > 10*time.Second {
				t.Errorf("it may take until %v", ends)
			}
			return fmt.Errorf("wait for their turn: %w", context.DeadlineExceeded)
		})
		told(t, err, apierr.CodeUnavailable, notAnswering)
		contains(t, err, "wait to ask 127.0.0.1 about them: wait for their turn")
	})
	t.Run("until whoever asked has gone", func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		_, err := d.SignIn(ctx, "farah", farahPW, func(ctx context.Context, _ *directory.Person) error {
			leave()
			<-ctx.Done()
			return fmt.Errorf("wait for their turn: %w", ctx.Err())
		})
		if _, ok := apierr.As(err); ok || !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want it given up on", err)
		}
	})
}

func TestAnAccountIsKeptUnderItsSubjectHashed(t *testing.T) {
	for _, subject := range []string{farah.Subject, ben.Subject, strings.Repeat("cn=a long name,", 50) + base} {
		t.Run(subject[:8], func(t *testing.T) {
			sum := sha256.Sum256([]byte(subject))
			if got := (directory.Person{Subject: subject}).Key(); got != hex.EncodeToString(sum[:]) || len(got) != 64 {
				t.Fatalf("got %q", got)
			}
		})
	}
}

func TestAWrongPasswordAndANameThatNobodyHasLookTheSame(t *testing.T) {
	_, d := serve(t, company())
	for _, tt := range []struct{ name, typed, password, cause string }{
		{"a wrong password", "farah", "Correct horse battery", "Invalid Credentials"},
		{"a name that nobody has", "nobody", farahPW, "nobody has that username"},
		{"somebody else's password", "farah", benPW, "Invalid Credentials"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := d.SignIn(t.Context(), tt.typed, tt.password, anybody)
			told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
			contains(t, err, tt.cause)
		})
	}

	// Nor does it take less to say so, which would tell them apart from far
	// away.
	t.Run("as long", func(t *testing.T) {
		server, d := serve(t, company())
		_, err := d.SignIn(t.Context(), "nobody", farahPW, anybody)
		told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
		asked := server.Asked()
		if len(asked) != 4 {
			t.Fatalf("asked %q", asked)
		}
		made := strings.TrimSuffix(strings.TrimPrefix(asked[3], "bind cn="), ","+people)
		if len(made) != 26 {
			t.Errorf("asked to let in %q, who is nobody", asked[3])
		}
	})
}

func TestSomebodyIsFoundWithoutTheirPassword(t *testing.T) {
	server, d := serve(t, company())
	got, err := d.Find(t.Context(), "farah")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, farah) {
		t.Fatalf("got %+v, want %+v", got, farah)
	}
	// Farah's memberOf says that she is in the admins, and the group for
	// billing is asked whether it has her DN, and then her uid.
	want := []string{"starttls", "bind " + account, "search " + people, "search " + billing, "search " + billing}
	if !reflect.DeepEqual(server.Asked(), want) {
		t.Errorf("asked %q, want %q", server.Asked(), want)
	}

	for _, tt := range []struct{ name, typed string }{
		{"a name nobody has", "nobody"},
		{"no name", ""},
		{"a name with a zero byte", "f\x00"},
		{"anybody", "*"},
		{"a name longer than any", strings.Repeat("a", 1025)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := d.Find(t.Context(), tt.typed)
			told(t, err, apierr.CodeNotFound, "The directory knows nobody by that username.")
		})
	}
	t.Run("a directory that is not there", func(t *testing.T) {
		s := settings(server)
		s.Servers = []string{"ldap://127.0.0.1:1"}
		_, err := open(t, s).Find(t.Context(), "farah")
		told(t, err, apierr.CodeUnavailable, notAnswering)
	})
}

func TestADirectoryThatTakesAnEmptyPasswordIsNotAsked(t *testing.T) {
	server, d := serve(t, company())
	for _, tt := range []struct{ name, typed, password string }{
		{"no password", "farah", ""},
		{"no name", "", farahPW},
		{"a zero byte", "farah", "\x00"},
		{"a zero byte at the end", "farah", farahPW + "\x00"},
		{"a zero byte in the name", "farah\x00", farahPW},
		{"a password longer than any", "farah", strings.Repeat("a", 1025)},
		{"a name longer than any", strings.Repeat("a", 1025), farahPW},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := d.SignIn(t.Context(), tt.typed, tt.password, anybody)
			told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
		})
	}
	if asked := server.Asked(); asked != nil {
		t.Errorf("asked %q", asked)
	}
}

func TestATypedNameIsOnlyAName(t *testing.T) {
	odd := `Ops (night)*\2a {username}`
	config := company()
	config.Entries = append(config.Entries, ldapserver.Entry{
		DN: "cn=ops," + people, Password: benPW, Attributes: values{"objectClass": {"person"}, "uid": {odd}},
	})
	_, d := serve(t, config)
	t.Run("an odd name", func(t *testing.T) {
		got, err := d.SignIn(t.Context(), odd, benPW, anybody)
		if err != nil || got.Username != strings.ToLower(odd) {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	for _, name := range []string{
		"*", "f*", "*arah", "fara?", "farah)(uid=*", "*)(uid=*", "nobody)(|(uid=farah", "farah))(|(cn=*", ")(",
		"{username}", "{username}{username}", `\66arah`, "farah,ou=people", "(uid=farah)", "&", "|",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := d.SignIn(t.Context(), name, farahPW, anybody)
			told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
			contains(t, err, "nobody has that username")
		})
	}
}

func TestANameThatSeveralHaveSignsNobodyIn(t *testing.T) {
	config := company()
	for _, one := range []string{"first", "second", "third"} {
		config.Entries = append(config.Entries, ldapserver.Entry{
			DN: "cn=" + one + "," + people, Password: "shared",
			Attributes: values{"objectClass": {"person"}, "uid": {"kiosk", "not-" + one}},
		})
	}
	server := ldapserver.Start(t, config)
	for _, tt := range []struct{ name, filter string }{
		{"the directory stops at two of them", ""},
		{"the filter finds two", "(&(uid={username})(!(uid=not-third)))"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings(server)
			s.Filter = tt.filter
			d, log := openLogged(t, s)
			_, err := d.SignIn(t.Context(), "kiosk", "shared", anybody)
			told(t, err, apierr.CodeUnavailable, "The directory knows more than one person by that username. Ask an Admin.")
			if !strings.Contains(log.String(), "finds more than one person") || strings.Contains(log.String(), "kiosk") {
				t.Errorf("logged %s", log)
			}
		})
	}
}

func TestADirectoryThatCannotBeAskedIsNoWrongGuess(t *testing.T) {
	for _, tt := range []struct {
		name    string
		config  func(*ldapserver.Config)
		change  func(*directory.Settings)
		answers string
	}{
		{
			name:    "nobody is there",
			change:  func(s *directory.Settings) { s.Servers = []string{"ldap://127.0.0.1:1"} },
			answers: "reach ldap://127.0.0.1:1: dial tcp",
		},
		{
			name:    "it speaks something else",
			change:  func(s *directory.Settings) { s.Servers = []string{ldapserver.Say(t, []byte("HTTP/1.1 400\r\n\r\n"))} },
			answers: "StartTLS: what it says is not LDAP",
		},
		{
			name:    "it cannot encrypt",
			config:  func(c *ldapserver.Config) { c.StartTLS = false },
			answers: "unsupported extended operation",
		},
		{
			name:    "the bind account is wrong",
			change:  func(s *directory.Settings) { s.BindPassword = "old" },
			answers: "sign in at 127.0.0.1 with the bind account",
		},
		{
			name:    "the base is wrong",
			change:  func(s *directory.Settings) { s.Base = "dc=example,dc=com" },
			answers: "No Such Object",
		},
		{
			name:    "it is busy looking",
			config:  func(c *ldapserver.Config) { c.Instead = instead("search", 51, "come back later") },
			answers: "come back later",
		},
		{
			name:    "it is busy letting in",
			config:  func(c *ldapserver.Config) { c.Instead = instead("bind cn=Farah", 51, "come back later") },
			answers: "come back later",
		},
		{
			name:    "it is unwilling",
			config:  func(c *ldapserver.Config) { c.Instead = instead("bind cn=Farah", 53, "Account inactivated.") },
			answers: "Account inactivated.",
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
			_, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, tt.answers)
		})
	}
}

func TestADirectoryThatDoesNotAnswerIsNotWaitedForWithoutEnd(t *testing.T) {
	silent := directory.Settings{Servers: []string{ldapserver.Say(t, nil)}, Base: people, BindDN: account, BindPassword: bindPW}

	t.Run("as long as the sign-in may take", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		_, err := open(t, silent).SignIn(ctx, "farah", farahPW, anybody)
		told(t, err, apierr.CodeUnavailable, notAnswering)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want the wait to have ended", err)
		}
	})
	t.Run("as long as a server is given", func(t *testing.T) {
		d := open(t, silent)
		d.WaitFor(100 * time.Millisecond)
		_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
		told(t, err, apierr.CodeUnavailable, notAnswering)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("got %v, want the wait to have ended", err)
		}
	})
	// Somebody who closes the page says nothing about the directory.
	t.Run("until whoever asked has gone", func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		time.AfterFunc(50*time.Millisecond, leave)
		_, err := open(t, silent).SignIn(ctx, "farah", farahPW, anybody)
		if _, ok := apierr.As(err); ok || !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want it given up on", err)
		}
	})
}

func TestADirectoryIsNotWhereOnlyThisServerCanReach(t *testing.T) {
	for _, address := range []string{
		"ldap://169.254.169.254:80", "ldaps://[fe80::1]", "ldap://224.0.0.1", "ldap://0.0.0.0", "ldap://[::]",
	} {
		t.Run(address, func(t *testing.T) {
			s := settings()
			s.Servers = []string{address}
			_, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, "is not an address that a directory can be at")
		})
	}
}

func TestTheGuardLetsThroughWhereADirectoryCanBe(t *testing.T) {
	for _, tt := range []struct {
		address string
		allowed bool
	}{
		{"127.0.0.1:389", true},
		{"[::1]:636", true},
		{"10.1.2.3:636", true},
		{"192.168.1.10:389", true},
		{"[fd00::10]:636", true},
		{"169.254.169.254:80", false},
		{"[::ffff:169.254.169.254]:80", false},
		{"[fe80::1%en0]:389", false},
		{"224.0.0.251:389", false},
		{"[ff02::1]:389", false},
		{"0.0.0.0:389", false},
		{"[::]:389", false},
		{"dc1.example.net:389", false},
	} {
		t.Run(tt.address, func(t *testing.T) {
			if err := directory.Guard("tcp", tt.address, nil); (err == nil) != tt.allowed {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestTheDirectoryHasToShowWhoItIs(t *testing.T) {
	for _, tt := range []struct {
		name   string
		config func(*ldapserver.Config)
	}{
		{"from the beginning", func(c *ldapserver.Config) { c.Encrypted, c.StartTLS = true, false }},
		{"when it is asked to", func(*ldapserver.Config) {}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			tt.config(&config)
			server := ldapserver.Start(t, config)
			s := settings(server)
			signIn := func() error {
				_, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
				return err
			}

			s.Authority = ""
			err := signIn()
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, "x509: ")
			s.Authority = server.Authority()
			if err := signIn(); err != nil {
				t.Fatalf("trusted: %v", err)
			}
			s.Servers = []string{strings.Replace(server.Address(), "127.0.0.1", "localhost", 1)} // which its certificate is not for
			told(t, signIn(), apierr.CodeUnavailable, notAnswering)

			if sent := strings.Count(strings.Join(server.Asked(), "\n"), "bind "+farahDN); sent != 1 {
				t.Errorf("asked %q, want the password sent only where the directory was trusted", server.Asked())
			}
		})
	}
}

// Whoever sits in between can put something behind the answer to StartTLS,
// which nobody has encrypted yet. It must not count as having been said by
// the directory.
func TestWhatIsSaidBeforeEncryptionBeginsIsNotTaken(t *testing.T) {
	yes := "\x30\x0c\x02\x01\x01\x78\x07\x0a\x01\x00\x04\x00\x04\x00"
	letIn := "\x30\x0c\x02\x01\x01\x61\x07\x0a\x01\x00\x04\x00\x04\x00"
	for _, tt := range []struct {
		name    string
		answers [][]byte
		says    string
	}{
		{"a yes with more behind it", [][]byte{[]byte(yes + letIn), nil}, "tls: "},
		{"nothing", [][]byte{[]byte("")}, "EOF"},
		{"an empty message", [][]byte{[]byte("\x30\x00")}, "is not LDAP"},
		{"a number without a length", [][]byte{[]byte("\x30\x02\x02\x00")}, "is not LDAP"},
		{"a number and nothing else", [][]byte{[]byte("\x30\x03\x02\x01\x01")}, "is not LDAP"},
		{"an empty answer", [][]byte{[]byte("\x30\x05\x02\x01\x01\x78\x00")}, "is not LDAP"},
		{"another protocol", [][]byte{[]byte("220 smtp ready\r\n")}, "is not LDAP"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings()
			s.Servers = []string{ldapserver.Say(t, tt.answers...)}
			_, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			contains(t, err, tt.says)
		})
	}
}

// activeDirectory refuses Farah the way that Active Directory does.
func activeDirectory(code string) ldapserver.Config {
	config := company()
	config.Instead = func(request string) (ldapserver.Result, bool) {
		message := "80090308: LdapErr: DSID-0C090447, comment: AcceptSecurityContext error, data " + code + ", v4563\x00"
		return ldapserver.Result{Code: 49, Message: message}, request == "bind "+farahDN
	}
	return config
}

func TestActiveDirectorySaysWhyToWhoeverKnowsThePassword(t *testing.T) {
	for _, tt := range []struct {
		code string
		says string
	}{
		{"530", "The directory does not let you sign in at this time of day."},
		{"531", "The directory does not let you sign in from here."},
		{"532", "Your directory password has expired. Change it where you change your work password, then sign in again."},
		{"533", "Your directory account is turned off. Ask whoever looks after the directory."},
		{"701", "Your directory account has expired. Ask whoever looks after the directory."},
		{"773", "Your directory password must be changed first. Change it where you change your work password, then sign in again."},
	} {
		t.Run(tt.code, func(t *testing.T) {
			_, d := serve(t, activeDirectory(tt.code))
			_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeForbidden, tt.says)
		})
	}
	// These it says to anybody, so that they would tell a stranger who has
	// an account.
	for _, code := range []string{"525", "52e", "775", "999"} {
		t.Run(code, func(t *testing.T) {
			_, d := serve(t, activeDirectory(code))
			_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeInvalidCredentials, wrongPassword)
		})
	}
}

func TestWhatADirectoryRepeatsOfAPasswordIsNotInTheLogNorOnThePage(t *testing.T) {
	for _, who := range []string{account, farahDN} {
		t.Run(who, func(t *testing.T) {
			config := company()
			config.Instead = func(request string) (ldapserver.Result, bool) {
				return ldapserver.Result{Code: 49, Message: "no such pair: " + bindPW + ", " + farahPW + ", farah"}, request == "bind "+who
			}
			server := ldapserver.Start(t, config)
			d, log := openLogged(t, settings(server))
			_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			contains(t, err, "no such pair: ")
			trial, _ := d.Try(t.Context(), "farah", farahPW)
			said := ""
			for _, step := range trial {
				said += step.Detail
			}
			if !strings.Contains(said, "no such pair: ") {
				t.Errorf("the Test said %q", said)
			}
			sent := map[string]string{account: bindPW, farahDN: farahPW}[who]
			if all := err.Error() + said + log.String(); strings.Contains(all, sent) {
				t.Errorf("the password is in %q", all)
			}
		})
	}
	t.Run("a password typed as a name", func(t *testing.T) {
		config := company()
		config.Instead = instead("search", 1, "I can’t look for (uid=hunter2)")
		_, d := serve(t, config)
		_, err := d.SignIn(t.Context(), "hunter2", "farah", anybody) // the one in the field of the other
		contains(t, err, "I can’t look for (uid=…)")
	})
}

func TestSomebodyStaysWhoTheyAreWhenTheirNameChanges(t *testing.T) {
	const uuid = "5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7"
	for _, tt := range []struct {
		name   string
		dn     string
		hidden values
		want   string
	}{
		{"OpenLDAP", farahDN, values{"entryUUID": {uuid}}, uuid},
		{"389 Directory Server", farahDN, values{"entryuuid": {uuid}, "nsuniqueid": {"E3A2A8A1-4a0b11ed-8bd5a4fb-9a9bb6a2"}}, "e3a2a8a1-4a0b11ed-8bd5a4fb-9a9bb6a2"},
		{"a GUID that is none", farahDN, values{"objectGUID": {"short"}}, strings.ToLower(farahDN)},
		{"nothing better", "CN=Farah Nasser, OU=People,dc=example,DC=net", nil, "cn=farah nasser,ou=people,dc=example,dc=net"},
		{"nothing that is one", "Farah, " + people, nil, "farah, " + people},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, d := serve(t, ldapserver.Config{StartTLS: true, Entries: []ldapserver.Entry{
				{DN: tt.dn, Password: farahPW, Attributes: values{"objectClass": {"person"}, "uid": {"farah"}}, Hidden: tt.hidden},
				{DN: account, Password: bindPW},
				{DN: people},
			}})
			got, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			if err != nil || got.Subject != tt.want {
				t.Fatalf("got %+v, %v, want the subject %q", got, err, tt.want)
			}
		})
	}
}

func TestSomebodysNameIsWhateverTheDirectoryHas(t *testing.T) {
	for _, tt := range []struct {
		name       string
		attributes values
		want       directory.Person
	}{
		{"a display name", values{"uid": {"Ada"}, "displayName": {"Ada L."}, "cn": {"Ada Lovelace"}}, directory.Person{Username: "ada", Name: "Ada L."}},
		{"a common name", values{"sAMAccountName": {"ADA"}, "cn": {"Ada Lovelace"}}, directory.Person{Username: "ada", Name: "Ada Lovelace"}},
		{"a given name and a surname", values{"uid": {"ada"}, "givenName": {"Ada"}, "sn": {"Lovelace"}}, directory.Person{Username: "ada", Name: "Ada Lovelace"}},
		{"a surname", values{"uid": {"ada"}, "sn": {"Lovelace"}}, directory.Person{Username: "ada", Name: "Lovelace"}},
		{"no name", values{"uid": {"ada"}, "displayName": {" "}}, directory.Person{Username: "ada"}},
		{"no username", values{"employeeNumber": {"17"}}, directory.Person{Username: "17", StandIn: true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			const dn = "cn=ada," + people
			config := company()
			tt.attributes["objectClass"] = []string{"person"}
			tt.attributes["employeeNumber"] = []string{"17"}
			config.Entries = append(config.Entries, ldapserver.Entry{DN: dn, Password: farahPW, Attributes: tt.attributes})
			s := settings(ldapserver.Start(t, config))
			s.Filter = "(employeeNumber={username})"
			got, err := open(t, s).SignIn(t.Context(), "17", farahPW, anybody)
			if err != nil {
				t.Fatal(err)
			}
			tt.want.Subject, tt.want.DN = dn, dn
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSettingsThatCannotWorkAreSaid(t *testing.T) {
	good := directory.Settings{
		Servers: []string{"ldaps://dc1.example.net", " ldap://dc2.example.net:3389 "}, BindDN: account, BindPassword: bindPW, Base: people,
	}
	if _, err := directory.New(good, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("good settings: %v", err)
	}
	for _, tt := range []struct {
		name    string
		change  func(*directory.Settings)
		setting string
		says    string
	}{
		{"no server", func(s *directory.Settings) { s.Servers = nil }, "directory_servers", "Give the directory's server"},
		{"three servers", func(s *directory.Settings) { s.Servers = append(s.Servers, "ldaps://dc3.example.net") }, "directory_servers", "one backup at most"},
		{"an empty server", func(s *directory.Settings) { s.Servers[1] = " " }, "directory_servers", "is not a server"},
		{"a host alone", func(s *directory.Settings) { s.Servers[0] = "dc1.example.net" }, "directory_servers", "is not a server"},
		{"a web address", func(s *directory.Settings) { s.Servers[0] = "https://dc1.example.net" }, "directory_servers", "is not a server"},
		{"no host", func(s *directory.Settings) { s.Servers[0] = "ldap://" }, "directory_servers", "is not a server"},
		{"no address at all", func(s *directory.Settings) { s.Servers[0] = "ldap://%zz" }, "directory_servers", "is not a server"},
		{"a password in it", func(s *directory.Settings) { s.Servers[0] = "ldaps://me:secret@dc1.example.net" }, "directory_servers", "is not a server"},
		{"a path", func(s *directory.Settings) { s.Servers[0] = "ldaps://dc1.example.net/dc=example" }, "directory_servers", "is not a server"},
		{"a query", func(s *directory.Settings) { s.Servers[0] = "ldaps://dc1.example.net?cn" }, "directory_servers", "is not a server"},
		{"a fragment", func(s *directory.Settings) { s.Servers[0] = "ldaps://dc1.example.net#cn" }, "directory_servers", "is not a server"},
		{"an authority that is none", func(s *directory.Settings) { s.Authority = "none" }, "directory_ca", "not a certificate"},
		{"no bind account", func(s *directory.Settings) { s.BindDN = " " }, "bind_dn", "Give the bind account"},
		{"no bind password", func(s *directory.Settings) { s.BindPassword = "" }, "bind_password", "Give the bind account's password"},
		{"no base", func(s *directory.Settings) { s.Base = " " }, "base_dn", "Give the base DN"},
		{"a base that is no DN", func(s *directory.Settings) { s.Base = "example.net" }, "base_dn", "Give the base DN"},
		{"a filter without the username", func(s *directory.Settings) { s.Filter = "(uid=farah)" }, "user_filter", "needs {username}"},
		{"a filter left open", func(s *directory.Settings) { s.Filter = "(uid={username}" }, "user_filter", "not one a directory understands"},
		{"a filter without brackets", func(s *directory.Settings) { s.Filter = "uid={username}" }, "user_filter", "not one a directory understands"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := good
			s.Servers = append([]string(nil), good.Servers...)
			tt.change(&s)
			_, err := directory.New(s, slog.New(slog.DiscardHandler))
			said, ok := apierr.As(err)
			if !ok || said.Code != apierr.CodeValidation || said.Details["setting"] != tt.setting || !strings.Contains(said.Message, tt.says) {
				t.Fatalf("got %v (%v), want %s to say %q", err, said, tt.setting, tt.says)
			}
		})
	}
}

func TestAServerIsAskedAtItsPort(t *testing.T) {
	for _, tt := range []struct{ server, dialled string }{
		{"ldaps://dc1.example.net", "dc1.example.net:636"},
		{"ldap://dc1.example.net", "dc1.example.net:389"},
		{"ldaps://dc1.example.net:3269/", "dc1.example.net:3269"},
		{"ldap://[2001:db8::10]", "[2001:db8::10]:389"},
	} {
		t.Run(tt.server, func(t *testing.T) {
			s := settings()
			s.Servers = []string{tt.server}
			d := open(t, s)
			var dialled string
			d.DialWith(func(_ context.Context, _, address string) (net.Conn, error) {
				dialled = address
				return nil, errors.New("nowhere")
			})
			_, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			told(t, err, apierr.CodeUnavailable, notAnswering)
			if dialled != tt.dialled {
				t.Fatalf("dialled %q, want %q", dialled, tt.dialled)
			}
		})
	}
}

func TestTheBackupIsAskedWhenTheServerDoesNotAnswer(t *testing.T) {
	backup := ldapserver.Start(t, company())
	untrusted := company()
	untrusted.Encrypted, untrusted.StartTLS = true, false
	busy := company()
	busy.Instead = instead("search", 51, "come back later")
	for _, tt := range []struct {
		name  string
		first func(t *testing.T) string
		says  string
	}{
		{"nobody is there", func(*testing.T) string { return "ldap://127.0.0.1:1" }, "dial tcp 127.0.0.1:1"},
		{"it says nothing", func(t *testing.T) string { return ldapserver.Say(t, []byte{}) }, "EOF"},
		{"it shows a certificate for another name", func(t *testing.T) string {
			return strings.Replace(ldapserver.Start(t, untrusted).Address(), "127.0.0.1", "localhost", 1)
		}, "reach ldaps://localhost"},
		{"it is busy", func(t *testing.T) string { return ldapserver.Start(t, busy).Address() }, "come back later"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings(backup)
			first := tt.first(t)
			s.Servers = []string{first, backup.Address()}
			d, log := openLogged(t, s)
			got, err := d.SignIn(t.Context(), "farah", farahPW, anybody)
			if err != nil || !reflect.DeepEqual(got, farah) {
				t.Fatalf("got %+v, %v", got, err)
			}
			if !strings.Contains(log.String(), "did not answer") || !strings.Contains(log.String(), tt.says) {
				t.Errorf("logged %s", log)
			}
		})
	}

	t.Run("each sign-in asks the server first", func(t *testing.T) {
		server, backup := ldapserver.Start(t, busy), ldapserver.Start(t, company())
		d := open(t, settings(server, backup))
		for range 2 {
			if _, err := d.SignIn(t.Context(), "farah", farahPW, anybody); err != nil {
				t.Fatal(err)
			}
		}
		if searched := strings.Count(strings.Join(server.Asked(), "\n"), "search"); searched != 2 {
			t.Errorf("the server was asked %q", server.Asked())
		}
	})
	t.Run("neither answers", func(t *testing.T) {
		s := settings()
		s.Servers = []string{"ldap://127.0.0.1:1", ldapserver.Say(t, []byte{})}
		_, err := open(t, s).SignIn(t.Context(), "farah", farahPW, anybody)
		told(t, err, apierr.CodeUnavailable, notAnswering)
		contains(t, err, "127.0.0.1:1", "EOF")
	})
}

func TestTheBackupIsNotAskedWhatTheServerAnswered(t *testing.T) {
	for _, tt := range []struct {
		name     string
		config   func(*ldapserver.Config)
		change   func(*directory.Settings)
		code     apierr.Code
		password string
	}{
		{name: "a wrong password", code: apierr.CodeInvalidCredentials, password: "wrong"},
		{name: "a name that nobody has", code: apierr.CodeInvalidCredentials, change: func(s *directory.Settings) { s.Filter = "(uid=x{username})" }},
		{name: "the bind account refused", code: apierr.CodeUnavailable, change: func(s *directory.Settings) { s.BindPassword = "old" }},
		{name: "no such base", code: apierr.CodeUnavailable, change: func(s *directory.Settings) { s.Base = "ou=gone," + base }},
		{
			name: "busy once the password is sent", code: apierr.CodeUnavailable,
			config: func(c *ldapserver.Config) { c.Instead = instead("bind cn=Farah", 51, "come back later") },
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			config := company()
			if tt.config != nil {
				tt.config(&config)
			}
			server, backup := ldapserver.Start(t, config), ldapserver.Start(t, company())
			s := settings(server, backup)
			if tt.change != nil {
				tt.change(&s)
			}
			_, err := open(t, s).SignIn(t.Context(), "farah", cmp.Or(tt.password, farahPW), anybody)
			told(t, err, tt.code, "")
			if asked := backup.Asked(); asked != nil {
				t.Errorf("the backup was asked %q", asked)
			}
		})
	}
}
