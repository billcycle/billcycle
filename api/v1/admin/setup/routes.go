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

package setup

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the setup page's routes: how setup stands on public,
// for good, and the two that make the first Admin on unset, which answers as
// if they were not there once any account exists.
func RegisterRoutes(public, unset *gin.RouterGroup, h *Handler) {
	public.GET("/setup", h.getSetup)
	unset.POST("/setup", h.postSetup)
	unset.POST("/setup/checks", h.postSetupChecks)
}
