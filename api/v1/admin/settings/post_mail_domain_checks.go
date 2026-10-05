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

	"github.com/billcycle/billcycle/middlewares/response"
)

// postMailDomainChecks checks the domain email is from again, as Check again
// on Sending mail asks, and answers what it found: after a change in DNS,
// before the morning's check would see it. It is for whoever may change how
// mail is sent, who would make the change; whoever may only look reads the
// answer kept.
func (h *Handler) postMailDomainChecks(c *gin.Context) {
	check, err := h.domain.Check(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newMailDomainResponse(check))
}
