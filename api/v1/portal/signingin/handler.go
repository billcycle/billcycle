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

// Package signingin is how a signed-in customer's contact gets into the
// portal, on Signing in: the emailed link, which always works; a password
// beside it, which they add, change and take away; and the devices they are
// signed in on, each of which they can sign out of, or every one but this.
package signingin

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves Signing in.
type Handler struct {
	portal *portal.Service
}

// NewHandler returns the handler.
func NewHandler(s *portal.Service) *Handler {
	return &Handler{portal: s}
}

// passwordRequest is a password chosen, or one being typed, to be checked.
type passwordRequest struct {
	Password string `json:"password"`
}

// checkResponse is what only the server can say of a password being typed:
// whether it is a common one.
type checkResponse struct {
	IsCommon bool `json:"is_common"`
}

// signingInResponse is how the contact signs in, as the page shows it: the
// address links go to, whether they have a password and since when, and the
// devices they are signed in on.
type signingInResponse struct {
	Email      string            `json:"email"`
	Password   bool              `json:"password"`
	PasswordAt *time.Time        `json:"password_at"`
	Sessions   []sessionResponse `json:"sessions"`
}

// sessionResponse is a device the contact is signed in on: what it is, as
// its browser says; where it signed in from, which is its address, as there
// is no knowing the town; when it signed in and was last used; and whether it
// is the one asking.
type sessionResponse struct {
	ID         uint64    `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	IPAddress  string    `json:"ip_address"`
	Browser    string    `json:"browser"`
	System     string    `json:"system"`
	Device     string    `json:"device"`
	Current    bool      `json:"current"`
}

// answer writes how p's contact signs in, as it stands now, which is what
// every change here answers with.
func (h *Handler) answer(c *gin.Context, p *portal.Principal) {
	in, err := h.portal.SigningIn(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := signingInResponse{
		Email: in.Email, Password: in.Password, PasswordAt: in.PasswordAt,
		Sessions: make([]sessionResponse, 0, len(in.Sessions)),
	}
	for _, s := range in.Sessions {
		a := utils.ReadAgent(s.UserAgent)
		out.Sessions = append(out.Sessions, sessionResponse{
			ID: s.ID, CreatedAt: s.CreatedAt, LastSeenAt: s.LastSeenAt, IPAddress: s.IPAddress,
			Browser: a.Browser, System: a.System, Device: a.Device, Current: s.ID == p.Session.ID,
		})
	}
	response.OK(c, out)
}
