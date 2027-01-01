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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getRefunds lists every refund, the latest given back first, a page at a
// time, with what this year's came to, as Payments' Refunds tab shows them,
// and the money marked to give back that no refund has taken yet.
func (h *Handler) getRefunds(c *gin.Context) {
	limit, offset := response.PageParams(c)
	page, err := h.payments.Refunds(c.Request.Context(), limit, offset)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listedRefundResponse, 0, len(page.Items))
	for i := range page.Items {
		r := &page.Items[i]
		items = append(items, listedRefundResponse{
			Payment: r.Payment.Number, CreditNote: r.CreditNote,
			Customer: customerResponse{Slug: r.Customer.Slug, Name: r.Customer.Name},
			Method:   r.Payment.Method, Reference: r.Payment.Reference, Provider: r.Payment.Provider,
			Card: r.Payment.CardBrand, Bank: r.Payment.BankName, Last4: r.Payment.Last4, Currency: r.Payment.Currency,
			Amount: r.Refund.Amount, Reason: r.Refund.Reason, Note: r.Refund.Note, RefundedOn: r.Refund.RefundedOn,
			RefundedBy: r.Refund.RefundedBy,
		})
	}
	back := make([]giveBackResponse, 0, len(page.ToGiveBack))
	for i := range page.ToGiveBack {
		p, c := &page.ToGiveBack[i].Payment, &page.ToGiveBack[i].Customer
		back = append(back, giveBackResponse{
			Payment: p.Number, Customer: customerResponse{Slug: c.Slug, Name: c.Name}, ReceivedOn: p.ReceivedOn,
			Method: p.Method, Reference: p.Reference, RecordedBy: p.RecordedBy, Currency: p.Currency,
			Amount: p.GiveBack,
		})
	}
	response.OK(c, refundsResponse{
		Page:     response.Page[listedRefundResponse]{Items: items, Total: page.Total, Limit: limit, Offset: offset},
		ThisYear: sums(page.ThisYear), ToGiveBack: back, GiveBack: sums(page.GiveBack),
	})
}
