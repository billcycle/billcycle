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

package account

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the customer's company, which is its account owners':
// see may read it; details may change its details and the addresses its
// invoices go to, while Settings › Customer portal lets customers change
// them; and change may choose the currency it is billed in and the language
// it is written to in. Staff viewing the portal are neither.
func RegisterRoutes(see, details, change *gin.RouterGroup, h *Handler) {
	see.GET("/account", h.getAccount)
	details.PUT("/account/company", h.putAccountCompany)
	details.POST("/account/addresses", h.postAccountAddress)
	details.DELETE("/account/addresses/:email", h.deleteAccountAddress)
	change.PUT("/account/currency", h.putAccountCurrency)
	change.PUT("/account/language", h.putAccountLanguage)
}
