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
	"context"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
)

// The editor shows a template as it is typed, before it is saved: Preview
// writes it from an email of its kind that was sent, chosen from the last
// ones (Samples), or, for a kind never sent, with each variable by its own
// name; and Test sends it, written the same way, to whoever is trying it.

// maxSamples is how many of a kind's last sendings Preview with offers.
const maxSamples = 10

// Sample is a sending of a kind as Preview with offers it: the first of the
// emails it was (Sending), when it went, every address it went to, and
// what it was about, by the customer's name and the document's number as
// they are now, each "" for none.
type Sample struct {
	ID       uint64
	At       time.Time
	To       []string
	Customer string
	Number   string
}

// Previewed is a template written as the editor shows it: its subject and
// its HTML.
type Previewed struct {
	Subject string
	HTML    string
}

// Tried is what came of a test of a template: the address it went to, and,
// when the mail server would not take it, why.
type Tried struct {
	To      string
	Sent    bool
	Problem string
}

// Samples are the last sendings of kind, the newest first, of those whose
// emails kept what they were written from: an email sent before then
// cannot be written again. A sending is never more emails than an invoice
// has addresses, so the last ten are among the last ten times MaxSendTo
// emails, and those are all that is read.
func (s *Templates) Samples(ctx context.Context, kind string) ([]Sample, error) {
	k, ok := KindNamed(kind)
	if !ok {
		return nil, apierr.NotFound("There is no email %q.", kind)
	}
	var found []Listed
	if err := listedFrom(s.db.WithContext(ctx)).Select(listedColumns).
		Where("emails.template = ? AND emails.kept IS NOT NULL", k.Name).
		Order("emails.created_at DESC").Order("emails.id DESC").Limit(maxSamples * models.MaxSendTo).
		Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("read the last %s emails: %w", k.Name, err)
	}
	emails := make([]models.Email, len(found))
	byID := make(map[uint64]Listed, len(found))
	for i, l := range found {
		emails[i], byID[l.ID] = l.Email, l
	}
	runs := sendings(emails)
	out := make([]Sample, 0, min(len(runs), maxSamples))
	for _, run := range runs[:min(len(runs), maxSamples)] {
		l := byID[run.ID]
		out = append(out, Sample{ID: run.ID, At: run.At, To: run.To, Customer: l.CustomerName, Number: numberOf(l)})
	}
	return out, nil
}

// numberOf is the number of what the email l is about: its document's, as
// it is now, or else the one it was written with, as an email about an
// invoice it does not carry names it.
func numberOf(l Listed) string {
	for _, n := range []string{l.InvoiceNumber, l.CreditNoteNumber, l.QuoteNumber} {
		if n != "" {
			return n
		}
	}
	for _, param := range []string{"number", "receipt", "payment"} {
		if n, ok := l.Kept[param].(string); ok && n != "" {
			return n
		}
	}
	return ""
}

// Preview writes d, unsaved, as kind's template in lang would write the
// email of the kind with the ID sample, as it was sent but for what opens
// anything, which leads nowhere, as in an email shown again; or, with
// sample 0, with each variable by its name. It is refused, naming the line,
// as Save would refuse it, so that the editor says what is wrong as it is
// typed.
func (s *Templates) Preview(ctx context.Context, kind, lang string, d Draft, sample uint64) (Previewed, error) {
	k, err := kindToEdit(kind, lang)
	if err != nil {
		return Previewed{}, err
	}
	written, err := s.write(ctx, k, lang, d, sample)
	if err != nil {
		return Previewed{}, err
	}
	return Previewed{Subject: written.Subject, HTML: written.HTML}, nil
}

// Test writes d, unsaved, as Preview does, and sends it at once to to, the
// address of by, who is trying it, through Sending mail as it is saved.
// Nothing is saved: it is no email of the outbox's, and Emails does not list
// it. A test the server would not take is a result, not an error: saying
// why is the point of trying.
func (s *Templates) Test(ctx context.Context, by audit.Actor, to, kind, lang string, d Draft, sample uint64) (Tried,
	error,
) {
	k, err := kindToEdit(kind, lang)
	if err != nil {
		return Tried{}, err
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil || addr.Name != "" {
		return Tried{}, apierr.Validation("You have no email address to send a test to: add one under Profile.").
			WithDetails(map[string]any{"field": "to"})
	}
	written, err := s.write(ctx, k, lang, d, sample)
	if err != nil {
		return Tried{}, err
	}
	delivery := s.worker.live.Load()
	if !delivery.ready() {
		return Tried{}, apierr.Conflict("Email has nowhere to go yet: set up Sending mail first.")
	}
	addr.Name = by.Name
	_, sendErr := delivery.Sender.Send(ctx, Envelope{From: fromFor(delivery.From, k.Name), ReplyTo: delivery.ReplyTo, To: *addr,
		Subject: written.Subject, Text: written.Text, HTML: written.HTML})
	tried := Tried{To: addr.Address, Sent: sendErr == nil}
	if sendErr != nil {
		tried.Problem = sendErr.Error()
	}
	s.log.Info("email template tested", "kind", k.Name, "language", lang, "sent", tried.Sent, "by", by.Name)
	return tried, nil
}

// write writes d, a template of kind k in lang, as Preview says.
func (s *Templates) write(ctx context.Context, k Kind, lang string, d Draft, sample uint64) (Rendered, error) {
	fields, err := customfields.ForEmails(ctx, s.db)
	if err != nil {
		return Rendered{}, err
	}
	custom := customNames(k, fields)
	t, err := s.check(k, d, custom)
	if err != nil {
		return Rendered{}, err
	}
	b, err := s.renderer.Brand(ctx)
	if err != nil {
		return Rendered{}, err
	}
	shared := Shared{Business: s.renderer.business(), Brand: b, Language: lang}
	if sample == 0 {
		return t.writes(k.Name, s.renderer.byName(shared, s.renderer.vocabulary(k.Name, custom)))
	}
	var e models.Email
	err = s.db.WithContext(ctx).Where("template = ?", k.Name).Take(&e, sample).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return Rendered{}, apierr.NotFound("There is no %s email %d to fill the template in from.", k.Name, sample)
	case err != nil:
		return Rendered{}, fmt.Errorf("read email %d: %w", sample, err)
	case e.Kept == nil:
		return Rendered{}, apierr.NotFound("What email %d said was not kept: it was sent before BillCycle kept what emails say.",
			sample)
	}
	m := Message{Template: k.Name, Language: lang, CustomerID: e.CustomerID}
	if e.DocumentID != nil {
		m.Document = &Document{Kind: e.DocumentKind, ID: *e.DocumentID}
	}
	if shared.Custom, err = s.renderer.custom(ctx, s.db, m); err != nil {
		return Rendered{}, err
	}
	shared.ToName = e.ToName
	params := standingIn(k.Name, e.Kept)
	// The subject typed in the window it was sent from is the email's, and
	// the template's is the one being written.
	if slices.Contains(typedSubjects, k.Name) {
		delete(params, "subject")
	}
	return t.writes(k.Name, s.renderer.fill(shared, k.Name, params))
}

// byName is the variables of an email whose variables are vocab, each by its
// own name ({{invoice.number}}), for a kind never sent, which has no email to
// fill them in from: but for the business's and its look's, which are the
// business's own, so that the email looks as it will; and the language it is
// written in. A link leads nowhere ("#"), as in an email shown again, and a
// list has one item, its fields by their names.
func (r *Renderer) byName(s Shared, vocab Vocabulary) *fill {
	f := &fill{p: map[string]any{}, c: r.catalog(language(s.Language)), v: Values{}, host: r.host}
	sharedValues(s, f)
	for name, shape := range vocab {
		if strings.HasPrefix(name, "business.") || strings.HasPrefix(name, "brand.") || name == "customer.language" {
			continue
		}
		f.set(name, nameOf(name, shape))
	}
	return f
}

// nameOf is what the variable name, of shape, says in an email written by
// name. One BillCycle writes as HTML says its name as words, which are
// escaped as any are.
func nameOf(name string, shape Shape) any {
	switch {
	case shape.List():
		item := map[string]any{}
		for field, s := range shape.Fields {
			item[field] = nameOf(field, s)
		}
		return []map[string]any{item}
	case strings.HasSuffix(name, "url"):
		return standIn(name)
	}
	return "{{" + name + "}}"
}
