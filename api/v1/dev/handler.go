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

// Package dev is what the development stand-in for the payment provider
// answers for a customer's bank: a payment the bank wants the customer to
// approve, approved or refused, as a real bank asks in a window of its own
// over the Pay page. It is mounted only on a server run with
// BILLING_PROVIDER=dev, which production refuses, and needs no sign-in, as a
// bank's window needs none of BillCycle's: the client secret is the proof,
// and the page then asks the server what came of the payment, as it does
// after a real bank's window.
package dev

import (
	"github.com/billcycle/billcycle/services/payments/devpay"
)

// Handler serves the stand-in's bank.
type Handler struct {
	bank *devpay.Provider
}

// NewHandler returns the handler.
func NewHandler(p *devpay.Provider) *Handler {
	return &Handler{bank: p}
}

// authenticationRequest is the customer's answer in the stand-in's bank
// window: the client secret the payment's refusal gave the page, and whether
// they approve the payment.
type authenticationRequest struct {
	ClientSecret string `json:"client_secret"`
	Approve      bool   `json:"approve"`
}
