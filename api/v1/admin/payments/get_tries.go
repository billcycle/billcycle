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

// getTries lists autopay's tries the bank declined, the latest first, a page
// at a time, as Payments' Failed tab shows them: the invoice each was at and
// whose it is, and, beside the latest try at an invoice autopay is still
// retrying, the day of its next.
func (h *Handler) getTries(c *gin.Context) {
	limit, offset := response.PageParams(c)
	page, err := h.payments.FailedTries(c.Request.Context(), limit, offset)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]failedTryResponse, 0, len(page.Items))
	for i := range page.Items {
		f := &page.Items[i]
		items = append(items, failedTryResponse{
			autopayTryResponse: newAutopayTryResponse(f.AutopayTry), Invoice: f.Invoice,
			Customer: customerResponse{Slug: f.Customer.Slug, Name: f.Customer.Name}, Next: f.Next, Of: f.Of,
		})
	}
	response.Paginated(c, items, page.Total, limit, offset)
}
