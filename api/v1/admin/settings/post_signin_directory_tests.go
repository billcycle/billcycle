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
	"github.com/billcycle/billcycle/models"
	settingsvc "github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
)

// postSignInDirectoryTests is Test with my account on Settings › Staff
// sign-in: it signs in to the directory as the Admin, with the directory as
// typed, before it is saved, and says how far it came. The settings are
// checked as a save would check them, so a test cannot send the saved bind
// password anywhere a save could not; nothing is saved, and the password
// typed is kept nowhere. Whatever the directory answered, the answer is
// 200: what it said is what the test is for.
func (h *Handler) postSignInDirectoryTests(c *gin.Context) {
	var req directoryTestRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	v, err := h.settings.Preview(settingsvc.Edit{Section: settingsvc.SectionSignIn, Actor: p.Actor(), Values: req.Settings})
	if err != nil {
		response.Fail(c, err)
		return
	}
	client := staff.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
	got, err := h.staff.TestDirectory(c.Request.Context(), v.SignIn, req.Username, req.Password, client)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := directoryTestResponse{
		Steps: []directoryStepResponse{}, Answered: orEmpty(got.Trial.Answered()),
		LocalHasUsername: got.LocalHasUsername, YouAreLocal: p.Staff.Source == models.SourceLocal,
	}
	for _, step := range got.Trial {
		out.Steps = append(out.Steps, stepResponse(step))
		out.TookMS += step.Took.Milliseconds()
	}
	if step, stopped := got.Trial.Stopped(); stopped {
		s := stepResponse(step)
		out.Stopped = &s
	}
	if found := got.Person; found.Username != "" {
		out.Person = &directoryPersonResponse{
			Username: found.Username, Name: found.Name, Email: found.Email, Role: found.Role, Group: found.Group,
		}
	}
	response.OK(c, out)
}
