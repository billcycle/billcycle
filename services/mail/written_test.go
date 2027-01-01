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
	"maps"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// An email is written when it is queued, and sent as it was written: a
// template edited, the business renamed or its look changed while it
// waits leaves it as it was. See the message shows the same email, each
// link that opens anything leading nowhere, and the copy it went as is
// cleared once it is sent.
func TestWhatIsSentIsWhatWasQueued(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	id := h.queue(invoiceEmail(c, inv, 1))
	queued := h.email(id)
	written, err := openWritten(h.worker.secrets, *queued.Written)
	if err != nil {
		t.Fatal(err)
	}

	r := h.worker.renderer
	edited, err := r.compile(TemplateInvoice, "Invoice {{invoice.number}}", `<p>{{invoice.number}}: `+
		`<a href="{{invoice.pay_url}}">Pay</a></p>{{brand.powered_by}}`, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.use("en", TemplateInvoice, &edited)
	renamed := fjordWorks()
	renamed.General.BusinessName = "Fjord Works Group"
	r.current = func() settings.Values { return renamed }
	own := brand.Default()
	own.Accent = brand.Partners("#197F64")
	r.looks = looks{b: own}

	h.run()
	if h.sender.count() != 1 {
		t.Fatalf("sent %d", h.sender.count())
	}
	sent := h.sender.sent[0]
	link := invoiceSample()["link"].(string)
	if sent.HTML != written.HTML || sent.Text != written.Text || sent.Subject != queued.Subject ||
		!strings.Contains(sent.HTML, `href="`+link+`"`) || !strings.Contains(sent.HTML, "Thank you,<br>Fjord Works</p>") ||
		!strings.Contains(sent.HTML, "#2f5bff") || strings.Contains(sent.HTML, "Fjord Works Group") {
		t.Fatalf("sent\n%s\nwant it as queued\n%s", sent.HTML, written.HTML)
	}
	if e := h.email(id); e.Written != nil || e.ParamsSealed != "" || e.Shown == nil {
		t.Fatalf("sent %+v", e)
	}

	shown, err := h.service(config.MailSMTP).Message(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.ReplaceAll(sent.HTML, `href="`+link+`"`, `href="#"`); shown.HTML != want {
		t.Fatalf("shown\n%s\nwant\n%s", shown.HTML, want)
	}

	// One queued now is written with the template and the business as they
	// are now.
	again := h.queue(invoiceEmail(c, inv, 2))
	h.run()
	if got := h.sender.sent[1]; got.HTML != "<p>INV-2026-0042: <a href=\""+link+"\">Pay</a></p>" || h.email(again).Written != nil {
		t.Fatalf("the next sent %q", got.HTML)
	}
}

// Every value is escaped for where it lands in the email: a customer's name
// as text, the business's in an attribute, which it cannot leave, a link as
// a URL, which a javascript: link cannot be, and an accent as CSS, which
// one that would end the rule cannot be.
func TestValuesAreEscapedWhereTheyLand(t *testing.T) {
	v := fjordWorks()
	v.General.BusinessName = `Fjord" onload="alert(1)`
	r := newRenderer(t, v)
	params := invoiceSample()
	params["customer"] = `<script>alert("Harbor")</script>`
	params["link"] = "javascript:alert(1)"
	b, err := r.Brand(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	b.Accent = "red;}"
	got, err := r.write(Shared{Business: r.business(), Brand: b, Language: "en"}, TemplateInvoice, params)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"sent &lt;script&gt;alert(&#34;Harbor&#34;)&lt;/script&gt; an invoice.",
		`alt="Fjord&#34; onload=&#34;alert(1)"`, `<a href="#ZgotmplZ"`, `<td style="background:ZgotmplZ;border-radius:8px;">`,
	} {
		if !strings.Contains(got.HTML, want) {
			t.Errorf("the HTML has no %s:\n%s", want, got.HTML)
		}
	}
	if strings.Contains(got.HTML, "<script") || strings.Contains(got.HTML, "javascript:") || strings.Contains(got.HTML, "red;}") ||
		strings.Contains(got.HTML, `" onload`) {
		t.Errorf("a value got through as it was:\n%s", got.HTML)
	}
	// The text is the words, as they were given.
	if !strings.Contains(got.Text, `sent <script>alert("Harbor")</script> an invoice.`) {
		t.Errorf("the text:\n%s", got.Text)
	}
}

// The business's own fields with In emails ticked join the email's
// variables, from its customer and the document it is about, as a document
// prints them, when it is queued and when it is previewed; a field named as
// one of BillCycle's own variables leaves BillCycle's as it is, and a field
// not ticked, or not the kind's, is not there.
func TestCustomFieldsInEmails(t *testing.T) {
	h := newHarness(t)
	c, inv := h.harbor(models.InvoiceDue)
	fields := []models.CustomField{
		{RecordKind: models.FieldOnInvoice, Name: "PO number", VarName: "po_number", Kind: models.FieldText, InEmails: true},
		{RecordKind: models.FieldOnInvoice, Name: "Number", VarName: "number", Kind: models.FieldText, InEmails: true},
		{RecordKind: models.FieldOnInvoice, Name: "Cost centre", VarName: "cost_centre", Kind: models.FieldText},
		{RecordKind: models.FieldOnCustomer, Name: "Renews", VarName: "renews", Kind: models.FieldDate, InEmails: true},
		{RecordKind: models.FieldOnCustomer, Name: "VIP", VarName: "vip", Kind: models.FieldYesNo, InEmails: true},
		{RecordKind: models.FieldOnCustomer, Name: "Paper", VarName: "paper", Kind: models.FieldYesNo, InEmails: true},
		{RecordKind: models.FieldOnCustomer, Name: "Services", VarName: "services", Kind: models.FieldSeveralOf,
			Choices: []string{"IT", "Web"}, InEmails: true},
		{RecordKind: models.FieldOnQuote, Name: "Wanted by", VarName: "wanted_by", Kind: models.FieldText, InEmails: true},
	}
	held := map[string]string{"po_number": "PO-4471", "number": "7", "cost_centre": "CC-9", "renews": "2027-03-01",
		"vip": models.FieldYes, "paper": models.FieldNo, "services": `["IT","Web"]`, "wanted_by": "June"}
	for i := range fields {
		f := &fields[i]
		f.NameKey, f.Choices, f.SortNo, f.CreatedAt, f.UpdatedAt = strings.ToLower(f.Name), append([]string{}, f.Choices...), i,
			start, start
		if err := h.db.Create(f).Error; err != nil {
			t.Fatal(err)
		}
		record := inv.ID
		if f.RecordKind == models.FieldOnCustomer {
			record = c.ID
		}
		if err := h.db.Create(&models.CustomValue{FieldID: f.ID, RecordID: record, Value: held[f.VarName], UpdatedAt: start}).Error; err != nil {
			t.Fatal(err)
		}
	}
	vocab := maps.Clone(h.worker.renderer.vocabs[TemplateInvoice])
	for _, name := range []string{"invoice.po_number", "invoice.cost_centre", "customer.renews", "customer.vip",
		"customer.paper", "customer.services", "quote.wanted_by"} {
		vocab[name] = Shape{}
	}
	says, err := ParseTemplate(TemplateInvoice, `<p>{{invoice.number}} {{invoice.po_number}} {{invoice.cost_centre}} `+
		`{{customer.renews}} {{customer.vip}} {{customer.paper}} {{customer.services}} {{quote.wanted_by}}</p>`+
		`<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`, vocab)
	if err != nil {
		t.Fatal(err)
	}
	own, _ := h.worker.renderer.own("en", TemplateInvoice)
	h.worker.renderer.use("en", TemplateInvoice, &compiled{subject: own.subject, html: says})
	const want = "<p>INV-2026-0042 PO-4471  Mar 1, 2027 Yes No IT, Web </p>"

	id := h.queue(invoiceEmail(c, inv, 1))
	written, err := openWritten(h.worker.secrets, *h.email(id).Written)
	if err != nil || !strings.HasPrefix(written.HTML, want) {
		t.Fatalf("queued %q, %v; want it to start %q", written.HTML, err, want)
	}
	s := NewService(h.db, h.worker.renderer, h.worker, ServiceOptions{Sender: config.MailSMTP}, testsupport.Logger())
	coming, err := s.Preview(t.Context(), invoiceEmail(c, inv, 2), nil)
	if err != nil || !strings.HasPrefix(coming.HTML, want) {
		t.Fatalf("previewed %q, %v; want it to start %q", coming.HTML, err, want)
	}

	// An email about nobody's records says none of them.
	test := test()
	test.CustomerID = &c.ID
	if got, err := h.worker.renderer.custom(t.Context(), h.db, test); err != nil || len(got) != 0 {
		t.Fatalf("the test's = %v, %v", got, err)
	}

	// When the fields cannot be read, nothing is queued, and nothing previewed.
	testsupport.Fail(t, h.db, testsupport.Fault{Op: testsupport.Query, Table: "custom_fields"})
	err = db.WithTx(t.Context(), h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return h.outbox.Queue(t.Context(), tx, invoiceEmail(c, inv, 3))
	})
	if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), "queue the invoice email: read the custom fields in emails: ") {
		t.Fatalf("Queue = %v, want the failure", err)
	}
	if _, err := s.Preview(t.Context(), invoiceEmail(c, inv, 4), nil); !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("Preview = %v, want the failure", err)
	}
}

// What a field holds is said in the email's language: a number with its
// decimal mark, a day, and yes and no.
func TestCustomFieldsInAnEmailsLanguage(t *testing.T) {
	german := newHarness(t).worker.renderer.catalog("de")
	for _, tc := range []struct{ kind, held, want string }{
		{models.FieldNumber, "2.50", "2,50"},
		{models.FieldDate, "2027-03-01", "1. März 2027"},
		{models.FieldYesNo, models.FieldYes, "Ja"},
		{models.FieldText, "2.50", "2.50"},
	} {
		if got := customValue(german, "month_day_year", customfields.Held{Kind: tc.kind, Value: tc.held}); got != tc.want {
			t.Errorf("a %s of %q reads %q, want %q", tc.kind, tc.held, got, tc.want)
		}
	}
}
