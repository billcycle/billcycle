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

// How a customer agreed to autopay (AutopayAgreement.How): in the portal, or
// by reading back to staff the support code BillCycle emailed them.
const (
	AgreedInPortal = "portal"
	AgreedByCode   = "support_code"
)

// AutopayAgreement is a customer's agreement that autopay may charge a saved
// card or bank account for their subscriptions' invoices: the words they
// were shown, word for word, with the day, the method, the charge day and who
// agreed. It is the business's record of the customer's say-so, so it is
// kept as it was given and never changed, only ended: when autopay is turned
// off, or another agreement takes its place (another method, another charge
// day). A customer has at most one that has not ended.
type AutopayAgreement struct {
	ID         uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	CustomerID uint64 `gorm:"column:customer_id;not null;index:idx_autopay_agreements_customer_id"`
	// MethodID is the saved method it lets autopay charge, and Method what
	// it was shown as ("Visa ••4242"), which the agreement goes on saying
	// once the method is removed.
	MethodID uint64 `gorm:"column:method_id;not null"`
	Method   string `gorm:"column:method;size:128;not null"`
	// ChargeOn is the day it charges each invoice, one of the ChargeOn days,
	// as the customer chose it, or as Settings › Autopay fixed it then.
	ChargeOn string `gorm:"column:charge_on;size:8;not null"`
	// Words are what the customer was shown and agreed to, paragraphs
	// separated by a blank line.
	Words string `gorm:"column:words;type:text;not null"`
	// How is one of the ways above. AgreedBy is who agreed, as they were
	// named then: the customer's contact in the portal, or, with a support
	// code, the member of staff the customer read it to. From is the
	// address the agreement came from.
	How      string    `gorm:"column:how;size:16;not null"`
	AgreedBy string    `gorm:"column:agreed_by;size:255;not null"`
	From     string    `gorm:"column:from_address;size:64;not null;default:''"`
	AgreedAt time.Time `gorm:"column:agreed_at;not null"`
	// EndedAt is when it stopped holding, and EndedBy who ended it, as they
	// were named then; nil and "" while it holds.
	EndedAt *time.Time `gorm:"column:ended_at"`
	EndedBy string     `gorm:"column:ended_by;size:255;not null;default:''"`
	// PausedToldAt is when the customer was emailed that autopay is paused,
	// as Settings keeps it from the method this lets it charge, which stays
	// saved: nil until they are, and again once autopay charges it.
	PausedToldAt *time.Time `gorm:"column:paused_told_at"`
}

// TableName is the autopay_agreements table.
func (AutopayAgreement) TableName() string { return "autopay_agreements" }
