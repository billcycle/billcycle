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

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
)

// getImports answers where importing stands, as Settings › Data's overview
// shows it: the import under way, the last dry run, and the import last
// brought in, when nothing was uploaded since; of import files, or of CSV
// files when the source asked for is csv, as their page shows them.
func (h *Handler) getImports(c *gin.Context) {
	source := models.ImportSourceFile
	if c.Query("source") == models.ImportSourceCSV {
		source = models.ImportSourceCSV
	}
	st, err := h.imports.Current(c.Request.Context(), source)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newStandingResponse(response.Locale(c), st))
}
