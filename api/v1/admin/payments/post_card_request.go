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

// postCardRequest emails the customer whose invoice numbered :invoice
// autopay could not charge, asking them for a new card, with a link to
// their portal: Ask for a new card. Their trail and the invoice's say who
// asked.
func (h *Handler) postCardRequest(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	if err := h.payments.AskForCard(c.Request.Context(), p.Actor(), c.Param("invoice")); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
