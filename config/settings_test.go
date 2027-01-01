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

import (
	"maps"
	"testing"
)

func TestTheEnvironmentPinsTheSettingsItSets(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  map[string]string
	}{
		{"unset", "", map[string]string{}},
		{"set", "debug", map[string]string{"server.log_level": "LOG_LEVEL"}},
		// A level the server reads as info still decides the setting: whoever
		// set the variable meant the environment to, and admin saying it may be
		// changed there would be wrong.
		{"set to what is read as info", "verbose", map[string]string{"server.log_level": "LOG_LEVEL"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("LOG_LEVEL", tt.value)
			if got := Load(Build{}).SettingPins; !maps.Equal(got, tt.want) {
				t.Errorf("LOG_LEVEL=%q pins %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}
