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

package quotelinks

import "github.com/gin-gonic/gin"

// RegisterRoutes adds a quote's links to site, the site's own group, which
// asks for no credential: the link is the credential. Answering the quote is
// on answer, which Settings › Customer portal may turn off for links.
func RegisterRoutes(site, answer *gin.RouterGroup, h *Handler) {
	site.GET("/quote-links/:token", h.getQuoteLink)
	site.GET("/quote-links/:token/pdf", h.getQuoteLinkPDF)
	answer.POST("/quote-links/:token/approve", h.postApprove)
	answer.POST("/quote-links/:token/decline", h.postDecline)
	site.POST("/quote-links/:token/renewals", h.postRenewal)
}
