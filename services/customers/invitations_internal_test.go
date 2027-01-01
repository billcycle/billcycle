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

import (
	"testing"

	"github.com/billcycle/billcycle/apierr"
)

// The refusal of a list that has changed says how many customers it holds
// now, in words.
func TestListChanged(t *testing.T) {
	for _, tt := range []struct {
		n    int64
		want string
	}{
		{0, "The list has changed: no customers now. Look again."},
		{1, "The list has changed: 1 customer now. Look again."},
		{36, "The list has changed: 36 customers now. Look again."},
		{1234, "The list has changed: 1,234 customers now. Look again."},
	} {
		t.Run(tt.want, func(t *testing.T) {
			if got, ok := apierr.As(listChanged(tt.n)); !ok || got.Message != tt.want {
				t.Errorf("listChanged(%d) = %v, want %q", tt.n, got, tt.want)
			}
		})
	}
}
