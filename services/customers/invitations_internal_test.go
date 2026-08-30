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

package customers

import "testing"

// The refusal of a list that has changed says how many customers it holds
// now, in words.
func TestCustomersCounted(t *testing.T) {
	for _, tt := range []struct {
		n    int64
		want string
	}{
		{0, "no customers"},
		{1, "1 customer"},
		{36, "36 customers"},
		{1234, "1,234 customers"},
	} {
		t.Run(tt.want, func(t *testing.T) {
			if got := customersCounted(tt.n); got != tt.want {
				t.Errorf("customersCounted(%d) = %q, want %q", tt.n, got, tt.want)
			}
		})
	}
}
