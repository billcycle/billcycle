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
	"context"

	"github.com/gin-gonic/gin"

	settingsvc "github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
)

// patchSignIn changes how staff sign in: the directory, the rules for a
// password they choose, the lock wrong ones put on an account, how long a
// reset link works and how long a session lasts. Every one asks for the
// password typed lately, whichever way it changes. A change to the
// directory while it is on is saved only once it answers, and never so as
// to leave no way in (staff.CheckSignIn); the answer names the servers that
// answered.
func (h *Handler) patchSignIn(c *gin.Context) {
	h.saveChecked(c, settingsvc.SectionSignIn,
		func(ctx context.Context, p *staff.Principal, before, after settingsvc.Values) ([]string, error) {
			return h.staff.CheckSignIn(ctx, p, before.SignIn, after.SignIn)
		})
}
