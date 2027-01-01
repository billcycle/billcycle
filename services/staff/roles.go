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

package staff

import (
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// Permission is one thing a member of staff may do, one line of the Roles
// page. Each admin route group needs one (api/v1/routes.go), and the
// interface shows or hides what each allows by the same names, which are API
// contract: add freely, never repurpose.
type Permission string

// The permissions, area by area, as the Roles page lists them.
const (
	// SeeCustomers is customers, quotes, invoices and payments, read.
	SeeCustomers Permission = "customers.read"
	// EditCustomers is adding and changing customers.
	EditCustomers Permission = "customers.edit"
	// GiveSignIns is giving a customer's people a sign-in to the portal, or
	// one that does more: who acts as the customer is the customer's own
	// matter, and an account owner pays with its saved cards and turns
	// autopay on.
	GiveSignIns Permission = "customers.sign_ins"
	// ViewAsCustomer is opening the portal as a customer sees it.
	ViewAsCustomer Permission = "customers.view_as"

	// WriteDocuments is writing quotes and draft invoices.
	WriteDocuments Permission = "documents.write"
	// SendQuotes is sending quotes.
	SendQuotes Permission = "quotes.send"
	// SendInvoices is sending invoices, and setting up subscriptions.
	SendInvoices Permission = "invoices.send"
	// VoidInvoices is voiding invoices, and issuing credit notes.
	VoidInvoices Permission = "invoices.void"

	// RecordPayments is recording payments taken some other way.
	RecordPayments Permission = "payments.record"
	// ChargeSaved is charging a saved card, bank account or PayPal account.
	ChargeSaved Permission = "payments.charge"
	// TurnOnAutopay is turning autopay on, with the customer's support code.
	TurnOnAutopay Permission = "autopay.turn_on"
	// Refund is refunding, and removing late fees.
	Refund Permission = "payments.refund"

	// LogTime is logging one's own time.
	LogTime Permission = "time.log"
	// EditOthersTime is changing time others logged.
	EditOthersTime Permission = "time.edit_others"
	// ManageProjects is setting up projects and tasks.
	ManageProjects Permission = "projects.manage"
	// InvoiceTime is invoicing unbilled time.
	InvoiceTime Permission = "time.invoice"
	// EditProducts is changing products.
	EditProducts Permission = "products.edit"

	// SeeRecords is reports, Activity and Emails.
	SeeRecords Permission = "records.read"
	// Resend is sending emails again and replaying payment events.
	Resend Permission = "records.resend"

	// SeeSettings is every settings page, read: changing one needs the
	// permission for its own area as well.
	SeeSettings Permission = "settings.read"
	// BillingSettings is the business, invoices, taxes, late fees, custom
	// fields, the portal and templates.
	BillingSettings Permission = "settings.billing"
	// PaymentSettings is the payment methods, the fees and autopay.
	PaymentSettings Permission = "settings.payments"
	// ProviderSettings is the payment providers' keys, and sending mail.
	ProviderSettings Permission = "settings.providers"
	// TeamSettings is the team, the roles, staff sign-in and two-step.
	TeamSettings Permission = "settings.team"
	// ResetPasswords is resetting a local password, setting a temporary
	// one, or resetting somebody's two-step sign-in; and changing the email
	// a reset link goes in.
	ResetPasswords Permission = "staff.reset_passwords" //nolint:gosec // a permission's name, not a credential
	// MakeAdmins is making somebody an Admin.
	MakeAdmins Permission = "staff.make_admins"
	// ServerSettings is the server, and import and export.
	ServerSettings Permission = "settings.server"
)

// Area is a heading of the Roles page, and the permissions under it.
type Area struct {
	Name        string
	Permissions []Permission
}

// Areas are the Roles page's rows, in its order. Every permission is in one.
var Areas = []Area{
	{"customers", []Permission{SeeCustomers, EditCustomers, GiveSignIns, ViewAsCustomer}},
	{"documents", []Permission{WriteDocuments, SendQuotes, SendInvoices, VoidInvoices}},
	{"money", []Permission{RecordPayments, ChargeSaved, TurnOnAutopay, Refund}},
	{"work", []Permission{LogTime, EditOthersTime, ManageProjects, InvoiceTime, EditProducts}},
	{"records", []Permission{SeeRecords, Resend}},
	{"settings", []Permission{
		SeeSettings, BillingSettings, PaymentSettings, ProviderSettings, TeamSettings, ResetPasswords, MakeAdmins,
		ServerSettings,
	}},
}

// Roles are the roles, from most to least able, in the order the pages list
// them.
var Roles = []string{models.RoleAdmin, models.RoleBilling, models.RoleStaff, models.RoleViewer}

// grants is what each role allows, as the Roles page draws it. Only an Admin
// has the team, the providers' keys and the server: whoever has those can
// give themselves anything else.
var grants = map[string][]Permission{
	models.RoleAdmin: allPermissions(),
	models.RoleBilling: {
		SeeCustomers, EditCustomers, GiveSignIns, ViewAsCustomer,
		WriteDocuments, SendQuotes, SendInvoices, VoidInvoices,
		RecordPayments, ChargeSaved, TurnOnAutopay, Refund,
		LogTime, EditOthersTime, ManageProjects, InvoiceTime, EditProducts,
		SeeRecords, Resend,
		SeeSettings, BillingSettings, PaymentSettings,
	},
	// Staff send quotes, not invoices: what reaches a customer as a bill
	// is Billing's, and so is giving somebody at a customer a sign-in, by
	// which bills are paid with what the customer saved.
	models.RoleStaff: {
		SeeCustomers, EditCustomers, ViewAsCustomer, WriteDocuments, SendQuotes, LogTime, ManageProjects,
	},
	models.RoleViewer: {SeeCustomers, SeeRecords, SeeSettings},
}

func allPermissions() []Permission {
	var all []Permission
	for _, a := range Areas {
		all = append(all, a.Permissions...)
	}
	return all
}

// IsRole reports whether role is one of the roles.
func IsRole(role string) bool { return slices.Contains(Roles, role) }

// RolePermissions is what a role allows, in the Roles page's order.
func RolePermissions(role string) []Permission { return slices.Clone(grants[role]) }

// Can reports whether the signed-in member of staff may do what perm allows.
func (p *Principal) Can(perm Permission) bool {
	return !p.Staff.Disabled && slices.Contains(grants[p.Staff.Role], perm)
}

// Require refuses unless the signed-in member of staff may do what perm
// allows.
func (p *Principal) Require(perm Permission) error {
	if p.Can(perm) {
		return nil
	}
	return apierr.Forbidden("Your role does not allow this. An Admin can change it in Settings › Team.").
		WithDetails(map[string]any{"permission": string(perm)})
}

// Permissions is everything the signed-in member of staff may do.
func (p *Principal) Permissions() []Permission {
	if p.Staff.Disabled {
		return nil
	}
	return RolePermissions(p.Staff.Role)
}
