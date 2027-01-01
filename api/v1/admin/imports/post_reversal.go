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

package imports

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postReversal undoes an import: everything it brought is deleted, in the
// background, and the counts it moved are put back. It answers the import,
// undoing. Once anything done since names what it brought, it is refused,
// saying why.
func (h *Handler) postReversal(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	if _, err := h.imports.Undo(c.Request.Context(), p.Actor(), id); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, id)
}
