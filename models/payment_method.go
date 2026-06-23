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

package models

import "time"

// PaymentMethod is a card, a bank account or a PayPal account a customer
// saved in the portal, to pay with again without typing it in or signing in
// to PayPal. The payment provider keeps the card or the account itself;
// BillCycle keeps the provider's ID for it, to pay with, and as much of it as
// is ever shown, as a payment keeps what it was paid with.
//
// A method removed is deleted: the payments it made keep their own record
// of it, and Activity says who removed it and when.
type PaymentMethod struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_payment_methods_customer_id"`
	// Provider is the payment provider that keeps it, by its name, and
	// ProviderMethod the provider's ID for it (Stripe's pm_…), which its
	// events name it by. A method is saved once: the browser coming back from
	// the bank's approval twice saves it once.
	Provider       string `gorm:"column:provider;size:16;not null;uniqueIndex:idx_payment_methods_method,priority:1"`
	ProviderMethod string `gorm:"column:provider_method;size:191;not null;uniqueIndex:idx_payment_methods_method,priority:2"`
	// ProviderCustomer is the provider's customer it is saved to, which a
	// payment with it is made for.
	ProviderCustomer string `gorm:"column:provider_customer;size:255;not null"`
	// Kind is a card, a bank account or a PayPal account (MethodCard,
	// MethodBankAccount, MethodPayPal).
	Kind string `gorm:"column:kind;size:16;not null"`
	// CardBrand, BankName and Last4 are what the method is shown as ("Visa
	// ••4242", "Ledyard Bank ••3307"), as a payment's are; ExpMonth and
	// ExpYear are when a card runs out, and 0 for a bank account.
	CardBrand string `gorm:"column:card_brand;size:32;not null;default:''"`
	BankName  string `gorm:"column:bank_name;size:100;not null;default:''"`
	Last4     string `gorm:"column:last4;size:4;not null;default:''"`
	ExpMonth  int    `gorm:"column:exp_month;not null;default:0"`
	ExpYear   int    `gorm:"column:exp_year;not null;default:0"`
	// SavedBy is who saved it, as they were named then: staff are told who
	// gave it, since only the customer can.
	SavedBy   string    `gorm:"column:saved_by;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	// RemindedFor is the month of the expiry its customer was last reminded
	// of, as 2006-01, and "" before any: a card is reminded once that it is
	// about to run out, and once more should the provider give it a new
	// expiry, as card networks do with many a reissued card.
	RemindedFor string `gorm:"column:reminded_for;size:7;not null;default:''"`
	// PayerEmail is the address of a PayPal account, which it is shown by
	// ("stay@blueheroninn.example · saved Dec 3"), as a card is by its brand
	// and last four digits. "" for a card or a bank account.
	PayerEmail string `gorm:"column:payer_email;size:255;not null;default:''"`
}

// TableName is the payment_methods table.
func (PaymentMethod) TableName() string { return "payment_methods" }

// ExpiredBy reports whether the card has run out by day, kept as
// 2006-01-02: a card works to the end of the month it expires in. A bank
// account, and a card whose expiry is not known, never runs out.
func (m PaymentMethod) ExpiredBy(day string) bool {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil || m.ExpYear == 0 || m.ExpMonth == 0 {
		return false
	}
	return m.ExpYear < d.Year() || (m.ExpYear == d.Year() && m.ExpMonth < int(d.Month()))
}
