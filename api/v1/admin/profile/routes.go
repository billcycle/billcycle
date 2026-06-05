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

package profile

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the profile, to a group that needs a session with a
// password of its own and nothing more: everybody has a profile.
func RegisterRoutes(chosen *gin.RouterGroup, h *Handler) {
	chosen.PATCH("/profile", h.patchProfile)
	chosen.PUT("/profile/password", h.putPassword)
	chosen.GET("/profile/notices", h.getNotices)
	chosen.PUT("/profile/notices", h.putNotices)
	chosen.GET("/profile/sessions", h.getSessions)
	chosen.DELETE("/profile/sessions", h.deleteSessions)
	chosen.DELETE("/profile/sessions/:id", h.deleteSession)
}
