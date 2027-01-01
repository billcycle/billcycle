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

import "github.com/billcycle/billcycle/models"

// A server takes payments online through a provider for each way to pay: cards
// and bank accounts through one, and PayPal accounts through another, each in
// force once its keys are saved. Every payment, try, saved method and event
// keeps the name of the provider it came through. So what is new goes through
// the provider of its way to pay (through), and what exists goes back to its
// own (named), never to another, which would know nothing of it.

// through is the payment provider a payment or a saving made with method goes
// through: the card provider for a card or a bank account, and PayPal for a
// PayPal account. It is nil for a way no provider takes, as one paid by hand
// is, or whose provider this server has none of.
func (s *Service) through(method string) Online {
	switch method {
	case models.MethodCard, models.MethodBankAccount:
		return s.cards
	case models.MethodPayPal:
		return s.paypal
	}
	return nil
}

// named is the payment provider called name, which a payment, try, saved
// method or event came through. It is nil when this server takes no payments
// through it: one it took payments through before it moved to another, say.
func (s *Service) named(name string) Online {
	for _, p := range s.providers {
		if p.Name() == name {
			return p
		}
	}
	return nil
}

// ProviderNames are the names of the payment providers this server takes
// payments through, the card provider's first, whether or not each has its
// keys yet. Settings › Server and Payment events say how each one's events
// stand, and customers' saved methods are of these alone.
func (s *Service) ProviderNames() []string {
	out := make([]string, 0, len(s.providers))
	for _, p := range s.providers {
		out = append(out, p.Name())
	}
	return out
}

// ProviderReady reports whether the provider called name takes payments
// now, its keys saved. The settings' side nav dots Payments by the events
// of those that do alone.
func (s *Service) ProviderReady(name string) bool { return ready(s.named(name)) }

// ready reports whether p takes payments now: a provider this server has,
// with its keys saved.
func ready(p Online) bool { return p != nil && p.Ready() }
