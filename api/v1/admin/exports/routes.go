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

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the exports. work may list them, follow one, ask for
// one for the accountant and download a file, as whoever may run the
// server can; recent, the same with the password typed lately, may ask for
// an export of everything, which takes every record BillCycle holds out.
func RegisterRoutes(work, recent *gin.RouterGroup, h *Handler) {
	work.GET("/exports", h.getExports)
	recent.POST("/exports/everything", h.postEverything)
	work.POST("/exports/accountant", h.postAccountant)
	work.GET("/exports/:id", h.getExport)
	work.GET("/exports/:id/file", h.getExportFile)
}
