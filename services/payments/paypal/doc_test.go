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

package paypal_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/payments/paypal"
)

// The deployment guide lists the events to choose for PayPal's webhook, so
// that it can be set up from the guide alone. The list after its marker must
// be the events BillCycle asks for, every one of them and no other, in the
// order the card shows them: a webhook set up from a list that missed one
// would leave payments waiting for the hourly catch-up, or a dispute's end
// unrecorded, which Check connection says only once the webhook is there.
func TestTheGuideListsEveryEvent(t *testing.T) {
	data, err := os.ReadFile("../../../docs/deploying.md")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "<!-- paypal-events -->" })
	if at < 0 {
		t.Fatal("the guide has no <!-- paypal-events --> marker")
	}
	var listed []string
	for _, line := range lines[at+1:] {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), "- `")
		if !ok {
			break
		}
		listed = append(listed, strings.TrimSuffix(name, "`"))
	}
	if want := paypal.EventTypes(); !slices.Equal(listed, want) {
		t.Errorf("the guide lists %q\nBillCycle asks for %q", listed, want)
	}
}
