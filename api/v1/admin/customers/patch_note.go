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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// patchNote pins a note to the top of a customer's notes, or lets go of it.
func (h *Handler) patchNote(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req pinRequest
	if !response.Bind(c, &req) {
		return
	}
	if req.Pinned == nil {
		response.Fail(c, apierr.Validation("Nothing to change: say whether the note is pinned."))
		return
	}
	p, _ := middlewares.Staff(c)
	note, err := h.customers.PinNote(c.Request.Context(), p.Actor(), c.Param("slug"), id, *req.Pinned)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newNoteResponse(note))
}
