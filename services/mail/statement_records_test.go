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

// An email about a statement is listed with the statement's ID, which its
// PDF is kept under, and with nothing once the statement is gone.
func TestAnEmailAboutAStatement(t *testing.T) {
	h := newHarness(t)
	c, _ := h.harbor(models.InvoiceDue)
	st := models.Statement{
		CustomerID: c.ID, StartsOn: "2026-11-01", EndsOn: "2026-12-08", Name: "Statement-HP-2026-12.pdf", Pages: 1,
		Content: []byte("%PDF-1.7"), SentBy: "Sam Ortiz", SentAt: h.now,
	}
	if err := h.db.Create(&st).Error; err != nil {
		t.Fatal(err)
	}
	about := func(id uint64) Message {
		return Message{
			Template: TemplateStatement, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"},
			CustomerID: &c.ID, Document: &Document{Kind: models.DocumentStatement, ID: id, AttachPDF: true},
			Params: maps.Clone(samples[TemplateStatement]),
		}
	}
	theirs, gone := h.queue(about(st.ID)), h.queue(about(st.ID+100))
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
	want.StatementID = st.ID
	if got[theirs] != want || got[gone] != harbor {
		t.Errorf("about %+v, want %+v and %+v", got, want, harbor)
	}
	shown, err := s.Message(t.Context(), theirs)
	if err != nil || shown.StatementID != st.ID || shown.Subject != "Your statement, December 8, 2026" || shown.Hidden {
		t.Errorf("shown %+v, subject %q, hidden %t (%v)", shown.About, shown.Subject, shown.Hidden, err)
	}
}
