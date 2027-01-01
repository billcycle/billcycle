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

package methods

import "github.com/gin-gonic/gin"

// RegisterRoutes adds a customer's saved cards, bank accounts and PayPal
// account, which are its account owners': see may read them, save may save
// one while Settings › Customer portal lets customers save them, and change
// may remove one, which a method saved can always be. Staff viewing the
// portal as the customer do neither.
func RegisterRoutes(see, save, change *gin.RouterGroup, h *Handler) {
	see.GET("/payment-methods", h.getPaymentMethods)
	save.POST("/payment-methods", h.postPaymentMethods)
	save.POST("/payment-methods/setups/:setup", h.postPaymentMethodSetup)
	change.DELETE("/payment-methods/:id", h.deletePaymentMethod)
}
