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
	"maps"
	"net/mail"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
)

// An email carrying a credit note is about it, by its number, as Emails
// names it, and about its customer; one about a credit note there is not is
// about the customer alone.
func TestAnEmailAboutACreditNote(t *testing.T) {
	h := newHarness(t)
	c, _ := h.harbor(models.InvoiceDue)
	n := models.CreditNote{
		CustomerID: c.ID, Number: "CN-2026-0007", Status: models.CreditNoteOpen, Reason: "Site down",
		IssuedOn: "2026-12-02", Currency: "USD", Amount: 15000, Total: 15000, Unused: 15000, IssuedBy: "Sam Ortiz",
		IssuedAt: h.now, UpdatedAt: h.now,
	}
	if err := h.db.Create(&n).Error; err != nil {
		t.Fatal(err)
	}
	about := func(id uint64) Message {
		return Message{
			Template: TemplateCreditNote, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"},
			CustomerID: &c.ID, Document: &Document{Kind: models.DocumentCreditNote, ID: id, AttachPDF: true},
			Params: maps.Clone(samples[TemplateCreditNote]),
		}
	}
	theirs, gone := h.queue(about(n.ID)), h.queue(about(n.ID+100))
	s := h.service(config.MailSMTP)
	list, _, err := s.List(t.Context(), ListOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint64]About{}
	for _, l := range list {
		got[l.ID] = l.About
	}
	harbor := About{CustomerSlug: "harbor-pine-dental", CustomerName: "Harbor & Pine Dental"}
	want := harbor
	want.CreditNoteNumber = "CN-2026-0007"
	if got[theirs] != want || got[gone] != harbor {
		t.Errorf("about %+v, want %+v and %+v", got, want, harbor)
	}
	r, err := s.Get(t.Context(), theirs)
	if err != nil || r.CreditNoteNumber != "CN-2026-0007" || r.Subject != "Credit note CN-2026-0007" {
		t.Errorf("the record is about %+v, subject %q (%v)", r.About, r.Subject, err)
	}
}
