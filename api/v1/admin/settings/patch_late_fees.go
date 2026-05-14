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

// patchLateFees changes when reminders ask for payment (whether one goes
// before an invoice is due and how long before, the days after its due date
// that the others go, and the invoices they leave alone) and the late fee
// added while an invoice stays unpaid: whether one is, how much, when, and
// whether the customer is told.
func (h *Handler) patchLateFees(c *gin.Context) {
	h.save(c, settingsvc.SectionLateFees)
}
