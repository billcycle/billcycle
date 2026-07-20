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

// RegisterRoutes adds the Emails page, which is each person's own: see may
// read it, and change, which staff viewing the portal are not, may change
// which emails they get.
func RegisterRoutes(see, change *gin.RouterGroup, h *Handler) {
	see.GET("/emails", h.getEmails)
	see.GET("/emails/:id", h.getEmail)
	change.PUT("/emails/invoices", h.putEmailsInvoices)
	change.PUT("/emails/quotes", h.putEmailsQuotes)
	change.PUT("/emails/receipts", h.putEmailsReceipts)
	change.PUT("/emails/reminders", h.putEmailsReminders)
}
