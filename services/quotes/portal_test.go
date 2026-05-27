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

package quotes_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// The portal lists the quotes sent to its customer, those waiting first,
// the soonest to run out first, and the others under them, the last sent
// first; drafts and other customers' are in neither, and the count beside
// Quotes is of those waiting. Opened by the contact, a quote is viewed;
// opened by staff viewing the portal as them, it is not.
func TestTheirQuotes(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	k := w.customer(t, "Kestrel Law", "Burlington", "USD")
	for i, until := range []string{"2027-01-07", "2026-12-20", "2027-01-07", "2027-01-07"} {
		in := store(c)
		in.ValidUntil = until
		o := w.create(t, w.as("sam"), in)
		w.clock = now.Add(time.Duration(i) * time.Minute)
		w.sent(t, o.Quote.Number, "owner@northwind-cycles.example")
	}
	w.stood(t, "QUO-2026-0003", models.QuoteDeclined, "2027-01-07")
	w.stood(t, "QUO-2026-0004", models.QuotePending, "2026-12-01")
	w.create(t, w.as("sam"), store(c))
	w.sent(t, w.create(t, w.as("sam"), store(k)).Quote.Number, "owner@kestrel-law.example")

	theirs, err := w.svc.Theirs(t.Context(), c.ID)
	if err != nil {
		t.Fatal(err)
	}
	numbers := func(qs []models.Quote) []string {
		out := []string{}
		for _, q := range qs {
			out = append(out, q.Number)
		}
		return out
	}
	if got, want := numbers(theirs.Waiting), []string{"QUO-2026-0002", "QUO-2026-0001"}; !slices.Equal(got, want) {
		t.Errorf("waiting %v, want %v", got, want)
	}
	if got, want := numbers(theirs.Earlier), []string{"QUO-2026-0004", "QUO-2026-0003"}; !slices.Equal(got, want) {
		t.Errorf("earlier %v, want %v", got, want)
	}
	if n, err := w.svc.WaitingFor(t.Context(), c.ID); err != nil || n != 2 {
		t.Errorf("waiting for them: %d, %v", n, err)
	}

	contact := audit.Contact(c)
	viewing, err := w.svc.Their(t.Context(), c.ID, "QUO-2026-0001", contact, true)
	if err != nil || viewing.Quote.ViewedAt != nil {
		t.Errorf("viewed as them: %+v, %v", viewing, err)
	}
	read, err := w.svc.Their(t.Context(), c.ID, "QUO-2026-0001", contact, false)
	if err != nil || read.Quote.ViewedAt == nil || read.Quote.ViewedBy != "Gerald Park" || len(read.Lines) != 3 {
		t.Errorf("read: %+v, %v", read, err)
	}
	if file, err := w.svc.TheirPDF(t.Context(), c.ID, "QUO-2026-0002"); err != nil ||
		!strings.HasPrefix(string(file.Data), "%PDF-") {
		t.Errorf("their PDF: %v", err)
	}
	for _, number := range []string{"QUO-2026-0005", "QUO-2026-0006", "QUO-2026-0404"} {
		if _, err := w.svc.Their(t.Context(), c.ID, number, contact, false); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s opened: %v", number, err)
		}
		if _, err := w.svc.TheirPDF(t.Context(), c.ID, number); !isCode(err, apierr.CodeNotFound) {
			t.Errorf("%s's PDF: %v", number, err)
		}
	}
}
