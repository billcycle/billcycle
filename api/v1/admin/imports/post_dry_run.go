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
	importsvc "github.com/billcycle/billcycle/services/imports"
)

// postDryRun asks for the dry run of an import of the choices sent: the
// kinds left out, the earlier links left out or kept, and the people who
// had a login invited or not; or for a CSV file, where each of its columns
// goes, and whether a row whose record BillCycle holds updates it. It
// works the import out and writes it, then rolls it all back, in the
// background, and answers the import, waiting its turn. One still being
// read, running, or past its dry runs is refused, as is a kind the file
// does not hold.
func (h *Handler) postDryRun(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req dryRunRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	choices := importsvc.Choices{
		Leave: req.Leave, LeaveLinks: req.LeaveLinks, Invite: req.Invite, Columns: req.Columns, Existing: req.Existing,
	}
	if _, err := h.imports.DryRun(c.Request.Context(), p.Actor(), id, choices); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, id)
}

// answer answers the import with id as it now stands.
func (h *Handler) answer(c *gin.Context, id uint64) {
	o, err := h.imports.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newImportResponse(response.Locale(c), o))
}
