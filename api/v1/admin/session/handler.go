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

// Package session is signing in to admin and out of it: the session, the
// password asked for again, the password chosen in place of a temporary
// one, a forgotten one chosen again with a link sent by email, and two-step
// sign-in: the code typed after the password, or a backup code, setting it
// up, at sign-in or on a new phone, and new backup codes.
package session

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/staff"
)

// Handler serves admin sign-in.
type Handler struct {
	staff   *staff.Service
	cookies middlewares.Cookies
}

// NewHandler returns the handler.
func NewHandler(s *staff.Service, cookies middlewares.Cookies) *Handler {
	return &Handler{staff: s, cookies: cookies}
}

type signInRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type confirmationRequest struct {
	Password string `json:"password"`
}

// codeRequest is a code typed after the password: six digits from the
// authenticator app, with a space or without, or a backup code.
type codeRequest struct {
	Code string `json:"code"`
}

// finishRequest is the set-up begun, as its answer sealed it, and the code
// the app shows for its key.
type finishRequest struct {
	SetUp string `json:"set_up"`
	Code  string `json:"code"`
}

// setUpResponse is two-step sign-in being set up: the key for the
// authenticator app, in groups of four, and the QR code that holds it, as
// SVG; the ten backup codes that work once it is finished, shown this once;
// and the set-up, sealed, for the page to send back with the code. It is
// never kept: every answer of the API is marked not to be.
type setUpResponse struct {
	Key         string   `json:"key"`
	QRCode      string   `json:"qr_code"`
	BackupCodes []string `json:"backup_codes"`
	SetUp       string   `json:"set_up"`
}

// backupCodesResponse is ten new backup codes, shown this once.
type backupCodesResponse struct {
	BackupCodes []string `json:"backup_codes"`
}

type firstPasswordRequest struct {
	Password string `json:"password"`
}

// firstPasswordCheckResponse says which rules only the server can check a
// password being chosen breaks: whether it is the temporary one, and whether
// it is common.
type firstPasswordCheckResponse struct {
	IsTemporary bool `json:"is_temporary"`
	IsCommon    bool `json:"is_common"`
}

type resetRequest struct {
	Username string `json:"username"`
}

// resetRequestedResponse is the answer to a reset link asked for, which is
// the same whether one was sent or not: how long a link works, for the page
// to say, and, while the directory is on, that it is, for the page to say
// also that a directory password is changed in the directory.
type resetRequestedResponse struct {
	Minutes   int  `json:"minutes"`
	Directory bool `json:"directory,omitempty"`
}

// resetUseRequest is a reset link's token, from after the "#" in its
// address, and the password typed so far, or chosen.
type resetUseRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// resetCheckResponse is whose password a reset link chooses, until when it
// works, the rules the new one is held to, and whether the password typed so
// far is a common one.
type resetCheckResponse struct {
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expires_at"`
	passwordRulesResponse
	IsCommon bool `json:"is_common"`
}

// passwordRulesResponse is what a password chosen now is held to, for the
// pages that tick the rules off as it is typed: the fewest characters it may
// have, and whether a common one is refused.
type passwordRulesResponse struct {
	PasswordLength int  `json:"password_length"`
	RefuseCommon   bool `json:"refuse_common"`
}

// newPasswordRulesResponse maps the rules for a new password.
func newPasswordRulesResponse(r password.Rules) passwordRulesResponse {
	return passwordRulesResponse{PasswordLength: r.MinLength, RefuseCommon: r.RefuseCommon}
}

// resetDoneResponse is the username a password was chosen for, for the
// sign-in page to fill in.
type resetDoneResponse struct {
	Username string `json:"username"`
}

// StaffResponse is who is signed in to admin, and what they may do: the
// interface shows only what their permissions allow, and the server refuses
// the rest whatever it shows.
type StaffResponse struct {
	ID          uint64   `json:"id"`
	Username    string   `json:"username"`
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	// Source is how they sign in, local or directory, and DirectoryGroup
	// the DN of the group that gave a directory account its role, for the
	// profile to say; null for a local account.
	Source         string  `json:"source"`
	DirectoryGroup *string `json:"directory_group"`
	// TimeZone is the zone they chose to see times in, by its IANA name, ""
	// for the business's (businessResponse): the interface writes every time
	// in admin in it.
	TimeZone string `json:"time_zone"`
	// Language is the language they chose to read admin in, "" for none
	// chosen, when the interface goes by their browser's.
	Language string `json:"language"`
	// PasswordChangedAt is when they last chose a password, for the
	// profile; null before they have.
	PasswordChangedAt *time.Time `json:"password_changed_at"`
	// RecentUntil is when the password last typed stops counting as recent,
	// so the interface can ask for it before a change that needs it rather
	// than after; null when it does not count now.
	RecentUntil *time.Time `json:"recent_until"`
	// MustChoosePassword is a session opened with a temporary password,
	// which may do nothing else until a password is chosen.
	MustChoosePassword bool `json:"must_choose_password"`
	// TemporarySetBy is who set that temporary password, for the page that
	// asks for a new one; empty when it was set on the server.
	TemporarySetBy string `json:"temporary_set_by,omitempty"`
	// TwoStep is two-step sign-in as it stands for them.
	TwoStep twoStepResponse `json:"two_step"`
}

// twoStepResponse is two-step sign-in as it stands for whoever is signed
// in: whether it is on for all staff, since when and who turned it on;
// whether they have set it up, and how many backup codes they have left;
// and what this session has yet to do before anything else (needs): type
// the code, "code", or set two-step up, "set_up", or "" for nothing.
type twoStepResponse struct {
	On              bool       `json:"on"`
	Since           *time.Time `json:"since"`
	By              string     `json:"by"`
	SetUp           bool       `json:"set_up"`
	BackupCodesLeft int        `json:"backup_codes_left"`
	Needs           string     `json:"needs"`
}

// rulesResponse is how staff sign in, as the server goes by it now, for the
// pages that say so: the interface repeats none of these numbers itself.
// Lengths of time are in minutes.
type rulesResponse struct {
	passwordRulesResponse
	// IdleMinutes ends a session left unused this long, and SessionMinutes
	// one this long after it began.
	IdleMinutes    int `json:"idle_minutes"`
	SessionMinutes int `json:"session_minutes"`
	// RecentMinutes is how long a typed password counts as typed lately,
	// for the changes that ask for it again.
	RecentMinutes int `json:"recent_minutes"`
	// TemporaryMinutes is how long a temporary password works, once.
	TemporaryMinutes int `json:"temporary_minutes"`
}

// newRulesResponse maps how staff sign in.
func newRulesResponse(r staff.Rules) rulesResponse {
	return rulesResponse{
		passwordRulesResponse: newPasswordRulesResponse(r.Passwords),
		IdleMinutes:           int(r.IdleFor / time.Minute), SessionMinutes: int(r.SessionFor / time.Minute),
		RecentMinutes: int(r.RecentFor / time.Minute), TemporaryMinutes: int(r.TemporaryFor / time.Minute),
	}
}

type sessionResponse struct {
	Staff StaffResponse `json:"staff"`
	Rules rulesResponse `json:"rules"`
}

// newSessionResponse maps a signed-in member of staff, two-step sign-in as
// it stands for them, and how staff sign in as rules have it.
func newSessionResponse(p *staff.Principal, two staff.TwoStep, rules staff.Rules, now time.Time) sessionResponse {
	perms := p.Permissions()
	out := StaffResponse{
		ID: p.Staff.ID, Username: p.Staff.Username, Name: p.Staff.Name, Email: p.Staff.Email, Role: p.Staff.Role,
		Permissions: make([]string, 0, len(perms)), Source: p.Staff.Source, DirectoryGroup: p.Staff.DirectoryGroup,
		TimeZone: p.Staff.TimeZone, Language: p.Staff.Language, PasswordChangedAt: p.Staff.PasswordChangedAt,
		MustChoosePassword: p.Staff.MustChoosePassword(),
		TwoStep: twoStepResponse{
			On: two.On, By: two.By, SetUp: two.SetUp, BackupCodesLeft: two.BackupCodesLeft, Needs: p.Needs(),
		},
	}
	if !two.Since.IsZero() {
		out.TwoStep.Since = &two.Since
	}
	for _, perm := range perms {
		out.Permissions = append(out.Permissions, string(perm))
	}
	if out.MustChoosePassword {
		out.TemporarySetBy = p.Staff.TemporarySetBy
	}
	if until := p.RecentUntil(); now.Before(until) {
		out.RecentUntil = &until
	}
	return sessionResponse{Staff: out, Rules: newRulesResponse(rules)}
}

// answer is the session as a step of signing in leaves it, to answer with:
// who is signed in, what they may do, two-step sign-in as it stands for
// them, and how staff sign in. It answers the failure itself, and says so,
// when two-step sign-in cannot be read.
func (h *Handler) answer(c *gin.Context, p *staff.Principal) (sessionResponse, bool) {
	two, err := h.staff.TwoStepOf(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return sessionResponse{}, false
	}
	return newSessionResponse(p, two, h.staff.Rules(), time.Now()), true
}

// client is the browser asking, as the service records it.
func client(c *gin.Context) staff.Client {
	return staff.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}
