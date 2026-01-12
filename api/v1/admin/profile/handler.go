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

// Package profile is what somebody signed in to admin changes about
// themselves: their name and email, their password, and where they are
// signed in.
package profile

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
)

// Handler serves the profile.
type Handler struct {
	staff *staff.Service
}

// NewHandler returns the handler.
func NewHandler(s *staff.Service) *Handler { return &Handler{staff: s} }

type profileRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type passwordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// profileResponse is somebody's details, as they changed them.
type profileResponse struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

func newProfileResponse(a *models.Staff) profileResponse {
	return profileResponse{ID: a.ID, Username: a.Username, Name: a.Name, Email: a.Email, Role: a.Role}
}

// SessionResponse is one place somebody is signed in.
type SessionResponse struct {
	ID         uint64    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	IPAddress  string    `json:"ip_address"`
	// Device is what it was signed in on, as far as its browser says:
	// phone, tablet or computer.
	Device string `json:"device"`
	// Current is the session this request came with.
	Current bool `json:"current"`
}

func newSessionResponse(s *models.StaffSession, current uint64) SessionResponse {
	return SessionResponse{
		ID: s.ID, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, IPAddress: s.IPAddress,
		Device: device(s.UserAgent), Current: s.ID == current,
	}
}

func newSessionResponses(rows []models.StaffSession, current uint64) []SessionResponse {
	out := make([]SessionResponse, 0, len(rows))
	for i := range rows {
		out = append(out, newSessionResponse(&rows[i], current))
	}
	return out
}

// passwordResponse is a password changed, and the sessions that ended with
// it, for the page to say where.
type passwordResponse struct {
	SignedOut []SessionResponse `json:"signed_out"`
}

// signedOutResponse is how many sessions signing out everywhere else ended.
type signedOutResponse struct {
	SignedOut int `json:"signed_out"`
}

// device is what a browser was on, from what its user agent says: enough
// for somebody to tell their phone from their computer in the list, which is
// all the list is for. A browser that says nothing recognisable is a
// computer.
func device(userAgent string) string {
	ua := strings.ToLower(userAgent)
	switch {
	case strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		(strings.Contains(ua, "android") && !strings.Contains(ua, "mobile")):
		return "tablet"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "mobile"):
		return "phone"
	}
	return "computer"
}

// client is the browser asking, as the service records it.
func client(c *gin.Context) staff.Client {
	return staff.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}
