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
// one opened with a temporary password, which may see who it is and choose
// its password; chosen needs a session with a password of its own.
func RegisterRoutes(public, signedIn, chosen *gin.RouterGroup, h *Handler) {
	public.POST("/sessions", h.postSessions)
	public.DELETE("/sessions/current", h.deleteSessionCurrent)
	public.POST("/password-resets", h.postPasswordResets)
	public.POST("/password-resets/checks", h.postPasswordResetChecks)
	public.POST("/password-resets/confirmations", h.postPasswordResetConfirmations)
	signedIn.GET("/session", h.getSession)
	signedIn.PUT("/first-password", h.putFirstPassword)
	signedIn.POST("/first-password/checks", h.postFirstPasswordChecks)
	chosen.POST("/sessions/current/confirmations", h.postConfirmations)
}
