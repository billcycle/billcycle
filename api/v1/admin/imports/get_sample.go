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

package imports

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	importsvc "github.com/billcycle/billcycle/services/imports"
)

// getSample downloads a sample file by its name: the sample import file,
// billcycle-import.zip, of invented records.
func (h *Handler) getSample(c *gin.Context) {
	name := c.Param("name")
	if name != importsvc.SampleName {
		response.Fail(c, apierr.NotFound("There is no sample file %s.", name))
		return
	}
	response.File(c, "application/zip", name, importsvc.Sample(), true)
}
