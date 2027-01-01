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

package mail

// staffFills read the params of the email that resets a password, and of
// the test: the emails to staff about no customer.
var staffFills = map[string]fillFunc{
	TemplatePasswordReset: fillPasswordReset,
	TemplateTest:          fillTest,
}

func fillPasswordReset(f *fill) {
	f.copyText("staff.name", "name", "staff.username", "username", "reset.by", "by", "reset.minutes", "minutes",
		"reset.url", "link")
	// The length in words, as the pages say it; the minutes stay for a
	// template changed in Settings › Email templates that writes them.
	f.set("reset.length", f.length("minutes"))
	f.why("why.password_reset")
}

func fillTest(f *fill) {
	f.copyText("test.by", "by", "test.server", "server", "test.from", "from")
	f.copyIs("test.log", "log")
	f.why("why.test")
}
