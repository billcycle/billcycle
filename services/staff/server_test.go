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
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

func TestAddAnAdminFromTheServer(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)

	got, err := s.AddAdminFromServer(t.Context(), NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam@harborpine.example", Role: models.RoleViewer})
	if err != nil || got.Staff.Role != models.RoleAdmin || got.Temporary == "" || got.Staff.TemporarySetBy != "" {
		t.Fatalf("AddAdminFromServer = %+v, %v", got, err)
	}
	trail := actions(t, gdb)
	if len(trail) != 1 || trail[0].Action != ActionAdded || trail[0].ActorKind != models.ActorSystem || details(t, trail[0])["via"] != viaCommandLine {
		t.Fatalf("trail %+v", trail)
	}
	if in := signIn(t, s, "sortiz", got.Temporary, laptop); !in.Staff.MustChoosePassword() {
		t.Fatal("the new Admin need not choose a password")
	}
	if _, err := s.AddAdminFromServer(t.Context(), NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam@harborpine.example"}); codeOf(err) != apierr.CodeConflict {
		t.Fatalf("a username somebody has = %v", err)
	}
	if _, err := s.AddAdminFromServer(t.Context(), NewMember{Name: "", Username: "pmoss", Email: "pat@harborpine.example"}); codeOf(err) != apierr.CodeValidation {
		t.Fatalf("no name = %v", err)
	}
}

// The way back in: an Admin locked, turned off and signed in somewhere they
// cannot reach is given a temporary password, and nothing else stands in
// the way.
func TestATemporaryPasswordFromTheServer(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	sam := addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	signIn(t, s, "sortiz", samPassword, phone)
	for range failuresToLock {
		_, _ = s.SignIn(t.Context(), "sortiz", "wrong-but-long-enough", laptop)
	}
	if err := gdb.Model(sam).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}

	got, err := s.TemporaryPasswordFromServer(t.Context(), " SOrtiz ")
	if err != nil || got.SignedOut != 1 || got.Staff.Disabled || got.Staff.LockedUntil != nil {
		t.Fatalf("TemporaryPasswordFromServer = %+v, %v", got, err)
	}
	trail := actions(t, gdb)
	last := trail[len(trail)-1]
	if d := details(t, last); last.Action != ActionTemporarySet || d["via"] != viaCommandLine || d["turned_on"] != true {
		t.Fatalf("trail ends %+v", last)
	}
	signIn(t, s, "sortiz", got.Temporary, laptop)

	if _, err := s.TemporaryPasswordFromServer(t.Context(), "nobody"); codeOf(err) != apierr.CodeNotFound {
		t.Fatalf("nobody = %v", err)
	}
}

func TestAdmins(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	addStaff(t, gdb, c, "lchen", "Lee Chen", models.RoleBilling, leePassword)
	addStaff(t, gdb, c, "arivera", "Alex Rivera", models.RoleAdmin, leePassword)
	admins, err := s.Admins(t.Context())
	if err != nil || len(admins) != 2 || admins[0].Username != "arivera" || admins[1].Username != "sortiz" {
		t.Fatalf("Admins = %+v, %v", admins, err)
	}
}

// An Admin added from the server, given up while the temporary password
// waits its turn to be hashed, is a fault, and is not added.
func TestAddingAnAdminFromTheServerGivenUp(t *testing.T) {
	gdb, c := openDB(t), newClock()
	s := newService(gdb, c)
	err := givenUpAfterHashing(t, s, 0, func(ctx context.Context) error {
		_, err := s.AddAdminFromServer(ctx, NewMember{Name: "Sam Ortiz", Username: "sortiz", Email: "sam@harborpine.example"})
		return err
	})
	if !errors.Is(err, context.Canceled) || codeOf(err) != "" {
		t.Fatalf("AddAdminFromServer = %v, want it given up", err)
	}
	if admins, err := s.Admins(t.Context()); err != nil || len(admins) != 0 {
		t.Fatalf("Admins = %+v, %v, want none", admins, err)
	}
}

// A temporary password from the server that cannot be set, at whichever
// step, leaves the account as it was: still turned off and locked, and
// signed in where it was.
func TestATemporaryPasswordFromTheServerThatFails(t *testing.T) {
	steps := []struct {
		name, said string
		// fault is the statement that fails; with none, the request is given
		// up while the temporary password waits its turn to be hashed.
		fault *testsupport.Fault
	}{
		{name: "waiting to hash it", said: context.Canceled.Error()},
		{name: "ending the sessions", said: "read the sessions", fault: &testsupport.Fault{Op: testsupport.Query, Table: "staff_sessions"}},
	}
	for _, tt := range steps {
		t.Run(tt.name, func(t *testing.T) {
			gdb, c := openDB(t), newClock()
			s := newService(gdb, c)
			sam := addStaff(t, gdb, c, "sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
			signIn(t, s, "sortiz", samPassword, phone)
			for range failuresToLock {
				_, _ = s.SignIn(t.Context(), "sortiz", "wrong-but-long-enough", laptop)
			}
			if err := gdb.Model(sam).Update("disabled", true).Error; err != nil {
				t.Fatal(err)
			}
			c.advance(time.Minute)
			before := footprint(t, gdb, sam.ID)

			var err error
			if tt.fault == nil {
				// Given up once the account has been found.
				ctx := givenUpAfterReading(t, gdb, "staff", 1)
				allTurnsTaken(s)
				_, err = s.TemporaryPasswordFromServer(ctx, "sortiz")
			} else {
				err = whileFailing(t, gdb, *tt.fault, func() error {
					_, err := s.TemporaryPasswordFromServer(t.Context(), "sortiz")
					return err
				})
			}
			if err == nil || codeOf(err) != "" || !strings.Contains(err.Error(), tt.said) {
				t.Fatalf("TemporaryPasswordFromServer = %v, want a fault: %s", err, tt.said)
			}
			unchanged(t, gdb, sam.ID, before)
		})
	}
}
