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

// putTwoStep finishes setting two-step sign-in up with the code the app
// shows for the key begun: from now on its codes, and its backup codes, are
// the only ones that work. A session setting it up at sign-in is let in.
func (h *Handler) putTwoStep(c *gin.Context) {
	var req finishRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	out, err := h.staff.FinishTwoStep(c.Request.Context(), p, req.SetUp, req.Code)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if body, ok := h.answer(c, out); ok {
		response.OK(c, body)
	}
}
