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

package team

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the team. see may read the settings; manage may change
// the team, and reset may set temporary passwords, email reset links and
// reset somebody's two-step sign-in, each with the password typed lately.
func RegisterRoutes(see, manage, reset *gin.RouterGroup, h *Handler) {
	see.GET("/team", h.getTeam)
	see.GET("/roles", h.getRoles)
	manage.POST("/team", h.postTeam)
	manage.PATCH("/team/:id", h.patchMember)
	manage.DELETE("/team/:id/lock", h.deleteLock)
	reset.POST("/team/:id/temporary-password", h.postTemporaryPassword)
	reset.POST("/team/:id/password-resets", h.postPasswordResets)
	reset.DELETE("/team/:id/two-step", h.deleteTwoStep)
}
