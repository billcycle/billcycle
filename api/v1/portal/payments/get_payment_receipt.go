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

// getPaymentReceipt is the receipt of the signed-in customer's payment
// numbered :number, as its PDF: shown in the browser, or saved under its
// file's name with ?download=1.
func (h *Handler) getPaymentReceipt(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	f, err := h.payments.PortalReceipt(c.Request.Context(), p.Customer, c.Param("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.File(c, "application/pdf", f.Name, f.Data, c.Query("download") == "1")
}
