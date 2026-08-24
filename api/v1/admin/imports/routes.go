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

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the imports. work may read them, download the sample
// file, ask for a dry run, Import now, and cancel an import not yet
// imported, as whoever may run the server can; recent, the same with the
// password typed lately, may upload a file, which gives up the import before
// it, and undo an import, which deletes everything it brought.
func RegisterRoutes(work, recent *gin.RouterGroup, h *Handler) {
	work.GET("/imports", h.getImports)
	recent.POST("/imports", h.postImport)
	work.GET("/imports/:id", h.getImport)
	work.POST("/imports/:id/dry-runs", h.postDryRun)
	work.POST("/imports/:id/runs", h.postRun)
	recent.POST("/imports/:id/reversals", h.postReversal)
	work.DELETE("/imports/:id", h.deleteImport)
	work.GET("/import-samples/:name", h.getSample)
}
