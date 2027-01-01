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
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// invoicesPage is the portal's Invoices, as the tests' statements lead there.
const invoicesPage = site + "/invoices"

// leading is the world's service with the portal's Invoices to lead a
// statement's reader to, which the world's own is given none of.
func (w *world) leading() *invoices.Service {
	return invoices.New(w.db, w.rules, w.taxes, w.sending, invoices.Options{
		Now: func() time.Time { return w.clock }, Paying: w.payments, InvoicesPage: invoicesPage,
	}, testsupport.Logger())
}

// belongs adds somebody at address to c, whose place there is role.
func (w *world) belongs(t *testing.T, c *models.Customer, name, address, role string) {
	t.Helper()
	p := models.Person{Name: name, Email: address, EmailKey: strings.ToLower(address), CreatedAt: w.clock, UpdatedAt: w.clock}
	if err := w.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := w.db.Create(&models.Membership{CustomerID: c.ID, PersonID: p.ID, Role: role, AddedBy: "Sam Ortiz",
		CreatedAt: w.clock, UpdatedAt: w.clock}).Error; err != nil {
		t.Fatal(err)
	}
}

// statements are the statements kept, the first first.
func (w *world) statements(t *testing.T) []models.Statement {
	t.Helper()
	var out []models.Statement
	if err := w.db.Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// note is what the window says when a test sends a statement to to.
func note(to ...string) invoices.StatementInput {
	return invoices.StatementInput{
		To: to, Subject: "Your statement, December 8, 2026", Message: "Hi Nora,\n\nHere is your statement of account.",
	}
}

// A customer's statement is offered to the addresses their invoices go to, in
// the words of its template, and sent to those the window says: kept as it
// was drawn, attached to an email to each, and on the trail about the
// customer. Whoever sees the invoices in the portal is led there, and nobody
// else is.
func TestAStatementIsSent(t *testing.T) {
	w := newWorld(t)
	c := w.account(t)
	w.belongs(t, c, "Ada Byrne", "Ada@Kestrel.example", models.MemberPays)
	w.belongs(t, c, "Files", "files@kestrel.example", models.MemberEmail)
	svc := w.leading()

	offered, err := svc.StatementEmail(t.Context(), c.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if want := (invoices.StatementEmail{
		To: []string{"kestrel-law@example.com"}, Subject: "Your statement, December 8, 2026",
		Message: "Hi Nora,\n\nHere is your statement of account.", From: "2026-11-01", Today: today,
	}); fmt.Sprint(offered) != fmt.Sprint(want) {
		t.Errorf("offered %+v, want %+v", offered, want)
	}

	before := len(w.outbox(t))
	in := note(" ada@kestrel.example", "files@kestrel.example", "ADA@kestrel.example", "books@firm.example")
	in.From, in.Subject = "2026-10-01", "  Your statement,  December 8, 2026 "
	kept, to, err := svc.SendStatement(t.Context(), sam, c.Slug, in)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ada@kestrel.example", "files@kestrel.example", "books@firm.example"}; !slices.Equal(to, want) {
		t.Errorf("went to %v, want %v", to, want)
	}
	rows := w.statements(t)
	if len(rows) != 1 {
		t.Fatalf("%d statements are kept, want one", len(rows))
	}
	row := rows[0]
	if row.ID != kept.ID || row.CustomerID != c.ID || row.StartsOn != "2026-10-01" || row.EndsOn != today ||
		row.Name != "Statement-KL-2026-12.pdf" || row.Pages < 1 || !bytes.HasPrefix(row.Content, []byte("%PDF-")) ||
		row.SentBy != "Sam Ortiz" || !row.SentAt.Equal(w.clock) || kept.Content != nil {
		t.Errorf("kept %+v", kept)
	}

	mails := w.outbox(t)[before:]
	if len(mails) != 3 {
		t.Fatalf("%d emails are queued, want one to each address", len(mails))
	}
	for i, want := range []struct{ name, address, link string }{
		{"Ada Byrne", "ada@kestrel.example", invoicesPage}, {"Files", "files@kestrel.example", ""},
		{"", "books@firm.example", ""},
	} {
		m := mails[i]
		if m.Template != "statement" || m.ToName != want.name || m.ToAddress != want.address || !m.AttachPDF ||
			m.DocumentKind != models.DocumentStatement || m.DocumentID == nil || *m.DocumentID != row.ID ||
			m.CustomerID == nil || *m.CustomerID != c.ID || m.Subject != "Your statement, December 8, 2026" {
			t.Errorf("email %d is %+v", i, m.Email)
		}
		for k, v := range map[string]any{
			"link": want.link, "from": "Oct 1, 2026", "until": "Dec 8, 2026", "until_long": "December 8, 2026",
			"credit": false, "open": float64(3), "overdue": "$4,392.00", "message": in.Message,
		} {
			if m.Params[k] != v {
				t.Errorf("email %d: %s is %v, want %v", i, k, m.Params[k], v)
			}
		}
	}
	if e := w.last(t); e.Action != invoices.ActionStatementSent || e.Actor != "Sam Ortiz" || e.Customer == nil ||
		*e.Customer != c.ID || said(t, e.Details) != said(t, map[string]any{"to": to, "from": "2026-10-01", "until": today}) {
		t.Errorf("the trail says %+v", e)
	}

	// The email carries the PDF kept, and so do staff and the customer open
	// it; nobody opens another customer's.
	a, err := svc.Attachment(t.Context(), models.DocumentStatement, row.ID)
	if err != nil || a.Name != row.Name || a.Pages != row.Pages || !bytes.Equal(a.Data, row.Content) {
		t.Errorf("the email carries something else than the PDF kept (%v)", err)
	}
	f, err := svc.SentStatement(t.Context(), c.ID, row.ID)
	if err != nil || f.Name != row.Name || f.Pages != row.Pages || !bytes.Equal(f.Data, row.Content) {
		t.Errorf("staff open something else than the PDF kept (%v)", err)
	}
	if _, err := svc.SentStatement(t.Context(), c.ID+1, row.ID); !coded(err, apierr.CodeNotFound) {
		t.Errorf("another customer's = %v, want not found", err)
	}
	if _, err := svc.Attachment(t.Context(), models.DocumentStatement, row.ID+1); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("one there is none of attached: %v", err)
	}
}

// An account in credit says so, with nothing open or overdue; and an
// archived customer, whose people sign in to nothing, is led nowhere.
func TestAStatementOfAnAccountInCredit(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Willow Creek", "Burlington", "VT")
	w.belongs(t, c, "Gerald Moss", "gerald@willow.example", models.MemberOwner)
	w.creditNote(t, c, "CN-2026-0001", 7500, today)
	w.archive(t, c)
	if _, _, err := w.leading().SendStatement(t.Context(), sam, c.Slug, note("gerald@willow.example")); err != nil {
		t.Fatal(err)
	}
	mails := w.outbox(t)
	if len(mails) != 1 {
		t.Fatalf("%d emails are queued, want one", len(mails))
	}
	for k, v := range map[string]any{"amount": "$75.00", "credit": true, "open": float64(0), "overdue": "", "link": "",
		"from": "Nov 1, 2026"} {
		if got := mails[0].Params[k]; got != v {
			t.Errorf("%s is %v, want %v", k, got, v)
		}
	}
}

// What the window gets wrong is refused, naming its field, and sends
// nothing.
func TestAStatementIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Kestrel Law", "Burlington", "VT")
	many := make([]string, models.MaxSendTo+1)
	for i := range many {
		many[i] = fmt.Sprintf("person%d@kestrel.example", i)
	}
	with := func(edit func(*invoices.StatementInput)) invoices.StatementInput {
		in := note("ada@kestrel.example")
		edit(&in)
		return in
	}
	for name, tt := range map[string]struct {
		slug        string
		in          invoices.StatementInput
		code        apierr.Code
		field, says string
	}{
		"to nobody":     {c.Slug, note(" "), apierr.CodeValidation, "to", "Add who the statement goes to."},
		"to no address": {c.Slug, note("ada"), apierr.CodeValidation, "to", `"ada" is not an email address.`},
		"to too many":   {c.Slug, note(many...), apierr.CodeValidation, "to", "A statement can go to 20 addresses at most."},
		"with no subject": {c.Slug, with(func(in *invoices.StatementInput) { in.Subject = " " }), apierr.CodeValidation,
			"subject", "Give the email a subject."},
		"with no message": {c.Slug, with(func(in *invoices.StatementInput) { in.Message = "\n" }), apierr.CodeValidation,
			"message", "Write what the email says."},
		"from no day": {c.Slug, with(func(in *invoices.StatementInput) { in.From = "soon" }), apierr.CodeValidation,
			"from", "Give the day the statement starts as a date."},
		"from tomorrow": {c.Slug, with(func(in *invoices.StatementInput) { in.From = "2026-12-09" }), apierr.CodeValidation,
			"from", "A statement cannot start after today."},
		"to a customer nobody has": {"nobody", note("ada@kestrel.example"), apierr.CodeNotFound, "", `There is no customer "nobody".`},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := w.svc.SendStatement(t.Context(), sam, tt.slug, tt.in)
			e, field := refusal(t, err)
			if e.Code != tt.code || field != tt.field || e.Message != tt.says {
				t.Errorf("refused %s %q: %q", e.Code, field, e.Message)
			}
		})
	}
	if _, err := w.svc.StatementEmail(t.Context(), "nobody"); !coded(err, apierr.CodeNotFound) {
		t.Errorf("a customer nobody has is offered one: %v", err)
	}
	if len(w.statements(t)) != 0 || len(w.outbox(t)) != 0 {
		t.Error("a statement refused was kept or sent")
	}
}

// A statement that cannot be drawn, written, kept, queued or recorded sends
// nothing, and says what failed.
func TestAStatementThatFailsSendsNothing(t *testing.T) {
	for _, tt := range []struct {
		fault testsupport.Fault
		says  string
	}{
		{testsupport.Fault{Op: testsupport.Create, Table: "statements"}, "keep the statement as it is sent"},
		{testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}, "read the customers' people"},
		{testsupport.Fault{Op: testsupport.Create, Table: "emails"}, "queue"},
		{testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "record customers.statement_sent"},
	} {
		t.Run(tt.says, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Kestrel Law", "Burlington", "VT")
			testsupport.Fail(t, w.db, tt.fault)
			_, _, err := w.svc.SendStatement(t.Context(), sam, c.Slug, note("ada@kestrel.example"))
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("SendStatement = %v, want one that says %q", err, tt.says)
			}
			if len(w.statements(t)) != 0 || len(w.outbox(t)) != 0 {
				t.Error("something of it was kept")
			}
		})
	}
	t.Run("drawing it", func(t *testing.T) {
		w := newWorld(t)
		c := w.customer(t, "Kestrel Law", "Burlington", "VT")
		drawn := w.drawing()
		drawn.err = errors.New("no ink")
		if _, _, err := w.svc.SendStatement(t.Context(), sam, c.Slug, note("ada@kestrel.example")); !errors.Is(err, drawn.err) {
			t.Errorf("SendStatement = %v, want the drawing's failure", err)
		}
	})
	t.Run("opening one", func(t *testing.T) {
		w := newWorld(t)
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "statements"})
		if _, err := w.svc.SentStatement(t.Context(), 1, 1); !errors.Is(err, testsupport.ErrInjected) {
			t.Errorf("SentStatement = %v, want the database's failure", err)
		}
	})
	for _, block := range []string{"default_subject", "default_message"} {
		t.Run("its "+block, func(t *testing.T) {
			w := newWorld(t)
			c := w.customer(t, "Kestrel Law", "Burlington", "VT")
			sending := w.sending
			sending.Words = brokenWords{block: block}
			svc := invoices.New(w.db, w.rules, w.taxes, sending, invoices.Options{Now: func() time.Time { return w.clock }},
				testsupport.Logger())
			if _, err := svc.StatementEmail(t.Context(), c.Slug); !errors.Is(err, errUnwritten) {
				t.Errorf("StatementEmail = %v, want the template's failure", err)
			}
		})
	}
}
