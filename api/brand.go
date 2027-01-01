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

package api

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/brand"
)

// brandPicture answers GET /brand/:name with one of the brand's pictures:
// the logo, its version for dark grounds and the icon the business uploaded,
// or BillCycle's own. Emails show them from here, so the route is public and
// outside the API's version, as /health is.
//
// Each name carries the hash of its picture, so an answer never goes stale
// and may be kept for a year by a browser or a webmail's proxy. Whatever the
// file once was, it is answered as a PNG the server drew itself, under a
// policy that lets it run and load nothing should a browser be talked into
// opening it as a page, and that lets a page of any origin show it.
func brandPicture(b *brand.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		name := c.Param("name")
		data, err := b.Picture(c.Request.Context(), name)
		if err != nil {
			response.Fail(c, err)
			return
		}
		h := c.Writer.Header()
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		response.File(c, "image/png", name, data, false)
	}
}
