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
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getComingUp is what BillCycle will send in the next 14 days, as things
// stand now, the soonest first: the drafts scheduled to be sent, each with
// an email to every address it goes to.
func (h *Handler) getComingUp(c *gin.Context) {
	upcoming, err := h.scheduled.ComingUp(c.Request.Context(), comingUpWithin)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]comingUpResponse, 0, len(upcoming))
	for _, u := range upcoming {
		items = append(items, comingUpResponse{
			Kind: "invoice", SendAt: u.Send.SendAt, Local: h.scheduled.Local(u.Send.SendAt), Emails: len(u.Send.SendTo),
			DraftID: u.Invoice.ID, Customer: customerResponse{Slug: u.Customer.Slug, Name: u.Customer.Name},
			Title: u.Invoice.Title, Total: u.Invoice.Total, Currency: u.Invoice.Currency,
		})
	}
	response.Items(c, items)
}
