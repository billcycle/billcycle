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

package taxes

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the taxes. see may read Settings › Taxes; billing may
// list and change the places and the named rates; customers may ask what a
// place pays, which the customer form says as an address is typed.
func RegisterRoutes(see, billing, customers *gin.RouterGroup, h *Handler) {
	see.GET("/taxes", h.getTaxes)
	customers.GET("/taxes/place", h.getPlace)
	billing.POST("/taxes/regions", h.postRegion)
	billing.PUT("/taxes/regions/:id", h.putRegion)
	billing.DELETE("/taxes/regions/:id", h.deleteRegion)
	billing.POST("/taxes/regions/:id/rates", h.postRegionRate)
	billing.POST("/taxes/eu/:country/rates", h.postEURate)
	billing.DELETE("/taxes/eu/:country/rates", h.deleteEURates)
	billing.POST("/taxes/rates", h.postRate)
	billing.PUT("/taxes/rates/:id", h.putRate)
	billing.DELETE("/taxes/rates/:id", h.deleteRate)
}
