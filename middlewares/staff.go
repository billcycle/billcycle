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

package middlewares

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/staff"
)

const (
	// staffCookie holds an admin session's token. It is a cookie of its own,
	// apart from the portal's: a member of staff who is also somebody's
	// customer is two people here.
	staffCookie = "billcycle_admin"
	staffKey    = "billcycle.staff"
)

// SetStaffSession writes the admin session cookie, to last as long as the
// session may (lasts). The server ends a session sooner once it goes unused,
// or once Settings › Staff sign-in shortens how long sessions last; the
// cookie is then a token it no longer takes.
func (k Cookies) SetStaffSession(c *gin.Context, token string, lasts time.Duration) {
	k.Set(c, staffCookie, token, lasts)
}

// ClearStaffSession removes it.
func (k Cookies) ClearStaffSession(c *gin.Context) { k.Clear(c, staffCookie) }

// StaffSession reads its token, or "" for none.
func (k Cookies) StaffSession(c *gin.Context) string { return k.Get(c, staffCookie) }

// RequireStaff answers 401 unless the request carries a live admin session,
// and puts who it is on the context for Staff to read.
func RequireStaff(s *staff.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(k.Name(staffCookie))
		p, err := s.Authenticate(c.Request.Context(), token)
		if err != nil {
			response.Fail(c, err)
			return
		}
		signedIn(c, p)
		c.Next()
	}
}

// signedIn puts p on the context for Staff to read, and on the request's
// context how p signed in, which every entry p records says (audit).
func signedIn(c *gin.Context, p *staff.Principal) {
	c.Set(staffKey, p)
	c.Request = c.Request.WithContext(audit.WithSession(c.Request.Context(), p.Staff.ID, p.Session.Via))
}

// OptionalStaff reads an admin session when there is one, and lets the
// request through either way: for signing in, and signing out.
func OptionalStaff(s *staff.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, _ := c.Cookie(k.Name(staffCookie)); token != "" {
			if p, err := s.Authenticate(c.Request.Context(), token); err == nil {
				signedIn(c, p)
			}
		}
		c.Next()
	}
}

// RequireChosenPassword refuses a session opened with a temporary password,
// which may do nothing until its own password is chosen. It runs after
// RequireStaff, on every group but the few such a session needs: who it is,
// choosing the password, and signing out.
func RequireChosenPassword() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := Staff(c)
		if !ok {
			response.Fail(c, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if p.Staff.MustChoosePassword() {
			response.Fail(c, apierr.PasswordChangeRequired("Choose your own password first."))
			return
		}
		c.Next()
	}
}

// RequireTypedCode refuses a session opened with the password alone while
// two-step sign-in is on, by somebody who has set it up, until the code from
// their authenticator app, or a backup code, is typed. It runs after
// RequireStaff, on every group but the few such a session needs: who it is,
// typing the code, and signing out.
func RequireTypedCode() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := Staff(c)
		if !ok {
			response.Fail(c, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if p.Needs() == staff.NeedsCode {
			response.Fail(c, apierr.TwoStepRequired("Type the code from your authenticator app first.").
				WithDetails(map[string]any{"needs": staff.NeedsCode}))
			return
		}
		c.Next()
	}
}

// RequireTwoStep refuses a session opened with the password alone while
// two-step sign-in is on, by somebody who has yet to set it up, until they
// have. It runs after RequireTypedCode and RequireChosenPassword, so that a
// first password is chosen before two-step is set up, on every group but
// those of setting it up.
func RequireTwoStep() gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := Staff(c)
		if !ok {
			response.Fail(c, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if needs := p.Needs(); needs != "" {
			response.Fail(c, apierr.TwoStepRequired("Set up two-step sign-in first.").
				WithDetails(map[string]any{"needs": needs}))
			return
		}
		c.Next()
	}
}

// RequirePermission refuses somebody whose role does not allow perm. It runs
// after RequireStaff, on the route group that needs it: access is decided by
// the group a route is in (api/v1/routes.go), never inside a handler.
func RequirePermission(perm staff.Permission) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := Staff(c)
		if !ok {
			response.Fail(c, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if !p.Can(perm) {
			response.Fail(c, apierr.Forbidden("Your role does not allow this. An Admin can change it in Settings › Team.").
				WithDetails(map[string]any{"permission": string(perm)}))
			return
		}
		c.Next()
	}
}

// RequireRecent refuses unless the password was typed in this session
// lately, for the changes that ask for it again. The answer, 403
// recent_sign_in_required, is the interface's cue to ask for the password and
// send the change again. It runs after RequireStaff.
func RequireRecent(s *staff.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := Staff(c)
		if !ok {
			response.Fail(c, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if err := s.RequireRecent(p); err != nil {
			response.Fail(c, err)
			return
		}
		c.Next()
	}
}

// RequireSetupIncomplete lets a request through only while BillCycle has no
// account at all, for the setup page's routes, which make the first Admin
// with no credential. Once any account exists they answer as routes that are
// not there. It asks at every request (staff.Service.SetupRequired), and
// refuses whenever it cannot tell.
func RequireSetupIncomplete(s *staff.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		required, err := s.SetupRequired(c.Request.Context())
		if err != nil {
			response.Fail(c, err)
			return
		}
		if !required {
			response.Fail(c, staff.SetupDone())
			return
		}
		c.Next()
	}
}

// Staff returns who is signed in to admin.
func Staff(c *gin.Context) (*staff.Principal, bool) {
	v, ok := c.Get(staffKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*staff.Principal)
	return p, ok
}
