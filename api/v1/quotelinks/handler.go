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
// signing in: the quote, as it was last sent, with its PDF, and a fresh link
// in place of one that has run out. A link opens one quote and nothing else
// of the account, so it is safe to forward to whoever decides.
//
// A token that opens nothing is a 404, and a link that has run out a 410,
// which says which quote it opened, when it stopped and where a fresh one
// would go, masked.
package quotelinks

import (
	"github.com/billcycle/billcycle/api/v1/sheet"
	qsvc "github.com/billcycle/billcycle/services/quotes"
)

// Handler serves the quotes' links.
type Handler struct {
	quotes *qsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *qsvc.Service) *Handler {
	return &Handler{quotes: s}
}

// linkResponse is the quote a link opens, as its customer reads it, on today,
// the business's day as 2026-12-31, which the page says how long it is valid
// from.
type linkResponse struct {
	sheet.Quote
	Today string `json:"today"`
}

// renewedResponse says where the fresh link went: the address the old one
// was sent to, masked (d•••a@example.com), as the page says it.
type renewedResponse struct {
	SentTo string `json:"sent_to"`
}
