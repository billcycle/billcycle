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
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// creditNoteBody is a credit note as its page is sent.
type creditNoteBody struct {
	Number   string `json:"number"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	IssuedOn string `json:"issued_on"`
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
	Total    int64  `json:"total"`
	Unused   int64  `json:"unused"`
	Customer struct {
		Slug   string   `json:"slug"`
		Name   string   `json:"name"`
		SendTo []string `json:"send_to"`
	} `json:"customer"`
	Applied []struct {
		Invoice string `json:"invoice"`
		Amount  int64  `json:"amount"`
		How     string `json:"how"`
	} `json:"applied"`
	Taxable  bool `json:"taxable"`
	TaxTotal int64
	Taxes    []struct {
		Rate   string `json:"rate"`
		Amount int64  `json:"amount"`
	} `json:"taxes"`
	Invoice  string  `json:"invoice"`
	IssuedBy string  `json:"issued_by"`
	UseOn    *string `json:"use_on"`
	History  []struct {
		ActorName string          `json:"actor_name"`
		Action    string          `json:"action"`
		Details   json.RawMessage `json:"details"`
	} `json:"history"`
}

// New credit note works out and issues a credit note for staff who may void
// invoices: applied now to the invoice it is for, taxed at the customer's
// rates, or kept as account credit; the list, its figures and Account credit
// count them; a credit note's page, its PDF and Send again serve it; the
// customer gets its PDF in the portal; and Activity leads to it.
func TestCreditNotesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	sent := sentDraft(t, a, sam)
	year := time.Now().In(mustZone(t, "America/New_York")).Format("2006")
	first, second := "CN-"+year+"-0001", "CN-"+year+"-0002"

	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/work-out", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "invoice": sent.Number, "amount": 10000, "taxable": true,
			"apply": true}})
	expect(t, rec, http.StatusOK, "")
	worked := decode[struct {
		Number   string `json:"number"`
		Invoices []struct {
			Number string `json:"number"`
			Taxed  bool   `json:"taxed"`
		} `json:"invoices"`
		Invoice *struct {
			Number string `json:"number"`
		} `json:"invoice"`
		Currency string `json:"currency"`
		Rates    []struct {
			Amount int64 `json:"amount"`
		} `json:"rates"`
		Total int64 `json:"total"`
		Limit int64 `json:"limit"`
		Owes  int64 `json:"owes"`
		After int64 `json:"after"`
	}](t, rec)
	if worked.Number != first || len(worked.Invoices) != 1 || worked.Invoice == nil ||
		worked.Invoice.Number != sent.Number || worked.Currency != "USD" || len(worked.Rates) != 2 ||
		worked.Total <= 10000 || worked.Owes != sent.Total || worked.After != sent.Total-worked.Total ||
		worked.Limit != sent.Total ||
		!strings.Contains(rec.Body.String(), `"send_to":["billing@kestrel.example"],"country":"US","region":"VT"`) {
		t.Errorf("worked out: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/work-out", cookie: sam,
		body: map[string]any{"customer": "nobody"}}), http.StatusUnprocessableEntity, "validation_failed")

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "invoice": sent.Number, "reason": "Two seats removed", "amount": 10000,
		"taxable": true, "apply": true, "email": true,
	}})
	expect(t, rec, http.StatusCreated, "")
	applied := decode[creditNoteBody](t, rec)
	if applied.Number != first || applied.Status != models.CreditNoteApplied || applied.Unused != 0 ||
		applied.Total != worked.Total || len(applied.Taxes) != 2 || applied.Invoice != sent.Number ||
		len(applied.Applied) != 1 || applied.Applied[0].How != "issued" || applied.IssuedBy != "Sam Ortiz" {
		t.Errorf("issued: %s", rec.Body)
	}
	var carried []models.Email
	if err := a.db.Where("template = ? AND document_kind = ?", "credit_note", models.DocumentCreditNote).
		Find(&carried).Error; err != nil {
		t.Fatal(err)
	}
	if len(carried) != 1 || carried[0].Subject != "Credit note "+first || !carried[0].AttachPDF ||
		carried[0].ToAddress != "billing@kestrel.example" {
		t.Errorf("the credit note's emails: %+v", carried)
	}
	for _, path := range []string{"", "/message"} {
		rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d%s", carried[0].ID, path),
			cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"credit_note":{"number":"`+first+`"}`) {
			t.Errorf("Emails' %q names no credit note: %s", path, rec.Body)
		}
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam, body: map[string]any{
		"customer": "kestrel-law", "reason": "Site down a day", "amount": 2500,
	}})
	expect(t, rec, http.StatusCreated, "")
	if kept := decode[creditNoteBody](t, rec); kept.Number != second || kept.Status != models.CreditNoteOpen ||
		kept.UseOn == nil || *kept.UseOn != sent.Number {
		t.Errorf("kept: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "reason": " ", "amount": 1}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if !strings.Contains(rec.Body.String(), `"field":"reason"`) {
		t.Errorf("the refusal names no field: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes?customer=kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	list := decode[struct {
		Items   []creditNoteBody `json:"items"`
		Total   int64            `json:"total"`
		Figures struct {
			Issued struct {
				Count int64 `json:"count"`
			} `json:"issued"`
			Held struct {
				Count   int64 `json:"count"`
				Amounts []struct {
					Currency string `json:"currency"`
					Amount   int64  `json:"amount"`
				} `json:"amounts"`
			} `json:"held"`
		} `json:"figures"`
		Today string `json:"today"`
	}](t, rec)
	if list.Total != 2 || len(list.Items) != 2 || list.Items[0].Number != second || list.Figures.Issued.Count != 2 ||
		list.Figures.Held.Count != 1 || len(list.Figures.Held.Amounts) != 1 || list.Figures.Held.Amounts[0].Amount != 2500 ||
		list.Today == "" {
		t.Errorf("the list: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/credit", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	holding := decode[struct {
		Items []struct {
			Customer struct {
				Slug string `json:"slug"`
			} `json:"customer"`
			Note *struct {
				Number string `json:"number"`
			} `json:"note"`
			Amount int64   `json:"amount"`
			UseOn  *string `json:"use_on"`
		} `json:"items"`
	}](t, rec)
	if len(holding.Items) != 1 || holding.Items[0].Note == nil || holding.Items[0].Note.Number != second ||
		holding.Items[0].Amount != 2500 || holding.Items[0].UseOn == nil || *holding.Items[0].UseOn != sent.Number {
		t.Errorf("account credit: %s", rec.Body)
	}

	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + second + "/send", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if again := decode[creditNoteBody](t, rec); len(again.History) != 2 || again.History[0].Action != "credit_notes.sent" {
		t.Errorf("sent again: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + first, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if page := decode[creditNoteBody](t, rec); page.Number != first || page.Customer.Slug != "kestrel-law" {
		t.Errorf("its page: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/CN-1999-0001", cookie: sam}),
		http.StatusNotFound, "not_found")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + first + "/pdf?download=1",
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") ||
		!strings.HasPrefix(rec.Body.String(), "%PDF-") {
		t.Errorf("the PDF: %v", rec.Header())
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/CN-1999-0001/pdf", cookie: sam}),
		http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/credit-notes/" + first + "/pdf", cookie: kestrel})
	expect(t, rec, http.StatusOK, "")
	if !strings.HasPrefix(rec.Body.String(), "%PDF-") {
		t.Error("the portal's PDF is no PDF")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/portal/credit-notes/CN-1999-0001/pdf",
		cookie: kestrel}), http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/activity?area=credit_notes&when=any", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if !strings.Contains(rec.Body.String(), `"credit_note":{"number":"`+second+`"}`) {
		t.Errorf("Activity leads nowhere: %s", rec.Body)
	}

	// Someone who may only look reads them, and issues and sends none.
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes", cookie: vic}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: vic,
		body: map[string]any{"customer": "kestrel-law", "reason": "No", "amount": 1}}), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + second + "/send",
		cookie: vic}), http.StatusForbidden, "forbidden")
}

// What is not New credit note is refused, and a database that fails is a
// 500 that says nothing of why, from each of the credit notes' endpoints,
// leaving nothing issued.
func TestCreditNotesRefusedOrFailing(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "reason": "Down a day", "amount": 2500}})
	expect(t, rec, http.StatusCreated, "")
	number := decode[creditNoteBody](t, rec).Number
	for _, path := range []string{"/api/v1/admin/credit-notes", "/api/v1/admin/credit-notes/work-out"} {
		expect(t, a.do(request{method: http.MethodPost, path: path, cookie: sam, body: "reason"}),
			http.StatusUnprocessableEntity, "validation_failed")
	}

	q := func(table string, after int) testsupport.Fault {
		return testsupport.Fault{Op: testsupport.Query, Table: table, After: after}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		req   request
	}{
		{"listing", q("credit_notes", 0), request{method: http.MethodGet, path: "/api/v1/admin/credit-notes"}},
		{"the figures", testsupport.Fault{Op: testsupport.Row, Table: "credit_notes"},
			request{method: http.MethodGet, path: "/api/v1/admin/credit-notes"}},
		{"account credit", q("payments", 0), request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/credit"}},
		{"opening one", q("credit_notes", 0), request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + number}},
		{"its PDF", q("credit_note_taxes", 0),
			request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + number + "/pdf"}},
		{"working out", q("counters", 0), request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/work-out",
			body: map[string]any{"customer": "kestrel-law"}}},
		{"issuing", trail, request{method: http.MethodPost, path: "/api/v1/admin/credit-notes",
			body: map[string]any{"customer": "kestrel-law", "reason": "Again", "amount": 100}}},
		{"sending again", trail, request{method: http.MethodPost, path: "/api/v1/admin/credit-notes/" + number + "/send"}},
		{"the portal's PDF", q("credit_notes", 0),
			request{method: http.MethodGet, path: "/api/v1/portal/credit-notes/" + number + "/pdf"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			notes, entries := a.rows(&models.CreditNote{}), a.rows(&models.Activity{})
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, tt.fault)
				tt.req.cookie = sam
				if strings.HasPrefix(tt.req.path, "/api/v1/portal/") {
					tt.req.cookie = kestrel
				}
				failed(t, a.do(tt.req))
			})
			if a.rows(&models.CreditNote{}) != notes || a.rows(&models.Activity{}) != entries {
				t.Error("the failure left something written")
			}
		})
	}
}

// mustZone is the time zone named, failing the test when there is none.
func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}
