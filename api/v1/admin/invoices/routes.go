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

// RegisterRoutes adds the invoices. see may read the list and what is
// overdue, the editor's choices, each draft and each sent invoice, a sent
// invoice's PDF and several in a zip, and the email each would be sent with;
// write may work a draft's totals out, save drafts and delete them; send may
// send a draft, now or later, call a later send off, send an invoice again,
// send it a reminder, or several chosen, or every one overdue, and make staff
// a fresh link to it; void may void one; refund may remove a late fee from
// one, as it may refund what was paid towards it; and bill may put a
// project's time not invoiced yet on a draft, as it may invoice it from the
// project's page.
//
// A draft is under drafts/ by its ID, and a sent invoice by its number. A
// number always has a digit in it, so it is never one of the words beside
// it here.
func RegisterRoutes(see, write, send, void, refund, bill *gin.RouterGroup, h *Handler) {
	see.GET("/invoices", h.getInvoices)
	see.GET("/invoices/choices", h.getChoices)
	see.GET("/invoices/overdue", h.getOverdue)
	see.GET("/invoices/drafts/:id", h.getDraft)
	see.GET("/invoices/drafts/:id/email", h.getDraftEmail)
	see.GET("/invoices/:number", h.getInvoice)
	see.GET("/invoices/:number/email", h.getInvoiceEmail)
	see.GET("/invoices/:number/pdf", h.getInvoicePDF)
	see.GET("/invoices/pdfs", h.getInvoicesPDFs)
	write.POST("/invoices", h.postInvoice)
	write.POST("/invoices/work-out", h.postWorkOut)
	write.PUT("/invoices/drafts/:id", h.putDraft)
	write.DELETE("/invoices/drafts/:id", h.deleteDraft)
	send.POST("/invoices/drafts/:id/send", h.postDraftSend)
	send.POST("/invoices/drafts/:id/schedule", h.postDraftSchedule)
	send.DELETE("/invoices/drafts/:id/schedule", h.deleteDraftSchedule)
	send.POST("/invoices/:number/send", h.postInvoiceSend)
	send.POST("/invoices/:number/reminders", h.postReminder)
	send.POST("/invoices/reminders", h.postReminders)
	send.POST("/invoices/overdue/reminders", h.postOverdueReminders)
	send.POST("/invoices/:number/link", h.postLink)
	void.PUT("/invoices/:number/void", h.putVoid)
	refund.DELETE("/invoices/:number/late-fees/:fee", h.deleteLateFee)
	bill.POST("/invoices/drafts/:id/time", h.postDraftTime)
}
