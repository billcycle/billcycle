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

package signingin

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postPasswordCheck says whether a password being typed is a common one, for
// the page to tick the rules off as it is typed.
func (h *Handler) postPasswordCheck(c *gin.Context) {
	var req passwordRequest
	if !response.Bind(c, &req) {
		return
	}
	response.OK(c, checkResponse{IsCommon: h.portal.CheckPassword(req.Password).Common})
}
