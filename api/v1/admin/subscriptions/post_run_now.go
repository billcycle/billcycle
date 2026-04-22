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

// postRunNow makes a subscription's next run today, whatever its day: an
// active one's next run, billing that run's month, or a scheduled one's
// first, which starts it today. Its invoice is sent, or kept as a draft, as
// its runs are, and its schedule moves on as though the day had come. It
// answers with the page as it is now. One paused or ended, or whose run would
// wait (its customer archived, or paying in another currency now), is
// refused with 409.
func (h *Handler) postRunNow(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.subscriptions.RunNow(c.Request.Context(), p.Actor(), id); err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, id)
}
