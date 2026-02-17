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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putEmailHandled marks a failed email dealt with some other way than
// sending it again from here, so that it leaves Failed, and answers with its
// record, which says who dealt with it and when. One that did not fail, or
// that somebody dealt with already, is a 409.
func (h *Handler) putEmailHandled(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.mail.Handle(c.Request.Context(), p.Actor(), id); err != nil {
		response.Fail(c, err)
		return
	}
	h.record(c, id)
}
