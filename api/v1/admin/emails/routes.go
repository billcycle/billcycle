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

package emails

import "github.com/gin-gonic/gin"

// RegisterRoutes adds Emails. see may read every email and its tries, what
// it said, how many failed that nobody has dealt with, and what is coming
// up, a reminder, a scheduled invoice, a subscription's run or a quote's
// reminder opened as it will be sent; resend may deal with one that failed, by sending it again or
// marking it handled.
func RegisterRoutes(see, resend *gin.RouterGroup, h *Handler) {
	see.GET("/emails", h.getEmails)
	see.GET("/emails/failed", h.getFailed)
	see.GET("/emails/coming-up", h.getComingUp)
	see.GET("/emails/coming-up/reminders/:number/:day", h.getComingReminder)
	see.GET("/emails/coming-up/invoices/:id", h.getComingInvoice)
	see.GET("/emails/coming-up/runs/:id/:day", h.getComingRun)
	see.GET("/emails/coming-up/quotes/:number", h.getComingQuote)
	see.GET("/emails/:id", h.getEmail)
	see.GET("/emails/:id/message", h.getEmailMessage)
	resend.PUT("/emails/:id/handled", h.putEmailHandled)
	resend.POST("/emails/:id/resend", h.postEmailResend)
}
