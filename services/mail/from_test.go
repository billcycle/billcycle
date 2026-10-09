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

package mail

import (
	"net/mail"
	"testing"

	"github.com/billcycle/billcycle/config"
)

// The email that tells staff a customer cancelled goes from BillCycle, by
// name, at the address email goes from, to the business's billing, as the
// drawing has it: so it is shown while it waits and before it is queued,
// sent, recorded, and tried from Settings › Email templates. Every other
// email goes from the name Sending mail gives, and one with no address to go
// from is from nobody.
func TestTheCancellationGoesToStaffFromBillCycle(t *testing.T) {
	h := newHarness(t)
	s := h.service(config.MailSMTP)
	billcycle := mail.Address{Name: "BillCycle", Address: "billing@fjord.example"}
	staff := Message{
		Template: TemplateSubscriptionCancelledStaff,
		To:       mail.Address{Name: "Fjord Works billing", Address: "billing@fjord.example"},
		Params:   samples[TemplateSubscriptionCancelledStaff],
	}

	coming, err := s.Preview(t.Context(), staff, nil)
	if err != nil || coming.FromName != billcycle.Name || coming.FromAddress != billcycle.Address {
		t.Fatalf("before it is queued, from %q <%s>, %v", coming.FromName, coming.FromAddress, err)
	}
	id := h.queue(staff)
	waiting, err := s.Message(t.Context(), id)
	if err != nil || waiting.FromName != billcycle.Name || waiting.FromAddress != billcycle.Address {
		t.Fatalf("waiting, from %q <%s>, %v", waiting.FromName, waiting.FromAddress, err)
	}

	h.run()
	if got := h.sender.sent[len(h.sender.sent)-1]; got.From != billcycle || got.To != staff.To {
		t.Fatalf("sent from %v to %v", got.From, got.To)
	}
	if e := h.email(id); e.FromName != billcycle.Name || e.FromAddress != billcycle.Address {
		t.Fatalf("recorded from %q <%s>", e.FromName, e.FromAddress)
	}

	tried, err := h.templates().Test(t.Context(), sam, "sam@fjord.example", TemplateSubscriptionCancelledStaff, "en",
		Draft{Subject: "{{customer.name}} cancelled", HTML: "<p>{{subscription.name}}</p>"}, 0)
	if err != nil || !tried.Sent {
		t.Fatalf("Test = %+v, %v", tried, err)
	}
	if got := h.sender.sent[len(h.sender.sent)-1]; got.From != billcycle {
		t.Fatalf("tried from %v", got.From)
	}

	other := h.queue(test())
	h.run()
	if e := h.email(other); e.FromName != "Fjord Works" || e.FromAddress != "billing@fjord.example" {
		t.Fatalf("another email from %q <%s>", e.FromName, e.FromAddress)
	}
	if got := fromFor(mail.Address{}, TemplateSubscriptionCancelledStaff); got != (mail.Address{}) {
		t.Fatalf("with no address to go from, from %v", got)
	}
}
