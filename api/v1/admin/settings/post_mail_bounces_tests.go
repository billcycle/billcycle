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
	"encoding/json"
	"errors"
	"net"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/bounces"
	settingsvc "github.com/billcycle/billcycle/services/settings"
)

// postMailBouncesTests signs in to the mailbox bounced email is read from as
// typed, before it is saved, and says how many messages its folder holds. As
// a test of the mail server, it checks the settings as a save would, so that
// it cannot send the saved password anywhere a save could not; nothing is
// saved, and signed in or not, the answer is 200.
func (h *Handler) postMailBouncesTests(c *gin.Context) {
	var req bouncesTestRequest
	if !response.Bind(c, &req) {
		return
	}
	// Whether it is read or not yet, trying it needs all that reading does.
	if req.Settings == nil {
		req.Settings = map[string]json.RawMessage{}
	}
	req.Settings["bounces"] = json.RawMessage("true")
	p, _ := middlewares.Staff(c)
	v, err := h.settings.Preview(settingsvc.Edit{Section: settingsvc.SectionMail, Actor: p.Actor(), Values: req.Settings})
	if err != nil {
		response.Fail(c, err)
		return
	}
	box := bounces.MailboxFor(v.Mail)
	started := time.Now()
	n, err := bounces.Try(c.Request.Context(), *box)
	out := bouncesTestResponse{
		SignedIn: err == nil, Server: net.JoinHostPort(box.Host, strconv.Itoa(box.Port)), Folder: box.Folder, Messages: n,
		TookMS: time.Since(started).Milliseconds(),
	}
	if err != nil {
		var r bounces.Refusal
		if errors.As(err, &r) {
			out.Setting = r.Setting
		}
		out.Problem = err.Error()
	}
	response.OK(c, out)
}
