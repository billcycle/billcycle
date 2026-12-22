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

package emails

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getEmail is one email and each try at sending it, with what the server
// answered: its delivery record, with what it was about and how a failure
// was dealt with.
func (h *Handler) getEmail(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	h.record(c, id)
}

// record answers with the record of the email with id, as it stands.
func (h *Handler) record(c *gin.Context, id uint64) {
	r, err := h.mail.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newEmailDetailResponse(response.Locale(c), &r))
}
