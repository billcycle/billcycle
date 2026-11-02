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

package portal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/utils"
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

// However many wrong passwords are sent at once for one address, no more are
// checked than lock it, one after another; and the right one after them is
// answered as they are, unchecked, whether the address is a customer's or
// nobody's.
func TestWrongPasswordsSentAtOnce(t *testing.T) {
	for _, email := range []string{"office@harborpine.example", "nobody@harborpine.example"} {
		t.Run(email, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			until := c.now().Add(password.LockFor)
			wrongs, locks := 0, 0
			for _, err := range atOnce(50, func(int) error {
				_, err := s.SignInWithPassword(t.Context(), email, wrong, false, laptop)
				return err
			}) {
				switch {
				case codeOf(err) == apierr.CodeInvalidCredentials:
					wrongs++
				case codeOf(err) == apierr.CodeAccountLocked && detail(err, "until") == until:
					locks++
				default:
					t.Fatalf("answered %v", err)
				}
			}
			if wrongs != password.FailuresToLock-1 || locks != 50-wrongs {
				t.Fatalf("%d said wrong and %d locked, want %d said wrong", wrongs, locks, password.FailuresToLock-1)
			}
			key := s.tries.Key(laptop.IP)
			if !s.limits.Full(key, password.FailuresToLock, failureWindow) ||
				s.limits.Full(key, password.FailuresToLock+1, failureWindow) {
				t.Fatalf("the network has not sent %d wrong passwords, as many as may be checked", password.FailuresToLock)
			}
			if dana := personAt(t, gdb, hp.Email); dana.FailedSignIns != 0 {
				t.Fatalf("%d counted past the lock", dana.FailedSignIns)
			}
			// With no turn left to hash, it could only wait for one.
			allTurnsTaken(s)
			_, err := s.SignInWithPassword(t.Context(), email, danaPassword, false, phone)
			if codeOf(err) != apierr.CodeAccountLocked || detail(err, "until") != until {
				t.Fatalf("the right password after them = %v, want it answered as they are", err)
			}
		})
	}
}

// From one network, no more wrong passwords are checked than it may send,
// however many addresses they are sent for at once; the rest are refused.
func TestManyAddressesFromOneNetworkAtOnce(t *testing.T) {
	s := newService(openDB(t), newClock(), nil)
	const more = 10
	wrongs, refused := 0, 0
	for _, err := range atOnce(failuresPerNetwork+more, func(i int) error {
		_, err := s.SignInWithPassword(t.Context(), fmt.Sprintf("nobody%d@harborpine.example", i), wrong, false, laptop)
		return err
	}) {
		switch codeOf(err) {
		case apierr.CodeInvalidCredentials:
			wrongs++
		case apierr.CodeRateLimited:
			refused++
		default:
			t.Fatalf("answered %v", err)
		}
	}
	if wrongs != failuresPerNetwork || refused != more {
		t.Fatalf("%d checked and %d refused, want %d and %d", wrongs, refused, failuresPerNetwork, more)
	}
}

// Right passwords count for nothing, however many are sent at once.
func TestRightPasswordsSentAtOnce(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	for i, err := range atOnce(6, func(int) error {
		_, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop)
		return err
	}) {
		if err != nil {
			t.Fatalf("sign-in %d = %v", i, err)
		}
	}
	if n := len(sessionsOf(t, gdb, hp.ID)); n != 6 || personAt(t, gdb, hp.Email).FailedSignIns != 0 {
		t.Fatalf("%d sessions, and %d wrong", n, personAt(t, gdb, hp.Email).FailedSignIns)
	}
	if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) {
		t.Fatal("a right password was counted against the network")
	}
}

// A request given up while it waits, for a place among its network's or for
// the turn of whoever the password was typed for, is no wrong password, and
// holds up nobody after it.
func TestATryGivenUpWhileItWaits(t *testing.T) {
	tests := []struct {
		name, email string
		// held is whose turn somebody else has, "id" being the person's:
		// "" has them hold every place of the network's instead.
		held string
	}{
		{"a place", "office@harborpine.example", ""},
		{"a person's turn", "office@harborpine.example", "id"},
		{"an address's turn", "nobody@harborpine.example", "name:nobody@harborpine.example"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c, nil)
			hp := harbor(t, gdb, c)
			choosePassword(t, gdb, c, hp, danaPassword)
			before := footprint(t, gdb, hp.ID)

			// Given up before it begins, to wait for a place, and otherwise
			// once the person, or the lack of one, has been found.
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if tt.held == "" {
				for range failuresPerNetwork {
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
				id := fmt.Sprintf("id:%d", personAt(t, gdb, hp.Email).ID)
				if err := try.Turn(t.Context(), strings.Replace(tt.held, "id", id, 1)); err != nil {
					t.Fatal(err)
				}
				ctx = givenUpAfterReading(t, gdb, "people", 1)
			}
			if _, err := s.SignInWithPassword(ctx, tt.email, wrong, false, laptop); !errors.Is(err, context.Canceled) || codeOf(err) != "" {
				t.Fatalf("answered %v, want it given up", err)
			}
			unchanged(t, gdb, hp.ID, before)
			if s.limits.Full(s.tries.Key(laptop.IP), 1, failureWindow) || s.unknown.Get(utils.FoldEmail(tt.email)).Failures != 0 {
				t.Fatal("a wrong password was counted")
			}
		})
	}
}

// A wrong password checked while another server locks the person's is
// answered as locked, as the right one is then, and is not counted past the
// lock.
func TestAWrongPasswordWhileItIsLockedElsewhere(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	until := c.now().Add(password.LockFor)
	err := changedWhileChecking(t, s, func() {
		if err := gdb.Session(&gorm.Session{NewDB: true}).Model(&models.Person{}).Where("email_key = ?", hp.EmailKey).
			Update("locked_until", until).Error; err != nil {
			t.Errorf("the lock meanwhile: %v", err)
		}
	}, func() error {
		_, err := s.SignInWithPassword(t.Context(), hp.Email, wrong, false, laptop)
		return err
	})
	if codeOf(err) != apierr.CodeAccountLocked || detail(err, "until") != until {
		t.Fatalf("SignInWithPassword = %v, want locked until %s", err, until)
	}
	if dana := personAt(t, gdb, hp.Email); dana.FailedSignIns != 0 {
		t.Fatalf("%d counted past the lock", dana.FailedSignIns)
	}
}

// Somebody deleted while their turn is waited for is answered as an address
// nobody has.
func TestAPasswordForSomebodyDeletedMeanwhile(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c, nil)
	hp := harbor(t, gdb, c)
	choosePassword(t, gdb, c, hp, danaPassword)
	onRead(t, gdb, "people", 2, false, func(*gorm.DB) {
		if err := gdb.Session(&gorm.Session{NewDB: true}).Where("email_key = ?", hp.EmailKey).Delete(&models.Person{}).Error; err != nil {
			t.Errorf("delete: %v", err)
		}
	})
	if _, err := s.SignInWithPassword(t.Context(), hp.Email, danaPassword, false, laptop); codeOf(err) != apierr.CodeInvalidCredentials {
		t.Fatalf("SignInWithPassword = %v, want it answered as a wrong one", err)
	}
	if s.unknown.Get(hp.EmailKey).Failures != 1 {
		t.Fatal("it was not counted as an address nobody has is")
	}
}
