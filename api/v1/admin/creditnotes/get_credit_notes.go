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

package creditnotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	cnsvc "github.com/billcycle/billcycle/services/creditnotes"
)

// getCreditNotes lists the credit notes, the newest first, every customer's
// or, with customer (a slug), one customer's, for their Credit tab. With the
// page come the figures, whatever the customer.
func (h *Handler) getCreditNotes(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	list, total, err := h.notes.List(ctx, cnsvc.ListOptions{Customer: c.Query("customer"), Limit: limit, Offset: offset})
	if err != nil {
		response.Fail(c, err)
		return
	}
	figures, err := h.notes.Figures(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listedResponse, 0, len(list))
	for _, x := range list {
		items = append(items, newListedResponse(x.Note, x.Customer, x.Applied, x.Refunds))
	}
	response.OK(c, creditNotesResponse{
		Page: response.Page[listedResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Figures: figuresResponse{
			Issued: newFigureResponse(figures.Issued), Applied: newFigureResponse(figures.Applied),
			Refunded: newFigureResponse(figures.Refunded), Held: newFigureResponse(figures.Held),
		},
		Today: h.notes.Today(),
	})
}
