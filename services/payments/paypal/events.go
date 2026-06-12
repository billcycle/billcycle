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

package paypal

// The payment events BillCycle acts on, by PayPal's names for them: a
// capture, which is PayPal taking the money, completed, denied or refunded; a
// dispute opened; and a customer's PayPal account saved for BillCycle to
// charge, or the saving removed, which pauses the autopay that charged it.
const (
	EventCaptureCompleted = "PAYMENT.CAPTURE.COMPLETED"
	EventCaptureDenied    = "PAYMENT.CAPTURE.DENIED"
	EventCaptureRefunded  = "PAYMENT.CAPTURE.REFUNDED"
	EventDisputeCreated   = "CUSTOMER.DISPUTE.CREATED"
	EventTokenCreated     = "VAULT.PAYMENT-TOKEN.CREATED"
	EventTokenDeleted     = "VAULT.PAYMENT-TOKEN.DELETED"
)

// EventTypes are the events the app's webhook must send BillCycle, in the
// order Settings › Payments lists them. The caller has its own copy.
func EventTypes() []string {
	return []string{
		EventCaptureCompleted, EventCaptureDenied, EventCaptureRefunded, EventDisputeCreated,
		EventTokenCreated, EventTokenDeleted,
	}
}

// missingEvents is the events BillCycle needs that a webhook sends none of,
// in EventTypes' order. "*" sends them all.
func missingEvents(sent []string) []string {
	on := map[string]bool{}
	for _, e := range sent {
		if e == "*" {
			return nil
		}
		on[e] = true
	}
	var out []string
	for _, e := range EventTypes() {
		if !on[e] {
			out = append(out, e)
		}
	}
	return out
}
