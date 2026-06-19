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

// Package webhooks takes in the events a payment provider sends: that a
// payment went through after the page that made it closed, that money went
// back in the provider's own dashboard, or that a card holder's bank, or a
// PayPal payer, disputed a payment. It needs no sign-in, as the provider has
// none of BillCycle's: the signature on each event is the proof, which the
// payments service checks on the body as it came, before anything else reads
// it.
package webhooks

import (
	"context"
	"io"
	"net/http"
)

// Receiver keeps an event the provider called name sent (payments.Receive).
type Receiver interface {
	Receive(ctx context.Context, name string, header http.Header, body io.Reader) error
}

// Handler serves the provider's events.
type Handler struct {
	events Receiver
}

// NewHandler returns the handler.
func NewHandler(r Receiver) *Handler {
	return &Handler{events: r}
}
