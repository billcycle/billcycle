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

package creditnotes

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the credit notes. see may read the list, Account
// credit, each credit note and its PDF; issue may work New credit note out,
// issue one and void one; send may email one to its customer again; refund
// may give one's credit back to its customer as money; and issueRefunded may
// issue one refunded at once.
func RegisterRoutes(see, issue, send, refund, issueRefunded *gin.RouterGroup, h *Handler) {
	see.GET("/credit-notes", h.getCreditNotes)
	see.GET("/credit-notes/credit", h.getCredit)
	see.GET("/credit-notes/:number", h.getCreditNote)
	see.GET("/credit-notes/:number/pdf", h.getCreditNotePDF)
	issue.POST("/credit-notes", h.postCreditNote)
	issue.POST("/credit-notes/work-out", h.postWorkOut)
	issue.PUT("/credit-notes/:number/void", h.putVoid)
	send.POST("/credit-notes/:number/send", h.postSend)
	issueRefunded.POST("/credit-notes/refunded", h.postRefundedCreditNote)
	refund.POST("/credit-notes/:number/refund", h.postRefund)
}
