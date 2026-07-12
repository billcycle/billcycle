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

package settings

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/files"
)

// postBrandingFiles keeps a picture chosen on Settings › Branding for the
// setting it is chosen for, named by the form's purpose: the logo, the logo
// for dark grounds or the icon. It stays unkept, served to nobody, until the
// page is saved with it, which keeps it; until then the page shows what it
// sent. The page sends a PNG, an SVG drawn as one.
func (h *Handler) postBrandingFiles(c *gin.Context) {
	up, ok := response.Upload(c, files.MaxLogo)
	if !ok {
		return
	}
	purpose := up.Fields["purpose"]
	if !models.IsBrandPicture(purpose) {
		response.Fail(c, apierr.Validation("A picture is chosen for the logo, the logo for dark grounds or the icon.").
			WithDetails(map[string]any{"field": "purpose"}))
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.files.Put(c.Request.Context(), files.Upload{Purpose: purpose, Name: up.Name, Data: up.Data, By: p.Actor()})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newFileResponse(f))
}
