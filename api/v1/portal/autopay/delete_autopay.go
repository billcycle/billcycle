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

package autopay

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteAutopay turns the signed-in customer's autopay off, and answers it as
// it is then.
func (h *Handler) deleteAutopay(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	a, err := h.payments.TurnOffAutopay(c.Request.Context(), p.Actor(), p.Customer)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newAutopayResponse(a))
}
