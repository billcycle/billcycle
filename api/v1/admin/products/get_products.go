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

package products

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	prodsvc "github.com/billcycle/billcycle/services/products"
)

// getProducts lists the products by name. q is found in the name or the
// SKU; kind is one kind; archived=true lists the archived with the rest.
// With the page come the counts, and the form's currency and way of
// charging tax.
func (h *Handler) getProducts(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	list, total, err := h.products.List(ctx, prodsvc.ListOptions{
		Query: c.Query("q"), Kind: c.Query("kind"), Archived: c.Query("archived") == "true", Limit: limit,
		Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.products.Counts(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]productResponse, 0, len(list))
	for i := range list {
		items = append(items, newProductResponse(&list[i]))
	}
	defaults := h.products.Defaults()
	response.OK(c, productsResponse{
		Page:     response.Page[productResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts:   countsResponse{All: counts.All, Archived: counts.Archived},
		Currency: defaults.Currency, TaxBy: defaults.TaxBy,
	})
}
