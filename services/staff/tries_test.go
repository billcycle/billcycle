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

package staff

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// atOnce makes n tries at once, and returns what each was answered.
func atOnce(n int, try func(i int) error) []error {
	answers := make([]error, n)
	var all sync.WaitGroup
	for i := range n {
		all.Go(func() { answers[i] = try(i) })
	}
	all.Wait()
	return answers
}

// said is an answer whole: its code, its words and what it adds to them, for
// telling whether two are the same.
func said(err error) string {
	return fmt.Sprintf("%s: %v (until %v, %v tries)", codeOf(err), err, detail(err, "until"), detail(err, "tries"))
}

// heldToTheLock fails the test unless, of answers to wrong passwords typed
// at once for one account or username, as many said so as come before the
// lock and every other was the lock's own answer, the same for all of them,
// with as many counted against the network as were checked. It returns the
// lock's answer.
func heldToTheLock(t *testing.T, s *Service, answers []error) string {
	t.Helper()
	wrong, locked := 0, map[string]int{}
	for _, err := range answers {
		switch codeOf(err) {
		case apierr.CodeInvalidCredentials, apierr.CodeValidation:
			wrong++
		case apierr.CodeAccountLocked:
			locked[said(err)]++
		default:
			t.Fatalf("answered %v", err)
		}
	}
	if wrong != failuresToLock-1 || len(locked) != 1 {
		t.Fatalf("%d of %d said wrong, and the rest %v, want %d and one answer", wrong, len(answers), locked, failuresToLock-1)
	}
	key := s.tries.Key(laptop.IP)
	if !s.limits.Full(key, failuresToLock, failureWindow) || s.limits.Full(key, failuresToLock+1, failureWindow) {
		t.Fatalf("the network has not sent %d wrong passwords, as many as may be checked", failuresToLock)
	}
	for answer := range locked {
		return answer
	}
	return ""
}

// However many wrong passwords are sent at once for one username, no more
// are checked than lock it, one after another; and the right one after them
// is answered as they are, unchecked, whether anybody has the username or
// not.
func TestWrongPasswordsSentAtOnce(t *testing.T) {
	for _, username := range []string{"lchen", "nobody"} {
		t.Run(username, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			locked := heldToTheLock(t, s, atOnce(50, func(int) error {
				_, err := s.SignIn(t.Context(), username, "wrong-but-long-enough", laptop)
				return err
			}))
			if !strings.Contains(locked, c.now().Add(lockFor).String()) {
				t.Fatalf("answered %q, want locked for %s", locked, lockFor)
			}
			if username == "lchen" {
				a := reload(t, gdb, lee.ID)
				if names := actionsNamed(t, gdb); a.FailedSignIns != 0 || len(names) != 1 || names[0] != ActionLocked {
					t.Fatalf("%d counted past the lock, and the trail is %q", a.FailedSignIns, names)
				}
			}
			// With no turn left to hash, it could only wait for one.
			allTurnsTaken(s)
			_, err := s.SignIn(t.Context(), username, leePassword, phone)
			if got := said(err); got != locked {
				t.Fatalf("the right password after them = %q, want %q", got, locked)
			}
		})
	}
}

// Signing in, typing the password again to confirm a change and changing it
// share one lock, and one turn: sent at once, they are held to it together.
func TestEveryWayToTypeAPasswordSharesTheTurn(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	p := &signIn(t, s, "lchen", leePassword, laptop).Principal
	const typed = "wrong-but-long-enough"
	ways := []func() error{
		func() error { _, err := s.SignIn(t.Context(), "lchen", typed, laptop); return err },
		func() error { _, err := s.ConfirmPassword(t.Context(), p, typed, laptop); return err },
		func() error {
			_, err := s.ChangePassword(t.Context(), p, typed, "quiet-harbor-maple-88", laptop)
			return err
		},
	}
	heldToTheLock(t, s, atOnce(30, func(i int) error { return ways[i%len(ways)]() }))
}

// askedAbout is how many passwords the directory has been asked about for p.
func askedAbout(server *ldapserver.Server, p dirPerson) int {
	n := 0
	for _, request := range server.Asked() {
		if request == "bind "+p.dn() {
			n++
		}
	}
	return n
}

// The directory is asked about no more wrong passwords sent at once than
// lock one of its people, however many of their names they are sent for: its
// own count of them goes no further than BillCycle's.
func TestWrongDirectoryPasswordsSentAtOnce(t *testing.T) {
	for _, tt := range []struct {
		name string
		// joined is whether they have signed in before, and so have an
		// account.
		joined bool
	}{{"an account's", true}, {"somebody's with none yet", false}} {
		t.Run(tt.name, func(t *testing.T) {
			server := company(t, []dirPerson{sasha}, []dirPerson{sasha}, nil)
			s, _, _, _ := withDirectory(t, server)
			if tt.joined {
				signIn(t, s, "sasha", sasha.password, phone)
			}
			before := askedAbout(server, sasha)
			heldToTheLock(t, s, atOnce(30, func(i int) error {
				_, err := s.SignIn(t.Context(), sashas[i%len(sashas)], "wrong", laptop)
				return err
			}))
			if n := askedAbout(server, sasha) - before; n != failuresToLock {
				t.Fatalf("the directory was asked about %d passwords, want %d", n, failuresToLock)
			}
		})
	}
}

// From one network, no more wrong passwords are checked than it may send,
// however many usernames they are sent for at once; the rest are refused.
func TestManyUsernamesFromOneNetworkAtOnce(t *testing.T) {
	s := newService(openDB(t), newClock())
	const more = 10
	wrong, refused := 0, 0
	for _, err := range atOnce(failuresPerAddress+more, func(i int) error {
		_, err := s.SignIn(t.Context(), fmt.Sprintf("guess%d", i), "wrong-but-long-enough", laptop)
		return err
	}) {
		switch codeOf(err) {
		case apierr.CodeInvalidCredentials:
			wrong++
		case apierr.CodeRateLimited:
			refused++
		default:
			t.Fatalf("answered %v", err)
		}
	}
	if wrong != failuresPerAddress || refused != more {
		t.Fatalf("%d checked and %d refused, want %d and %d", wrong, refused, failuresPerAddress, more)
	}
}

// Right passwords count for nothing, however many people of one office send
// theirs at once.
func TestRightPasswordsSentAtOnce(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := addStaff(t, gdb, c, "sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	for i, err := range atOnce(8, func(i int) error {
		username, plain := "lchen", leePassword
		if i%2 == 1 {
			username, plain = "sam", samPassword
		}
		_, err := s.SignIn(t.Context(), username, plain, laptop)
		return err
	}) {
		if err != nil {
			t.Fatalf("sign-in %d = %v", i, err)
		}
	}
	for _, id := range []uint64{lee.ID, sam.ID} {
		if a := reload(t, gdb, id); a.FailedSignIns != 0 || len(sessionsOf(t, gdb, id)) != 4 {
			t.Fatalf("%s has %d wrong and %d sessions", a.Username, a.FailedSignIns, len(sessionsOf(t, gdb, id)))
		}
	}
	if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
		t.Fatal("a right password was counted against the network")
	}
}

// A request given up while it waits, for a place among its network's or for
// the turn of whoever the password was typed for, is no wrong password, and
// holds up nobody after it.
func TestATryGivenUpWhileItWaits(t *testing.T) {
	const typed = "wrong-but-long-enough"
	tests := []struct {
		name string
		// held is whose turn somebody else has, "id" being the account's: ""
		// has them hold every place of the network's instead.
		held string
		// reads is how many times the account is looked for before it
		// waits.
		reads int
		call  func(ctx context.Context, s *Service, p *Principal) error
	}{
		{"a place", "", 0, func(ctx context.Context, s *Service, _ *Principal) error {
			_, err := s.SignIn(ctx, "lchen", typed, laptop)
			return err
		}},
		{"a place, to confirm a change", "", 0, func(ctx context.Context, s *Service, p *Principal) error {
			_, err := s.ConfirmPassword(ctx, p, typed, laptop)
			return err
		}},
		{"an account's turn", "id", 1, func(ctx context.Context, s *Service, _ *Principal) error {
			_, err := s.SignIn(ctx, "lchen", typed, laptop)
			return err
		}},
		{"a username's turn", "name:nobody", 1, func(ctx context.Context, s *Service, _ *Principal) error {
			_, err := s.SignIn(ctx, "nobody", typed, laptop)
			return err
		}},
		{"their own turn, to confirm a change", "id", 0, func(ctx context.Context, s *Service, p *Principal) error {
			_, err := s.ConfirmPassword(ctx, p, typed, laptop)
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
			in := signIn(t, s, "lchen", leePassword, phone)
			before := footprint(t, gdb, lee.ID)

			if tt.held == "" {
				for range failuresPerAddress {
					try, err := s.tries.Start(t.Context(), laptop.IP)
					if err != nil {
						t.Fatal(err)
					}
					defer try.Done()
				}
			} else {
				try, err := s.tries.Start(t.Context(), "")
				if err != nil {
					t.Fatal(err)
				}
				defer try.Done()
				if err := try.Turn(t.Context(), strings.Replace(tt.held, "id", fmt.Sprintf("id:%d", lee.ID), 1)); err != nil {
					t.Fatal(err)
				}
			}
			ctx := givenUp(t)
			if tt.reads > 0 {
				ctx = givenUpAfterReading(t, gdb, "staff", tt.reads)
			}
			if err := tt.call(ctx, s, &in.Principal); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("answered %v, want it given up", err)
			}
			unchanged(t, gdb, lee.ID, before)
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) || s.unknown.Get("nobody").Failures != 0 {
				t.Fatal("a wrong password was counted")
			}
		})
	}
}

// With the directory on, a request is given up as well while it waits for
// the turn of whoever the directory found, or of a name that it finds nobody
// by: the directory has not heard of the password then.
func TestADirectoryTryGivenUpWhileItWaits(t *testing.T) {
	for _, tt := range []struct{ name, typed, held string }{
		{"somebody's turn", "farah@example.net", personName(directory.Person{Subject: farah.uuid}.Key())},
		{"a username's turn", "nobody", "nobody"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, leave := context.WithCancel(t.Context())
			config := companyConfig([]dirPerson{farah}, []dirPerson{farah}, nil)
			config.Instead = func(request string) (ldapserver.Result, bool) {
				if strings.HasPrefix(request, "search") {
					// There is only the turn to wait for once this is answered.
					time.AfterFunc(20*time.Millisecond, leave)
				}
				return ldapserver.Result{}, false
			}
			server := ldapserver.Start(t, config)
			s, _, _, _ := withDirectory(t, server)
			before, err := s.tries.Start(t.Context(), "")
			if err != nil {
				t.Fatal(err)
			}
			defer before.Done()
			if err := before.Turn(t.Context(), "name:"+tt.held); err != nil {
				t.Fatal(err)
			}
			if _, err := s.SignIn(ctx, tt.typed, farahPW, laptop); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("answered %v, want it given up", err)
			}
			for _, request := range server.Asked() {
				if strings.HasPrefix(request, "bind ") && request != "bind "+dirAccount {
					t.Fatalf("the directory was asked to %s", request)
				}
			}
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) || s.unknown.Get(tt.held).Failures != 0 {
				t.Fatal("a wrong password was counted")
			}
		})
	}
}

// A wrong password checked while another server locks the account is
// answered as locked, as the right one is then, and is not counted past the
// lock.
func TestAWrongPasswordWhileTheAccountIsLockedElsewhere(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	lee := addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	until := c.now().Add(lockFor)
	err := changedWhileChecking(t, s, func() {
		if err := gdb.Model(&models.Staff{}).Where("id = ?", lee.ID).Update("locked_until", until).Error; err != nil {
			t.Errorf("the lock meanwhile: %v", err)
		}
	}, func() error {
		_, err := s.SignIn(t.Context(), "lchen", "wrong-but-long-enough", laptop)
		return err
	})
	if codeOf(err) != apierr.CodeAccountLocked || !sameTime(detail(err, "until"), until) {
		t.Fatalf("SignIn = %v, want locked until %s", err, until)
	}
	if a := reload(t, gdb, lee.ID); a.FailedSignIns != 0 || len(actions(t, gdb)) != 0 {
		t.Fatalf("%d counted past the lock, with %d on the trail", a.FailedSignIns, len(actions(t, gdb)))
	}
}

// So is one the directory is asked about while another server, or a code
// typed wrong, locks the account: the right one signs nobody in then, and a
// wrong one is not counted past the lock.
func TestADirectoryPasswordWhileTheAccountIsLockedElsewhere(t *testing.T) {
	for _, tt := range []struct{ name, typed string }{{"the right one", farahPW}, {"a wrong one", "wrong"}} {
		t.Run(tt.name, func(t *testing.T) {
			// What happens as the directory is asked about her password.
			var meanwhile atomic.Pointer[func()]
			config := companyConfig([]dirPerson{farah}, []dirPerson{farah}, nil)
			config.Instead = func(request string) (ldapserver.Result, bool) {
				if lock := meanwhile.Load(); lock != nil && request == "bind "+farah.dn() {
					(*lock)()
				}
				return ldapserver.Result{}, false
			}
			s, gdb, c, _ := withDirectory(t, ldapserver.Start(t, config))
			account := signIn(t, s, "farah", farahPW, laptop).Staff.ID
			until := c.now().Add(lockFor)
			lock := func() {
				if err := gdb.Model(&models.Staff{}).Where("id = ?", account).Update("locked_until", until).Error; err != nil {
					t.Errorf("the lock meanwhile: %v", err)
				}
			}
			meanwhile.Store(&lock)

			_, err := s.SignIn(t.Context(), "farah", tt.typed, phone)
			if codeOf(err) != apierr.CodeAccountLocked || !sameTime(detail(err, "until"), until) {
				t.Fatalf("SignIn = %v, want locked until %s", err, until)
			}
			if a := reload(t, gdb, account); a.FailedSignIns != 0 {
				t.Fatalf("%d counted past the lock", a.FailedSignIns)
			}
			if n := len(sessionsOf(t, gdb, account)); n != 1 {
				t.Fatalf("%d sessions, want only the one from before", n)
			}
		})
	}
}
