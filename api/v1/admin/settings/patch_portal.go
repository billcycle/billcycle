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

// patchPortal changes the customer side's rules: what customers can do for
// themselves in the portal, how they sign in to it, how long the links in
// their emails last, and the notice they are shown. The three lengths ask for
// the password typed lately, whichever way they change.
func (h *Handler) patchPortal(c *gin.Context) {
	h.save(c, settingsvc.SectionPortal)
}
