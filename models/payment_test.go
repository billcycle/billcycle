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

package models

import "testing"

// A receipt shares its payment's number, RCT in place of PAY, and RCT-
// before a number of another form.
func TestPaymentReceipt(t *testing.T) {
	tests := []struct{ number, want string }{
		{"PAY-2026-0415", "RCT-2026-0415"},
		{"PAY0007", "RCT0007"},
		{"P-2026-0415", "RCT-P-2026-0415"},
		{"2026/0415", "RCT-2026/0415"},
	}
	for _, tt := range tests {
		t.Run(tt.number, func(t *testing.T) {
			p := Payment{Number: tt.number}
			if got := p.Receipt(); got != tt.want {
				t.Errorf("Receipt() = %q, want %q", got, tt.want)
			}
		})
	}
}
