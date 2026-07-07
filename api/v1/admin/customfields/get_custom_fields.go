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

package customfields

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// getCustomFields lists every field: by record, customers first, then in the
// order each record's were added.
func (h *Handler) getCustomFields(c *gin.Context) {
	h.answer(c, http.StatusOK)
}
