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

package session

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postViews opens staff's view of the portal with the ticket admin gave them
// for it, and sets its cookie: what admin does itself when it is beside the
// portal, and cannot from an address of its own. A session the browser has of
// its own is left as it was. The page has whose portal it is from GET
// /portal/session, as on any visit.
func (h *Handler) postViews(c *gin.Context) {
	var req viewRequest
	if !response.Bind(c, &req) {
		return
	}
	token, err := h.portal.TakeOver(c.Request.Context(), req.Ticket)
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.cookies.SetCustomerView(c, token)
	response.NoContent(c)
}
