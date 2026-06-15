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

import "testing"

// A payment provider is named as staff know it, each stand-in for the
// provider it stands in for, or by its own name when it has no other.
func TestProviderName(t *testing.T) {
	for name, want := range map[string]string{
		"stripe": "Stripe", "dev": "Stripe stand-in", "paypal": "PayPal", "dev_paypal": "PayPal stand-in", "acme": "acme",
	} {
		if got := providerName(name); got != want {
			t.Errorf("providerName(%q) = %q, want %q", name, got, want)
		}
	}
}
