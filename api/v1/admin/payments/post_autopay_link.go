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

package payments

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postAutopayLink emails a customer's contact a link that signs them in to
// the portal and opens one of their subscriptions (linkRequest), for them to
// turn autopay on themselves, and answers with the address it went to. It
// is refused for a subscription that has ended, a customer archived, one
// whose autopay is on, and past the bound on links to one address.
func (h *Handler) postAutopayLink(c *gin.Context) {
	var req linkRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	to, err := h.portal.SendAutopayLink(c.Request.Context(), p.Actor(), c.Param("customer"), req.Subscription)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, linkResponse{SentTo: to})
}
