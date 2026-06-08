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
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getFailed is how many emails failed that nobody has dealt with yet, which
// admin's rail counts beside Emails. It is asked of every page, so it is a
// count alone rather than a page of the list.
func (h *Handler) getFailed(c *gin.Context) {
	counts, err := h.mail.Counts(c.Request.Context(), time.Time{})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, failedResponse{Count: counts.Failed})
}
