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

// postChecks says who already has the name or the email typed, so that the
// form can say so before a second record is made. It changes nothing.
func (h *Handler) postChecks(c *gin.Context) {
	var req checkRequest
	if !response.Bind(c, &req) {
		return
	}
	ctx := c.Request.Context()
	var except uint64
	if req.Except != "" {
		self, err := h.customers.Get(ctx, req.Except)
		if err != nil {
			response.Fail(c, err)
			return
		}
		except = self.ID
	}
	found, err := h.customers.Check(ctx, req.Name, req.Email, except)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := checksResponse{Clashes: make([]clashResponse, 0, len(found))}
	for _, f := range found {
		out.Clashes = append(out.Clashes, clashResponse{
			Field: f.Field, Slug: f.Customer.Slug, Name: f.Customer.Name, AddedBy: f.Customer.AddedBy,
			AddedAt: f.Customer.CreatedAt,
		})
	}
	response.OK(c, out)
}
