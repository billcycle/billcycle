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

package paymentevents

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/payments"
)

// getPaymentEvents lists the payment events, the latest to come first. status
// is a tab: failed (those that ran out of tries which nobody has dealt with
// yet), ignored, or left out for every event; provider is the name of the
// provider they came from; when is last-7-days, last-30-days (the default) or
// this-year, where the business is, and lists every tab but failed, which
// holds every event waiting for staff; q is found in the event's ID or type,
// the provider's ID for the payment it is about, that payment's number or
// the customer's name. With the page come each tab's count, and how the
// events of each provider this server takes payments through come.
func (h *Handler) getPaymentEvents(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	list, total, err := h.payments.ListEvents(ctx, payments.EventListOptions{
		Status: c.Query("status"), Provider: c.Query("provider"), When: c.Query("when"), Query: c.Query("q"),
		Limit: limit, Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.payments.CountEvents(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := eventsResponse{
		Page:   response.Page[eventResponse]{Items: make([]eventResponse, 0, len(list)), Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{All: counts.All, Failed: counts.Failed, Ignored: counts.Ignored},
	}
	for i := range list {
		out.Items = append(out.Items, newEventResponse(&list[i]))
	}
	names := h.payments.ProviderNames()
	out.Sources = make([]sourceResponse, 0, len(names))
	for _, name := range names {
		src, err := h.payments.EventsFrom(ctx, name)
		if err != nil {
			response.Fail(c, err)
			return
		}
		out.Sources = append(out.Sources, newSourceResponse(src, h.webhooks[name]))
	}
	response.OK(c, out)
}
