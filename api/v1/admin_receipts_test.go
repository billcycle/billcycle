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
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// receiptEmailsBody is a payment's page as it says where the receipt went,
// and who was told of a bank payment's start and its return.
type receiptEmailsBody struct {
	Receipt       string `json:"receipt"`
	ReceiptEmails []struct {
		ID     uint64  `json:"id"`
		To     string  `json:"to"`
		Status string  `json:"status"`
		SentAt *string `json:"sent_at"`
		Error  string  `json:"error"`
	} `json:"receipt_emails"`
	BankEmails []struct {
		Template string  `json:"template"`
		Name     string  `json:"name"`
		To       string  `json:"to"`
		Status   string  `json:"status"`
		SentAt   *string `json:"sent_at"`
	} `json:"bank_emails"`
}

// receiptLinks are the links in every receipt email queued, the first first.
func (a *api) receiptLinks() []string {
	a.t.Helper()
	var rows []models.Email
	if err := a.db.Where("template = ?", "receipt").Order("id").Find(&rows).Error; err != nil {
		a.t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		raw, err := a.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			a.t.Fatal(err)
		}
		var params map[string]any
		if err := json.Unmarshal(raw, &params); err != nil {
			a.t.Fatal(err)
		}
		out = append(out, params["link"].(string))
	}
	return out
}

// Recording a payment offers the addresses its receipt would go to, which
// the invoice's page offers too. Recorded with its receipt emailed, the
// payment's page lists the email: on its way, then sent, or failed with why
// until somebody deals with it. The email's link opens the receipt without
// signing in, by its number and then as its PDF, until it runs out.
func TestReceiptsEmailedThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	first := sentDraft(t, a, sam)
	today := time.Now().UTC().Format(time.DateOnly)
	number := "PAY-" + today[:4] + "-0001"
	receipt := "RCT" + number[3:]

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/open/kestrel-law", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		SendTo []string `json:"send_to"`
	}](t, rec); !slices.Equal(got.SendTo, []string{"billing@kestrel.example"}) {
		t.Fatalf("open: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + first.Number, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	// The receipt goes where the customer's invoices go, and the payment
	// comes in one of the ways Settings › Payments offers.
	if got := decode[struct {
		ReceiptTo   []string `json:"receipt_to"`
		HandMethods []string `json:"hand_methods"`
	}](t, rec); !slices.Equal(got.ReceiptTo, []string{"billing@kestrel.example"}) ||
		!slices.Equal(got.HandMethods, []string{"check", "transfer", "other"}) {
		t.Fatalf("the invoice: %s", rec.Body)
	}

	body := checkBody(first.Total, first.Number, first.Total)
	body["email_receipt"] = true
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	made := decode[receiptEmailsBody](t, rec)
	if made.Receipt != receipt || len(made.ReceiptEmails) != 1 || made.ReceiptEmails[0].To != "billing@kestrel.example" ||
		made.ReceiptEmails[0].Status != "queued" || made.ReceiptEmails[0].SentAt != nil || made.ReceiptEmails[0].Error != "" {
		t.Fatalf("recorded: %s", rec.Body)
	}
	id := made.ReceiptEmails[0].ID

	// The page says what became of the email.
	page := func(changes map[string]any) receiptEmailsBody {
		t.Helper()
		if err := a.db.Model(&models.Email{}).Where("id = ?", id).Updates(changes).Error; err != nil {
			t.Fatal(err)
		}
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[receiptEmailsBody](t, rec)
	}
	if got := page(map[string]any{"status": "failed", "last_error": "550 mailbox full"}).ReceiptEmails; got[0].Status != "failed" ||
		got[0].Error != "550 mailbox full" {
		t.Errorf("failed: %+v", got)
	}
	if got := page(map[string]any{"handled_at": time.Now()}).ReceiptEmails; got[0].Status != "failed" || got[0].Error != "" {
		t.Errorf("failed, and dealt with: %+v", got)
	}
	if got := page(map[string]any{"status": "sent", "sent_at": time.Now()}).ReceiptEmails; got[0].Status != "sent" ||
		got[0].SentAt == nil {
		t.Errorf("sent: %+v", got)
	}
	if got := page(map[string]any{}); got.BankEmails == nil || len(got.BankEmails) != 0 {
		t.Errorf("a payment by check told of a bank's answer: %+v", got.BankEmails)
	}

	// The emails that tell of a bank payment's start and its return are
	// filed with its receipt, and are told apart from it: written in beside
	// the receipt's own here, as how a bank payment comes to send them is not
	// what is tested.
	var carried models.Email
	if err := a.db.Take(&carried, id).Error; err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		template, status string
		sent             *time.Time
	}{{"bank_started", "sent", &carried.CreatedAt}, {"bank_returned", "queued", nil}} {
		told := carried
		told.ID, told.Template, told.Status, told.SentAt, told.DedupeKey = 0, e.template, e.status, e.sent, nil
		told.ToName = "Maya Brooks"
		if err := a.db.Create(&told).Error; err != nil {
			t.Fatal(err)
		}
	}
	got := page(map[string]any{})
	if len(got.ReceiptEmails) != 1 || got.ReceiptEmails[0].ID != id {
		t.Errorf("the receipt's emails are %+v, want its own alone", got.ReceiptEmails)
	}
	if b := got.BankEmails; len(b) != 2 || b[0].Template != "bank_started" || b[0].Name != "Maya Brooks" ||
		b[0].To != "billing@kestrel.example" || b[0].Status != "sent" || b[0].SentAt == nil ||
		b[1].Template != "bank_returned" || b[1].Status != "queued" || b[1].SentAt != nil {
		t.Errorf("the bank's emails are %+v", b)
	}

	links := a.receiptLinks()
	if len(links) != 1 {
		t.Fatalf("%d receipt emails, want 1", len(links))
	}
	_, token, ok := strings.Cut(links[0], "/r/")
	if !ok || token == "" {
		t.Fatalf("%q is not a receipt's link", links[0])
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/receipt-links/" + token})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Number string `json:"number"`
	}](t, rec); got.Number != receipt {
		t.Fatalf("opened by its link: %s", rec.Body)
	}
	for _, c := range []struct{ query, kind string }{{"", "inline"}, {"?download=1", "attachment"}} {
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/receipt-links/" + token + "/pdf" + c.query})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" ||
			h.Get("Content-Disposition") != c.kind+`; filename="`+receipt+` Kestrel Law.pdf"; filename*=UTF-8''`+receipt+`%20Kestrel%20Law.pdf` ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("the receipt by its link%s is %v", c.query, h)
		}
	}

	// A link that opens nothing is not found; one that has run out says so,
	// and to whom it was sent.
	for _, path := range []string{"/api/v1/receipt-links/nothing", "/api/v1/receipt-links/nothing/pdf"} {
		expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusNotFound, "not_found")
	}
	if err := a.db.Model(&models.DocumentLink{}).Where("kind = ?", models.LinkReceipt).
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/receipt-links/" + token, "/api/v1/receipt-links/" + token + "/pdf"} {
		rec = a.do(request{method: http.MethodGet, path: path})
		expect(t, rec, http.StatusGone, "link_expired")
		if e := decode[errorBody](t, rec); e.Details["number"] != receipt || e.Details["sent_to"] != "b•••g@kestrel.example" ||
			e.Details["stopped_at"] == nil {
			t.Errorf("run out: %s", rec.Body)
		}
	}
}
