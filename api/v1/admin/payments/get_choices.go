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

// getChoices is what recording a payment offers: the customers on the lists,
// the ways Settings › Payments offers a payment recorded by hand to come, and
// today.
func (h *Handler) getChoices(c *gin.Context) {
	payers, err := h.payments.Payers(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := choicesResponse{
		Customers: make([]customerResponse, 0, len(payers)), Methods: h.payments.HandMethods(),
		Today: h.payments.Today(),
	}
	for _, p := range payers {
		out.Customers = append(out.Customers, customerResponse{Slug: p.Slug, Name: p.Name})
	}
	response.OK(c, out)
}
