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
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	qsvc "github.com/billcycle/billcycle/services/quotes"
)

// postApprove records the yes the customer of the quote numbered :number
// gave by phone, by email, in person or on paper, and starts what approving
// it starts: the deposit or the invoice for all it bills once, sent at once,
// and what it bills every month added to a subscription. A quote that is
// not waiting on its customer, or was sent again since the page showed it,
// is a 409. It is the quote's page that answers.
func (h *Handler) postApprove(c *gin.Context) {
	var req approveRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	page, err := h.quotes.Approve(c.Request.Context(), p.Actor(), c.Param("number"), qsvc.Approval{
		By: req.By, How: req.How, On: req.On, Version: req.Version, Proof: req.Proof,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPageResponse(c.Request.Context(), page, h.quotes.Today(), h.quotes.SentOn(page.Quote), h.logos))
}
