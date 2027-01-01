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

package settings

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getPortalFacts is what Settings › Customer portal says beside its
// settings, read from what customers and staff have done: how far into the
// portal the customers on the lists have come, the subscription a customer
// cancelled last, and when every link was last revoked. They are read apart
// from the settings, which every settings page shares, as only this page
// shows them.
func (h *Handler) getPortalFacts(c *gin.Context) {
	ctx := c.Request.Context()
	use, err := h.customers.PortalUse(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	last, err := h.subscriptions.LastCancelled(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	revoked, err := h.portal.LastRevoked(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := portalFactsResponse{
		Customers: portalUseResponse{SignedIn: use.Visited, Invited: use.Invited, Never: use.Never},
	}
	if revoked != nil {
		out.LastRevoked = &revokedResponse{
			At: revoked.At, By: revoked.By, Links: revoked.Links, SignInLinks: revoked.SignInLinks,
		}
	}
	if last != nil {
		sub := last.Subscription
		out.LastCancelled = &lastCancelledResponse{
			ID: sub.ID, Name: sub.Name,
			Customer: expiringCustomerResponse{Slug: last.Customer.Slug, Name: last.Customer.Name},
			At:       *sub.CancelledAt, EndsOn: *sub.CancelEndsOn, Ended: !sub.Cancelled(),
		}
	}
	response.OK(c, out)
}
