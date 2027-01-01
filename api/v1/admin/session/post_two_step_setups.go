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

package session

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postTwoStepSetups begins setting two-step sign-in up: a new key, its QR
// code, and the backup codes that go with it. Nothing is kept until the
// code the app shows finishes it (putTwoStep), so a set-up put aside changes
// nothing.
func (h *Handler) postTwoStepSetups(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	begun, err := h.staff.BeginTwoStep(p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, setUpResponse{
		Key: begun.Key, QRCode: begun.QR, BackupCodes: begun.BackupCodes, SetUp: begun.SetUp,
	})
}
