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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getCustomer is one customer, by slug, with what they pay in tax today, what
// fixes their currency, whether their contact's email is held, whether
// Settings adds late fees and processing fees now, what they hold in the
// business's own fields, and the copy of their certificate kept.
func (h *Handler) getCustomer(c *gin.Context) {
	found, err := h.customers.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.customerOf(c.Request.Context(), found)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if out.Tax, err = h.taxOf(c.Request.Context(), found); err != nil {
		response.Fail(c, err)
		return
	}
	if out.Fixed, err = h.customers.Fixed(c.Request.Context(), found.ID); err != nil {
		response.Fail(c, err)
		return
	}
	held, err := h.customers.ContactHeld(c.Request.Context(), found.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out.ContactHeld = &held
	adds, processing := h.customers.AddsFees(), h.customers.AddsProcessingFees()
	out.AddsFees, out.ProcessingFees = &adds, &processing
	if out.Fields, err = h.customers.Fields(c.Request.Context(), found.ID); err != nil {
		response.Fail(c, err)
		return
	}
	copied, err := h.customers.Copy(c.Request.Context(), found)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if copied != nil {
		out.ExemptionCopy = newCopyResponse(copied)
	}
	response.OK(c, out)
}
