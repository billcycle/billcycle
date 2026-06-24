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

// The states of a saving under way (MethodSetup.Status): started, while the
// customer is away agreeing to it at the provider; saved, once the method is
// listed; failed, when the provider would not save it; and canceled, when the
// customer left without agreeing, or never came back before the provider let
// it lapse.
const (
	SetupStarted  = "started"
	SetupSaved    = "saved"
	SetupFailed   = "failed"
	SetupCanceled = "canceled"
)

// MethodSetup is a payment method being saved at a provider that keeps none
// of BillCycle's own details with it, as PayPal keeps none with its vault's
// setup tokens: BillCycle's record of whose saving it is, made before the
// customer is sent to agree to it. The customer comes back with
// BillCycle's reference for it, and the saving is finished only for the
// customer whose row it is, so that a reference is never enough to save a
// method to anybody else.
//
// It carries across the trip to the provider what the customer chose before
// they left, which may come back in another tab: whether autopay is to
// charge the method once it is saved, on which day, and the words they were
// shown. It is kept once the saving ends, as the record of what came of it.
type MethodSetup struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_method_setups_customer_id"`
	// Provider is the provider the method is saved at, by its name.
	Provider string `gorm:"column:provider;size:16;not null"`
	// Reference is BillCycle's own for the saving, which the address the
	// provider sends the customer back to carries, and the request's
	// idempotency key there.
	Reference string `gorm:"column:reference;size:64;not null;uniqueIndex:idx_method_setups_reference"`
	// ProviderSetup is the provider's ID for the saving (PayPal's setup
	// token), "" until the provider has answered.
	ProviderSetup string `gorm:"column:provider_setup;size:255;not null;default:'';index:idx_method_setups_provider_setup"`
	// Kind is the way to pay being saved (MethodPayPal).
	Kind string `gorm:"column:kind;size:16;not null"`
	// Status is one of the states above, and MethodID the method listed,
	// once it is saved.
	Status   string  `gorm:"column:status;size:16;not null"`
	MethodID *uint64 `gorm:"column:method_id"`
	// Autopay is whether the customer chose for autopay to charge the method
	// once it is saved, ChargeOn the day it is to charge each invoice (one
	// of the ChargeOn days), Words what they were shown and agree to, and
	// From the address they agreed from, as an autopay agreement keeps them.
	Autopay  bool   `gorm:"column:autopay;not null;default:false"`
	ChargeOn string `gorm:"column:charge_on;size:8;not null;default:''"`
	Words    string `gorm:"column:words;type:text;not null"`
	From     string `gorm:"column:from_address;size:64;not null;default:''"`
	// BackTo is the portal's page the provider sends the customer back to,
	// which the server chose: never an address the browser gave.
	BackTo    string    `gorm:"column:back_to;size:255;not null"`
	CreatedAt time.Time `gorm:"column:created_at;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

// TableName is the method_setups table.
func (MethodSetup) TableName() string { return "method_setups" }
