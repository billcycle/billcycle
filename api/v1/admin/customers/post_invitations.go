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
	custsvc "github.com/billcycle/billcycle/services/customers"
)

// postInvitations invites to the portal every customer on the list, as the
// list's Invite them to the portal does with its Portal filter at Never
// signed in: each one's contact is emailed a link to sign in. It takes the
// list's tab, search and filters, and how many customers it showed, and
// refuses, inviting nobody, when the list holds another number now. It
// answers how many were invited.
func (h *Handler) postInvitations(c *gin.Context) {
	var req invitationsRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	o := custsvc.ListOptions{Status: req.Status, Query: req.Q, Portal: req.Portal, Autopay: req.Autopay}
	n, err := h.customers.InviteAll(c.Request.Context(), p.Actor(), o, req.Count)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, invitationsResponse{Invited: n})
}
