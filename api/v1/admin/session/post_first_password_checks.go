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

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postFirstPasswordChecks checks a password being chosen in place of a
// temporary one against the rules the page cannot check itself, as it is
// typed. It changes nothing; PUT /first-password checks it all again.
func (h *Handler) postFirstPasswordChecks(c *gin.Context) {
	var req firstPasswordRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	got, err := h.staff.CheckFirstPassword(c.Request.Context(), p, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, firstPasswordCheckResponse{IsTemporary: got.Temporary, IsCommon: got.Common})
}
