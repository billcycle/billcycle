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
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/billcycle/billcycle/testsupport"
)

// A statement the database refuses while a customer is reminded of a quote,
// or while Coming up looks ahead, fails it, and changes nothing.
func TestWhenTheDatabaseFailsReminding(t *testing.T) {
	q, on := queryFault, opFault
	remind := func(ctx context.Context, w *world, _ made) error {
		_, err := w.svc.Remind(ctx, w.as("sam"), "QUO-2026-0002")
		return err
	}
	due := func(ctx context.Context, w *world, _ made) error {
		w.clock = morningOf("2026-12-31")
		n, err := w.svc.RemindDue(ctx)
		if n != 0 {
			return fmt.Errorf("reminded of %d", n)
		}
		return err
	}
	coming := func(ctx context.Context, w *world, _ made) error {
		_, err := w.svc.RemindersComing(ctx, 30*24*time.Hour)
		return err
	}
	comingOne := func(ctx context.Context, w *world, _ made) error {
		_, _, err := w.svc.ComingReminder(ctx, "QUO-2026-0002", 30*24*time.Hour)
		return err
	}
	failing(t, []sendingFault{
		{"locking it to remind", q("quotes", 0), remind, "find quote QUO-2026-0002"},
		{"the reminder's customer", q("customers", 0), remind, "find the quote's customer"},
		{"the links sent before", q("document_links", 0), remind, "list the links to quote"},
		{"naming the reminder's addresses", q("customer_people", 0), remind, "read the customers' people"},
		{"the reminder's link", on(testsupport.Create, "document_links", 0), remind, "make a link to quote"},
		{"keeping the reminder", on(testsupport.Update, "quotes", 0), remind,
			"keep that the customer was reminded of the quote"},
		{"the trail of reminding", on(testsupport.Create, "activity", 0), remind, "record quotes.reminded"},
		{"finding the due", q("quotes", 0), due, "find the quotes to remind of"},
		{"locking one due", q("quotes", 1), due, "find quote %d to remind of"},
		{"the due one's customer", q("customers", 0), due, "find the quote's customer"},
		{"queuing the reminder", on(testsupport.Create, "emails", 0), due, "queue the quote_reminder email"},
		{"finding those coming", q("quotes", 0), coming, "find the quotes to remind of"},
		{"their customers", q("customers", 0), coming, "find the quote's customer"},
		{"the one coming", q("quotes", 0), comingOne, "find the quotes to remind of"},
		{"who the one coming goes to", q("customer_people", 0), comingOne, "read the customers' people"},
		{"the link they were sent", q("document_links", 0), comingOne, "list the links to quote"},
	})
}
