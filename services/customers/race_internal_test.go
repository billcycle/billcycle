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

package customers

import (
	"errors"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

type usd struct{}

func (usd) Current() settings.Values {
	return settings.Values{General: settings.General{Currency: "USD", Language: "en", TimeZone: "UTC"}}
}

// A customer the index refused because another was saved with its name at
// the same moment is told what the form would have said a moment later: who
// has the name now. Any other failure is passed on as it is, and so is one
// looking for who has it.
func TestRacedSaysWhatTheFormWouldHave(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	svc := New(gdb, usd{}, Options{}, testsupport.Logger())
	first, err := svc.Add(t.Context(), audit.Staff(7, "Sam Ortiz"), Input{Name: "Birchwood Books", Email: "hello@birchwood.example"})
	if err != nil {
		t.Fatal(err)
	}
	second := &models.Customer{NameKey: first.NameKey, EmailKey: "other@birchwood.example"}

	err = svc.raced(t.Context(), errRace, second, 0)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || e.Message != "A customer has this name." {
		t.Errorf("raced = %v, want the name's clash", err)
	}
	if err := svc.raced(t.Context(), errRace, second, first.ID); err == nil || err.Error() != "conflict: Another customer was saved at the same moment. Save again." {
		t.Errorf("raced against itself = %v, want to be asked to save again", err)
	}
	other := errors.New("the disk is full")
	if err := svc.raced(t.Context(), other, second, 0); !errors.Is(err, other) {
		t.Errorf("raced = %v, want the failure passed on", err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "customers"})
	if err := svc.raced(t.Context(), errRace, second, 0); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("raced with the lookup failing = %v, want that failure", err)
	}
}

// The ID of a customer not read yet is 0, the ID nobody has.
func TestIDOfNobody(t *testing.T) {
	if idOf(nil) != 0 || idOf(&models.Customer{ID: 12}) != 12 {
		t.Error("idOf is wrong")
	}
}
