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

package reports

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the reports. see may read every one of them; a report
// is added up from the records as it is asked for, and nothing changes one.
func RegisterRoutes(see *gin.RouterGroup, h *Handler) {
	see.GET("/reports/revenue", h.getRevenue)
	see.GET("/reports/aging", h.getAging)
	see.GET("/reports/mrr", h.getMRR)
	see.GET("/reports/methods", h.getMethods)
	see.GET("/reports/tax", h.getTax)
	see.GET("/reports/fees", h.getFees)
	see.GET("/reports/time", h.getTime)
}
