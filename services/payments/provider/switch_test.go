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

package provider_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/services/payments/provider"
)

// counting is a provider that answers every call with nothing, and counts
// the calls it was asked, by the method's name.
type counting struct{ calls map[string]int }

var _ provider.Provider = (*counting)(nil)

func (c *counting) call(name string) { c.calls[name]++ }

func (c *counting) Name() string           { return "counting" }
func (c *counting) PublishableKey() string { return "pk_test_counting" }
func (c *counting) SaveCustomer(context.Context, provider.Customer) (string, error) {
	c.call("SaveCustomer")
	return "cus_1", nil
}
func (c *counting) Pay(context.Context, provider.Request) (provider.Result, error) {
	c.call("Pay")
	return provider.Result{ID: "pi_1"}, nil
}
func (c *counting) Payment(context.Context, string) (provider.Result, error) {
	c.call("Payment")
	return provider.Result{ID: "pi_1"}, nil
}
func (c *counting) Complete(context.Context, string) (provider.Result, error) {
	c.call("Complete")
	return provider.Result{ID: "pi_1"}, nil
}
func (c *counting) CancelPayment(context.Context, string) error { c.call("CancelPayment"); return nil }
func (c *counting) SaveMethod(context.Context, provider.SetupRequest) (provider.Setup, error) {
	c.call("SaveMethod")
	return provider.Setup{ID: "seti_1"}, nil
}
func (c *counting) Setup(context.Context, string) (provider.Setup, error) {
	c.call("Setup")
	return provider.Setup{ID: "seti_1"}, nil
}
func (c *counting) CompleteSetup(context.Context, string) (provider.Setup, error) {
	c.call("CompleteSetup")
	return provider.Setup{ID: "seti_1"}, nil
}
func (c *counting) Card(context.Context, string) (provider.Card, error) {
	c.call("Card")
	return provider.Card{Last4: "4242"}, nil
}
func (c *counting) RemoveMethod(context.Context, string) error { c.call("RemoveMethod"); return nil }
func (c *counting) Refund(context.Context, provider.RefundRequest) (provider.Refund, error) {
	c.call("Refund")
	return provider.Refund{ID: "re_1"}, nil
}
func (c *counting) Charge(context.Context, string) (provider.Charge, error) {
	c.call("Charge")
	return provider.Charge{ID: "ch_1"}, nil
}
func (c *counting) VerifyWebhook(context.Context, http.Header, []byte) error {
	c.call("VerifyWebhook")
	return nil
}
func (c *counting) ParseEvent([]byte) (provider.Event, error) {
	c.call("ParseEvent")
	return provider.Event{ID: "evt_1"}, nil
}
func (c *counting) Events(context.Context, time.Time, time.Time) ([][]byte, error) {
	c.call("Events")
	return [][]byte{[]byte("{}")}, nil
}
func (c *counting) DashboardURL(kind, id string) string {
	return "https://dashboard.test/" + kind + "/" + id
}

// switchCalls are every call a payment provider takes, made through a switch,
// each answering only its error.
func switchCalls(ctx context.Context) []struct {
	name string
	call func(sw *provider.Switch) error
} {
	at := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	return []struct {
		name string
		call func(sw *provider.Switch) error
	}{
		{"SaveCustomer", func(sw *provider.Switch) error {
			_, err := sw.SaveCustomer(ctx, provider.Customer{Email: "jo@example.com", Reference: "kestrel-law"})
			return err
		}},
		{"Pay", func(sw *provider.Switch) error {
			_, err := sw.Pay(ctx, provider.Request{Reference: "pay_1", Amount: 999, Currency: "usd", ConfirmationToken: "ctok_1"})
			return err
		}},
		{"Payment", func(sw *provider.Switch) error { _, err := sw.Payment(ctx, "pi_1"); return err }},
		{"Complete", func(sw *provider.Switch) error { _, err := sw.Complete(ctx, "pi_1"); return err }},
		{"CancelPayment", func(sw *provider.Switch) error { return sw.CancelPayment(ctx, "pi_1") }},
		{"SaveMethod", func(sw *provider.Switch) error {
			_, err := sw.SaveMethod(ctx, provider.SetupRequest{Customer: "cus_1", ConfirmationToken: "ctok_1"})
			return err
		}},
		{"Setup", func(sw *provider.Switch) error { _, err := sw.Setup(ctx, "seti_1"); return err }},
		{"CompleteSetup", func(sw *provider.Switch) error { _, err := sw.CompleteSetup(ctx, "seti_1"); return err }},
		{"Card", func(sw *provider.Switch) error { _, err := sw.Card(ctx, "pm_1"); return err }},
		{"RemoveMethod", func(sw *provider.Switch) error { return sw.RemoveMethod(ctx, "pm_1") }},
		{"Refund", func(sw *provider.Switch) error {
			_, err := sw.Refund(ctx, provider.RefundRequest{PaymentID: "pi_1"})
			return err
		}},
		{"Charge", func(sw *provider.Switch) error { _, err := sw.Charge(ctx, "ch_1"); return err }},
		{"VerifyWebhook", func(sw *provider.Switch) error { return sw.VerifyWebhook(ctx, http.Header{}, []byte("{}")) }},
		{"ParseEvent", func(sw *provider.Switch) error { _, err := sw.ParseEvent([]byte("{}")); return err }},
		{"Events", func(sw *provider.Switch) error { _, err := sw.Events(ctx, at, at.Add(time.Hour)); return err }},
	}
}

// TestSwitchWithNoProvider: until a provider is set, which for Stripe is
// until its keys are, the switch keeps its name and answers every call as
// the provider being unavailable, which is what tells a payment event to come
// back later and a customer to try again in a minute.
func TestSwitchWithNoProvider(t *testing.T) {
	sw := provider.NewSwitch("stripe", nil)
	if sw.Ready() || sw.Name() != "stripe" || sw.PublishableKey() != "" || sw.DashboardURL(provider.LinkPayment, "pi_1") != "" {
		t.Errorf("ready %v, name %q, key %q", sw.Ready(), sw.Name(), sw.PublishableKey())
	}
	for _, tc := range switchCalls(context.Background()) {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(sw); !errors.Is(err, provider.ErrUnavailable) {
				t.Errorf("err = %v, want provider.ErrUnavailable", err)
			}
		})
	}
}

// TestSwitchPassesCallsOn: with a provider set, every call reaches it, the
// switch keeping the name it was made with whatever the provider calls
// itself; taken out again, the calls stop.
func TestSwitchPassesCallsOn(t *testing.T) {
	p := &counting{calls: map[string]int{}}
	sw := provider.NewSwitch("stripe", nil)
	sw.Set(p)
	if !sw.Ready() || sw.Name() != "stripe" || sw.PublishableKey() != "pk_test_counting" {
		t.Fatalf("ready %v, name %q, key %q", sw.Ready(), sw.Name(), sw.PublishableKey())
	}
	if got := sw.DashboardURL(provider.LinkPayment, "pi_1"); got != "https://dashboard.test/payment/pi_1" {
		t.Errorf("DashboardURL = %q", got)
	}
	for _, tc := range switchCalls(context.Background()) {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(sw); err != nil {
				t.Errorf("err = %v", err)
			}
			if p.calls[tc.name] != 1 {
				t.Errorf("%s reached the provider %d times, want once", tc.name, p.calls[tc.name])
			}
		})
	}
	sw.Set(nil)
	if sw.Ready() {
		t.Error("ready with the provider taken out")
	}
	if _, err := sw.Payment(context.Background(), "pi_1"); !errors.Is(err, provider.ErrUnavailable) || p.calls["Payment"] != 1 {
		t.Errorf("after it was taken out: %v, and the provider was asked %d times", err, p.calls["Payment"])
	}
}
