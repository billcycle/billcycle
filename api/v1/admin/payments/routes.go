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

package payments

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the payments. see may read the list, the refunds, each
// payment and its receipt, and a customer's saved cards and bank accounts
// and account credit; record may read what recording a payment offers, a
// customer's open invoices, and record one, apply a customer's account
// credit to an invoice of theirs, and keep what of a payment is marked to
// give back as account credit after all; refund may give money back from
// one; and charge may charge a customer's saved card or bank account for an
// invoice, with their agreement, and remove one. see may read a customer's
// autopay too, and charge turn it off, as it may remove what it charges;
// turnOn may turn it on, with a support code emailed to the customer that
// they read back, or send the customer a link to turn it on themselves.
//
// see may read autopay's failed tries, each one's page, by its invoice and
// its number there, and where autopay is with an invoice; charge may make an
// invoice's next try now, as it may charge what autopay does; and turnOn may
// ask the customer for a new card, as it may send them the link to turn
// autopay on, and ask them for a payment method from their page, for no
// invoice in particular.
//
// A payment is under its number, which always has a digit in it, so it is
// never one of the words beside it here.
func RegisterRoutes(see, record, refund, charge, turnOn *gin.RouterGroup, h *Handler) {
	see.GET("/payments", h.getPayments)
	see.GET("/payments/refunds", h.getRefunds)
	see.GET("/payments/methods/:customer", h.getMethods)
	see.GET("/payments/credit/:customer", h.getCredit)
	see.GET("/payments/autopay/:customer", h.getAutopay)
	see.GET("/payments/tries", h.getTries)
	see.GET("/payments/tries/:invoice", h.getInvoiceTries)
	see.GET("/payments/tries/:invoice/:attempt", h.getInvoiceTry)
	see.GET("/payments/:number", h.getPayment)
	see.GET("/payments/:number/receipt", h.getPaymentReceipt)
	record.GET("/payments/choices", h.getChoices)
	record.GET("/payments/open/:customer", h.getOpen)
	record.POST("/payments", h.postPayment)
	record.POST("/payments/credit", h.postCredit)
	record.POST("/payments/:number/credit", h.postPaymentCredit)
	refund.POST("/payments/:number/refunds", h.postPaymentRefund)
	charge.POST("/payments/charges", h.postCharge)
	charge.DELETE("/payments/methods/:customer/:id", h.deleteMethod)
	charge.DELETE("/payments/autopay/:customer", h.deleteAutopay)
	charge.POST("/payments/tries/:invoice", h.postInvoiceTry)
	turnOn.POST("/payments/autopay/:customer/code", h.postAutopayCode)
	turnOn.POST("/payments/autopay/:customer/links", h.postAutopayLink)
	turnOn.PUT("/payments/autopay/:customer", h.putAutopay)
	turnOn.POST("/payments/tries/:invoice/card-requests", h.postCardRequest)
	turnOn.POST("/payments/methods/:customer/requests", h.postMethodRequest)
}
