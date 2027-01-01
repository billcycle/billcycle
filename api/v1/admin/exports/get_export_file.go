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

package exports

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	exportsvc "github.com/billcycle/billcycle/services/exports"
)

// getExportFile downloads the file of the export with id, read part by
// part as it is written, once the trail says who downloaded it. It is
// refused while the export is being made, once it failed, and once its
// day is over.
func (h *Handler) getExportFile(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.exports.Download(c.Request.Context(), p.Actor(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	// The server writes an answer only within SERVER_WRITE_TIMEOUT of the
	// request's headers, a minute, which a large export on a slow line
	// outlasts, so this one is given as long as a download may take; the
	// sweep leaves the file that long after its day. A server that gives
	// answers no time of their own has no deadline to move, and is given
	// none. Gin's writer unwraps to the server's own, so the controller
	// reaches the connection; a test's recorder has none, and there is
	// nothing to move.
	if srv, ok := c.Request.Context().Value(http.ServerContextKey).(*http.Server); ok && srv.WriteTimeout > 0 {
		_ = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(exportsvc.DownloadTime))
	}
	response.Stream(c, "application/zip", f.Name, f.Size, f.Body)
}
