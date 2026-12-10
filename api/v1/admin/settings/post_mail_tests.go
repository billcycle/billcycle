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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// postMailTests sends a test email through Sending mail as typed, before it
// is saved, and says what came of it. The settings are checked as a save
// would check them, so a test cannot send the saved password anywhere a save
// could not; nothing is saved. Sent or refused, the answer is 200: why the
// server would not take it is what the test is for.
func (h *Handler) postMailTests(c *gin.Context) {
	var req mailTestRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	v, err := h.settings.Preview(settingsvc.Edit{Section: settingsvc.SectionMail, Actor: p.Actor(), Values: req.Settings})
	if err != nil {
		response.Fail(c, err)
		return
	}
	got, err := h.mail.Test(c.Request.Context(), response.Locale(c), v, req.To, p.Actor())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, mailTestResponse{
		Sent: got.Sent, Server: got.Server, Log: got.Log, Reply: got.Reply, Problem: got.Problem, Setting: got.Setting,
		TookMS: got.Took.Milliseconds(),
	})
}
