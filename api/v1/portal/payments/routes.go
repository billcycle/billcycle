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

import "github.com/gin-gonic/gin"

// RegisterRoutes adds a customer's payments, which need them signed in, and
// paying online and using their account credit, which need them acting for
// themselves: staff viewing the portal as the customer pay nothing.
func RegisterRoutes(customer, acting *gin.RouterGroup, h *Handler) {
	customer.GET("/payments", h.getPayments)
	customer.GET("/payments/:number", h.getPayment)
	customer.GET("/payments/:number/receipt", h.getPaymentReceipt)
	acting.POST("/payments", h.postPayments)
	acting.POST("/payments/credit", h.postCredit)
	acting.POST("/payments/:reference/returns", h.postPaymentReturns)
}
