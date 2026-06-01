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

// An email carrying a quote is about it, by its number, as Emails names it,
// and about its customer; one about a quote there is not is about the
// customer alone.
func TestAnEmailAboutAQuote(t *testing.T) {
	h := newHarness(t)
	c, _ := h.harbor(models.InvoiceDue)
	q := models.Quote{
		CustomerID: c.ID, Number: "QUO-2026-0090", Status: models.QuotePending, Title: "Second office",
		IssuedOn: "2026-11-30", ValidUntil: "2026-12-30", Currency: "USD", CreatedAt: h.now, UpdatedAt: h.now,
	}
	if err := h.db.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	about := func(template string, id uint64) Message {
		return Message{
			Template: template, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"},
			CustomerID: &c.ID, Document: &Document{Kind: models.LinkQuote, ID: id},
			Params: maps.Clone(samples[template]),
		}
	}
	sent, gone := h.queue(about(TemplateQuote, q.ID)), h.queue(about(TemplateQuote, q.ID+100))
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
	want.QuoteNumber = "QUO-2026-0090"
	if got[sent] != want || got[gone] != harbor {
		t.Errorf("about %+v, want %+v and %+v", got, want, harbor)
	}
	r, err := s.Get(t.Context(), sent)
	if err != nil || r.QuoteNumber != "QUO-2026-0090" || r.Subject != samples[TemplateQuote]["subject"] {
		t.Errorf("the record is about %+v, subject %q (%v)", r.About, r.Subject, err)
	}
}
