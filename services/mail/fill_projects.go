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

// projectFills read the params of the email telling a project's lead how
// its hours stand against its budget.
var projectFills = map[string]fillFunc{
	TemplateProjectBudget: fillProjectBudget,
}

func fillProjectBudget(f *fill) {
	f.copyText("project.name", "name", "project.customer", "customer", "project.logged", "logged",
		"project.budget", "budget", "project.percent", "percent", "project.left", "left", "project.over", "over",
		"project.admin_url", "link")
	f.why("why.project_budget", "project", f.text("name"))
}
