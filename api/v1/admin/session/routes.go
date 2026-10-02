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

package session

import "github.com/gin-gonic/gin"

// RegisterRoutes adds admin sign-in. public reads a session if there is one,
// and is where a forgotten password is chosen again; signedIn needs one, even
// one opened with a temporary password or still to take two-step sign-in's
// second step, which may see who it is and take that step; typed needs the
// code typed, when there was one to type, and may choose a password in place
// of a temporary one; ready needs a password of its own as well, and may
// type it again; settingUp is ready with the password typed lately, and may
// set two-step sign-in up, at sign-in or on a new phone; renewing is a whole
// session with the password typed lately, and may make new backup codes.
func RegisterRoutes(public, signedIn, typed, ready, settingUp, renewing *gin.RouterGroup, h *Handler) {
	public.POST("/sessions", h.postSessions)
	public.DELETE("/sessions/current", h.deleteSessionCurrent)
	public.POST("/password-resets", h.postPasswordResets)
	public.POST("/password-resets/checks", h.postPasswordResetChecks)
	public.POST("/password-resets/confirmations", h.postPasswordResetConfirmations)
	signedIn.GET("/session", h.getSession)
	signedIn.POST("/sessions/current/codes", h.postCodes)
	signedIn.POST("/sessions/current/backup-codes", h.postBackupCodes)
	typed.PUT("/first-password", h.putFirstPassword)
	typed.POST("/first-password/checks", h.postFirstPasswordChecks)
	ready.POST("/sessions/current/confirmations", h.postConfirmations)
	settingUp.POST("/two-step/setups", h.postTwoStepSetups)
	settingUp.PUT("/two-step", h.putTwoStep)
	renewing.POST("/two-step/backup-codes", h.postTwoStepBackupCodes)
}
