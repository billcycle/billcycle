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

package customfields

import (
	"errors"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// A field the index refused because another was saved with its name at the
// same moment is told what the window would have said a moment later: which
// field has the name now. Any other failure is passed on as it is, and so is
// one looking for who has it.
func TestRacedSaysWhatTheWindowWould(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	svc := New(gdb, Options{}, testsupport.Logger())
	first, err := svc.Add(t.Context(), audit.Staff(7, "Sam Ortiz"), Input{
		On: models.FieldOnCustomer, Kind: models.FieldYesNo, Name: "PO required",
	})
	if err != nil {
		t.Fatal(err)
	}
	second := &models.CustomField{RecordKind: first.RecordKind, NameKey: utils.FoldName("po REQUIRED"), VarName: first.VarName}

	err = svc.raced(t.Context(), errRace, second, true)
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeConflict || e.Message != "Another field on the same kind of record is called that." {
		t.Errorf("raced = %v, want the name's clash", err)
	}
	other := errors.New("the disk is full")
	if err := svc.raced(t.Context(), other, second, true); !errors.Is(err, other) {
		t.Errorf("raced = %v, want the failure passed on", err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"})
	if err := svc.raced(t.Context(), errRace, second, true); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("raced with the lookup failing = %v, want that failure", err)
	}
}
