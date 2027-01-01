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

package quotes

import (
	"cmp"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getQuotes is the signed-in customer's quotes: those waiting for them, and
// the earlier ones, with who can approve them, each by their name or, for
// one with none of their own, their address.
func (h *Handler) getQuotes(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	t, err := h.quotes.Theirs(c.Request.Context(), p.Customer.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	approvers := make([]string, 0, len(t.Approvers))
	for _, a := range t.Approvers {
		approvers = append(approvers, cmp.Or(a.Named(), a.Email))
	}
	today := h.quotes.Today()
	response.OK(c, quotesResponse{
		Waiting: h.listed(t.Waiting, today), Earlier: h.listed(t.Earlier, today), Today: today, Approvers: approvers,
	})
}
