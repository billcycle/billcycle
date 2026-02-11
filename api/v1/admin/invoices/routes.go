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

package invoices

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the invoices. see may read the list, the editor's
// choices and each draft; write may work a draft's totals out, save drafts
// and delete them.
func RegisterRoutes(see, write *gin.RouterGroup, h *Handler) {
	see.GET("/invoices", h.getInvoices)
	see.GET("/invoices/choices", h.getChoices)
	see.GET("/invoices/drafts/:id", h.getDraft)
	write.POST("/invoices", h.postInvoice)
	write.POST("/invoices/work-out", h.postWorkOut)
	write.PUT("/invoices/drafts/:id", h.putDraft)
	write.DELETE("/invoices/drafts/:id", h.deleteDraft)
}
