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

package setup

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postSetupChecks checks a password being chosen for the first Admin against
// the rule the page cannot check itself, as it is typed. It changes nothing;
// POST /setup checks every rule again.
func (h *Handler) postSetupChecks(c *gin.Context) {
	var req passwordCheckRequest
	if !response.Bind(c, &req) {
		return
	}
	common, err := h.staff.CheckSetupPassword(req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, passwordCheckResponse{IsCommon: common})
}
