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

package config

import "github.com/billcycle/billcycle/utils"

// What an Admin decides while the server runs is set in admin, under Settings,
// and kept in the database (services/settings). The environment keeps only
// what the server needs before it can read its database, and what a stolen
// admin session must not be able to change: the addresses, the database, the
// secret that seals saved secrets, and the trusted proxies.
//
// A few settings also have a variable, each for the reason given beside it. A
// variable that is set wins, one setting at a time, and nothing is written to
// the database for that setting while it does: the setting is locked, and a
// change to it is refused with the name of the variable that decides it. What
// Load reads for it is what the server goes by when nothing is saved: the
// variable's value, or the default.

// SettingVariables is which variable sets each setting that has one, by the
// setting's whole name: its section's and its own, joined by a dot.
var SettingVariables = map[string]string{ //nolint:gosec // names of settings and variables, not their values
	// From the first line the server writes, before it has read its
	// database: how a server that cannot reach its database is looked into.
	"server.log_level": "LOG_LEVEL",
}

// loadSettingPins is which of the settings the environment decides, by whole
// name, each with the variable that does. A variable set to nothing has not
// said anything.
func loadSettingPins() map[string]string {
	pins := map[string]string{}
	for name, variable := range SettingVariables {
		if utils.GetEnv(variable, "") != "" {
			pins[name] = variable
		}
	}
	return pins
}
