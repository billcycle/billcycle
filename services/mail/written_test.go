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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/settings"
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
	edited, err := ParseTemplate(TemplateInvoice, `<p>{{invoice.number}}: <a href="{{invoice.pay_url}}">Pay</a></p>`+
		`{{brand.powered_by}}`, r.vocabs[TemplateInvoice])
	if err != nil {
		t.Fatal(err)
	}
	r.html["en/"+TemplateInvoice] = edited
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
