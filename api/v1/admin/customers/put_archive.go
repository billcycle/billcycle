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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// putArchive archives a customer: off the lists, with everything they have
// kept, their subscriptions ended, which takes a role that bills while there
// is one to end. Archiving one archived already changes nothing.
func (h *Handler) putArchive(c *gin.Context) {
	archived, err := h.customers.Archive(c.Request.Context(), who(c), c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.customerOf(c.Request.Context(), archived)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
