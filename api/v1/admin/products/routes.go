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

package products

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the products. see may read the price list and each
// product; edit may add and change them, archive them and bring them back.
func RegisterRoutes(see, edit *gin.RouterGroup, h *Handler) {
	see.GET("/products", h.getProducts)
	see.GET("/products/:slug", h.getProduct)
	edit.POST("/products", h.postProduct)
	edit.PUT("/products/:slug", h.putProduct)
	edit.PUT("/products/:slug/archive", h.putArchive)
	edit.DELETE("/products/:slug/archive", h.deleteArchive)
}
