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

// Package business is what the foot of every page says of the business and of
// BillCycle: the business's name and how to reach it, the version running, and
// the address customers sign in at, which a quote tells them they can answer
// it at.
//
// It is public, because the pages it is for are the ones open to anybody: the
// sign-in pages, setup, and the system's own pages. Nothing in it is more than
// every invoice and email the business sends already prints, and the version
// is what /health reports to anybody who asks.
package business

import (
	"github.com/billcycle/billcycle/services/settings"
)

// Handler serves the business's public facts.
type Handler struct {
	settings *settings.Service
	version  string
	site     string
}

// NewHandler returns the handler. version is the build's, as main stamped it,
// and site the public address as people type it (config.AppConfig.PublicSite).
func NewHandler(s *settings.Service, version, site string) *Handler {
	return &Handler{settings: s, version: version, site: site}
}

// businessResponse is the foot of a page. Before setup has named the business
// each of its own facts is empty, and the page shows only what there is.
type businessResponse struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Version string `json:"version"`
	Site    string `json:"site"`
}
