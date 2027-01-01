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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// A statement the database refuses while the portal lists a customer's
// quotes or opens one fails it, and changes nothing.
func TestWhenTheDatabaseFailsInThePortal(t *testing.T) {
	q, on := queryFault, opFault
	theirs := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.Theirs(ctx, m.customer)
		return err
	}
	waitingFor := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.WaitingFor(ctx, m.customer)
		return err
	}
	their := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.Their(ctx, m.customer, "QUO-2026-0002", audit.Actor{Kind: models.ActorCustomer, Name: "Gerald Park"},
			false)
		return err
	}
	theirPDF := func(ctx context.Context, w *world, m made) error {
		_, err := w.svc.TheirPDF(ctx, m.customer, "QUO-2026-0002")
		return err
	}
	failing(t, []sendingFault{
		{"their quotes", q("quotes", 0), theirs, "read the customer's quotes"},
		{"who approves them", q("customer_people", 0), theirs, "read the customers' people"},
		{"counting theirs", q("quotes", 0), waitingFor, "count the quotes waiting for the customer"},
		{"finding theirs", q("quotes", 0), their, "find quote QUO-2026-0002"},
		{"keeping their view", on(testsupport.Update, "quotes", 0), their, "keep that the quote was viewed"},
		{"reading theirs", q("quote_lines", 0), their, "read the quote's lines"},
		{"finding their PDF", q("quotes", 0), theirPDF, "find quote QUO-2026-0002"},
		{"reading their PDF", q("quote_lines", 0), theirPDF, "read the quote's lines"},
	})
}
