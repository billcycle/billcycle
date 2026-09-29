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

// Package team is Settings › Team and Settings › Roles: who can sign in to
// admin, with what role, and what each role allows.
package team

import (
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
)

// Handler serves the team.
type Handler struct {
	staff *staff.Service
}

// NewHandler returns the handler.
func NewHandler(s *staff.Service) *Handler { return &Handler{staff: s} }

type addRequest struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

// memberRequest is a change to somebody: a role, or turning them off or on.
// A field left out is left as it is.
type memberRequest struct {
	Role     *string `json:"role"`
	Disabled *bool   `json:"disabled"`
}

// MemberResponse is somebody on the team, as Settings › Team lists them.
type MemberResponse struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	// Source is how they sign in, local or directory. DirectoryGroup is the
	// DN of the group that gave a directory account its role: null for a
	// local account, and for one in none of the groups, whose role is "".
	Source         string  `json:"source"`
	DirectoryGroup *string `json:"directory_group"`
	Disabled       bool    `json:"disabled"`
	// LockedUntil is when a lock wrong passwords put on the account
	// ends; null when it is not locked.
	LockedUntil *time.Time `json:"locked_until"`
	// Temporary is the temporary password waiting to be replaced, if there
	// is one: never the password, only who set it and how it stands.
	Temporary *TemporaryResponse `json:"temporary"`
	// TwoStep is whether they have set two-step sign-in up, which Team
	// shows while it is on.
	TwoStep      bool       `json:"two_step"`
	LastSignInAt *time.Time `json:"last_sign_in_at"`
	CreatedAt    time.Time  `json:"created_at"`
}

// TemporaryResponse is how a temporary password stands.
type TemporaryResponse struct {
	SetBy     string     `json:"set_by"`
	SetAt     *time.Time `json:"set_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	// UsedAt is when it was signed in with; it works once.
	UsedAt *time.Time `json:"used_at"`
}

func newMemberResponse(a *models.Staff, now time.Time) MemberResponse {
	out := MemberResponse{
		ID: a.ID, Username: a.Username, Name: a.Name, Email: a.Email, Role: a.Role, Source: a.Source,
		DirectoryGroup: a.DirectoryGroup, Disabled: a.Disabled, TwoStep: a.HasTwoStep(), LastSignInAt: a.LastSignInAt,
		CreatedAt: a.CreatedAt,
	}
	if a.LockedAt(now) {
		out.LockedUntil = a.LockedUntil
	}
	if a.MustChoosePassword() {
		out.Temporary = &TemporaryResponse{
			SetBy: a.TemporarySetBy, SetAt: a.TemporarySetAt, ExpiresAt: a.TemporaryExpiresAt, UsedAt: a.TemporaryUsedAt,
		}
	}
	return out
}

// withTemporaryResponse is somebody and the temporary password just made for
// them, which this answer shows the one time it is shown.
type withTemporaryResponse struct {
	Member            MemberResponse `json:"member"`
	TemporaryPassword string         `json:"temporary_password"`
	// SignedOut is how many sessions they had, which ended.
	SignedOut int `json:"signed_out"`
}

// twoStepResetResponse is somebody whose two-step sign-in was reset, and
// how many sessions they had, which ended.
type twoStepResetResponse struct {
	Member    MemberResponse `json:"member"`
	SignedOut int            `json:"signed_out"`
}

// resetSentResponse is somebody a reset link was queued for, the address it
// goes to, and how long it works, for the page to say.
type resetSentResponse struct {
	Member  MemberResponse `json:"member"`
	SentTo  string         `json:"sent_to"`
	Minutes int            `json:"minutes"`
}

// rolesResponse is Settings › Roles: each role and what it allows, and the
// page's areas, each with its permissions in order; and how people join
// from the directory, for Roles and Team to say which group gives each role.
type rolesResponse struct {
	Roles     []roleResponse  `json:"roles"`
	Areas     []areaResponse  `json:"areas"`
	Directory joiningResponse `json:"directory"`
}

// joiningResponse is whether the directory is on, and each group that gives
// a role, in the order Settings › Staff sign-in lists them.
type joiningResponse struct {
	On     bool            `json:"on"`
	Groups []groupResponse `json:"groups"`
}

type groupResponse struct {
	DN   string `json:"dn"`
	Role string `json:"role"`
}

type roleResponse struct {
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

type areaResponse struct {
	Area        string   `json:"area"`
	Permissions []string `json:"permissions"`
}

func permissionNames(perms []staff.Permission) []string {
	out := make([]string, 0, len(perms))
	for _, p := range perms {
		out = append(out, string(p))
	}
	return out
}
