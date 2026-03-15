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

package payments

import (
	"testing"

	"github.com/billcycle/billcycle/models"
)

// A draft has no number, which no payment pays; a sent invoice says its own.
func TestNumberOf(t *testing.T) {
	number := "INV-2026-0358"
	if numberOf(models.Invoice{}) != "" || numberOf(models.Invoice{Number: &number}) != number {
		t.Errorf("numberOf = %q", numberOf(models.Invoice{Number: &number}))
	}
}
