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

// postAutopayCode emails a customer's account owner a support code to read
// back, for staff to turn their autopay on with, and answers with their
// autopay as staff see it, the code sent in it: to whom, when, and until
// when it works. It is refused while Settings does not let staff, while
// autopay is on, while the customer has no address or nothing to charge,
// and after a few codes in an hour.
func (h *Handler) postAutopayCode(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	a, err := h.payments.SendCode(c.Request.Context(), p.Actor(), c.Param("customer"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.autopay(c, a)
}
