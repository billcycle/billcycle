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

package projects

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/customfields"
)

// getChoices is what the project window offers, as things stand, with the
// quotes of the customer whose slug customer is that a project may start
// from, and what they hold in their own fields; with no customer, neither.
func (h *Handler) getChoices(c *gin.Context) {
	ch, err := h.projects.Choices(c.Request.Context(), c.Query("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := choicesResponse{
		Today: ch.Today, Currency: ch.Currency, Customers: make([]choiceCustomer, 0, len(ch.Customers)),
		Leads: make([]personRef, 0, len(ch.Leads)), Quotes: make([]startableResponse, 0, len(ch.Quotes)),
		Theirs: customfields.Form(ch.Theirs),
	}
	for _, x := range ch.Customers {
		out.Customers = append(out.Customers, choiceCustomer{Slug: x.Slug, Name: x.Name, Currency: x.Currency})
	}
	for i := range ch.Leads {
		out.Leads = append(out.Leads, *newPersonRef(&ch.Leads[i]))
	}
	for _, q := range ch.Quotes {
		out.Quotes = append(out.Quotes, startableResponse{
			Number: q.Quote.Number, Title: q.Quote.Title, Standing: q.Standing, Tasks: q.Tasks, Rate: q.Rate,
			Product: newProductRef(q.Product), BudgetMinutes: q.BudgetMinutes,
		})
	}
	response.OK(c, out)
}
