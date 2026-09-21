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

package settings

import (
	"github.com/gin-gonic/gin"

	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// patchSignIn changes how staff sign in: the rules for a password they
// choose, the lock wrong ones put on an account, how long a reset link works
// and how long a session lasts. Every one asks for the password typed lately,
// whichever way it changes.
func (h *Handler) patchSignIn(c *gin.Context) {
	h.save(c, settingsvc.SectionSignIn)
}
