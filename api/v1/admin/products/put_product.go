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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	prodsvc "github.com/billcycle/billcycle/services/products"
)

// putProduct saves the form over a product. Its slug and its currency stay
// as they were, whatever its SKU and the business's currency become. Asked
// to, it changes the subscriptions that bill it at the price it had to a new
// one with it, in the same transaction.
func (h *Handler) putProduct(c *gin.Context) {
	var req productRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	var also []prodsvc.Also
	if req.Subscriptions {
		also = append(also, h.subscriptions.Repricer(p.Actor()))
	}
	saved, err := h.products.Change(c.Request.Context(), p.Actor(), c.Param("slug"), req.input(), also...)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newProductResponse(saved))
}
