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

package quotes_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// mailed is an email in the outbox as a test reads it, with what its
// template is given opened.
type mailed struct {
	models.Email
	Params map[string]any
}

// outbox is every email queued, the first first.
func (w *world) outbox(t *testing.T) []mailed {
	t.Helper()
	var rows []models.Email
	if err := w.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := make([]mailed, 0, len(rows))
	for _, r := range rows {
		raw, err := w.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			t.Fatalf("open email %d's parameters: %v", r.ID, err)
		}
		m := mailed{Email: r}
		if err := json.Unmarshal(raw, &m.Params); err != nil {
			t.Fatalf("email %d's parameters: %v", r.ID, err)
		}
		out = append(out, m)
	}
	return out
}

// linksOf are the links to the quote with id, the oldest first.
func (w *world) linksOf(t *testing.T, id uint64) []models.DocumentLink {
	t.Helper()
	var out []models.DocumentLink
	if err := w.db.Where("kind = ? AND document_id = ?", models.LinkQuote, id).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// letter is the send window's email to the addresses given, as it is
// written, sent by somebody who may bill the customer, as Sam may.
func letter(to ...string) quotes.SendInput {
	return quotes.SendInput{To: to, Subject: "Your quote", Message: "Hi Gerald,\n\nHere it is.", Bills: true}
}

// sent sends the quote numbered number as Sam to the addresses given,
// failing the test if it cannot.
func (w *world) sent(t *testing.T, number string, to ...string) *quotes.One {
	t.Helper()
	o, err := w.svc.Send(t.Context(), w.as("sam"), number, letter(to...))
	if err != nil {
		t.Fatalf("send %s: %v", number, err)
	}
	return o
}

// fresh reads the quote numbered number as it is kept.
func (w *world) fresh(t *testing.T, number string) models.Quote {
	t.Helper()
	var q models.Quote
	if err := w.db.Where("number = ?", number).Take(&q).Error; err != nil {
		t.Fatal(err)
	}
	return q
}

// The send window starts from the email the quote's template writes: to
// the addresses the quote names, or else the customer's, with the subject
// and the message for what the editor says it is for, and the last day a
// quote sent today has.
func TestOutgoingIsTheTemplatesEmail(t *testing.T) {
	phase := "Online store, phase 2"
	untitled := ""
	tests := []struct {
		name  string
		to    []string
		title *string
		want  string
	}{
		{"as the quote is kept", []string{"owner@northwind-cycles.example"}, nil,
			"[owner@northwind-cycles.example] \"Quote: Online store\" \"Hi Gerald,\\n\\nHere is our quote " +
				"QUO-2026-0001, for Online store.\" false 2027-01-07"},
		{"to nobody yet", nil, nil,
			"[northwind-cycles@example.com] \"Quote: Online store\" \"Hi Gerald,\\n\\nHere is our quote " +
				"QUO-2026-0001, for Online store.\" false 2027-01-07"},
		{"retitled in the editor", nil, &phase,
			"[northwind-cycles@example.com] \"Quote: Online store, phase 2\" \"Hi Gerald,\\n\\nHere is our " +
				"quote QUO-2026-0001, for Online store, phase 2.\" false 2027-01-07"},
		{"for nothing said", nil, &untitled,
			"[northwind-cycles@example.com] \"Quote QUO-2026-0001 from Fjord Works\" \"Hi Gerald,\\n\\nHere " +
				"is our quote QUO-2026-0001.\" false 2027-01-07"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			in := store(c)
			in.SendTo = tt.to
			w.create(t, w.as("sam"), in)
			o, err := w.svc.Outgoing(t.Context(), "QUO-2026-0001", tt.title)
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%v %q %q %v %s", o.To, o.Subject, o.Message, o.AttachPDF, o.ValidUntil); got != tt.want {
				t.Errorf("outgoing = %s\nwant       %s", got, tt.want)
			}
		})
	}

	w := newWorld(t)
	if _, err := w.svc.Outgoing(t.Context(), "QUO-2026-0404", nil); !isCode(err, apierr.CodeNotFound) {
		t.Errorf("a quote there is not: %v", err)
	}

	// To nobody yet, the customer's people are read for where it goes, which
	// fails as the database does.
	in := store(w.customer(t, "Northwind Cycles", "Woodstock", "USD"))
	in.SendTo = nil
	w.create(t, w.as("sam"), in)
	testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "customer_people"})
	if _, err := w.svc.Outgoing(t.Context(), "QUO-2026-0001", nil); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.Contains(err.Error(), "read the customers' people") {
		t.Errorf("the people unread: %v", err)
	}
}

// A new quote goes to the address of each of the customer's people whose
// Quotes switch is on, beside where their invoices go, and not to that of
// one whose switch is off, wherever it is.
func TestOutgoingFollowsEachPersonsSwitch(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	c.SendTo = []string{"northwind-cycles@example.com", "accounts@northwind.example"}
	if err := w.db.Save(&c).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Model(&models.Membership{}).Where("customer_id = ?", c.ID).Update("quotes_off", true).Error; err != nil {
		t.Fatal(err)
	}
	ana, err := people.Make(t.Context(), w.db, "Ana Ruiz", "ana@northwind.example", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := people.Join(t.Context(), w.db, c.ID, ana, models.MemberOwner, false, "Sam Ortiz", now); err != nil {
		t.Fatal(err)
	}
	in := store(c)
	in.SendTo = nil
	w.create(t, w.as("sam"), in)
	o, err := w.svc.Outgoing(t.Context(), "QUO-2026-0001", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(o.To); got != "[ana@northwind.example accounts@northwind.example]" {
		t.Errorf("goes to %s", got)
	}
}

// isCode reports whether err is the client's error with code.
func isCode(err error, code apierr.Code) bool {
	e, ok := apierr.As(err)
	return ok && e.Code == code
}

// fieldOf is the field the client's error err names, "" for none.
func fieldOf(err error) string {
	e, ok := apierr.As(err)
	if !ok {
		return ""
	}
	field, _ := e.Details["field"].(string)
	return field
}

// Sending a draft keeps it as waiting on its customer, the first version of
// it, with what it said of the business and the customer; each address is
// emailed a link of its own, with the PDF when asked, staff get one to copy,
// and the trail says who sent it where.
func TestSendingADraft(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	w.clock = now.Add(time.Hour)
	yes := true

	// The customer's own address typed in capitals is still theirs, so its
	// email greets the contact; an address typed twice is sent to once.
	o, err := w.svc.Send(t.Context(), w.as("sam"), "QUO-2026-0001", quotes.SendInput{
		To:      []string{" owner@northwind-cycles.example ", "NORTHWIND-CYCLES@example.com", "Owner@northwind-cycles.example"},
		Subject: "  Your quote  for the store ", Message: "Hi Gerald,  \r\n\r\nHere is the quote.\n\n", AttachPDF: &yes,
	})
	if err != nil {
		t.Fatal(err)
	}
	q := o.Quote
	if q.Status != models.QuotePending || q.Version != 1 || q.SentAt == nil || !q.SentAt.Equal(w.clock) ||
		q.SentBy != "Sam Ortiz" || q.ViewedAt != nil || q.RemindedAt != nil || q.Number != "QUO-2026-0001" {
		t.Errorf("sent as %s v%d at %v by %q", q.Status, q.Version, q.SentAt, q.SentBy)
	}
	if a := q.SentAs; a == nil || a.Business.Name != "Fjord Works" || a.Customer.Name != "Northwind Cycles" ||
		!a.ShowRates || a.Language != "en" {
		t.Errorf("sent as %+v", a)
	}
	if want := []string{"owner@northwind-cycles.example", "NORTHWIND-CYCLES@example.com"}; !slices.Equal(q.SendTo, want) {
		t.Errorf("sent to %v, want %v", q.SendTo, want)
	}
	if got := w.fresh(t, "QUO-2026-0001"); got.Version != 1 || got.Status != models.QuotePending {
		t.Errorf("kept as %s v%d", got.Status, got.Version)
	}

	mails := w.outbox(t)
	ls := w.linksOf(t, q.ID)
	if len(mails) != 2 || len(ls) != 3 {
		t.Fatalf("%d emails and %d links, want 2 and 3", len(mails), len(ls))
	}
	for i, m := range mails {
		l := ls[i]
		if m.Template != "quote" || m.Subject != "Your quote for the store" || m.ToAddress != q.SendTo[i] ||
			m.DocumentKind != models.LinkQuote || m.DocumentID == nil || *m.DocumentID != q.ID || !m.AttachPDF ||
			m.Params["link"] != w.links.URL(l) || !strings.HasPrefix(w.links.URL(l), site+"/q/") ||
			m.Params["message"] != "Hi Gerald,\n\nHere is the quote." || m.Params["amount"] != "$3,900.15" ||
			m.Params["monthly"] != "$150.00" || m.Params["valid"] != "Jan 7, 2027" ||
			m.Params["valid_long"] != "January 7, 2027" || l.Email != q.SendTo[i] {
			t.Errorf("email %d = %s to %s about %s %v, %v", i, m.Template, m.ToAddress, m.DocumentKind, m.DocumentID,
				m.Params)
		}
	}
	if mails[0].ToName != "" || mails[1].ToName != "Gerald Park" {
		t.Errorf("greeted %q and %q", mails[0].ToName, mails[1].ToName)
	}
	if !ls[2].IsStaffs() || !w.links.Opens(ls[2]) {
		t.Errorf("staff's link %+v", ls[2])
	}
	if got := w.trail(t); !slices.Equal(got, []string{"quotes.draft_made QUO-2026-0001", "quotes.sent QUO-2026-0001"}) {
		t.Errorf("trail %v", got)
	}
	var entry models.Activity
	if err := w.db.Where("action = ?", quotes.ActionSent).Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	var said struct {
		To      []string `json:"to"`
		Version int      `json:"version"`
		Until   string   `json:"valid_until"`
	}
	if err := json.Unmarshal([]byte(entry.Details), &said); err != nil {
		t.Fatal(err)
	}
	if entry.ActorName != "Sam Ortiz" || len(said.To) != 2 || said.Version != 1 || said.Until != "2027-01-07" ||
		strings.Contains(entry.Details, "total_before") || strings.Contains(entry.Details, "valid_before") {
		t.Errorf("trail says %s by %s", entry.Details, entry.ActorName)
	}

	// The page has staff's link and where it stands, the latest first.
	p, err := w.svc.Page(t.Context(), "QUO-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	var stands []string
	for _, a := range p.Stands {
		stands = append(stands, a.Action)
	}
	if p.StaffLink != w.links.URL(ls[2]) || !slices.Equal(stands, []string{"quotes.sent", "quotes.draft_made"}) {
		t.Errorf("page has %s and %v", p.StaffLink, stands)
	}
	if w.svc.SentOn(q) != "2026-12-08" || w.svc.SentOn(models.Quote{}) != "" {
		t.Errorf("sent on %q", w.svc.SentOn(q))
	}
}

// Sent again, a quote waiting on its customer is the next version, as it was
// kept or as the editor changed it, with its number and its links: those
// sent before open the latest. Who viewed it starts again; the trail says
// what changed.
func TestSendingAgain(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	first := w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example")
	early := w.linksOf(t, first.Quote.ID)[0]
	if _, err := w.svc.Open(t.Context(), w.links.Token(early)); err != nil {
		t.Fatal(err)
	}

	// As it is: the same lines, version 2, viewed by nobody.
	w.clock = now.Add(2 * time.Hour)
	again := w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example", "gerald@northwind-cycles.example")
	q := again.Quote
	if q.Version != 2 || q.ViewedAt != nil || q.ViewedBy != "" || q.RemindedAt != nil || !q.SentAt.Equal(w.clock) ||
		q.Total != first.Quote.Total || len(again.Lines) != 3 {
		t.Errorf("sent again as v%d, viewed %v by %q, reminded %v, total %d", q.Version, q.ViewedAt, q.ViewedBy,
			q.RemindedAt, q.Total)
	}

	// Changed in the editor: what it comes to is worked out again, and the
	// trail says what it came to before; the first link opens the change.
	in := store(c)
	in.Title, in.Lines = "Online store, smaller", in.Lines[:1]
	w.clock = now.Add(3 * time.Hour)
	changed, err := w.svc.Send(t.Context(), w.as("lee"), "QUO-2026-0001",
		quotes.SendInput{To: []string{"owner@northwind-cycles.example"}, Subject: "Changed", Message: "Smaller.",
			Quote: &in})
	if err != nil {
		t.Fatal(err)
	}
	if q := changed.Quote; q.Version != 3 || q.Title != "Online store, smaller" || q.MonthlyTotal != 0 ||
		len(changed.Lines) != 1 || q.SentBy != "Lee Park" || q.Number != "QUO-2026-0001" {
		t.Errorf("changed to v%d %q, %d a month, %d lines, by %s", q.Version, q.Title, q.MonthlyTotal,
			len(changed.Lines), q.SentBy)
	}
	opened, err := w.svc.Open(t.Context(), w.links.Token(early))
	if err != nil || opened.Quote.Version != 3 || len(opened.Lines) != 1 {
		t.Errorf("the first link opens %+v, %v", opened, err)
	}
	var entry models.Activity
	if err := w.db.Where("action = ?", quotes.ActionSentAgain).Order("id DESC").Take(&entry).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(entry.Details, `"total_before":390015`) || !strings.Contains(entry.Details, `"monthly_before":15000`) {
		t.Errorf("the trail says %s", entry.Details)
	}
	want := []string{
		"quotes.draft_made QUO-2026-0001", "quotes.sent QUO-2026-0001", "quotes.viewed QUO-2026-0001",
		"quotes.sent_again QUO-2026-0001", "quotes.sent_again QUO-2026-0001", "quotes.viewed QUO-2026-0001",
	}
	if got := w.trail(t); !slices.Equal(got, want) {
		t.Errorf("trail %v\nwant  %v", got, want)
	}
}

// A quote that ran out is sent again only with a new last day, which makes
// it wait on its customer again; one waiting is given a new day as well.
// The trail says the day it had before.
func TestExtendingAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.create(t, w.as("sam"), store(c))
	w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example")
	w.clock = time.Date(2027, 1, 12, 15, 0, 0, 0, time.UTC)

	if _, err := w.svc.Send(t.Context(), w.as("sam"), "QUO-2026-0001", letter("owner@northwind-cycles.example")); !isCode(err, apierr.CodeValidation) ||
		!strings.Contains(err.Error(), "ran out on January 7, 2027") {
		t.Errorf("sent again without a day: %v", err)
	}
	in := letter("owner@northwind-cycles.example")
	in.ValidUntil = "2027-02-11"
	o, err := w.svc.Send(t.Context(), w.as("sam"), "QUO-2026-0001", in)
	if err != nil {
		t.Fatal(err)
	}
	if q := o.Quote; q.ValidUntil != "2027-02-11" || q.Standing("2027-01-12") != models.QuotePending || q.Version != 2 {
		t.Errorf("extended to %s, %s, v%d", q.ValidUntil, q.Standing("2027-01-12"), q.Version)
	}
	// The editor's own day does as well.
	w.clock = time.Date(2027, 2, 20, 15, 0, 0, 0, time.UTC)
	edited := store(c)
	edited.ValidUntil = "2027-03-01"
	if _, err := w.svc.Send(t.Context(), w.as("sam"), "QUO-2026-0001", quotes.SendInput{
		To: []string{"owner@northwind-cycles.example"}, Subject: "Again", Message: "Again.", Quote: &edited,
	}); err != nil {
		t.Fatal(err)
	}
	var entries []models.Activity
	if err := w.db.Where("action = ?", quotes.ActionExtended).Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !strings.Contains(entries[0].Details, `"valid_before":"2027-01-07"`) {
		t.Errorf("extended %+v", entries)
	}
	if got := w.trail(t); got[len(got)-1] != "quotes.sent_again QUO-2026-0001" {
		t.Errorf("trail %v", got)
	}
}

// What is not sent is refused, saying why, under the field at fault where
// there is one, and leaves the quote as it was with no email queued.
func TestSendingRefused(t *testing.T) {
	type setup func(t *testing.T, w *world, c models.Customer)
	none := func(*testing.T, *world, models.Customer) {}
	sentOnce := func(t *testing.T, w *world, _ models.Customer) {
		w.sent(t, "QUO-2026-0001", "owner@northwind-cycles.example")
		if err := w.db.Exec("DELETE FROM emails").Error; err != nil {
			t.Fatal(err)
		}
	}
	answered := func(status string) setup {
		return func(t *testing.T, w *world, c models.Customer) {
			sentOnce(t, w, c)
			w.stood(t, "QUO-2026-0001", status, "2027-01-07")
		}
	}
	other := store(models.Customer{Slug: "kestrel-law"})
	nobody := store(models.Customer{Slug: "nobody"})
	empty := store(models.Customer{Slug: "northwind-cycles"})
	empty.Lines = nil
	tests := []struct {
		name   string
		setup  setup
		number string
		in     quotes.SendInput
		code   apierr.Code
		field  string
	}{
		{"to nobody", none, "", quotes.SendInput{To: []string{" "}, Subject: "Quote", Message: "Hi."},
			apierr.CodeValidation, "to"},
		{"to no address", none, "", quotes.SendInput{To: []string{"gerald"}, Subject: "Quote", Message: "Hi."},
			apierr.CodeValidation, "to"},
		{"with no subject", none, "", quotes.SendInput{To: []string{"a@b.example"}, Message: "Hi."},
			apierr.CodeValidation, "subject"},
		{"with no message", none, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Quote"},
			apierr.CodeValidation, "message"},
		{"on no day", none, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q", Message: "Hi.",
			ValidUntil: "soon"}, apierr.CodeValidation, "valid_until"},
		{"a quote there is not", none, "QUO-2026-0404", letter("a@b.example"), apierr.CodeNotFound, ""},
		{"with an editor that is wrong", none, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q",
			Message: "Hi.", Quote: &nobody}, apierr.CodeValidation, "customer"},
		{"to someone archived", func(t *testing.T, w *world, c models.Customer) {
			if err := w.db.Model(&c).Update("archived_at", now).Error; err != nil {
				t.Fatal(err)
			}
		}, "", letter("a@b.example"), apierr.CodeConflict, ""},
		{"approved", answered(models.QuoteApproved), "", letter("a@b.example"), apierr.CodeConflict, ""},
		{"declined", answered(models.QuoteDeclined), "", letter("a@b.example"), apierr.CodeConflict, ""},
		{"run out, with no day", func(t *testing.T, w *world, c models.Customer) {
			sentOnce(t, w, c)
			w.stood(t, "QUO-2026-0001", models.QuotePending, "2026-12-01")
		}, "", letter("a@b.example"), apierr.CodeValidation, "valid_until"},
		{"until a day gone", none, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q",
			Message: "Hi.", ValidUntil: "2026-12-07"}, apierr.CodeValidation, "valid_until"},
		{"until before it is dated", func(t *testing.T, w *world, _ models.Customer) {
			if err := w.db.Model(&models.Quote{}).Where("number = ?", "QUO-2026-0001").
				Update("issued_on", "2026-12-20").Error; err != nil {
				t.Fatal(err)
			}
		}, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q", Message: "Hi.",
			ValidUntil: "2026-12-10"}, apierr.CodeValidation, "valid_until"},
		{"to another customer once sent", func(t *testing.T, w *world, c models.Customer) {
			sentOnce(t, w, c)
			w.customer(t, "Kestrel Law", "Burlington", "USD")
		}, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q", Message: "Hi.", Quote: &other},
			apierr.CodeValidation, "customer"},
		{"with no lines", none, "", quotes.SendInput{To: []string{"a@b.example"}, Subject: "Q", Message: "Hi.",
			Quote: &empty}, apierr.CodeValidation, "lines"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
			w.create(t, w.as("sam"), store(c))
			tt.setup(t, w, c)
			before := w.fresh(t, "QUO-2026-0001")
			number := tt.number
			if number == "" {
				number = "QUO-2026-0001"
			}
			_, err := w.svc.Send(t.Context(), w.as("sam"), number, tt.in)
			if !isCode(err, tt.code) || fieldOf(err) != tt.field {
				t.Fatalf("got %v, want %s on %q", err, tt.code, tt.field)
			}
			if after := w.fresh(t, "QUO-2026-0001"); after.Version != before.Version || after.Status != before.Status {
				t.Errorf("left as %s v%d", after.Status, after.Version)
			}
			if n := len(w.outbox(t)); n != 0 {
				t.Errorf("%d emails queued", n)
			}
		})
	}
}

// A draft sent from the editor goes to the customer the editor names, with
// the lines it says.
func TestSendingADraftFromTheEditor(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	k := w.customer(t, "Kestrel Law", "Burlington", "USD")
	w.create(t, w.as("sam"), store(c))
	in := store(k)
	in.Lines = append(in.Lines, invoices.LineInput{Kind: models.LineItem, Description: "Training",
		Quantity: 1000, UnitPrice: 50000})
	o, err := w.svc.Send(t.Context(), w.as("sam"), "QUO-2026-0001", quotes.SendInput{
		To: []string{"owner@kestrel-law.example"}, Subject: "Q", Message: "Hi.", Quote: &in,
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.Quote.CustomerID != k.ID || o.Customer.Name != "Kestrel Law" || len(o.Lines) != 4 ||
		o.Quote.SentAs.Customer.Name != "Kestrel Law" {
		t.Errorf("sent to %d (%s) with %d lines", o.Quote.CustomerID, o.Customer.Name, len(o.Lines))
	}
}
