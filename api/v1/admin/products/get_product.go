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
)

// getProduct is one product, by slug, archived or not, with how many
// subscriptions bill it at its price.
func (h *Handler) getProduct(c *gin.Context) {
	found, err := h.products.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	billing, err := h.subscriptions.ThatBill(c.Request.Context(), *found)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, openedResponse{productResponse: newProductResponse(found), Subscriptions: billing})
}
