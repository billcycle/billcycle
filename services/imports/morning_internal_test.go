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

package imports

import (
	"context"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/testsupport"
)

// The morning's pass after an import sets nothing off: a reminder whose
// day fell before it is never caught up, as no missed day is, and an
// imported invoice, sent under no rule, takes no late fee, with late fees
// on and one of its due under the rule today's settings have.
func TestTheMorningsAfterAnImport(t *testing.T) {
	l := newLab(t)
	l.rules.v.LateFees.AddFees = true
	l.imported(t)
	for _, tc := range []struct {
		name string
		at   time.Time
	}{
		// INV-2026-0010, due Dec 5, had its reminder of three days after on
		// the import's own day.
		{"the morning after", time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)},
		// Its first late fee would have been due Dec 19, fourteen days
		// after its due date.
		{"past a late fee's day", time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bills := invoices.New(l.db, l.rules, nil, invoices.Sending{},
				invoices.Options{Now: func() time.Time { return tc.at }}, testsupport.Logger())
			m, err := bills.MorningPass(context.Background())
			if err != nil || m != (invoices.Morning{}) {
				t.Errorf("the pass did %+v (%v)", m, err)
			}
		})
	}
	for _, table := range []string{"late_fees", "emails"} {
		if n := l.rows(t, table); n != 0 {
			t.Errorf("%s holds %d rows", table, n)
		}
	}

	// The same invoice sent here, under the rule, takes its fee that day:
	// the pass found it, and passed it over for the rule it lacks.
	var inv models.Invoice
	if err := l.db.Where("number = ?", "INV-2026-0010").Take(&inv).Error; err != nil {
		t.Fatal(err)
	}
	inv.SentAs.LateFee = l.rules.v.LateFees.Rule()
	if err := l.db.Model(&inv).Select("sent_as").Updates(&inv).Error; err != nil {
		t.Fatal(err)
	}
	l.rules.v.LateFees.TellCustomer = false
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	bills := invoices.New(l.db, l.rules, nil, invoices.Sending{}, invoices.Options{Now: func() time.Time { return at }},
		testsupport.Logger())
	if m, err := bills.MorningPass(context.Background()); err != nil || m.Fees != 1 {
		t.Errorf("under a rule, the pass did %+v (%v)", m, err)
	}
}
