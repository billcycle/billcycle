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

// Package exports is Settings › Import & export's Export: everything
// BillCycle holds, or a period of it for the accountant, each made in the
// background on the server that was asked, kept a day and downloaded. The
// page follows an export by asking for it again while it is made.
//
// An export is addressed by its ID (/admin/exports/7).
package exports

import (
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	exportsvc "github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the exports.
type Handler struct {
	exports *exportsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *exportsvc.Service) *Handler {
	return &Handler{exports: s}
}

// accountantRequest is For your accountant's period: its first day and its
// last, both included, written as 2026-12-31.
type accountantRequest struct {
	From  string `json:"from"`
	Until string `json:"until"`
}

// exportResponse is an export as the page lists it and follows it.
type exportResponse struct {
	ID uint64 `json:"id"`
	// Kind is what it is of, everything or accountant, and FromOn and
	// UntilOn the period of one for the accountant: "" for everything.
	Kind    string `json:"kind"`
	FromOn  string `json:"from_on"`
	UntilOn string `json:"until_on"`
	// Status is where it stands: making, made, failed or expired.
	Status string `json:"status"`
	// Progress is how far its making has come.
	Progress progressResponse `json:"progress"`
	// FileName and ByteCount are the name its file downloads as and its
	// size, once it is made.
	FileName  string `json:"file_name"`
	ByteCount int64  `json:"byte_count"`
	// StartedBy and CreatedAt are who asked for it, and when; MadeAt when
	// it was made and ExpiresAt when its file goes, null before; Downloads
	// how often it was downloaded; and Problem why it could not be made.
	StartedBy string     `json:"started_by"`
	CreatedAt time.Time  `json:"created_at"`
	MadeAt    *time.Time `json:"made_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	Downloads int        `json:"downloads"`
	Problem   string     `json:"problem"`
}

// exportsResponse is the exports as the page lists them, with the day it
// is where the business is, which For your accountant's period runs up to
// unless it is changed.
type exportsResponse struct {
	response.List[exportResponse]
	Today string `json:"today"`
}

// progressResponse is Done of Total things done: each record and each
// document one, a document's PDF counting as many, as it takes longer.
type progressResponse struct {
	Done  int64 `json:"done"`
	Total int64 `json:"total"`
}

// newExportResponse is e as the page has it.
func newExportResponse(l utils.Locale, e *models.Export) exportResponse {
	return exportResponse{
		ID: e.ID, Kind: e.Kind, FromOn: e.FromOn, UntilOn: e.UntilOn, Status: e.Status,
		Progress: progressResponse{Done: e.Done, Total: e.Total}, FileName: e.FileName, ByteCount: e.ByteCount,
		StartedBy: e.StartedBy, CreatedAt: e.CreatedAt, MadeAt: e.MadeAt, ExpiresAt: e.ExpiresAt,
		Downloads: e.Downloads, Problem: apierr.Retold(l, e.Problem),
	}
}
