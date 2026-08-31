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
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	importsvc "github.com/billcycle/billcycle/services/imports"
)

// uploadTime is how long an upload's body may take to arrive: a file of
// 64 MB on a slow line, which the server's own read deadline would cut
// short.
const uploadTime = 10 * time.Minute

// postImport keeps an uploaded import file, the form's file, read with its
// source, and for a CSV file the kind of record it holds, as a new import,
// which the server reads and counts next, in the background, and gives up
// the import before it. It answers the import, counting. A BillCycle that
// holds records already takes no import file, though it takes a CSV file
// beside them, and none is taken where an import is running.
func (h *Handler) postImport(c *gin.Context) {
	// The server stops reading a request 30 seconds after it began, which a
	// large file on a slow line outlasts, so this one is given longer. Gin's
	// writer unwraps to the server's own, so the controller reaches the
	// connection; a test's recorder has none, and there is nothing to move.
	_ = http.NewResponseController(c.Writer).SetReadDeadline(time.Now().Add(uploadTime))
	up, ok := response.Upload(c, importsvc.UploadLimit)
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	imp, err := h.imports.Stage(c.Request.Context(), p.Actor(),
		importsvc.Upload{Source: up.Fields["source"], Name: up.Name, Data: up.Data, Holds: up.Fields["holds"]})
	if err != nil {
		response.Fail(c, err)
		return
	}
	o, err := h.imports.Get(c.Request.Context(), imp.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newImportResponse(o))
}
