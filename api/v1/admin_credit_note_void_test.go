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

package v1_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// voidNoteBody is a credit note as its page is sent, with what voiding it
// did.
type voidNoteBody struct {
	Number    string     `json:"number"`
	Status    string     `json:"status"`
	Total     int64      `json:"total"`
	Unused    int64      `json:"unused"`
	VoidedOn  string     `json:"voided_on"`
	VoidedBy  string     `json:"voided_by"`
	VoidedAt  *time.Time `json:"voided_at"`
	TakenBack int64      `json:"taken_back"`
	History   []struct {
		Action string `json:"action"`
	} `json:"history"`
}

// Staff who may void invoices void a credit note once its number is typed,
// taking back what is left of it, and it is then neither voided nor sent
// again; staff who may only look are refused, and a database that fails is
// a 500, leaving it as it was. An invoice voided gives a credit note applied
// to it its share back, and the credit note is open again.
func TestCreditNoteVoidThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "reason": "Site down a day", "amount": 2500}})
	expect(t, rec, http.StatusCreated, "")
	kept := decode[voidNoteBody](t, rec).Number
	path := "/api/v1/admin/credit-notes/" + kept + "/void"

	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{"confirm": "CN"}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if !strings.Contains(rec.Body.String(), `"field":"confirm"`) {
		t.Errorf("the refusal names no field: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: "confirm"}),
		http.StatusUnprocessableEntity, "validation_failed")
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: vic, body: map[string]any{"confirm": kept}}),
		http.StatusForbidden, "forbidden")
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, trail)
		failed(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{"confirm": kept}}))
	})

	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{"confirm": kept}})
	expect(t, rec, http.StatusOK, "")
	voided := decode[voidNoteBody](t, rec)
	if voided.Status != models.CreditNoteVoid || voided.Unused != 0 || voided.TakenBack != 2500 ||
		voided.VoidedOn == "" || voided.VoidedBy != "Sam Ortiz" || voided.VoidedAt == nil ||
		len(voided.History) != 2 || voided.History[0].Action != "credit_notes.voided" {
		t.Errorf("voided: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: map[string]any{"confirm": kept}}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + kept + "/send",
		cookie: sam}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/credit-notes/CN-1999-0001/void", cookie: sam,
		body: map[string]any{"confirm": "CN-1999-0001"}}), http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "invoice": sent.Number, "reason": "Two seats removed", "amount": 1000,
		"apply": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	applied := decode[voidNoteBody](t, rec)
	expect(t, a.do(request{method: http.MethodPut, path: "/api/v1/admin/invoices/" + sent.Number + "/void",
		cookie: sam, body: map[string]any{"reason": "Billed twice.", "confirm": sent.Number}}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + applied.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if back := decode[voidNoteBody](t, rec); back.Status != models.CreditNoteOpen || back.Unused != applied.Total ||
		len(back.History) == 0 || back.History[0].Action != "credit_notes.given_back" {
		t.Errorf("given back: %s", rec.Body)
	}
}
