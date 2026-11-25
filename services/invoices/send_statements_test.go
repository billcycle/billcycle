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

package invoices_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// billedAt adds a customer whose invoices go to to, who owes an invoice due
// on each day of due.
func (w *world) billedAt(t *testing.T, name string, to []string, due ...string) *models.Customer {
	t.Helper()
	c := w.customer(t, name, "Burlington", "VT", func(c *models.Customer) { c.Contact, c.SendTo = "Nora Fields", to })
	for _, day := range due {
		w.owing(t, c, "Website care", day, []string{"billing@example.com"})
	}
	return c
}

// slugsOf are the address names of cs.
func slugsOf(cs ...*models.Customer) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Slug
	}
	return out
}

// The window that sends several their statements lists everybody who owes in
// a currency, the most overdue first and those who owe as much by name, each
// with what they owe, what of it is late, where their invoices go, whether
// they are archived, and whether they were sent a statement today. One due
// today is not late yet, and one sent a statement yesterday is as one never
// sent any.
func TestStatementsAreOffered(t *testing.T) {
	w := reminding(t)
	books := []string{"billing@kestrel.example", "books@kestrel.example"}
	harbor := w.billedAt(t, "Harbor and Pine", nil, today)
	osprey := w.billedAt(t, "Osprey Charter", nil, "2026-11-20", "2026-11-25")
	kestrel := w.billedAt(t, "Kestrel Law", books, "2026-11-20", "2026-12-20")
	abbey := w.billedAt(t, "Abbey Books", nil, "2026-12-20")
	w.customer(t, "Quiet Office", "Burlington", "VT")
	willow := w.customer(t, "Willow Creek", "Burlington", "VT", func(c *models.Customer) { c.Currency = "CAD" })
	one := w.owing(t, willow, "Website care", "2026-12-20", []string{"billing@example.com"}).Invoice.Total
	w.archive(t, osprey)

	w.clock = w.clock.Add(-24 * time.Hour)
	if _, err := w.svc.SendStatements(t.Context(), sam, slugsOf(harbor), ""); err != nil {
		t.Fatal(err)
	}
	w.clock = w.clock.Add(24 * time.Hour)
	if _, err := w.svc.SendStatements(t.Context(), sam, slugsOf(abbey), ""); err != nil {
		t.Fatal(err)
	}

	usd := []invoices.StatementOffered{
		{Slug: osprey.Slug, Name: "Osprey Charter", Total: 2 * one, Overdue: 2 * one, To: []string{osprey.Email}, Archived: true},
		{Slug: kestrel.Slug, Name: "Kestrel Law", Total: 2 * one, Overdue: one, To: books},
		{Slug: abbey.Slug, Name: "Abbey Books", Total: one, To: []string{abbey.Email}, SentToday: true},
		{Slug: harbor.Slug, Name: "Harbor and Pine", Total: one, To: []string{harbor.Email}},
	}
	for _, tt := range []struct {
		asked, currency string
		want            []invoices.StatementOffered
	}{
		{"", "USD", usd},
		{" usd", "USD", usd},
		{"cad", "CAD", []invoices.StatementOffered{{Slug: willow.Slug, Name: "Willow Creek", Total: one, To: []string{willow.Email}}}},
		{"eur", "EUR", []invoices.StatementOffered{}},
	} {
		got, err := w.svc.StatementsOffered(t.Context(), tt.asked)
		if err != nil {
			t.Fatal(err)
		}
		if want := (invoices.StatementsOffered{
			Currency: tt.currency, From: "2026-11-01", Today: today, Customers: tt.want,
		}); fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
			t.Errorf("in %q, offered\n%+v, want\n%+v", tt.asked, got, want)
		}
	}
	_, err := w.svc.StatementsOffered(t.Context(), "dollars")
	if e, field := refusal(t, err); e.Code != apierr.CodeValidation || field != "currency" {
		t.Errorf("in dollars, refused %s of %q", e.Code, field)
	}
}

// Several are each sent their own statement from the day chosen, at every
// address their invoices go to, in the words of its template, in the order
// they are given and once each; and one sent a statement that day already is
// passed over, until the next day.
func TestStatementsAreSentAtOnce(t *testing.T) {
	w := reminding(t)
	kestrel := w.billedAt(t, "Kestrel Law", []string{"billing@kestrel.example", "books@kestrel.example"}, "2026-11-20")
	harbor := w.billedAt(t, "Harbor and Pine", nil, "2026-12-20")
	osprey := w.billedAt(t, "Osprey Charter", nil, "2026-11-20")
	w.archive(t, osprey)
	if _, _, err := w.svc.SendStatement(t.Context(), sam, harbor.Slug, note("ada@harbor.example")); err != nil {
		t.Fatal(err)
	}
	mails, entries := len(w.outbox(t)), len(w.entries(t))

	all := slugsOf(osprey, harbor, kestrel, osprey)
	got, err := w.svc.SendStatements(t.Context(), sam, all, "2026-10-01")
	if want := (invoices.StatementsSent{Sent: 2, Today: 1}); err != nil || got != want {
		t.Fatalf("SendStatements = %+v, %v; want %+v", got, err, want)
	}
	kept := w.statements(t)[1:]
	if len(kept) != 2 || kept[0].CustomerID != osprey.ID || kept[1].CustomerID != kestrel.ID {
		t.Fatalf("%d more statements are kept, want Osprey's, then Kestrel's", len(kept))
	}
	for _, s := range kept {
		if s.StartsOn != "2026-10-01" || s.EndsOn != today || s.SentBy != "Sam Ortiz" || len(s.Content) == 0 {
			t.Errorf("kept one from %s to %s, by %s, of %d bytes", s.StartsOn, s.EndsOn, s.SentBy, len(s.Content))
		}
	}
	sent := w.outbox(t)[mails:]
	var went []string
	for _, m := range sent {
		went = append(went, m.ToAddress)
		if m.Template != "statement" || m.Subject != "Your statement, December 8, 2026" || !m.AttachPDF ||
			m.Params["message"] != "Hi Nora,\n\nHere is your statement of account." || m.Params["from"] != "Oct 1, 2026" {
			t.Errorf("wrote to %s %+v", m.ToAddress, m.Email)
		}
	}
	if want := []string{osprey.Email, "billing@kestrel.example", "books@kestrel.example"}; !slices.Equal(went, want) {
		t.Errorf("wrote to %v, want %v", went, want)
	}
	if *sent[0].DocumentID != kept[0].ID || *sent[1].DocumentID != kept[1].ID || *sent[2].DocumentID != kept[1].ID {
		t.Error("an email carries another customer's statement")
	}
	trail := w.entries(t)[entries:]
	if len(trail) != 2 || trail[1].Action != invoices.ActionStatementSent || *trail[1].Customer != kestrel.ID ||
		said(t, trail[1].Details) != said(t, map[string]any{"to": went[1:], "from": "2026-10-01", "until": today}) {
		t.Errorf("the trail says %+v", trail)
	}

	if got, err = w.svc.SendStatements(t.Context(), sam, all, ""); err != nil || got != (invoices.StatementsSent{Today: 3}) {
		t.Errorf("asked again: %+v, %v; want every one passed over", got, err)
	}
	w.clock = w.clock.Add(24 * time.Hour)
	if got, err = w.svc.SendStatements(t.Context(), sam, all, ""); err != nil || got != (invoices.StatementsSent{Sent: 3}) {
		t.Errorf("asked the next day: %+v, %v; want every one sent", got, err)
	}
	if last := w.statements(t); last[len(last)-1].StartsOn != "2026-11-01" {
		t.Errorf("without a day, one starts on %s", last[len(last)-1].StartsOn)
	}
}

// meanwhile is the documents service with something else going on, the once,
// while it draws a statement.
type meanwhile struct {
	invoices.Documents
	do func()
}

func (m *meanwhile) Statement(st documents.Statement, opt documents.Options) (*documents.File, error) {
	if do := m.do; do != nil {
		m.do = nil
		do()
	}
	return m.Documents.Statement(st, opt)
}

// Somebody else on staff sends one its statement while it is drawn with
// several: they are sent no second one, and are counted as passed over.
func TestAStatementSentMeanwhileIsPassedOver(t *testing.T) {
	w := reminding(t)
	kestrel := w.billedAt(t, "Kestrel Law", nil, "2026-11-20")
	harbor := w.billedAt(t, "Harbor and Pine", nil, "2026-12-20")
	d := w.drawing()
	d.real = &meanwhile{d.real, func() {
		if _, _, err := w.svc.SendStatement(t.Context(), sam, kestrel.Slug, note("nora@kestrel.example")); err != nil {
			t.Error(err)
		}
	}}
	got, err := w.svc.SendStatements(t.Context(), sam, slugsOf(kestrel, harbor), "")
	if want := (invoices.StatementsSent{Sent: 1, Today: 1}); err != nil || got != want {
		t.Errorf("SendStatements = %+v, %v; want %+v", got, err, want)
	}
	if rows := w.statements(t); len(rows) != 2 || rows[0].CustomerID != kestrel.ID || rows[1].CustomerID != harbor.ID {
		t.Errorf("%d statements are kept, want one for each", len(rows))
	}
}

// Two on staff who send the same customers their statements at the same
// moment send each one between them.
func TestStatementsAskedForTwiceAreSentOnce(t *testing.T) {
	w := reminding(t)
	all := slugsOf(w.billedAt(t, "Kestrel Law", nil, "2026-11-20"), w.billedAt(t, "Harbor and Pine", nil, "2026-12-20"))
	mails := len(w.outbox(t))
	var got [2]invoices.StatementsSent
	var errs [2]error
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i], errs[i] = w.svc.SendStatements(t.Context(), sam, all, "") })
	}
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		t.Fatal(err)
	}
	if got[0].Sent+got[1].Sent != 2 || got[0].Today+got[1].Today != 2 {
		t.Errorf("they came to %+v and %+v, want two sent and two passed over between them", got[0], got[1])
	}
	if kept, sent := len(w.statements(t)), len(w.outbox(t))-mails; kept != 2 || sent != 2 {
		t.Errorf("%d are kept and %d emailed, want one each", kept, sent)
	}
}

// Whom to send to and from when are checked before anything is sent.
func TestStatementsAtOnceAreRefused(t *testing.T) {
	w := reminding(t)
	c := w.billedAt(t, "Kestrel Law", nil, "2026-11-20")
	mails := len(w.outbox(t))
	for name, tt := range map[string]struct {
		slugs       []string
		from        string
		code        apierr.Code
		field, says string
	}{
		"to nobody":     {nil, "", apierr.CodeValidation, "customers", "Choose who is sent their statement."},
		"to too many":   {make([]string, invoices.MaxStatements+1), "", apierr.CodeValidation, "customers", "Choose at most 50 customers to send statements at once."},
		"from no day":   {slugsOf(c), "soon", apierr.CodeValidation, "from", "Give the day the statement starts as a date."},
		"from tomorrow": {slugsOf(c), "2026-12-09", apierr.CodeValidation, "from", "A statement cannot start after today."},
		"to one nobody has": {[]string{c.Slug, "nobody"}, "", apierr.CodeNotFound, "",
			`There is no customer "nobody".`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := w.svc.SendStatements(t.Context(), sam, tt.slugs, tt.from)
			if e, field := refusal(t, err); e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q: %q", e.Code, field, e.Message)
			}
		})
	}
	if len(w.statements(t)) != 0 || len(w.outbox(t)) != mails {
		t.Error("a request refused sent something")
	}
}

// Trouble stops the rest and is said, what was sent before it stays sent,
// and asking again sends the rest alone.
func TestStatementsAtOnceInTrouble(t *testing.T) {
	for _, tt := range []struct {
		fault testsupport.Fault
		says  string
		sent  int
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "find the customers", 0},
		{testsupport.Fault{Op: testsupport.Query, Table: "statements"}, "find who was sent a statement", 0},
		{testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, "read the customer's invoices", 0},
		{testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, "hold the customer to send a statement to", 0},
		{testsupport.Fault{Op: testsupport.Query, Table: "statements", After: 2}, "find whether the customer was sent a statement", 1},
		{testsupport.Fault{Op: testsupport.Create, Table: "statements", After: 1}, "keep the statement as it is sent", 1},
		{testsupport.Fault{Op: testsupport.Create, Table: "activity", After: 1}, "record customers.statement_sent", 1},
	} {
		t.Run(tt.says, func(t *testing.T) {
			w := reminding(t)
			all := slugsOf(w.billedAt(t, "Kestrel Law", nil, "2026-11-20"), w.billedAt(t, "Harbor and Pine", nil, "2026-12-20"))
			t.Run("in trouble", func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				got, err := w.svc.SendStatements(t.Context(), sam, all, "")
				if got != (invoices.StatementsSent{Sent: tt.sent}) || !errors.Is(err, testsupport.ErrInjected) ||
					!strings.Contains(err.Error(), tt.says) {
					t.Fatalf("SendStatements = %+v, %v; want %d sent, and trouble saying %q", got, err, tt.sent, tt.says)
				}
			})
			got, err := w.svc.SendStatements(t.Context(), sam, all, "")
			if want := (invoices.StatementsSent{Sent: 2 - tt.sent, Today: tt.sent}); err != nil || got != want {
				t.Errorf("asked again: %+v, %v; want %+v", got, err, want)
			}
		})
	}
	for _, tt := range []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Query, Table: "statements"}, "find who was sent a statement"},
		{testsupport.Fault{Op: testsupport.Row, Table: "invoices"}, "find the customers who owe"},
	} {
		t.Run("offering them, "+tt.fault.Table, func(t *testing.T) {
			w := reminding(t)
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := w.svc.StatementsOffered(t.Context(), ""); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.says) {
				t.Errorf("StatementsOffered = %v, want trouble saying %q", err, tt.says)
			}
		})
	}
	t.Run("writing it", func(t *testing.T) {
		w := reminding(t)
		c := w.billedAt(t, "Kestrel Law", nil, "2026-11-20")
		sending := w.sending
		sending.Words = brokenWords{block: "default_message"}
		svc := invoices.New(w.db, w.rules, w.taxes, sending, invoices.Options{Now: func() time.Time { return w.clock }},
			testsupport.Logger())
		if _, err := svc.SendStatements(t.Context(), sam, slugsOf(c), ""); !errors.Is(err, errUnwritten) {
			t.Errorf("SendStatements = %v, want the template's failure", err)
		}
	})
}
