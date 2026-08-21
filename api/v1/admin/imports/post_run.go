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

// postRun is Import now: it writes the import for good, in the background,
// as its dry run did, which the key sent must be of. It answers the import,
// waiting its turn. One whose last dry run was not of the same file and
// choices, or found problems, is refused, as on SQLite is one whose dry
// run's write took too long.
func (h *Handler) postRun(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req runRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if _, err := h.imports.Import(c.Request.Context(), p.Actor(), id, req.Key); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, id)
}
