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
	"slices"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestPointers(t *testing.T) {
	items := []int{1, 2, 3}
	for _, p := range utils.Pointers(items) {
		*p *= 10
	}
	if want := []int{10, 20, 30}; !slices.Equal(items, want) {
		t.Errorf("items = %v, want %v: each pointer must be to the item itself", items, want)
	}
	if got := utils.Pointers([]int(nil)); len(got) != 0 {
		t.Errorf("Pointers of nothing = %v, want none", got)
	}
}
