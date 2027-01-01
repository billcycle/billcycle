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

// Package setup serves the setup page: whether BillCycle needs setting up,
// and its first Admin.
//
// Making the first Admin takes no credential, as on a new install there is
// nobody yet to sign in as. That makes these the most dangerous routes in the
// server, and the reason the two that act are on a group of their own, which
// answers as if they were not there once any account exists
// (middlewares.RequireSetupIncomplete), and the reason the service refuses
// them thirty minutes after the server started (staff.SetupWindow).
package setup

import (
	"time"

	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/status"
)

// Handler serves the setup page.
type Handler struct {
	staff  *staff.Service
	status *status.Service
}

// NewHandler returns the handler.
func NewHandler(s *staff.Service, st *status.Service) *Handler {
	return &Handler{staff: s, status: st}
}

// setupResponse is how setup stands.
type setupResponse struct {
	// Required is set while BillCycle has no account at all.
	Required bool `json:"required"`
	// Closed is set when it has none and the setup page's window has closed,
	// which then takes a start again, or billcycle setup on the server.
	Closed bool `json:"closed"`
	// OpenUntil is when the window closes; null once setup is not required.
	OpenUntil *time.Time `json:"open_until"`
	// Database is the database the server's environment gave it, for the
	// page to say it is connected; null but while the window is open.
	Database *databaseResponse `json:"database"`
}

// databaseResponse is the database BillCycle is set up in.
type databaseResponse struct {
	// Engine is postgres, mysql, mariadb or sqlite.
	Engine string `json:"engine"`
	// Name is the database's name, or SQLite's file.
	Name string `json:"name"`
	// Host is the server it is on; "" for SQLite.
	Host string `json:"host"`
}

// firstAdminRequest is the first Admin, as the setup page asks for them. No
// role is taken: the first account is an Admin.
type firstAdminRequest struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// firstAdminResponse is the account made, by the username it signs in with.
type firstAdminResponse struct {
	Username string `json:"username"`
}

type passwordCheckRequest struct {
	Password string `json:"password"`
}

// passwordCheckResponse says whether a password being chosen is a common
// one, the one rule the page cannot check itself.
type passwordCheckResponse struct {
	IsCommon bool `json:"is_common"`
}
