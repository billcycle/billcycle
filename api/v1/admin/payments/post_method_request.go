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

// postMethodRequest emails the account owner of the customer whose slug is
// :customer, asking them to add a payment method in the portal, with a link
// to their payment methods: Ask for a method, on the customer's Payment
// methods tab. It answers with the address it went to, and the customer's
// trail says who asked. It is refused for a customer archived, one with no
// address, and one who can add nothing now.
func (h *Handler) postMethodRequest(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	to, err := h.payments.AskForMethod(c.Request.Context(), p.Actor(), c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, askedResponse{SentTo: to})
}
