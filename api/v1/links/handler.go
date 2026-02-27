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

// Package links is the site's side of an invoice's link: the invoice it
// opens, without signing in, and its PDF; and a fresh link emailed in place
// of one that has run out.
//
// The link is the credential. It opens its one invoice and nothing else of
// the customer's account, and what it shows is what the invoice said when it
// was sent. A link that opens nothing is a 404, whether it never did or its
// invoice is no longer there; one that has run out is a 410 saying which
// invoice it opened, when it stopped, and where a fresh one would go, masked.
package links

import (
	invsvc "github.com/billcycle/billcycle/services/invoices"
)

// Handler serves the links.
type Handler struct {
	invoices *invsvc.Service
}

// NewHandler returns the handler.
func NewHandler(inv *invsvc.Service) *Handler {
	return &Handler{invoices: inv}
}

// renewedResponse says where the fresh link went: the address the old one
// was sent to, masked (d•••a@example.com), as the page says it.
type renewedResponse struct {
	SentTo string `json:"sent_to"`
}
