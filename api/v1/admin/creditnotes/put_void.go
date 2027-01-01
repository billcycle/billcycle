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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putVoid voids the credit note numbered :number once its number is typed
// to confirm it, taking back what is left of it, and answers with its page.
// A void credit note keeps its number; one with nothing left, or voided
// already, is a 409, and voiding is never undone.
func (h *Handler) putVoid(c *gin.Context) {
	var req voidRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	o, err := h.notes.Void(c.Request.Context(), p.Actor(), c.Param("number"), req.Confirm)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newCreditNoteResponse(o))
}
