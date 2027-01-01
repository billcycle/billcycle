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

package statement

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the statement, and those the customer was emailed, for
// whoever sees the invoices.
func RegisterRoutes(see *gin.RouterGroup, h *Handler) {
	see.GET("/statement", h.getStatement)
	see.GET("/statements/:id", h.getSentStatement)
}
