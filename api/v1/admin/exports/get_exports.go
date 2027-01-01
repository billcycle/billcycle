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
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getExports lists the exports, the latest first: those being made, and
// the earlier ones, kept, failed or expired; with the day it is where the
// business is.
func (h *Handler) getExports(c *gin.Context) {
	list, err := h.exports.List(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := make([]exportResponse, len(list))
	for i := range list {
		out[i] = newExportResponse(response.Locale(c), &list[i])
	}
	response.OK(c, exportsResponse{List: response.List[exportResponse]{Items: out}, Today: h.exports.Today()})
}
