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

// deleteAutopay turns off the autopay of the customer whose slug is
// :customer, as the member of staff signed in turned it off: it ends their
// agreement, and none of their invoices is charged by itself until they turn
// it on again. Nobody is emailed. It answers with their autopay as it left
// it; autopay off already is answered as it is.
func (h *Handler) deleteAutopay(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	a, err := h.payments.TurnOffAutopayFor(c.Request.Context(), p.Actor(), c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.autopay(c, a)
}
