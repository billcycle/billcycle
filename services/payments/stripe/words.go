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

package stripe

import "github.com/billcycle/billcycle/apierr"

// What Stripe tells a customer whose card, or whose bank, did not pay. A try
// keeps what it said, which the emails and pages quote; these are the ones
// known, so that each is quoted in the language of whoever reads it
// (apierr.Retold). Anything else Stripe says is quoted as it said it.
var _ = []apierr.Phrase{
	"Your card was declined.",
	"Your card has insufficient funds.",
	"Your card has expired.",
	"Your card's security code is incorrect.",
	"Your card's security code is invalid.",
	"Your card number is incorrect.",
	"Your card number is invalid.",
	"Your card's expiration month is invalid.",
	"Your card's expiration year is invalid.",
	"Your card's expiration date is incorrect.",
	"The zip code you supplied failed validation.",
	"Your card does not support this type of purchase.",
	"Your card is not supported.",
	"Your card was declined. This transaction requires authentication.",
	"Your card was declined for making repeated attempts too frequently or exceeding its amount limit.",
	"An error occurred while processing your card. Try again in a little bit.",
	"An error occurred while processing your card. Please try again in a little bit.",
	"We are unable to authenticate your payment method. Please choose a different payment method and try again.",
	"The customer's bank account has been closed.",
	"The customer's bank account could not be located.",
	"The customer's account has insufficient funds to cover this payment.",
	"The customer has notified their bank that this payment was unauthorized.",
}
