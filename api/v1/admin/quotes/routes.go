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

// RegisterRoutes adds the quotes. see may read the list, the count of quotes
// waiting on customers, the editor's choices, and each quote and its PDF;
// write may work a quote out as it is typed, save a new one, change a draft
// and throw one away, and draft the invoice for the rest of an approved one,
// as staff who write invoices draft any; send may send one, which is how a quote sent is
// changed or given a new last day, as the email it is sent with offers, and
// remind its customer of it. approve may record a yes its customer gave them,
// which sends invoices, as approving it does, with the file uploaded as its
// proof, and move the start of what an approved quote started, which changes
// when its subscription bills.
//
// A number always has a digit in it, so it is never one of the words beside
// it here.
func RegisterRoutes(see, write, send, approve *gin.RouterGroup, h *Handler) {
	see.GET("/quotes", h.getQuotes)
	see.GET("/quotes/choices", h.getChoices)
	see.GET("/quotes/waiting", h.getWaiting)
	see.GET("/quotes/:number", h.getQuote)
	see.GET("/quotes/:number/pdf", h.getQuotePDF)
	write.POST("/quotes", h.postQuote)
	write.POST("/quotes/work-out", h.postWorkOut)
	write.PUT("/quotes/:number", h.putQuote)
	write.DELETE("/quotes/:number", h.deleteQuote)
	write.POST("/quotes/:number/rest", h.postRest)
	send.GET("/quotes/:number/outgoing", h.getOutgoing)
	send.POST("/quotes/:number/send", h.postSend)
	send.POST("/quotes/:number/reminders", h.postReminder)
	approve.POST("/quotes/:number/approve", h.postApprove)
	approve.POST("/quotes/:number/proofs", h.postProof)
	approve.POST("/quotes/:number/start", h.postStart)
}
