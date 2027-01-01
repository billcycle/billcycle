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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteMethod takes the saved card or bank account with :id off the
// customer whose slug is :customer, and off their customer at the payment
// provider, so that it is never charged again. One removed already is not
// found, as one never saved.
func (h *Handler) deleteMethod(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.payments.RemoveKept(c.Request.Context(), p.Actor(), c.Param("customer"), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
