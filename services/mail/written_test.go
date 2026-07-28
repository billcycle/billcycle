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

// An email is written when it is queued, and sent as it was written: the
// business renamed or its look changed while it waits leaves it as it
// was. See the message shows the same email, each link that opens
// anything leading nowhere, and the copy it went as is cleared once it is
// sent.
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

	// One queued now is written with the business as it is now, looking as
	// it does now.
	again := h.queue(invoiceEmail(c, inv, 2))
	h.run()
	if got := h.sender.sent[1]; !strings.Contains(got.HTML, "Thank you,<br>Fjord Works Group</p>") ||
		!strings.Contains(got.HTML, "#197f64") || h.email(again).Written != nil {
		t.Fatalf("the next sent %q", got.HTML)
	}
}
