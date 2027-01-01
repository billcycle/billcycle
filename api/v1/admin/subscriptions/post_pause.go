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

package subscriptions

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postPause pauses an active subscription until a day after today: no
// invoice is made for its runs before that day, and from its first run on or
// after it, it runs again by itself. It answers with the page as it is now.
// One not active is refused with 409; a day not after today, or after which
// it has no run left, with 422.
func (h *Handler) postPause(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req pauseRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.subscriptions.Pause(c.Request.Context(), p.Actor(), id, req.Until); err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, id)
}
