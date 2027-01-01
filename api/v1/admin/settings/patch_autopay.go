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

	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// patchAutopay changes how autopay charges customers' saved cards and bank
// accounts: who may turn it on and what the customer agrees to, when it
// charges, what happens when a charge is declined, and the reminder that a
// saved card is running out.
func (h *Handler) patchAutopay(c *gin.Context) {
	h.save(c, settingsvc.SectionAutopay)
}
