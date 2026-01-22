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

package business

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the business's public facts to the site's API and to
// admin's, each with no credential: admin's pages ask admin's API, so that they
// keep working once admin listens on an address of its own.
func RegisterRoutes(site, admin *gin.RouterGroup, h *Handler) {
	site.GET("/business", h.getBusiness)
	admin.GET("/business", h.getBusiness)
}
