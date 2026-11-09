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

// Package quotelinks is what Review quote in a quote's email opens, without
// signing in: the quote, as it was last sent, with its PDF; approving it,
// signed with a typed name, or declining it; and a fresh link in place of
// one that has run out. A link opens one quote and nothing else of the
// account, so it is safe to forward to whoever decides, who answers for the
// customer. One emailed to an address that is nobody's of the customer's, by
// somebody who may not bill them, opens the quote to read and no more.
//
// A token that opens nothing is a 404, and a link that has run out a 410,
// which says which quote it opened, when it stopped and where a fresh one
// would go, masked.
package quotelinks

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/middlewares/response"
	qsvc "github.com/billcycle/billcycle/services/quotes"
)

// Handler serves the quotes' links.
type Handler struct {
	quotes *qsvc.Service
	logos  sheet.Logos
}

// NewHandler returns the handler. logos say where the logo a quote was sent
// with is served.
func NewHandler(s *qsvc.Service, logos sheet.Logos) *Handler {
	return &Handler{quotes: s, logos: logos}
}

// linkResponse is the quote a link opens, as its customer reads it, with
// what the page needs to answer it or says once it is answered, on today,
// the business's day as 2026-12-31, which the page says how long it is valid
// from. Answers is whether the quote may be approved or declined by this
// link, rather than only read; Settings › Customer portal has a say of its
// own, over every link.
type linkResponse struct {
	sheet.TheirQuote
	Today   string `json:"today"`
	Answers bool   `json:"answers"`
}

// page answers with the quote o as the page of its link shows it.
func (h *Handler) page(c *gin.Context, o *qsvc.Shown) {
	today := h.quotes.Today()
	quote := sheet.NewTheirQuote(c.Request.Context(), o, today, h.quotes.SentOn(o.Quote), h.logos)
	response.OK(c, linkResponse{TheirQuote: quote, Today: today, Answers: o.Answers})
}

// answerRequest is a customer's answer to the quote, as the page gives it:
// the version of the quote it showed; for an approval, the name typed to
// sign it, whether the box was ticked that says they approve it and accept
// the terms, and the terms it showed, word for word; for a decline, why, if
// they say. A refusal names the field to fix in its details by these names.
type answerRequest struct {
	Version int    `json:"version"`
	Name    string `json:"name"`
	Agreed  bool   `json:"agreed"`
	Terms   string `json:"terms"`
	Reason  string `json:"reason"`
}

func (r answerRequest) answer(c *gin.Context) qsvc.Answer {
	return qsvc.Answer{
		Version: r.Version, Name: r.Name, Agreed: r.Agreed, Terms: r.Terms, Reason: r.Reason,
		Client: qsvc.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()},
	}
}

// renewedResponse says where the fresh link went: the address the old one
// was sent to, masked (d•••a@example.com), as the page says it.
type renewedResponse struct {
	SentTo string `json:"sent_to"`
}
