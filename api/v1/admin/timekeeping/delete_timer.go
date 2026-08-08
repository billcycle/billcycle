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

package timekeeping

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteTimer stops a timer, the asker's own or, when their role changes
// others' time, anybody's, and answers with the time it logged.
func (h *Handler) deleteTimer(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	e, err := h.time.Stop(c.Request.Context(), who(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newEntryResponse(e))
}
