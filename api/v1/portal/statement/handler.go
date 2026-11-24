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

// Package statement is a signed-in customer's statement in the portal: their
// account as a PDF, as staff would send it them, from the beginning of last
// month to today. The portal offers no other period, as the drawing offers
// none. A statement staff did send them opens too, as it was sent.
package statement

import (
	"github.com/billcycle/billcycle/services/invoices"
)

// Handler serves the statement.
type Handler struct {
	invoices *invoices.Service
}

// NewHandler returns the handler.
func NewHandler(s *invoices.Service) *Handler {
	return &Handler{invoices: s}
}
