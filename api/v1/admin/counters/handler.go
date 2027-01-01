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

// Package counters is the counts documents are numbered by, as Settings ›
// Invoices & quotes shows them: where each stands, how many numbers it has
// given this year, and the raise that moves the next number up. A count is
// never lowered, so that no number is given twice.
//
// A count is addressed by the kind of document it numbers
// (/admin/counters/invoice).
package counters

import (
	"time"

	countsvc "github.com/billcycle/billcycle/services/counters"
)

// Handler serves the counts.
type Handler struct {
	counters *countsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *countsvc.Service) *Handler {
	return &Handler{counters: s}
}

// raiseRequest is the raise: the place in the count the next document takes.
// The field name is the one a refusal names in its details.
type raiseRequest struct {
	Next int64 `json:"next"`
}

// countResponse is a count as it stands.
type countResponse struct {
	// Kind is the kind of document it numbers: invoice.
	Kind string `json:"kind"`
	// Year is the year the count is in, in the business's time, which the
	// next number is written with.
	Year int `json:"year"`
	// Next is the place in the count the next document takes; the page
	// writes it in the form the settings give.
	Next int64 `json:"next"`
	// Issued is how many numbers the count has given this year, and Skipped
	// how many a raise passed over.
	Issued  int64 `json:"issued"`
	Skipped int64 `json:"skipped"`
	// RaisedAt and RaisedBy are when the count was last raised this year,
	// and by whom: null and "" when it was not.
	RaisedAt *time.Time `json:"raised_at"`
	RaisedBy string     `json:"raised_by"`
}

func newCountResponse(c countsvc.Count) countResponse {
	return countResponse{
		Kind: c.Kind, Year: c.Year, Next: c.Next, Issued: c.Issued, Skipped: c.Skipped, RaisedAt: c.RaisedAt,
		RaisedBy: c.RaisedBy,
	}
}
