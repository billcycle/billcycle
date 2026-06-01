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

package quotes

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the customer's quotes to customer, a portal session,
// which staff viewing as the customer have too: reading a quote as them views
// nothing. Answering one is on acting, which refuses staff viewing: a quote is
// the customer's to answer. A number always has a digit in it, so it is never
// the word beside it here.
func RegisterRoutes(customer, acting *gin.RouterGroup, h *Handler) {
	customer.GET("/quotes", h.getQuotes)
	customer.GET("/quotes/waiting", h.getWaiting)
	customer.GET("/quotes/:number", h.getQuote)
	customer.GET("/quotes/:number/pdf", h.getQuotePDF)
	acting.POST("/quotes/:number/approve", h.postApprove)
	acting.POST("/quotes/:number/decline", h.postDecline)
}
