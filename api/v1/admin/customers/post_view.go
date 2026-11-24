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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	portalsvc "github.com/billcycle/billcycle/services/portal"
)

// postView starts staff's view of the portal as one of a customer's people
// sees it, its contact unless the body names another, for View as customer,
// Open the portal and What Jamie sees. Beside the portal, admin sets the view's
// cookie, and the browser then opens the portal, which reads it: the token goes
// no further than the cookie. At an address of its own admin can set no cookie
// the portal reads, so it answers with a ticket for the browser to take there
// (api/v1/portal/session, postViews).
func (h *Handler) postView(c *gin.Context) {
	var req viewRequest
	if c.Request.ContentLength != 0 && !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	start := h.portal.View
	if h.apart {
		start = h.portal.HandOver
	}
	v, err := start(c.Request.Context(), p.Actor(), c.Param("slug"), req.Person,
		portalsvc.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()})
	if err != nil {
		response.Fail(c, err)
		return
	}
	if h.apart {
		response.Created(c, viewResponse{EndsAt: v.Session.ExpiresAt, Ticket: v.Token})
		return
	}
	h.cookies.SetCustomerView(c, v.Token)
	response.Created(c, viewResponse{EndsAt: v.Session.ExpiresAt})
}
