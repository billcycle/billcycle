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

package search

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the search box's two questions, for every role that
// sees the customers and their invoices: what is typed is found among exactly
// what such a role sees on the lists.
func RegisterRoutes(see *gin.RouterGroup, h *Handler) {
	see.GET("/search", h.getSearch)
	see.GET("/search/opened", h.getSearchOpened)
}
