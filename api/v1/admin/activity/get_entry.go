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

package activity

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getEntry is one entry, as the page opens it beside the list: by its
// address too, so that an entry opened and then reloaded, or sent as a link,
// opens again whichever page of the list it is on.
func (h *Handler) getEntry(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	e, err := h.activity.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newEntryResponse(&e))
}
