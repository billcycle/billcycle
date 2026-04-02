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

package webhooks

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postWebhook keeps an event the provider named in the path sent, by its body
// as it came, never bound: the signature is of those bytes. A kept event, or
// one kept already, is answered with no content: any 2xx is a delivery that
// worked, to Stripe, and it reads nothing more.
func (h *Handler) postWebhook(c *gin.Context) {
	if err := h.events.Receive(c.Request.Context(), c.Param("provider"), c.Request.Header, c.Request.Body); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
