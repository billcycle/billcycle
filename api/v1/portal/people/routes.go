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

package people

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the customer's people, which are its account owners'
// to manage: see may list them, and change, which staff viewing the portal
// are not, may add, change and remove them while Settings › Customer portal
// lets customers do it. Turned off, the list stays for them to read.
func RegisterRoutes(see, change *gin.RouterGroup, h *Handler) {
	see.GET("/people", h.getPeople)
	change.POST("/people", h.postPerson)
	change.PUT("/people/:id", h.putPerson)
	change.DELETE("/people/:id", h.deletePerson)
}
