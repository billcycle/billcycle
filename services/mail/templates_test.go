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
	"encoding/json"
	"errors"
	"net/mail"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// templates is Settings › Email templates over h's database, writing through
// the outbox's renderer, so that a template saved there is the one the next
// email queued is written from.
func (h *harness) templates() *Templates {
	return NewTemplates(h.db, h.outbox.renderer, h.worker, TemplatesOptions{Now: func() time.Time { return h.now }},
		testsupport.Logger())
}

// overdueEmail is the overdue reminder about inv to Dana.
func overdueEmail(c models.Customer, inv models.Invoice) Message {
	return Message{
		Template: TemplateOverdue, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"},
		CustomerID: &c.ID, Document: &Document{Kind: models.LinkInvoice, ID: inv.ID}, Params: overdueSample(),
	}
}

// drawn is the overdue reminder as Sam Ortiz wrote it in the drawing.
func drawn(t *testing.T) Draft {
	t.Helper()
	return Draft{Subject: drawnSubject, HTML: drawnOverdue(t)}
}

// subjectOf is the subject the email queued with m goes with.
func (h *harness) subjectOf(m Message) string {
	h.t.Helper()
	return h.email(h.queue(m)).Subject
}

// entries are the Activity page's entries for action, by their details.
func (h *harness) entries(action string) []map[string]any {
	h.t.Helper()
	var rows []models.Activity
	if err := h.db.Where("action = ?", action).Order("id").Find(&rows).Error; err != nil {
		h.t.Fatal(err)
	}
	var out []map[string]any
	for _, r := range rows {
		var d map[string]any
		if err := json.Unmarshal([]byte(r.Details), &d); err != nil {
			h.t.Fatal(err)
		}
		d["by"] = r.ActorName
		out = append(out, d)
	}
	return out
}

// kept are the templates the table keeps.
func (h *harness) kept() []models.EmailTemplate {
	h.t.Helper()
	var rows []models.EmailTemplate
	if err := h.db.Order("id").Find(&rows).Error; err != nil {
		h.t.Fatal(err)
	}
	return rows
}

// addFields adds custom fields as Settings › Custom fields would.
func (h *harness) addFields(fields ...models.CustomField) {
	h.t.Helper()
	for i := range fields {
		f := &fields[i]
		f.NameKey, f.Choices, f.SortNo, f.CreatedAt, f.UpdatedAt = strings.ToLower(f.Name), []string{}, i, start, start
		if err := h.db.Create(f).Error; err != nil {
			h.t.Fatal(err)
		}
	}
}

// A template saved is the one the next email of its kind is written from,
// and the Activity page says who saved it. Saved again, it is changed in
// place: one template for a kind in a language, as it was last saved.
func TestATemplateIsSavedAndSent(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	c, inv := h.harbor(models.InvoiceDue)
	if got := h.subjectOf(overdueEmail(c, inv)); got != "Overdue: invoice was due Nov 24" {
		t.Fatalf("BillCycle's own subject = %q", got)
	}

	got, err := s.Save(t.Context(), sam, TemplateOverdue, "en", drawn(t))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind.Name != TemplateOverdue || got.Language != "en" || got.Subject != drawnSubject || got.HTML != drawnOverdue(t) ||
		got.Edited == nil || got.Edited.Language != "en" || got.Edited.By != "Sam Ortiz" || !got.Edited.At.Equal(start) ||
		got.Edited.Broken != "" {
		t.Fatalf("Save = %+v", got)
	}
	if got := h.subjectOf(overdueEmail(c, inv)); got != "Overdue: invoice was due Nov 24, 2026" {
		t.Fatalf("the next email's subject = %q, want the template's", got)
	}
	if got := h.entries(ActionTemplateChanged); len(got) != 1 || got[0]["template"] != TemplateOverdue ||
		got[0]["language"] != "en" || got[0]["by"] != "Sam Ortiz" {
		t.Fatalf("the Activity page has %v", got)
	}

	// Saved again, later, by somebody else.
	h.now = start.Add(time.Hour)
	again := Draft{Subject: "Still open: {{invoice.number}}", HTML: drawnOverdue(t)}
	if _, err := s.Save(t.Context(), audit.Staff(2, "Alex Kim"), TemplateOverdue, "en", again); err != nil {
		t.Fatal(err)
	}
	rows := h.kept()
	if len(rows) != 1 || rows[0].Subject != again.Subject || rows[0].UpdatedByID != 2 || rows[0].UpdatedBy != "Alex Kim" ||
		!rows[0].UpdatedAt.Equal(h.now) || !rows[0].CreatedAt.Equal(start) {
		t.Fatalf("the table keeps %+v", rows)
	}
	if got := h.subjectOf(overdueEmail(c, inv)); got != "Still open: INV-2026-0042" {
		t.Fatalf("the next email's subject = %q, want the template as saved again", got)
	}

	// BillCycle itself has no member of staff's ID to keep.
	if _, err := s.Save(t.Context(), audit.System, TemplateReminder, "en", Draft{Subject: "Due soon",
		HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`}); err != nil {
		t.Fatal(err)
	}
	if rows := h.kept(); len(rows) != 2 || rows[1].UpdatedByID != 0 || rows[1].UpdatedBy != "BillCycle" {
		t.Fatalf("the table keeps %+v", rows)
	}
}

// A template the email could not be written from, or that leaves out what
// the email is no use without, is refused, naming the part and the line, for
// the editor to say under the field; and so is one for an email or a
// language there is none of. Nothing is saved, and nothing recorded.
func TestATemplateIsRefused(t *testing.T) {
	html := drawnOverdue(t)
	tests := []struct {
		name  string
		kind  string
		lang  string
		draft Draft
		code  apierr.Code
		says  string
		field string
		line  int
	}{
		{"a variable the email does not know", TemplateOverdue, "en",
			Draft{drawnSubject, strings.Replace(html, "{{late_fee.notice}}", "{{invoice.po_number}}", 1)},
			apierr.CodeValidation, "The HTML, line 10: {{invoice.po_number}} is not a variable this email knows.", PartHTML, 10},
		{"no link to pay", TemplateOverdue, "en",
			Draft{drawnSubject, strings.Replace(html, `href="{{invoice.pay_url}}"`, `href="https://example.com"`, 1)},
			apierr.CodeValidation, "The HTML: the email must have {{invoice.pay_url}} in it.", PartHTML, 0},
		{"no Powered by", TemplateOverdue, "en", Draft{drawnSubject, strings.Replace(html, "{{brand.powered_by}}", "", 1)},
			apierr.CodeValidation, "The HTML: the email must have {{brand.powered_by}} in it.", PartHTML, 0},
		{"a script", TemplateOverdue, "en",
			Draft{drawnSubject, strings.Replace(html, "<body", "<script>alert(1)</script><body", 1)},
			apierr.CodeValidation, "The HTML, line 3: ", PartHTML, 3},
		{"no subject", TemplateOverdue, "en", Draft{"  ", html},
			apierr.CodeValidation, "The subject: an email needs a subject.", PartSubject, 0},
		{"a subject too long", TemplateOverdue, "en", Draft{strings.Repeat("é", 1001), html},
			apierr.CodeValidation, "The subject: a subject is at most 1000 characters, and this one is 1001.", PartSubject, 0},
		{"a variable the subject does not know", TemplateOverdue, "en", Draft{"Overdue {{invoice.gone}}", html},
			apierr.CodeValidation, "The subject, line 1: {{invoice.gone}} is not a variable this email knows.", PartSubject, 1},
		{"an email there is none of", "no_such_email", "en", drawn(t), apierr.CodeNotFound, `There is no email "no_such_email".`, "", 0},
		{"Sending mail's test", TemplateTest, "en", drawn(t), apierr.CodeNotFound, `There is no email "test".`, "", 0},
		{"a language BillCycle does not write", TemplateOverdue, "fr", drawn(t), apierr.CodeNotFound,
			`BillCycle writes no emails in "fr".`, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			_, err := h.templates().Save(t.Context(), sam, tt.kind, tt.lang, tt.draft)
			ae, ok := apierr.As(err)
			if !ok || ae.Code != tt.code || !strings.HasPrefix(ae.Message, tt.says) {
				t.Fatalf("Save = %v, want %s saying %q", err, tt.code, tt.says)
			}
			if tt.field != "" && (ae.Details["field"] != tt.field || ae.Details["line"] != tt.line ||
				ae.Details["problem"] == "") {
				t.Fatalf("details = %v, want the field %s and line %d", ae.Details, tt.field, tt.line)
			}
			if rows := h.kept(); len(rows) != 0 {
				t.Fatalf("saved %+v", rows)
			}
			if got := h.entries(ActionTemplateChanged); len(got) != 0 {
				t.Fatalf("recorded %v", got)
			}
		})
	}
}

// Reset takes the template away: the next email is BillCycle's own, the
// Activity page says who reset it, and the editor opens BillCycle's own.
// There is nothing to reset where BillCycle's own is sent already.
func TestATemplateIsReset(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	c, inv := h.harbor(models.InvoiceDue)
	if _, err := s.Save(t.Context(), sam, TemplateOverdue, "en", drawn(t)); err != nil {
		t.Fatal(err)
	}

	got, err := s.Reset(t.Context(), audit.Staff(2, "Alex Kim"), TemplateOverdue, "en")
	own := h.outbox.renderer.sources["en/"+TemplateOverdue]
	if err != nil || got.Edited != nil || got.Subject != own.Subject || got.HTML != own.HTML || got.Kind.Name != TemplateOverdue {
		t.Fatalf("Reset = %+v, %v; want BillCycle's own", got, err)
	}
	if rows := h.kept(); len(rows) != 0 {
		t.Fatalf("the table keeps %+v", rows)
	}
	if got := h.subjectOf(overdueEmail(c, inv)); got != "Overdue: invoice was due Nov 24" {
		t.Fatalf("the next email's subject = %q, want BillCycle's own", got)
	}
	if got := h.entries(ActionTemplateReset); len(got) != 1 || got[0]["template"] != TemplateOverdue ||
		got[0]["language"] != "en" || got[0]["by"] != "Alex Kim" {
		t.Fatalf("the Activity page has %v", got)
	}

	for _, tt := range []struct {
		name, kind, lang string
		code             apierr.Code
	}{
		{"BillCycle's own already", TemplateOverdue, "en", apierr.CodeNotFound},
		{"an email there is none of", "no_such_email", "en", apierr.CodeNotFound},
		{"a language BillCycle does not write", TemplateOverdue, "de", apierr.CodeNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.Reset(t.Context(), sam, tt.kind, tt.lang); !isCode(err, tt.code) {
				t.Fatalf("Reset = %v, want %s", err, tt.code)
			}
		})
	}
	if got := h.entries(ActionTemplateReset); len(got) != 1 {
		t.Fatalf("the Activity page has %v, want the one reset", got)
	}
}

// The list is every kind of email, in Kinds' order, each with when one of
// its emails last went, and the templates saved for it in the languages
// BillCycle writes in.
func TestTheTemplatesAreListed(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	got, err := s.List(t.Context())
	if err != nil || len(got) != len(Kinds) {
		t.Fatalf("List = %d kinds, %v; want %d", len(got), err, len(Kinds))
	}
	for i, l := range got {
		if l.Kind.Name != Kinds[i].Name || l.LastSent != nil || l.Edited == nil || len(l.Edited) != 0 {
			t.Fatalf("listed %d as %+v, want %s, never sent nor edited", i, l, Kinds[i].Name)
		}
	}

	// One overdue reminder sent, one after it that failed, and a receipt
	// marked sent before the time one went was kept.
	c, inv := h.harbor(models.InvoiceDue)
	h.now = start.Add(time.Minute)
	h.queue(overdueEmail(c, inv))
	h.run()
	h.now = start.Add(time.Hour)
	h.fail(h.queue(overdueEmail(c, inv)))
	old := models.Email{Template: TemplateReceipt, Language: "en", ToAddress: "dana@harborpine.example", Subject: "Receipt",
		ParamsSealed: "x", Status: models.EmailSent, CreatedAt: start.Add(-48 * time.Hour), UpdatedAt: start}
	if err := h.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(t.Context(), sam, TemplateReminder, "en", Draft{Subject: "Due soon",
		HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`}); err != nil {
		t.Fatal(err)
	}
	// One of a language BillCycle no longer writes is no version of any.
	if err := h.db.Create(&models.EmailTemplate{Kind: TemplateReminder, Language: "fr", Subject: "Bientôt", HTML: "x",
		UpdatedBy: "Sam Ortiz", CreatedAt: start, UpdatedAt: start}).Error; err != nil {
		t.Fatal(err)
	}

	got, err = s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	byKind := map[string]Listing{}
	for _, l := range got {
		byKind[l.Kind.Name] = l
	}
	if l := byKind[TemplateOverdue]; l.LastSent == nil || !l.LastSent.Equal(start.Add(time.Minute)) || len(l.Edited) != 0 {
		t.Fatalf("the overdue reminder: %+v, want it last sent a minute in", l)
	}
	if l := byKind[TemplateReceipt]; l.LastSent == nil || !l.LastSent.Equal(old.CreatedAt) {
		t.Fatalf("the receipt: %+v, want it last sent when it was queued", l)
	}
	if l := byKind[TemplateReminder]; l.LastSent != nil || len(l.Edited) != 1 || l.Edited[0].Language != "en" ||
		l.Edited[0].By != "Sam Ortiz" || !l.Edited[0].At.Equal(h.now) || l.Edited[0].Broken != "" {
		t.Fatalf("the reminder: %+v, want its English edited", l)
	}
}

// The editor opens the template saved, or else BillCycle's own, with every
// variable the kind knows and the custom fields with In emails ticked on
// the records its emails are about: not a field on other records, not one
// left out of emails, and not one named as the kind's own.
func TestTheEditorOpensATemplate(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	h.addFields(
		models.CustomField{RecordKind: models.FieldOnInvoice, Name: "PO number", VarName: "po_number", Kind: models.FieldText, InEmails: true},
		models.CustomField{RecordKind: models.FieldOnInvoice, Name: "Number", VarName: "number", Kind: models.FieldText, InEmails: true},
		models.CustomField{RecordKind: models.FieldOnInvoice, Name: "Cost centre", VarName: "cost_centre", Kind: models.FieldText},
		models.CustomField{RecordKind: models.FieldOnQuote, Name: "Wanted by", VarName: "wanted_by", Kind: models.FieldText, InEmails: true},
		models.CustomField{RecordKind: models.FieldOnCustomer, Name: "Account manager", VarName: "account_manager",
			Kind: models.FieldText, InEmails: true},
	)
	k, _ := KindNamed(TemplateOverdue)
	want := append(k.All(),
		Variable{Name: "customer.account_manager", About: "The customer's custom field “Account manager”, as a document prints it, or nothing."},
		Variable{Name: "invoice.po_number", About: "The invoice's custom field “PO number”, as a document prints it, or nothing."},
	)

	got, err := s.Get(t.Context(), TemplateOverdue, "en")
	own := h.outbox.renderer.sources["en/"+TemplateOverdue]
	if err != nil || got.Edited != nil || got.Subject != own.Subject || got.HTML != own.HTML || own.HTML == "" {
		t.Fatalf("Get = %+v, %v; want BillCycle's own", got, err)
	}
	if !reflect.DeepEqual(got.Variables, want) {
		t.Fatalf("variables = %v, want %v", got.Variables, want)
	}

	// A custom field is a variable of the template saved, as of the editor.
	d := Draft{Subject: "Overdue {{invoice.po_number}}", HTML: drawnOverdue(t)}
	if _, err := s.Save(t.Context(), sam, TemplateOverdue, "en", d); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(t.Context(), TemplateOverdue, "en")
	if err != nil || got.Subject != d.Subject || got.HTML != d.HTML || got.Edited == nil || got.Edited.By != "Sam Ortiz" ||
		!reflect.DeepEqual(got.Variables, want) {
		t.Fatalf("Get = %+v, %v; want the template saved", got, err)
	}

	if _, err := s.Get(t.Context(), "no_such_email", "en"); !isCode(err, apierr.CodeNotFound) {
		t.Fatalf("Get(no_such_email) = %v, want not found", err)
	}
}

// A template saved that no longer compiles at startup, as when an upgrade
// took away a variable it writes, does not stop the server: BillCycle's own
// is sent until it is fixed, the list and the editor say why, and saving it
// again, or resetting it, puts it right. One of an email or a language
// BillCycle no longer writes is passed over.
func TestATemplateThatNoLongerWorksIsPassedOver(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	h.addFields(models.CustomField{RecordKind: models.FieldOnInvoice, Name: "PO number", VarName: "po_number",
		Kind: models.FieldText, InEmails: true})
	poField := models.CustomField{}
	if err := h.db.Where("var_name = ?", "po_number").Take(&poField).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.EmailTemplate{
		{Kind: TemplateLateFee, Language: "en", Subject: "A fee on {{invoice.number}}",
			HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`},
		{Kind: TemplateOverdue, Language: "en", Subject: "PO {{invoice.po_number}}", HTML: drawnOverdue(t)},
		{Kind: TemplateReminder, Language: "en", Subject: "Due {{invoice.gone}}", HTML: drawnOverdue(t)},
		{Kind: "no_such_email", Language: "en", Subject: "Statement", HTML: "<p>Statement</p>"},
		{Kind: TemplateInvoice, Language: "fr", Subject: "Facture", HTML: "<p>Facture</p>"},
	} {
		row.UpdatedBy, row.CreatedAt, row.UpdatedAt = "Sam Ortiz", start, start
		if err := h.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	// The custom field the overdue reminder's says goes, as an upgrade
	// might take one of BillCycle's own variables away.
	if err := h.db.Delete(&poField).Error; err != nil {
		t.Fatal(err)
	}

	s := h.templates()
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		m    Message
		want string
	}{
		{"the late fee", Message{Template: TemplateLateFee, To: mail.Address{Address: "dana@harborpine.example"},
			Params: samples[TemplateLateFee]}, "A fee on INV-2026-0358"},
		{"the overdue reminder", overdueEmail(c, inv), "Overdue: invoice was due Nov 24"},
		{"the reminder", Message{Template: TemplateReminder, To: mail.Address{Address: "dana@harborpine.example"},
			Params: samples[TemplateReminder]}, "Payment reminder: due in 3 days"},
	} {
		if got := h.subjectOf(tt.m); got != tt.want {
			t.Errorf("%s goes as %q, want %q", tt.name, got, tt.want)
		}
	}
	listed, err := s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	broken := map[string]string{}
	for _, l := range listed {
		for _, e := range l.Edited {
			broken[l.Kind.Name+"/"+e.Language] = e.Broken
		}
	}
	if len(broken) != 3 || broken[TemplateLateFee+"/en"] != "" || broken[TemplateOverdue+"/en"] != "subject, line 1: {{invoice.po_number}} is not a variable this email knows" ||
		broken[TemplateReminder+"/en"] != "subject, line 1: {{invoice.gone}} is not a variable this email knows" {
		t.Fatalf("listed as broken: %v", broken)
	}
	if got, err := s.Get(t.Context(), TemplateReminder, "en"); err != nil || got.Subject != "Due {{invoice.gone}}" ||
		got.Edited == nil || got.Edited.Broken == "" {
		t.Fatalf("Get = %+v, %v; want the template saved, to put right", got, err)
	}

	// Saved again, it works; reset, it is gone.
	fixed := Draft{Subject: "Due soon", HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`}
	if got, err := s.Save(t.Context(), sam, TemplateReminder, "en", fixed); err != nil || got.Edited.Broken != "" {
		t.Fatalf("Save = %+v, %v; want it working", got, err)
	}
	if _, err := s.Reset(t.Context(), sam, TemplateOverdue, "en"); err != nil {
		t.Fatal(err)
	}
	listed, err = s.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		for _, e := range l.Edited {
			if e.Broken != "" || (l.Kind.Name != TemplateReminder && l.Kind.Name != TemplateLateFee) {
				t.Fatalf("listed %s as %+v, want the reminder and the late fee, working", l.Kind.Name, e)
			}
		}
	}
}

// The templates that cannot be read, or kept, are the server's failure,
// saying what was being done: not a list that looks empty, nor BillCycle's
// own standing for a template that is there. What failed to be kept is not
// what the next email is written from.
func TestTheTemplatesCannotBeRead(t *testing.T) {
	load := func(h *harness, s *Templates) error { return s.Load(h.t.Context()) }
	list := func(h *harness, s *Templates) error { _, err := s.List(h.t.Context()); return err }
	get := func(h *harness, s *Templates) error {
		_, err := s.Get(h.t.Context(), TemplateOverdue, "en")
		return err
	}
	save := func(h *harness, s *Templates) error {
		_, err := s.Save(h.t.Context(), sam, TemplateOverdue, "en", drawn(h.t))
		return err
	}
	reset := func(h *harness, s *Templates) error {
		_, err := s.Reset(h.t.Context(), sam, TemplateReminder, "en")
		return err
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(h *harness, s *Templates) error
		says  string
	}{
		{"reading them at startup", testsupport.Fault{Op: testsupport.Query, Table: "email_templates"}, load,
			"read the email templates: "},
		{"reading the custom fields at startup", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, load,
			"read the custom fields in emails: "},
		{"reading them for the list", testsupport.Fault{Op: testsupport.Query, Table: "email_templates"}, list,
			"read the email templates: "},
		{"finding the emails last sent", testsupport.Fault{Op: testsupport.Query, Table: "emails"}, list,
			"find the emails last sent: "},
		{"reading the emails last sent", testsupport.Fault{Op: testsupport.Query, Table: "emails", After: 1}, list,
			"read the emails last sent: "},
		{"reading one", testsupport.Fault{Op: testsupport.Query, Table: "email_templates"}, get,
			"read the overdue email's template: "},
		{"reading the custom fields to open one", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, get,
			"read the custom fields in emails: "},
		{"reading the custom fields to save one", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, save,
			"read the custom fields in emails: "},
		{"keeping one", testsupport.Fault{Op: testsupport.Create, Table: "email_templates"}, save,
			"save the overdue email's template: "},
		{"reading one kept", testsupport.Fault{Op: testsupport.Query, Table: "email_templates"}, save,
			"read the overdue email's template: "},
		{"recording one kept", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, save, ""},
		{"taking one away", testsupport.Fault{Op: testsupport.Delete, Table: "email_templates"}, reset,
			"reset the reminder email's template: "},
		{"reading the custom fields to reset one", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"}, reset,
			"read the custom fields in emails: "},
		{"recording one reset", testsupport.Fault{Op: testsupport.Create, Table: "activity"}, reset, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			c, inv := h.harbor(models.InvoiceDue)
			s := h.templates()
			// A reminder to reset, and an email sent, for the list's second look.
			if _, err := s.Save(t.Context(), sam, TemplateReminder, "en", Draft{Subject: "Due soon",
				HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`}); err != nil {
				t.Fatal(err)
			}
			h.queue(overdueEmail(c, inv))
			h.run()
			testsupport.Fail(t, h.db, tt.fault)
			err := tt.do(h, s)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, tt.says)
			}
			if _, ok := apierr.As(err); ok {
				t.Fatalf("err = %v, want the server's, not the client's", err)
			}
		})
	}

	// Neither a save nor a reset that failed reaches the emails.
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	s := h.templates()
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Create, Table: "activity"})
	if _, err := s.Save(t.Context(), sam, TemplateOverdue, "en", drawn(t)); err == nil {
		t.Fatal("saved without its entry on the Activity page")
	}
	if got := h.subjectOf(overdueEmail(c, inv)); got != "Overdue: invoice was due Nov 24" {
		t.Fatalf("the next email's subject = %q, want BillCycle's own", got)
	}
}

// What is not a refusal of the template, which the editor could put right,
// is the server's failure, and passes as it is.
func TestOnlyARefusalIsTheEditors(t *testing.T) {
	failed := errors.New("write the email: the disk is full")
	err := editorRefusal(failed)
	if _, client := apierr.As(err); client || !errors.Is(err, failed) || err.Error() != failed.Error() {
		t.Fatalf("editorRefusal = %v, want %v as it is", err, failed)
	}
}

// Settings › Custom fields asks which template writes a field's variable
// before it takes the field out of emails: one whose subject writes it, or
// whose HTML does, as a section too and inside Outlook's conditional
// comments. A name that is a kind's own variable is the kind's, whatever
// field shares it.
func TestWhichTemplateWritesAField(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	h.addFields(
		models.CustomField{RecordKind: models.FieldOnInvoice, Name: "PO number", VarName: "po_number", Kind: models.FieldText, InEmails: true},
		models.CustomField{RecordKind: models.FieldOnCustomer, Name: "Account manager", VarName: "account_manager",
			Kind: models.FieldText, InEmails: true},
		models.CustomField{RecordKind: models.FieldOnCustomer, Name: "Region", VarName: "region", Kind: models.FieldText, InEmails: true},
	)
	for _, saved := range []struct {
		kind  string
		draft Draft
	}{
		{TemplateOverdue, Draft{"Overdue {{invoice.po_number}} {{invoice.number}}", drawnOverdue(t)}},
		{TemplateReminder, Draft{"Due soon", "<!--[if mso]>{{#customer.account_manager}}<p>Yours</p>" +
			"{{/customer.account_manager}}<![endif]--><a href=\"{{invoice.pay_url}}\">Pay</a>{{brand.powered_by}}"}},
	} {
		if _, err := s.Save(t.Context(), sam, saved.kind, "en", saved.draft); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		variable, kind string
	}{
		{"invoice.po_number", TemplateOverdue},
		{"customer.account_manager", TemplateReminder},
		{"customer.region", ""},
		{"invoice.number", ""},
	} {
		t.Run(tt.variable, func(t *testing.T) {
			kind, lang, err := s.Writing(t.Context(), h.db, tt.variable)
			if err != nil || kind != tt.kind || (kind != "" && lang != "en") || (kind == "" && lang != "") {
				t.Fatalf("Writing = %q, %q, %v; want %q", kind, lang, err, tt.kind)
			}
		})
	}

	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "email_templates"})
	if _, _, err := s.Writing(t.Context(), h.db, "invoice.po_number"); !errors.Is(err, testsupport.ErrInjected) ||
		!strings.HasPrefix(err.Error(), "read the email templates: ") {
		t.Fatalf("Writing = %v, want the database's failure", err)
	}
}
