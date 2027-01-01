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

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// refundedNoteBody is a credit note as its page is sent, with what of it
// went back to the customer and what would go back now.
type refundedNoteBody struct {
	Number  string `json:"number"`
	Status  string `json:"status"`
	Total   int64  `json:"total"`
	Unused  int64  `json:"unused"`
	Refunds []struct {
		Amount  int64  `json:"amount"`
		On      string `json:"on"`
		By      string `json:"by"`
		Payment struct {
			Number    string `json:"number"`
			Method    string `json:"method"`
			Reference string `json:"reference"`
			Online    bool   `json:"online"`
		} `json:"payment"`
	} `json:"refunds"`
	Back *struct {
		Payment struct {
			Number string `json:"number"`
		} `json:"payment"`
		Amount int64 `json:"amount"`
	} `json:"back"`
}

// A credit note's credit goes back through a check Kestrel Law paid an
// invoice with: worked out with the most that can, issued refunded at once
// by staff who may refund, or refunded later from its page, which says
// through which payment and how much. The list counts what went back, and
// staff who may not refund are refused both ways; a database that fails is
// a 500, leaving nothing refunded.
func TestCreditNoteRefundsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(10000, sent.Number, 10000)})
	expect(t, rec, http.StatusCreated, "")
	paid := decode[struct {
		Number string `json:"number"`
	}](t, rec).Number

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/work-out", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "invoice": sent.Number, "amount": 20000, "refund": true}})
	expect(t, rec, http.StatusOK, "")
	worked := decode[struct {
		Limit int64 `json:"limit"`
		Back  *struct {
			Payment struct {
				Number string `json:"number"`
				Method string `json:"method"`
			} `json:"payment"`
			Amount int64 `json:"amount"`
		} `json:"back"`
	}](t, rec)
	if worked.Back == nil || worked.Back.Payment.Number != paid || worked.Back.Payment.Method != "check" ||
		worked.Back.Amount != 10000 || worked.Limit != 10000 {
		t.Errorf("worked out to refund: %s", rec.Body)
	}

	// New credit note's own path keeps the credit, whatever it is sent.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "invoice": sent.Number, "reason": "Site down a day", "amount": 5000, "refund": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	kept := decode[refundedNoteBody](t, rec)
	if kept.Status != models.CreditNoteOpen || kept.Unused != 5000 || len(kept.Refunds) != 0 {
		t.Errorf("kept: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/refunded", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "invoice": sent.Number, "reason": "Two seats removed",
			"amount": 3000, "refund": true}})
	expect(t, rec, http.StatusCreated, "")
	refunded := decode[refundedNoteBody](t, rec)
	if refunded.Status != models.CreditNoteRefunded || refunded.Unused != 0 || len(refunded.Refunds) != 1 ||
		refunded.Refunds[0].Amount != 3000 || refunded.Refunds[0].By != "Sam Ortiz" ||
		refunded.Refunds[0].Payment.Number != paid || refunded.Refunds[0].Payment.Reference != "3134" ||
		refunded.Refunds[0].Payment.Online || refunded.Back != nil {
		t.Errorf("issued refunded: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/refunded", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "invoice": sent.Number, "reason": "Too much",
			"amount": 8000, "refund": true}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if !strings.Contains(rec.Body.String(), `"field":"amount"`) {
		t.Errorf("the refusal names no field: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/refunded", cookie: sam,
		body: "reason"}), http.StatusUnprocessableEntity, "validation_failed")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + kept.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if page := decode[refundedNoteBody](t, rec); page.Back == nil || page.Back.Payment.Number != paid ||
		page.Back.Amount != 7000 {
		t.Errorf("its page: %s", rec.Body)
	}

	// Someone who may only look is refused both ways, and changes nothing.
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + kept.Number + "/refund",
		cookie: vic}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/refunded", cookie: vic,
		body: map[string]any{"customer": "kestrel-law", "reason": "No", "amount": 1, "refund": true}}),
		http.StatusForbidden, "forbidden")

	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"refunding", trail, request{method: http.MethodPost,
			path: "/api/v1/admin/credit-notes/" + kept.Number + "/refund"}},
		{"issuing refunded", trail, request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/refunded",
			body: map[string]any{"customer": "kestrel-law", "reason": "Again", "amount": 100, "refund": true}}},
		{"its refunds", q("refunds", 0), request{method: http.MethodGet,
			path: "/api/v1/admin/credit-notes/" + kept.Number}},
		{"the figures", testsupport.Fault{Op: testsupport.Row, Table: "refunds"},
			request{method: http.MethodGet, path: "/api/v1/admin/credit-notes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			notes, refunds := a.rows(&models.CreditNote{}), a.rows(&models.Refund{})
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				failed(t, a.do(tt.req))
			})
			if a.rows(&models.CreditNote{}) != notes || a.rows(&models.Refund{}) != refunds {
				t.Error("the failure left something written")
			}
		})
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + kept.Number + "/refund",
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if back := decode[refundedNoteBody](t, rec); back.Status != models.CreditNoteRefunded || back.Unused != 0 ||
		len(back.Refunds) != 1 || back.Refunds[0].Amount != 5000 || back.Back != nil {
		t.Errorf("refunded: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + kept.Number + "/refund",
		cookie: sam}), http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/CN-1999-0001/refund",
		cookie: sam}), http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[struct {
		Items   []refundedNoteBody `json:"items"`
		Figures struct {
			Refunded struct {
				Count   int64 `json:"count"`
				Amounts []struct {
					Amount int64 `json:"amount"`
				} `json:"amounts"`
			} `json:"refunded"`
		} `json:"figures"`
	}](t, rec)
	if len(list.Items) != 2 || len(list.Items[0].Refunds) != 1 || list.Figures.Refunded.Count != 2 ||
		len(list.Figures.Refunded.Amounts) != 1 || list.Figures.Refunded.Amounts[0].Amount != 8000 {
		t.Errorf("the list: %s", rec.Body)
	}

	// Payments' Refunds tab lists each by its credit note, and why it was given.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/refunds", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	tab := decode[struct {
		Items []struct {
			Payment    string `json:"payment"`
			CreditNote string `json:"credit_note"`
			Note       string `json:"note"`
		} `json:"items"`
	}](t, rec)
	if len(tab.Items) != 2 || tab.Items[0].CreditNote != kept.Number || tab.Items[0].Payment != paid ||
		tab.Items[0].Note != "Site down a day" || tab.Items[1].CreditNote != refunded.Number {
		t.Errorf("the Refunds tab: %s", rec.Body)
	}
}
