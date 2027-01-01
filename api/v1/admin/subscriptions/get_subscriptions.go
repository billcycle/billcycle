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

package subscriptions

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// getSubscriptions lists the subscriptions, the next to run first, the
// largest first or by customer (sort is next, largest or customer), ended
// ones last. status is active, scheduled, paused or ended, or left out for
// every subscription; customer is a customer's slug; q is found in what a
// subscription bills for or its customer's name; autopay is charged for
// those that charge themselves, or emailed for the rest. With the page come
// the tabs' counts, which follow every filter but the status, and the
// figures, whatever the filters.
//
// failing=1 keeps to the subscriptions autopay is failing for, the Failing
// tab, whatever their status, of those that run again: a cancelled or ended
// one's last invoice is still tried, and is not one. Each of those says the
// invoice autopay is retrying, and the Failing count and figure count them.
func (h *Handler) getSubscriptions(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	o := subsvc.ListOptions{
		Status: c.Query("status"), Customer: c.Query("customer"), Query: c.Query("q"), Sort: c.Query("sort"),
		Autopay: c.Query("autopay"), Limit: limit, Offset: offset, Failing: c.Query("failing") == "1",
	}
	list, total, err := h.subscriptions.List(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.subscriptions.Counts(ctx, o)
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.subscriptions.Figures(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listedResponse, 0, len(list))
	for i := range list {
		items = append(items, newListedResponse(&list[i]))
	}
	response.OK(c, subscriptionsResponse{
		Page: response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{
			All: counts.All, Active: counts.Active, Scheduled: counts.Scheduled, Paused: counts.Paused,
			Ended: counts.Ended, Cancelled: counts.Cancelled, Failing: counts.Failing,
		},
		Figures: newFiguresResponse(figures),
		Today:   h.subscriptions.Today(),
	})
}
