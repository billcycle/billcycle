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

package utils_test

import (
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestGetEnv(t *testing.T) {
	tests := []struct {
		name string
		set  bool
		val  string
		def  string
		want string
	}{
		{name: "unset returns default", set: false, def: "fallback", want: "fallback"},
		{name: "set returns value", set: true, val: "actual", def: "fallback", want: "actual"},
		// The case this helper exists for: an orchestrator materialising every
		// declared variable turns an unfilled field into "", and honouring that
		// literally would override the default with nothing.
		{name: "empty is treated as unset", set: true, val: "", def: "fallback", want: "fallback"},
		{name: "whitespace is a real value", set: true, val: " ", def: "fallback", want: " "},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const key = "BILLCYCLE_TEST_STRING"
			if tc.set {
				t.Setenv(key, tc.val)
			}
			if got := utils.GetEnv(key, tc.def); got != tc.want {
				t.Errorf("GetEnv() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestGetEnvAsSlice(t *testing.T) {
	tests := []struct {
		name string
		val  string
		def  []string
		want []string
	}{
		{name: "splits and trims", val: "a, b ,c", want: []string{"a", "b", "c"}},
		{name: "single value", val: "only", want: []string{"only"}},
		// A trailing comma is how these are most often written by hand, and an
		// empty element in a list of proxies or name servers is never meant.
		{name: "drops empty elements", val: "a,,b,", want: []string{"a", "b"}},
		{name: "all empty falls back", val: ",,,", def: []string{"d"}, want: []string{"d"}},
		{name: "unset falls back", val: "", def: []string{"d"}, want: []string{"d"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("BILLCYCLE_TEST_SLICE", tc.val)
			got := utils.GetEnvAsSlice("BILLCYCLE_TEST_SLICE", tc.def)
			if len(got) != len(tc.want) {
				t.Fatalf("GetEnvAsSlice() = %q, want %q", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("GetEnvAsSlice() = %q, want %q", got, tc.want)
				}
			}
		})
	}
}
