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

package migrations

import (
	"fmt"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// baselineTables is every table in the initial schema, each beside the ones
// it is read with. No table declares a foreign key, on purpose (each model
// says why), so the order is for the reader, not for the database.
func baselineTables() []any {
	return []any{
		// What an Admin changed from its default (services/settings).
		&models.Setting{},
		// The files BillCycle keeps: the brand's pictures Settings › Branding
		// names, the proof of an approval and a certificate's copy
		// (services/files).
		&models.StoredFile{},
		// Who did what, written with each change it describes
		// (services/audit).
		&models.Activity{},
		// Who signs in to admin, and the browsers they are signed in on
		// (services/staff).
		&models.Staff{},
		&models.StaffSession{},
		// Links emailed to choose a new password (services/staff).
		&models.PasswordReset{},
		// The backup codes that let staff in when their authenticator app is not
		// at hand, each used once (services/staff).
		&models.BackupCode{},
		// Every email sent, from the outbox to the mail server, and each try
		// (services/mail).
		&models.Email{},
		&models.EmailAttempt{},
		// The templates staff wrote for emails, which take the place of
		// BillCycle's own, one for each kind and language (services/mail).
		&models.EmailTemplate{},
		// How each worker last fared, for Settings › Server (services/jobs).
		&models.JobRun{},
		// Each customer, and what staff wrote down about them
		// (services/customers).
		&models.Customer{},
		&models.CustomerNote{},
		// Who signs in to the portal, or is sent its emails, once for every
		// customer they belong to, and their place at each: a customer's
		// contact is always one of its people (services/people).
		&models.Person{},
		&models.Membership{},
		// Fields of the business's own on customers, invoices, quotes and
		// payments, and what each record holds in them
		// (services/customfields).
		&models.CustomField{},
		&models.CustomValue{},
		// Sales tax: the states the business collects it in, each state's
		// rates over time and the rates its towns add, and the named rates of
		// the one-rate way (services/taxes).
		&models.TaxRegion{},
		&models.TaxRegionRate{},
		&models.TaxLocalRate{},
		&models.TaxRate{},
		// The price list (services/products).
		&models.Product{},
		// The counters documents are numbered by, which start empty: a kind's
		// row is made when its first number is given or raised
		// (services/counters).
		&models.Counter{},
		// Invoices, their lines, and the tax on them (services/invoices).
		&models.Invoice{},
		&models.InvoiceLine{},
		&models.InvoiceTax{},
		// The late fees added to invoices that stayed unpaid, those removed
		// kept (services/invoices).
		&models.LateFee{},
		// The links that open one document without signing in
		// (services/links).
		&models.DocumentLink{},
		// Drafts to be sent later, each with the email it goes with: a table of
		// its own rather than columns on invoices, as a send waits a while and
		// is then gone (services/invoices).
		&models.ScheduledSend{},
		// Where customers are signed in to the portal, and the links emailed
		// to sign them in (services/portal).
		&models.PortalSession{},
		&models.SignInLink{},
		// Money that came in from customers, and how much of each payment
		// went to each invoice (services/payments).
		&models.Payment{},
		&models.PaymentAllocation{},
		// Money given back from payments, and how much of each refund came
		// off each invoice (services/payments).
		&models.Refund{},
		&models.RefundAllocation{},
		// Credit given back against what customers were billed, the tax on
		// it, and how much of each credit note went to each invoice
		// (services/creditnotes; services/payments spends the credit).
		&models.CreditNote{},
		&models.CreditNoteTax{},
		&models.CreditNoteAllocation{},
		// Each statement emailed to a customer, as they were sent it
		// (services/invoices).
		&models.Statement{},
		// Each try at paying online, and the invoices it was for: written
		// before the payment provider is asked, and a payment once it is paid
		// (services/payments).
		&models.PaymentTry{},
		&models.PaymentTryInvoice{},
		// What the payment provider told BillCycle, kept once each and applied
		// by a worker, and each try at applying one (services/payments).
		&models.PaymentEvent{},
		&models.PaymentEventTry{},
		// The cards, bank accounts and PayPal accounts customers saved, to pay
		// with again, and the savings under way at a provider that keeps none
		// of BillCycle's own details with them (services/payments).
		&models.PaymentMethod{},
		&models.MethodSetup{},
		// Invoices made on a schedule, and the lines each bills
		// (services/subscriptions).
		&models.Subscription{},
		&models.SubscriptionLine{},
		// Each change to what a subscription adds to monthly recurring, by
		// the day it happened, which Reports › Monthly recurring adds up
		// (services/subscriptions).
		&models.SubscriptionChange{},
		// What each customer agreed to when they turned autopay on
		// (services/payments).
		&models.AutopayAgreement{},
		// The codes customers read back to staff to turn autopay on
		// (services/payments).
		&models.SupportCode{},
		// Work offered to customers before it is billed, its lines, billed
		// once or every month, and the tax on those billed once
		// (services/quotes).
		&models.Quote{},
		&models.QuoteLine{},
		&models.QuoteTax{},
		// A customer's answer to a quote (services/quotes).
		&models.QuoteDecision{},
		// Work done for customers, billed by the hour or at a fixed price, and
		// the business's own; what there is to do on each, and the
		// milestones a fixed price is paid in (services/projects).
		&models.Project{},
		&models.ProjectTask{},
		&models.ProjectMilestone{},
		// The time staff log, on a project or on none, and the timers
		// running, one a person (services/timekeeping).
		&models.TimeEntry{},
		&models.Timer{},
		// Records brought in from a file in one go: each import, the rows
		// it wrote, which undo removes, and the file it reads, kept in
		// parts until it is imported or given up (services/imports).
		&models.Import{},
		&models.ImportRow{},
		&models.FilePart{},
		// The paths the system a business moved from emailed its invoices
		// and quotes at, which an import keeps, as hashes, beside the
		// document links they lead to (services/earlier).
		&models.EarlierLink{},
		// Everything BillCycle holds, or a period of it for the
		// accountant, made in the background and kept a day, its file in
		// parts beside it (services/exports).
		&models.Export{},
	}
}

// m0001Baseline creates the initial schema.
//
// Until the first release this migration may be edited freely: it is the
// whole schema, and a change to the schema is a change here. A development
// database made before such an edit is refused at startup by Verify, naming
// what it lacks, and is made again. From the first tag onwards it has run
// somewhere and is frozen: every later change is a new
// NNNN_short_description.go appended to All().
func m0001Baseline() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "0001_baseline",

		Migrate: func(tx *gorm.DB) error {
			// Table options are pinned on MySQL and MariaDB. Left to the
			// server's defaults, the character set depends on how the engine
			// was configured — and utf8mb3, which older installations still
			// default to, silently truncates anything outside the basic plane.
			if tx.Dialector.Name() == "mysql" {
				tx = tx.Set("gorm:table_options",
					"ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci")
			}

			for _, table := range baselineTables() {
				// Skipped rather than failed, so this is safe to re-run against
				// a database where a previous attempt got part way.
				if tx.Migrator().HasTable(table) {
					continue
				}
				if err := tx.Migrator().CreateTable(table); err != nil {
					return fmt.Errorf("create table for %T: %w", table, err)
				}
			}
			return nil
		},

		Rollback: func(tx *gorm.DB) error {
			// Reverse order, so a table is dropped before whatever it points at.
			tables := baselineTables()
			for i := len(tables) - 1; i >= 0; i-- {
				if !tx.Migrator().HasTable(tables[i]) {
					continue
				}
				if err := tx.Migrator().DropTable(tables[i]); err != nil {
					return fmt.Errorf("drop table for %T: %w", tables[i], err)
				}
			}
			return nil
		},
	}
}
