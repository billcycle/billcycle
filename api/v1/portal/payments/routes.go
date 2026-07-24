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

// RegisterRoutes adds a customer's payments and their receipts to see, and
// paying online and using account credit to pay, while Settings › Customer
// portal lets customers pay; finish asks after a payment begun, which goes
// on to its end even once paying is turned off, as the customer has said yes
// to it at their bank or at PayPal. Staff viewing the portal as the customer
// pay nothing.
func RegisterRoutes(see, pay, finish *gin.RouterGroup, h *Handler) {
	see.GET("/payments", h.getPayments)
	see.GET("/payments/:number", h.getPayment)
	see.GET("/payments/:number/receipt", h.getPaymentReceipt)
	pay.POST("/payments", h.postPayments)
	pay.POST("/payments/credit", h.postCredit)
	finish.POST("/payments/:reference/returns", h.postPaymentReturns)
}
