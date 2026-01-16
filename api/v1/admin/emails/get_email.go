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
// answered: its delivery record.
func (h *Handler) getEmail(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	e, tries, err := h.mail.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := emailDetailResponse{emailResponse: newEmailResponse(&e), MessageID: e.MessageID,
		Tries: make([]tryResponse, 0, len(tries))}
	for _, t := range tries {
		out.Tries = append(out.Tries, tryResponse{At: t.AttemptedAt, Result: t.Result, Reply: t.Reply})
	}
	response.OK(c, out)
}
