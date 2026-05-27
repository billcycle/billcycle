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

package emails

import (
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getComingUp is what BillCycle will send in the next 14 days, as things
// stand now, the soonest first: the drafts scheduled to be sent, each with
// an email to every address it goes to; the daily reminders, a row for each
// day's step, with an email to every address each invoice goes to; and the
// subscriptions' runs, a row for each day, with an email to every address
// each invoice goes to; and the reminders of quotes in their last week, a row
// for each quote, with an email to every address it was sent to. A draft
// scheduled for the very time reminders or runs go is listed before them.
func (h *Handler) getComingUp(c *gin.Context) {
	ctx := c.Request.Context()
	sends, err := h.invoices.ComingUp(ctx, comingUpWithin)
	if err != nil {
		response.Fail(c, err)
		return
	}
	reminders, err := h.invoices.RemindersComing(ctx, comingUpWithin)
	if err != nil {
		response.Fail(c, err)
		return
	}
	runs, err := h.subscriptions.Coming(ctx, comingUpWithin)
	if err != nil {
		response.Fail(c, err)
		return
	}
	quoted, err := h.quotes.RemindersComing(ctx, comingUpWithin)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]comingUpResponse, 0, len(sends)+len(reminders)+len(runs)+len(quoted))
	for _, u := range sends {
		items = append(items, newComingInvoice(u, h.invoices.Local))
	}
	for _, r := range reminders {
		items = append(items, newComingReminders(r, h.invoices.Local))
	}
	for _, r := range runs {
		items = append(items, newComingRuns(r, h.invoices.Local))
	}
	for _, q := range quoted {
		items = append(items, newComingQuote(q, h.invoices.Local))
	}
	slices.SortStableFunc(items, func(a, b comingUpResponse) int { return a.SendAt.Compare(b.SendAt) })
	response.Items(c, items)
}
