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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// The directory's health is asked as a sign-in asks it: the servers in turn
// until one answers, and none after it, nor after one whose answer a sign-in
// would stop at, which the bind account's refusal is.
func TestTheDirectorysHealth(t *testing.T) {
	refusing := company()
	refusing.Instead = instead("bind "+account, 49, "")
	gone := func(port string) directory.Step {
		return failed(directory.NotAnswering, "dial tcp 127.0.0.1:"+port+": connect: connection refused")
	}

	for _, tt := range []struct {
		name          string
		first, second string // how each server does: "answers", "refuses" the bind account, or is "gone"
		answered      int    // the server that answered, by its place; -1 for none
		failed        func(one, two string) directory.Trial
	}{
		{name: "the first answers, and the backup is not asked", first: "answers", second: "answers", answered: 0},
		{
			name: "the first is gone", first: "gone", second: "answers", answered: 1,
			failed: func(one, _ string) directory.Trial { return at(one, gone("1"))[:1] },
		},
		{
			name: "the first refuses the bind account", first: "refuses", second: "answers", answered: -1,
			failed: func(one, _ string) directory.Trial {
				return at(one, passed, failed(directory.Refused, "invalid credentials (LDAP 49)"))[1:2]
			},
		},
		{
			name: "both are gone", first: "gone", second: "gone", answered: -1,
			failed: func(one, two string) directory.Trial {
				return directory.Trial{at(one, gone("1"))[0], at(two, gone("2"))[0]}
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := settings()
			var backup *ldapserver.Server
			for i, how := range []string{tt.first, tt.second} {
				if how == "gone" {
					s.Servers = append(s.Servers, "ldap://127.0.0.1:"+strconv.Itoa(i+1))
					continue
				}
				config := company()
				if how == "refuses" {
					config = refusing
				}
				server := ldapserver.Start(t, config)
				s.Servers, s.Authority = append(s.Servers, server.Address()), server.Authority()
				if i == 1 {
					backup = server
				}
			}

			h := open(t, s).Health(t.Context())
			want := ""
			if tt.answered >= 0 {
				want = s.Servers[tt.answered]
			}
			if h.Server != want || (h.Server == "") != (h.Took == 0) {
				t.Fatalf("answered by %q in %v, want %q", h.Server, h.Took, want)
			}
			var failedWant directory.Trial
			if tt.failed != nil {
				failedWant = tt.failed(s.Servers[0], s.Servers[1])
			}
			if got := untimed(t, h.Failed); len(got) != len(failedWant) || len(got) > 0 && !reflect.DeepEqual(got, failedWant) {
				t.Fatalf("failed\n%+v\nwant\n%+v", got, failedWant)
			}
			if h.RefusedAccount() != (tt.first == "refuses") {
				t.Fatalf("refused the account: %v", h.RefusedAccount())
			}
			if asked := backup != nil && len(backup.Asked()) > 0; asked != (tt.answered == 1) {
				t.Fatalf("the backup was asked: %v", asked)
			}
		})
	}
}

// What the check before a save found, which asks every server, says the same
// of the directory's health as asking it would: the first server to answer,
// and how long its own steps took; the servers passed over before it; and
// nothing of the person's steps, nor of a server after the one that answered
// or after one whose answer a sign-in would stop at.
func TestATrialsHealth(t *testing.T) {
	step := func(name, server string, state directory.State, why directory.Why, took time.Duration) directory.Step {
		return directory.Step{Name: name, Server: server, State: state, Why: why, Took: took}
	}
	ms := time.Millisecond
	var (
		reach      = step("reach", "one", directory.Passed, "", 3*ms)
		bind       = step("bind", "one", directory.Passed, "", 4*ms)
		base       = step("base", "one", directory.Passed, "", 5*ms)
		unreached  = step("reach", "one", directory.Failed, directory.NotAnswering, 10*ms)
		refused    = step("bind", "one", directory.Failed, directory.Refused, ms)
		reachTwo   = step("reach", "two", directory.Passed, "", 20*ms)
		bindTwo    = step("bind", "two", directory.Passed, "", 30*ms)
		baseTwo    = step("base", "two", directory.Passed, "", 40*ms)
		untrusted  = step("reach", "two", directory.Failed, directory.NotTrusted, ms)
		person     = step("person", "one", directory.Passed, "", 100*ms)
		notReached = step("bind", "two", directory.NotReached, "", 0)
	)
	for _, tt := range []struct {
		name   string
		trial  directory.Trial
		server string
		took   time.Duration
		failed directory.Trial
	}{
		{"the first answered", directory.Trial{reach, bind, base, untrusted, person}, "one", 12 * ms, nil},
		{"the backup answered", directory.Trial{unreached, reachTwo, bindTwo, baseTwo}, "two", 90 * ms, directory.Trial{unreached}},
		{"the first stopped it", directory.Trial{reach, refused, reachTwo, bindTwo, baseTwo}, "", 0, directory.Trial{refused}},
		{
			"none answered", directory.Trial{unreached, untrusted, notReached, step("person", "", directory.NotReached, "", 0)},
			"", 0, directory.Trial{unreached, untrusted},
		},
		{"nothing was asked", nil, "", 0, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := tt.trial.Health()
			if h.Server != tt.server || h.Took != tt.took || !slices.Equal(h.Failed, tt.failed) {
				t.Fatalf("health %+v", h)
			}
		})
	}
}

// A refused bind account is told apart from the rest, which may be tried
// again soon.
func TestARefusedAccountIsToldApart(t *testing.T) {
	for _, tt := range []struct {
		failed directory.Step
		want   bool
	}{
		{directory.Step{Name: "bind", Why: directory.Refused}, true},
		{directory.Step{Name: "bind", Why: directory.Otherwise}, false},
		{directory.Step{Name: "password", Why: directory.Refused}, false},
		{directory.Step{Name: "reach", Why: directory.NotAnswering}, false},
	} {
		t.Run(strings.Join([]string{tt.failed.Name, string(tt.failed.Why)}, " "), func(t *testing.T) {
			if got := (directory.Health{Failed: []directory.Step{tt.failed}}).RefusedAccount(); got != tt.want {
				t.Fatalf("RefusedAccount = %v", got)
			}
		})
	}
}
