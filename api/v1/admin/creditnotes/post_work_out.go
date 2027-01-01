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

package creditnotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postWorkOut works New credit note out as it stands, recording nothing: the
// number it would take, the customer's open invoices, the tax, and what the
// invoice would owe after. A customer or an invoice that cannot be chosen
// is refused with 422, naming the field.
func (h *Handler) postWorkOut(c *gin.Context) {
	var req creditNoteRequest
	if !response.Bind(c, &req) {
		return
	}
	w, err := h.notes.WorkOut(c.Request.Context(), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newWorkedResponse(w))
}
