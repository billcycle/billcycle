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

package connect_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/services/settings"
)

// wire is Stripe and the site as the requests meant for them find them, with
// no network under them, so that the days between two looks pass at once.
type wire struct {
	mu sync.Mutex
	// apple is Apple Pay's status at the site's address, and down whether
	// Stripe cannot be reached.
	apple string
	down  bool
	// page is the site's answer to its own address: its status, and its
	// Permissions-Policy ("" for none). A status of 0 is no answer.
	page   int
	policy string
	// looks is how many times Stripe was asked for the address.
	looks int
	// during runs while Stripe is asked, once.
	during func()
}

func (w *wire) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	answer := func(status int, h http.Header, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if r.URL.Host == "billing.example.com" {
		if w.page == 0 || r.URL.Path != "/" {
			return nil, errors.New("no route to host")
		}
		h := http.Header{}
		if w.policy != "" {
			h.Set("Permissions-Policy", w.policy)
		}
		return answer(w.page, h, "<!doctype html>")
	}
	if during := w.during; during != nil {
		w.during = nil
		w.mu.Unlock()
		during()
		w.mu.Lock()
	}
	if w.down {
		return nil, errors.New("connection refused")
	}
	d := `{"id":"pmd_1","object":"payment_method_domain","domain_name":"billing.example.com","enabled":true,` +
		`"apple_pay":{"status":"` + w.apple + `"},"google_pay":{"status":"active"}}`
	h := http.Header{"Content-Type": {"application/json"}}
	switch r.Method + " " + r.URL.Path {
	case "GET /v1/payment_method_domains":
		w.looks++
		return answer(http.StatusOK, h, `{"object":"list","has_more":false,"data":[`+d+`]}`)
	case "POST /v1/payment_method_domains/pmd_1/validate":
		return answer(http.StatusOK, h, d)
	}
	return nil, errors.New("unexpected " + r.Method + " " + r.URL.Path)
}

func (w *wire) set(change func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	change()
}

func (w *wire) looked() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.looks
}

// onWire is the service with w under it, for a server at address.
func onWire(w *wire, address string) *connect.Service {
	client := &http.Client{Transport: w}
	return connect.New(provider.NewSwitch(connect.Stripe, nil), nil, address,
		connect.Options{Stripe: stripe.Options{URL: "https://api.stripe.test", HTTPClient: client}, Site: client}, logger())
}

// says is what is said of the wallets: "none" before anything is known.
func says(s *connect.Service) string {
	w := s.Wallets()
	switch {
	case w == nil:
		return "none"
	case w.Problem == "":
		return "on for " + w.Domain
	}
	return w.Problem
}

// Stripe is asked as its keys come into force, once a day while both wallets
// are on, and once an hour while one is not; it says nothing more once the
// keys have gone.
func TestTheWalletsAreSeenTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &wire{apple: "inactive"}
		s := onWire(w, publicURL)
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			s.Run(ctx)
			close(done)
		}()
		step := func(name string, looks int, want string) {
			t.Helper()
			synctest.Wait()
			if got := says(s); !strings.Contains(got, want) || w.looked() != looks {
				t.Fatalf("%s: %q after %d looks, want %q after %d", name, got, w.looked(), want, looks)
			}
		}
		step("no keys yet", 0, "none")
		s.Apply(settings.Values{Stripe: keys})
		step("keys saved", 1, "hasn’t turned on Apple Pay")

		w.set(func() { w.apple = "active" })
		time.Sleep(59 * time.Minute)
		step("within the hour", 1, "hasn’t turned on Apple Pay")
		time.Sleep(time.Minute)
		step("an hour on", 2, "on for billing.example.com")
		time.Sleep(23 * time.Hour)
		step("on, and left for the day", 2, "on for billing.example.com")

		// What Stripe said last stands while it does not answer.
		w.set(func() { w.down = true })
		time.Sleep(time.Hour)
		step("Stripe out of reach", 2, "on for billing.example.com")

		s.Apply(settings.Values{})
		step("the keys removed", 2, "none")
		w.set(func() { w.down = false })
		time.Sleep(48 * time.Hour)
		step("and nothing more asked", 2, "none")
		s.Apply(settings.Values{Stripe: keys})
		step("the keys back", 3, "on for billing.example.com")
		stop()
		<-done
	})
}

// Neither wallet opens on a page that is not https, nor at an address that is
// only a computer's own or its network's, so Stripe is asked for none there.
func TestWhereTheWalletsCanOpen(t *testing.T) {
	for address, want := range map[string]string{
		"https://billing.example.com":      "on for billing.example.com",
		"https://Billing.Example.com:8443": "on for billing.example.com",
		"http://billing.example.com":       "none",
		"https://localhost:8080":           "none",
		"https://10.0.0.5":                 "none",
		"https://[2001:db8::5]":            "none",
		"https://billing":                  "none",
		"https://billing.example.com:port": "none",
	} {
		t.Run(address, func(t *testing.T) {
			w := &wire{apple: "active"}
			s := onWire(w, address)
			s.Apply(settings.Values{Stripe: keys})
			s.CheckWallets(t.Context())
			if got := says(s); got != want || (w.looked() == 0) != (want == "none") {
				t.Fatalf("%q after %d looks, want %q", got, w.looked(), want)
			}
		})
	}
}

// Stripe may have both on and a proxy still keep them from opening, by a
// header the site's own address shows. Any answer but the page says nothing
// of the page's headers.
func TestAProxyThatTurnsPaymentsOff(t *testing.T) {
	const on, off = "on for billing.example.com", "a proxy in front of it adds it"
	tests := []struct {
		name   string
		page   int
		policy string
		want   string
	}{
		{"BillCycle's own header", http.StatusOK, "camera=(), microphone=(), geolocation=()", on},
		{"no header", http.StatusOK, "", on},
		{"payments off", http.StatusOK, "camera=(), payment=(), usb=()", off},
		{"for the site alone", http.StatusOK, "payment=(self)", off},
		{"for the site and Stripe", http.StatusOK, `payment=(self "https://js.stripe.com")`, on},
		{"for everybody", http.StatusOK, "payment=*", on},
		{"off, and then on", http.StatusOK, "payment=(), payment=*", on},
		{"a page that turns programs away", http.StatusForbidden, "payment=()", on},
		{"an address this server cannot reach", 0, "", on},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := &wire{apple: "active", page: tt.page, policy: tt.policy}
			s := onWire(w, publicURL)
			s.Apply(settings.Values{Stripe: keys})
			s.CheckWallets(t.Context())
			if got := says(s); !strings.Contains(got, tt.want) {
				t.Fatalf("says %q, want %q", got, tt.want)
			}
		})
	}
}

// A look that finds nothing leaves what is known: Stripe out of reach the
// first time is said, whoever asked having gone is not, and what the keys
// before these found is never said of these.
func TestAWalletsLookThatFails(t *testing.T) {
	t.Run("Stripe out of reach", func(t *testing.T) {
		s := onWire(&wire{down: true}, publicURL)
		s.Apply(settings.Values{Stripe: keys})
		s.CheckWallets(t.Context())
		if got := says(s); !strings.Contains(got, "tries again within the hour") {
			t.Fatalf("says %q", got)
		}
	})
	t.Run("whoever asked has gone", func(t *testing.T) {
		ctx, leave := context.WithCancel(t.Context())
		s := onWire(&wire{down: true, during: leave}, publicURL)
		s.Apply(settings.Values{Stripe: keys})
		s.CheckWallets(ctx)
		if got := says(s); got != "none" {
			t.Fatalf("says %q", got)
		}
	})
	t.Run("the keys change meanwhile", func(t *testing.T) {
		w := &wire{apple: "active"}
		s := onWire(w, publicURL)
		w.during = func() {
			s.Apply(settings.Values{Stripe: settings.Stripe{SecretKey: "sk_test_51Other", WebhookSecret: "whsec_Other"}})
		}
		s.Apply(settings.Values{Stripe: keys})
		s.CheckWallets(t.Context())
		if got := says(s); got != "none" || w.looked() != 1 {
			t.Fatalf("says %q after %d looks", got, w.looked())
		}
	})
}
