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

// Package activity reads the trail: everything staff, customers and BillCycle
// itself did, as services/audit wrote it, for the Activity page.
//
// It only reads. Each entry was written by the service that made the change,
// in the change's own transaction, and nothing changes or deletes one: the
// trail is worth something only because nobody can tidy it.
//
// Each action belongs to one area of the business, the page's What filter
// and the chip beside each entry, so that the two always agree. The areas are
// named here once, rather than worked out from the action's words.
package activity

import (
	"slices"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"
)

// The areas of the business an entry can be in, as the page names them.
const (
	// AreaSignIns is getting in: signing in, the passwords chosen to do it,
	// accounts locked against it, and somebody's own account.
	AreaSignIns = "sign_ins"
	// AreaSettings is everything under Settings, the team and taxes
	// included.
	AreaSettings = "settings"
	// AreaQuotes is the quotes, from the draft on.
	AreaQuotes = "quotes"
	// AreaInvoices is the invoices, from the draft to the sent invoice and
	// its links.
	AreaInvoices = "invoices"
	// AreaPayments is the money that came in from customers.
	AreaPayments = "payments"
	// AreaLateFees is the late fees added to invoices that stayed unpaid,
	// and those staff removed: what an invoice came to owe beyond what it
	// was sent for, which the page offers apart from the invoices.
	AreaLateFees = "late_fees"
	// AreaSubscriptions is the subscriptions: setting them up and changing
	// them.
	AreaSubscriptions = "subscriptions"
	// AreaAutopay is autopay, as the drawing offers it apart: a customer's
	// autopay turned on, moved, paused and turned off, the support code
	// staff send to turn it on, and its tries that were declined. A charge
	// that goes through is a payment, kept with the payments; a change to
	// its retry days is a setting, kept with the settings.
	AreaAutopay = "autopay"
	// AreaCreditNotes is the credit notes: issuing them, sending them,
	// refunding them and voiding them, and the shares of them an invoice
	// voided gave back. What of their credit invoices took is the payments'
	// news.
	AreaCreditNotes = "credit_notes"
	// AreaCustomers is the customers, and the notes staff keep about them.
	AreaCustomers = "customers"
	// AreaPortal is staff looking at the portal as a customer's contact sees
	// it.
	AreaPortal = "portal"
	// AreaProjects is the projects and the time staff log: starting a
	// project, changing it and marking it done, and logging, changing and
	// removing time, on a project or on none.
	AreaProjects = "projects"
	// AreaProducts is the price list.
	AreaProducts = "products"
	// AreaOther is an action no area names, which a test keeps from
	// happening; it is never offered as a filter.
	AreaOther = "other"
)

// areas are the areas in the order the page offers them.
var areas = []string{
	AreaSignIns, AreaSettings, AreaQuotes, AreaInvoices, AreaLateFees, AreaPayments, AreaSubscriptions, AreaAutopay,
	AreaCreditNotes, AreaCustomers, AreaPortal, AreaProjects, AreaProducts,
}

// actions are every action the trail records, by the area it is in. An
// action added anywhere in services/ without a line here fails
// TestEveryActionHasAnArea.
var actions = map[string]string{
	staff.ActionSignedIn:        AreaSignIns,
	staff.ActionLocked:          AreaSignIns,
	staff.ActionPasswordChosen:  AreaSignIns,
	staff.ActionPasswordChanged: AreaSignIns,
	staff.ActionPasswordReset:   AreaSignIns,
	staff.ActionResetSent:       AreaSignIns,
	staff.ActionSignedOutOthers: AreaSignIns,
	staff.ActionProfileChanged:  AreaSignIns,

	// The directory's people join the team, get their role from their
	// groups, and are turned away for having none, as they sign in.
	staff.ActionJoined:         AreaSignIns,
	staff.ActionRoleFromGroups: AreaSignIns,
	staff.ActionNoGroup:        AreaSignIns,

	// Somebody setting their own two-step sign-in up, at a sign-in or on a
	// new phone, and making themselves new backup codes.
	staff.ActionTwoStepSetUp:    AreaSignIns,
	staff.ActionBackupCodesMade: AreaSignIns,

	// A customer's contact choosing how they get into the portal, and staff
	// sending them a way in: the invitation, or a sign-in link. The link to
	// turn autopay on is such a way in, and stays here though it is about
	// autopay: an entry here, unlike one about the customer's records, does
	// not count as using a customer an import made (AboutRecords).
	portal.ActionPasswordSet:     AreaSignIns,
	portal.ActionPasswordRemoved: AreaSignIns,
	portal.ActionSignedOutOthers: AreaSignIns,
	portal.ActionInvited:         AreaSignIns,
	portal.ActionLinkSent:        AreaSignIns,
	portal.ActionAutopayLinkSent: AreaSignIns,

	// The team is changed in Settings › Team.
	staff.ActionAdded:        AreaSettings,
	staff.ActionRoleChanged:  AreaSettings,
	staff.ActionTemporarySet: AreaSettings,
	staff.ActionUnlocked:     AreaSettings,
	staff.ActionTurnedOff:    AreaSettings,
	staff.ActionTurnedOn:     AreaSettings,
	staff.ActionTwoStepReset: AreaSettings,
	settings.ActionChanged:   AreaSettings,
	mail.ActionTested:        AreaSettings,

	// Taxes are set in Settings › Taxes.
	taxes.ActionRegionAdded:   AreaSettings,
	taxes.ActionRegionChanged: AreaSettings,
	taxes.ActionRegionRate:    AreaSettings,
	taxes.ActionRegionRemoved: AreaSettings,
	taxes.ActionEURateReset:   AreaSettings,
	taxes.ActionRateAdded:     AreaSettings,
	taxes.ActionRateChanged:   AreaSettings,
	taxes.ActionRateRemoved:   AreaSettings,

	// The counts documents are numbered by are raised in Settings ›
	// Invoices & quotes.
	counters.ActionRaised: AreaSettings,

	// An import is made under Settings › Import & export, and its records
	// came from elsewhere: it is one entry, never one per record, as is
	// taking it back out.
	imports.ActionImported: AreaSettings,
	imports.ActionUndone:   AreaSettings,
	// An export is made there too, and takes nothing out but a copy, as
	// downloading it does.
	exports.ActionExported:   AreaSettings,
	exports.ActionDownloaded: AreaSettings,

	// Fields of the business's own are kept in Settings › Custom fields.
	customfields.ActionAdded:   AreaSettings,
	customfields.ActionChanged: AreaSettings,
	customfields.ActionRemoved: AreaSettings,

	// The emails' own templates are written in Settings › Email templates.
	mail.ActionTemplateChanged: AreaSettings,
	mail.ActionTemplateReset:   AreaSettings,

	payments.ActionRecorded:    AreaPayments,
	payments.ActionRefunded:    AreaPayments,
	payments.ActionPaidOnline:  AreaPayments,
	payments.ActionBankStarted: AreaPayments,
	payments.ActionCleared:     AreaPayments,
	payments.ActionReturned:    AreaPayments,
	payments.ActionDisputed:    AreaPayments,
	payments.ActionDisputeWon:  AreaPayments,
	// How else a dispute ended: an inquiry closed, a loss reversed, and a
	// loss BillCycle could not take off the payment.
	payments.ActionInquiryClosed:   AreaPayments,
	payments.ActionDisputeReversed: AreaPayments,
	payments.ActionDisputeOver:     AreaPayments,
	payments.ActionDisputeCurrency: AreaPayments,
	// Account credit applied is an entry about the invoice it paid, but it
	// is money that came in, so it is among the payments.
	payments.ActionCreditApplied: AreaPayments,
	// A card or a bank account a customer saved to pay with, and one taken
	// off, are kept with the payments they make.
	payments.ActionMethodSaved:   AreaPayments,
	payments.ActionMethodRemoved: AreaPayments,
	// Money marked to give back kept as account credit after all.
	payments.ActionKeptAsCredit: AreaPayments,
	// Autopay's tries, each about the invoice it charged: one declined, the
	// last declined and the invoice given up on, and staff asking the
	// customer for another card.
	payments.ActionAutopayDeclined: AreaAutopay,
	payments.ActionAutopayGaveUp:   AreaAutopay,
	payments.ActionAutopayAsked:    AreaAutopay,
	// Autopay turned on, moved to another method or day, paused when its
	// method went, and turned off are the customer's say over how they pay.
	payments.ActionAutopayOn:     AreaAutopay,
	payments.ActionAutopayMoved:  AreaAutopay,
	payments.ActionAutopayDay:    AreaAutopay,
	payments.ActionAutopayPaused: AreaAutopay,
	payments.ActionAutopayOff:    AreaAutopay,
	// A support code sent for the customer to read back is staff asking to
	// turn their autopay on, kept beside it.
	payments.ActionCodeSent: AreaAutopay,
	// A reminder that a saved card is about to expire is about the card,
	// whatever pays with it, so it is kept with the methods saved.
	payments.ActionExpiryReminded: AreaPayments,
	// Staff asking the customer for a payment method, from their page, is
	// kept with the methods they save.
	payments.ActionMethodAsked: AreaPayments,

	invoices.ActionDraftMade:    AreaInvoices,
	invoices.ActionDraftChanged: AreaInvoices,
	invoices.ActionDraftDeleted: AreaInvoices,
	invoices.ActionSent:         AreaInvoices,
	invoices.ActionSentAgain:    AreaInvoices,
	invoices.ActionVoided:       AreaInvoices,
	// A customer opening an invoice by its link, or asking for a fresh one,
	// is something that happened to the invoice, so it is filed with it.
	invoices.ActionViewed:      AreaInvoices,
	invoices.ActionLinkRenewed: AreaInvoices,
	invoices.ActionScheduled:   AreaInvoices,
	invoices.ActionUnscheduled: AreaInvoices,
	invoices.ActionNotSent:     AreaInvoices,
	invoices.ActionReminded:    AreaInvoices,
	// A late fee BillCycle added, and one staff removed.
	invoices.ActionLateFeeAdded:   AreaLateFees,
	invoices.ActionLateFeeRemoved: AreaLateFees,

	subscriptions.ActionMade:    AreaSubscriptions,
	subscriptions.ActionChanged: AreaSubscriptions,
	subscriptions.ActionEnded:   AreaSubscriptions,
	// Staff's actions on one subscription, and a pause BillCycle ends on
	// its day.
	subscriptions.ActionRanNow:     AreaSubscriptions,
	subscriptions.ActionStartedNow: AreaSubscriptions,
	subscriptions.ActionPaused:     AreaSubscriptions,
	subscriptions.ActionResumed:    AreaSubscriptions,
	subscriptions.ActionSkipped:    AreaSubscriptions,
	subscriptions.ActionStartMoved: AreaSubscriptions,
	subscriptions.ActionEndSet:     AreaSubscriptions,
	// A cancellation in the portal, its undoing by the customer or by staff
	// as the customer asked, and a change the customer asked staff for.
	subscriptions.ActionCancelled:   AreaSubscriptions,
	subscriptions.ActionKept:        AreaSubscriptions,
	subscriptions.ActionChangeAsked: AreaSubscriptions,
	// The morning's runs, one entry a pass: each invoice a run made is an
	// entry of its own among the invoices.
	subscriptions.ActionRan: AreaSubscriptions,

	quotes.ActionDraftMade:    AreaQuotes,
	quotes.ActionDraftChanged: AreaQuotes,
	quotes.ActionDraftDeleted: AreaQuotes,
	// A quote sent, sent again or given a new last day; its first view since
	// it was last sent; its reminder; and a fresh link its customer asked for.
	quotes.ActionSent:        AreaQuotes,
	quotes.ActionSentAgain:   AreaQuotes,
	quotes.ActionExtended:    AreaQuotes,
	quotes.ActionViewed:      AreaQuotes,
	quotes.ActionReminded:    AreaQuotes,
	quotes.ActionLinkRenewed: AreaQuotes,
	// A yes its customer gave staff, recorded for them.
	quotes.ActionApprovedFor: AreaQuotes,
	// A yes or a no its customer gave themselves, from the emailed link or
	// in the portal.
	quotes.ActionApproved: AreaQuotes,
	quotes.ActionDeclined: AreaQuotes,

	creditnotes.ActionIssued:   AreaCreditNotes,
	creditnotes.ActionSent:     AreaCreditNotes,
	creditnotes.ActionRefunded: AreaCreditNotes,
	creditnotes.ActionVoided:   AreaCreditNotes,
	// An invoice voided gives credit notes back their shares of it, which
	// is news of the credit notes.
	invoices.ActionNoteGivenBack: AreaCreditNotes,

	customers.ActionAdded:        AreaCustomers,
	customers.ActionChanged:      AreaCustomers,
	customers.ActionArchived:     AreaCustomers,
	customers.ActionRestored:     AreaCustomers,
	customers.ActionNoteAdded:    AreaCustomers,
	customers.ActionNotePinned:   AreaCustomers,
	customers.ActionNoteUnpinned: AreaCustomers,
	// A statement is of the whole account, so sending one is the customer's
	// news rather than any invoice's.
	invoices.ActionStatementSent: AreaCustomers,
	// A customer's people are the customer's news, whoever added them.
	customers.ActionPersonAdded:   AreaCustomers,
	customers.ActionPersonChanged: AreaCustomers,
	customers.ActionPersonRemoved: AreaCustomers,

	portal.ActionViewed: AreaPortal,
	// Every link in emails revoked at once is done from Settings › Customer
	// portal, and is about no customer in particular.
	portal.ActionLinksRevoked: AreaSettings,

	projects.ActionAdded:    AreaProjects,
	projects.ActionChanged:  AreaProjects,
	projects.ActionDone:     AreaProjects,
	projects.ActionReopened: AreaProjects,

	timekeeping.ActionLogged:  AreaProjects,
	timekeeping.ActionChanged: AreaProjects,
	timekeeping.ActionRemoved: AreaProjects,

	products.ActionAdded:    AreaProducts,
	products.ActionChanged:  AreaProducts,
	products.ActionArchived: AreaProducts,
	products.ActionRestored: AreaProducts,
}

// AreaOf is the area an action is in.
func AreaOf(action string) string {
	if area, ok := actions[action]; ok {
		return area
	}
	return AreaOther
}

// AboutRecords reports whether entries of action are about the business's
// records, as every area's but sign-ins' and the settings' are: an entry
// about an imported record means it has been used since, and the import
// can no longer be undone.
func AboutRecords(action string) bool {
	area := AreaOf(action)
	return area != AreaSignIns && area != AreaSettings
}

// Areas are the areas in the order the page offers them.
func Areas() []string { return slices.Clone(areas) }

// actionsIn are the actions in area, sorted, or nil for no area.
func actionsIn(area string) []string {
	var in []string
	for action, a := range actions {
		if a == area {
			in = append(in, action)
		}
	}
	slices.Sort(in)
	return in
}

// The Who filter's values for those who are not people. A username cannot
// hold an @ (services/staff), so neither can be somebody's.
const (
	WhoBillCycle = "@billcycle"
	WhoCustomers = "@customers"
)

// Service reads the trail.
type Service struct {
	db *gorm.DB
}

// New returns the service.
func New(gdb *gorm.DB) *Service {
	return &Service{db: gdb}
}
