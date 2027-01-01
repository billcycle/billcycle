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

package links

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the links to the site, where nobody signs in: the link
// itself is what opens its invoice, its PDF, paying it and the receipts of
// what paid it, or its receipt. Paying is on pay, which Settings › Customer
// portal may turn off for links; a payment begun is finished on site, as the
// customer has said yes to it at their bank or at PayPal.
func RegisterRoutes(site, pay *gin.RouterGroup, h *Handler) {
	site.GET("/links/:token", h.getLink)
	site.GET("/links/:token/pdf", h.getLinkPDF)
	site.POST("/links/:token/renewals", h.postRenewal)
	pay.POST("/links/:token/payments", h.postLinkPayments)
	site.POST("/links/:token/payments/:reference/returns", h.postLinkPaymentReturns)
	site.GET("/links/:token/receipts/:number", h.getLinkReceipt)
	site.GET("/receipt-links/:token", h.getReceiptLink)
	site.GET("/receipt-links/:token/pdf", h.getReceiptLinkPDF)
}
