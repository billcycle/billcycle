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

// Package creditnotes is a signed-in customer's own credit notes in the
// portal: each one's PDF, which Payments offers beside the credit it holds.
//
// A credit note is the customer's only if it was issued to them; any other
// number is not found, whoever's it is, so that a customer learns nothing of
// any credit note but their own.
package creditnotes

import cnsvc "github.com/billcycle/billcycle/services/creditnotes"

// Handler serves a customer's credit notes.
type Handler struct {
	notes *cnsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *cnsvc.Service) *Handler {
	return &Handler{notes: s}
}
