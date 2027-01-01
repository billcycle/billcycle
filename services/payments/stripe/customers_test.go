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

package stripe_test

import (
	"context"
	"net/http"
	"net/url"
	"testing"

	"github.com/billcycle/billcycle/services/payments/provider"
)

func TestSaveCustomer(t *testing.T) {
	customer := answer(map[string]any{"id": "cus_1", "object": "customer"})
	tests := []struct {
		name   string
		in     provider.Customer
		path   string
		answer func(url.Values) (int, any)
		sent   map[string]string
		absent []string
		key    string
		err    error
	}{
		{"made", provider.Customer{Email: "jo@example.com", Name: "Jo Bloggs", Reference: "kestrel-law"},
			"/v1/customers", customer,
			map[string]string{"email": "jo@example.com", "name": "Jo Bloggs", "metadata[billcycle_customer]": "kestrel-law"},
			nil, "customer:kestrel-law", nil},
		{"made with no name", provider.Customer{Email: "jo@example.com", Reference: "harbor-pine"},
			"/v1/customers", customer,
			map[string]string{"email": "jo@example.com", "metadata[billcycle_customer]": "harbor-pine"},
			[]string{"name"}, "customer:harbor-pine", nil},
		{"brought up to date", provider.Customer{ID: "cus_1", Email: "jo@example.org", Reference: "kestrel-law"},
			"/v1/customers/cus_1", customer,
			map[string]string{"email": "jo@example.org", "metadata[billcycle_customer]": "kestrel-law"},
			[]string{"name"}, "", nil},
		{"renamed", provider.Customer{ID: "cus_1", Email: "jo@example.org", Name: "Jo Bloggs"},
			"/v1/customers/cus_1", customer,
			map[string]string{"email": "jo@example.org", "name": "Jo Bloggs"},
			[]string{"metadata[billcycle_customer]"}, "", nil},
		{"deleted in the dashboard", provider.Customer{ID: "cus_1", Email: "jo@example.com"},
			"/v1/customers/cus_1", answer(map[string]any{"id": "cus_1", "object": "customer", "deleted": true}),
			nil, nil, "", provider.ErrNotFound},
		{"gone", provider.Customer{ID: "cus_1", Email: "jo@example.com"},
			"/v1/customers/cus_1", stripeError(http.StatusNotFound, "invalid_request_error", "resource_missing", "No such customer", nil),
			nil, nil, "", provider.ErrNotFound},
		{"Stripe failing", provider.Customer{Email: "jo@example.com", Reference: "kestrel-law"},
			"/v1/customers", stripeError(http.StatusBadGateway, "api_error", "", "down", nil),
			nil, nil, "", provider.ErrUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, f := newProvider(t, "")
			f.on(http.MethodPost, tt.path, tt.answer)
			id, err := p.SaveCustomer(context.Background(), tt.in)
			if tt.err != nil {
				wantErr(t, err, tt.err)
				return
			}
			if err != nil || id != "cus_1" {
				t.Fatalf("SaveCustomer = %q, %v", id, err)
			}
			sent := f.last(http.MethodPost, tt.path)
			wantForm(t, sent.form, tt.sent, tt.absent)
			if tt.key != "" && sent.header.Get("Idempotency-Key") != tt.key {
				t.Fatalf("Idempotency-Key = %q, want %q", sent.header.Get("Idempotency-Key"), tt.key)
			}
		})
	}
	t.Run("not an ID", func(t *testing.T) {
		p, f := newProvider(t, "")
		_, err := p.SaveCustomer(context.Background(), provider.Customer{ID: "cus_1/x"})
		wantErr(t, err, provider.ErrNotFound)
		if f.requests() != 0 {
			t.Fatalf("%d requests sent", f.requests())
		}
	})
}
