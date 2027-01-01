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

package mail

import (
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// to is m sent to address instead, under a dedupe key of its own.
func to(m Message, address string) Message {
	m.To = mail.Address{Address: address}
	m.DedupeKey += ":" + address
	return m
}

// signIn is the sign-in link emailed to the contact of customer c.
func signIn(c models.Customer) Message {
	return Message{Template: TemplateSignInLink, To: mail.Address{Name: c.Contact, Address: c.Email},
		CustomerID: &c.ID, Params: samples[TemplateSignInLink]}
}

// owner is the account owner of customer c, its contact, as they read its
// emails in the portal: every topic, and what came to their own address.
func owner(c models.Customer) Reader {
	return Reader{CustomerID: c.ID, Email: c.Email, Topics: Topics}
}

// sendingsSaid is each sending as the test reads it: its email, its
// template, its addresses, how it stands and when.
func sendingsSaid(found []Sending) []string {
	var out []string
	for _, s := range found {
		out = append(out, fmt.Sprintf("%d %s %s %s %s", s.ID, s.Template, strings.Join(s.To, ","), s.Status,
			s.At.UTC().Format(time.TimeOnly)))
	}
	return out
}

// A customer's portal lists each sending once, the newest first: an invoice
// sent to three addresses is one row, naming them in the order they were
// queued and opening the first; the same invoice sent again is a row of its
// own, however soon; and a sending failed when any of its emails did, and
// waits while any of them does. Nobody else's emails are among them.
func TestTheSendingsToACustomer(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	other := models.Customer{
		Slug: "cedar-ridge-vet", Name: "Cedar Ridge Vet", NameKey: "cedar ridge vet", Contact: "Lee Park",
		Email: "lee@cedarridge.example", EmailKey: "lee@cedarridge.example", SendTo: []string{"lee@cedarridge.example"},
		Since: "2026-02-01", CreatedAt: start, UpdatedAt: start,
	}
	if err := h.db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	s := h.service(config.MailSMTP)

	// Sent to three addresses, the first of which refuses it.
	m := invoiceEmail(c, inv, 1)
	dana := h.queue(m)
	h.queue(to(m, "ap@harborpine.example"))
	h.queue(to(m, "owner@harborpine.example"))
	h.fail(dana)
	// Two minutes on, a sign-in link; ten seconds on, the invoice again to
	// two of them; five seconds on, again to Dana, a sending of its own.
	h.now = h.now.Add(2 * time.Minute)
	link := h.queue(signIn(c))
	h.queue(signIn(other))
	h.queue(test())
	h.run()
	h.now = h.now.Add(10 * time.Second)
	again := h.queue(invoiceEmail(c, inv, 2))
	h.queue(to(invoiceEmail(c, inv, 2), "ap@harborpine.example"))
	h.run()
	h.now = h.now.Add(5 * time.Second)
	waiting := h.queue(invoiceEmail(c, inv, 3))

	got, err := s.SentTo(t.Context(), owner(c), 10)
	if err != nil {
		t.Fatal(err)
	}
	at := func(d time.Duration) string { return start.Add(d).UTC().Format(time.TimeOnly) }
	want := []string{
		fmt.Sprintf("%d invoice dana@harborpine.example queued %s", waiting, at(135*time.Second)),
		fmt.Sprintf("%d invoice dana@harborpine.example,ap@harborpine.example sent %s", again, at(130*time.Second)),
		fmt.Sprintf("%d signin_link dana@harborpine.example sent %s", link, at(2*time.Minute)),
		fmt.Sprintf("%d invoice dana@harborpine.example,ap@harborpine.example,owner@harborpine.example failed %s", dana, at(0)),
	}
	if said := sendingsSaid(got); strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sendings:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
	if got[1].Subject != h.email(again).Subject {
		t.Fatalf("subject %q", got[1].Subject)
	}

	// The last n, and no more.
	if two, err := s.SentTo(t.Context(), owner(c), 2); err != nil || len(two) != 2 || two[1].ID != again {
		t.Fatalf("the last two: %v, %v", sendingsSaid(two), err)
	}
	nobody := Reader{CustomerID: other.ID + 1, Email: c.Email, Topics: Topics}
	if none, err := s.SentTo(t.Context(), nobody, 10); err != nil || len(none) != 0 {
		t.Fatalf("a customer sent nothing: %v, %v", none, err)
	}
}

// Emails go together only when one change sent them: the same template,
// subject and document, each queued within two seconds of the next, and to
// an address the sending has not had. A sending fails with any of its emails,
// and waits while any of them waits and none failed.
func TestEmailsMakeSendings(t *testing.T) {
	invoice := func(id uint64) *uint64 { return &id }
	email := func(id uint64, address string, ago time.Duration, status string, change func(*models.Email)) models.Email {
		e := models.Email{ID: id, Template: TemplateInvoice, Subject: "INV-2026-0042 from Fjord Works",
			DocumentKind: models.LinkInvoice, DocumentID: invoice(42), ToAddress: address,
			CreatedAt: start.Add(-ago), Status: status}
		if change != nil {
			change(&e)
		}
		return e
	}
	sent, queued, failed := models.EmailSent, models.EmailQueued, models.EmailFailed
	tests := []struct {
		name   string
		emails []models.Email
		want   []string
	}{
		{"three addresses at once", []models.Email{
			email(3, "c@x.example", 0, sent, nil), email(2, "b@x.example", 0, sent, nil),
			email(1, "a@x.example", time.Second, sent, nil),
		}, []string{"1 a,b,c sent"}},
		{"two seconds apart, and more", []models.Email{
			email(3, "c@x.example", 0, sent, nil), email(2, "b@x.example", 2*time.Second, sent, nil),
			email(1, "a@x.example", 4*time.Second+time.Millisecond, sent, nil),
		}, []string{"2 b,c sent", "1 a sent"}},
		{"each soon after the one before", []models.Email{
			email(3, "c@x.example", 0, sent, nil), email(2, "b@x.example", 1500*time.Millisecond, sent, nil),
			email(1, "a@x.example", 3*time.Second, sent, nil),
		}, []string{"1 a,b,c sent"}},
		{"an address again", []models.Email{
			email(2, "A@x.example", 0, sent, nil), email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 A sent", "1 a sent"}},
		{"another template", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.Template = TemplateReminder }),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 b sent", "1 a sent"}},
		{"another subject", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.Subject = "INV-2026-0043 from Fjord Works" }),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 b sent", "1 a sent"}},
		{"another kind of document", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.DocumentKind = "estimate" }),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 b sent", "1 a sent"}},
		{"another document", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.DocumentID = invoice(43) }),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 b sent", "1 a sent"}},
		{"a document and none", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.DocumentID = nil }),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"2 b sent", "1 a sent"}},
		{"none and none", []models.Email{
			email(2, "b@x.example", 0, sent, func(e *models.Email) { e.DocumentKind, e.DocumentID = "", nil }),
			email(1, "a@x.example", 0, sent, func(e *models.Email) { e.DocumentKind, e.DocumentID = "", nil }),
		}, []string{"1 a,b sent"}},
		{"one failed among them", []models.Email{
			email(3, "c@x.example", 0, queued, nil), email(2, "b@x.example", 0, failed, nil),
			email(1, "a@x.example", 0, sent, nil),
		}, []string{"1 a,b,c failed"}},
		{"one waiting among them", []models.Email{
			email(2, "b@x.example", 0, sent, nil), email(1, "a@x.example", 0, queued, nil),
		}, []string{"1 a,b queued"}},
		{"nothing", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var said []string
			for _, s := range sendings(tt.emails) {
				var names []string
				for _, a := range s.To {
					names = append(names, strings.TrimSuffix(a, "@x.example"))
				}
				said = append(said, fmt.Sprintf("%d %s %s", s.ID, strings.Join(names, ","), s.Status))
			}
			if strings.Join(said, "|") != strings.Join(tt.want, "|") {
				t.Fatalf("sendings = %q, want %q", said, tt.want)
			}
		})
	}
}

// Emails that cannot be read are an error that says whose they were.
func TestTheSendingsWhenTheDatabaseFails(t *testing.T) {
	h := newHarness(t)
	c, _ := h.harbor(models.InvoiceDue)
	s := h.service(config.MailSMTP)
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "emails"})
	_, err := s.SentTo(t.Context(), owner(c), 10)
	if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), fmt.Sprintf("read the emails sent to customer %d", c.ID)) {
		t.Fatalf("SentTo = %v", err)
	}
}

// A customer sees an email they were sent as See the message shows it, and
// no other: another customer's, nobody's and one there is none of are all
// one there is none of.
func TestAMessageToItsCustomer(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	h.run()
	staff := h.queue(test())
	s := h.service(config.MailSMTP)

	got, err := s.MessageTo(t.Context(), owner(c), id)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || !got.Hidden || !strings.Contains(got.HTML, `href="#"`) || strings.Contains(got.HTML, invoiceSample()["link"].(string)) ||
		got.InvoiceNumber != "INV-2026-0042" {
		t.Fatalf("shown %+v", got.Listed)
	}
	for name, ask := range map[string][2]uint64{
		"another customer's": {c.ID + 1, id},
		"nobody's":           {c.ID, staff},
		"none there is":      {c.ID, staff + 1},
	} {
		_, err := s.MessageTo(t.Context(), Reader{CustomerID: ask[0], Email: c.Email, Topics: Topics}, ask[1])
		if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeNotFound || ae.Message != fmt.Sprintf("There is no email %d.", ask[1]) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Each person reads, of the emails sent to their customer, those of the
// topics they read, and those sent to their own address, whatever its case
// and whatever they are about: a way in or a code is nobody else's to read,
// though they read every topic. Nobody reads one sent to staff, at the
// address it went to even, nor any with a member of staff on it. One they do
// not read is not listed, and opens as one there is none of.
func TestWhoReadsWhichEmails(t *testing.T) {
	h := newHarness(t)
	c, _ := h.harbor(models.InvoiceDue)
	s := h.service(config.MailSMTP)
	const books, sam = "Books@HarborPine.example", "sam@fjord.example"
	staff := uint64(7)
	ids := map[string]uint64{}
	for _, k := range Kinds {
		m := Message{Template: k.Name, To: mail.Address{Address: books}, CustomerID: &c.ID, Params: samples[k.Name]}
		if !k.Customer {
			m.To.Address = sam
		}
		if k.Name == TemplateQuoteDecided || k.Name == TemplateAutopayStopped {
			m.StaffID = &staff
		}
		ids[k.Name] = h.queue(m)
	}
	// An email of a kind that goes to customers, sent to a member of staff.
	tried := h.queue(Message{Template: TemplateInvoice, To: mail.Address{Address: sam}, StaffID: &staff, CustomerID: &c.ID,
		Params: samples[TemplateInvoice]})

	about := func(topics ...Topic) []string {
		var names []string
		for _, k := range Kinds {
			if k.Customer && slices.Contains(topics, k.Topic) {
				names = append(names, k.Name)
			}
		}
		return names
	}
	everyKind := append(about(Topics...), about(TopicWayIn)...)
	tests := []struct {
		name  string
		email string
		reads []Topic
		want  []string
	}{
		{"invoices", "dana@harborpine.example", []Topic{TopicInvoices}, []string{
			TemplateInvoice, TemplateReminder, TemplateOverdue, TemplateLateFee, TemplateCreditNote, TemplateStatement}},
		{"payments", "dana@harborpine.example", []Topic{TopicPayments}, []string{
			TemplateReceipt, TemplateBankStarted, TemplateBankReturned, TemplateCardExpiring, TemplateMethodRequest}},
		{"subscriptions", "dana@harborpine.example", []Topic{TopicSubscriptions}, []string{
			TemplateAutopayBefore, TemplateAutopayFailed, TemplateAutopayNewCard, TemplateAutopayOn, TemplateAutopayPaused,
			TemplateAutopayRemoved,
			TemplateSubscriptionCancelled, TemplateSubscriptionSkipped, TemplateSubscriptionEnded, TemplateSubscriptionAmount}},
		{"quotes", "dana@harborpine.example", []Topic{TopicQuotes}, []string{
			TemplateQuote, TemplateQuoteReminder, TemplateQuoteApproved}},
		{"every topic", "dana@harborpine.example", Topics, about(Topics...)},
		{"none of them", "dana@harborpine.example", nil, nil},
		{"the address they went to", "books@harborpine.example", nil, everyKind},
		{"that address, and every topic", "BOOKS@harborpine.example", Topics, everyKind},
		{"the address staff's went to", sam, nil, nil},
		{"that address, and every topic", sam, Topics, about(Topics...)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := Reader{CustomerID: c.ID, Email: tt.email, Topics: tt.reads}
			listed, err := s.SentTo(t.Context(), r, 100)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, sending := range listed {
				if sending.ID != ids[sending.Template] || !slices.Equal(sending.To, []string{books}) {
					t.Errorf("listed %+v, want the %s sent to %s alone", sending, sending.Template, books)
				}
				got = append(got, sending.Template)
			}
			want := slices.Clone(tt.want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("listed %v\nwant %v", got, want)
			}
			opens := func(id uint64) bool {
				t.Helper()
				m, err := s.MessageTo(t.Context(), r, id)
				if ae, ok := apierr.As(err); ok && ae.Code == apierr.CodeNotFound {
					return false
				}
				if err != nil || m.ID != id {
					t.Fatalf("opened %d as %d: %v", id, m.ID, err)
				}
				return true
			}
			for name, id := range ids {
				if got := opens(id); got != slices.Contains(want, name) {
					t.Errorf("the %s email opens: %v", name, got)
				}
			}
			if opens(tried) {
				t.Error("one with a member of staff on it opens")
			}
		})
	}
}

// The last sendings are the last of those the person reads, however many
// others went out after them, and a sending that went to several addresses
// names, to somebody who reads it as it came to their own, theirs alone.
func TestTheLastSendingsAreOfThoseTheyRead(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	s := h.service(config.MailSMTP)
	m := invoiceEmail(c, inv, 1)
	m.DedupeKey = ""
	dana := h.queue(m)
	m.To = mail.Address{Address: "desk@harborpine.example"}
	desk := h.queue(m)
	for range 2 * models.MaxSendTo {
		h.now = h.now.Add(time.Minute)
		h.queue(Message{Template: TemplateReceipt, To: mail.Address{Address: "ap@harborpine.example"}, CustomerID: &c.ID,
			Params: samples[TemplateReceipt]})
	}
	for _, tt := range []struct {
		name  string
		email string
		reads []Topic
		want  string
	}{
		{"who reads invoices", "nora@harborpine.example", []Topic{TopicInvoices},
			fmt.Sprintf("%d dana@harborpine.example,desk@harborpine.example", dana)},
		{"one it went to", "desk@harborpine.example", []Topic{TopicQuotes},
			fmt.Sprintf("%d desk@harborpine.example", desk)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.SentTo(t.Context(), Reader{CustomerID: c.ID, Email: tt.email, Topics: tt.reads}, 1)
			if err != nil || len(got) != 1 {
				t.Fatalf("the last: %v, %v", sendingsSaid(got), err)
			}
			if said := fmt.Sprintf("%d %s", got[0].ID, strings.Join(got[0].To, ",")); said != tt.want {
				t.Fatalf("the last: %s, want %s", said, tt.want)
			}
		})
	}
}
