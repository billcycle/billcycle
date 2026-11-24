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

// Package v1 is the first version of the JSON API.
//
// This file does one thing: it says which resource packages make up v1 and
// which access tier each of them sits behind. It knows nothing about individual
// paths — those live in each resource's own routes.go — and the composition
// root knows nothing about either.
package v1

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/api/ui"
	adminactivity "github.com/billcycle/billcycle/api/v1/admin/activity"
	admincounters "github.com/billcycle/billcycle/api/v1/admin/counters"
	admincreditnotes "github.com/billcycle/billcycle/api/v1/admin/creditnotes"
	admincustomers "github.com/billcycle/billcycle/api/v1/admin/customers"
	admincustomfields "github.com/billcycle/billcycle/api/v1/admin/customfields"
	"github.com/billcycle/billcycle/api/v1/admin/emails"
	"github.com/billcycle/billcycle/api/v1/admin/emailtemplates"
	adminexports "github.com/billcycle/billcycle/api/v1/admin/exports"
	adminfiles "github.com/billcycle/billcycle/api/v1/admin/files"
	adminhome "github.com/billcycle/billcycle/api/v1/admin/home"
	adminimports "github.com/billcycle/billcycle/api/v1/admin/imports"
	admininvoices "github.com/billcycle/billcycle/api/v1/admin/invoices"
	"github.com/billcycle/billcycle/api/v1/admin/paymentevents"
	adminpayments "github.com/billcycle/billcycle/api/v1/admin/payments"
	adminproducts "github.com/billcycle/billcycle/api/v1/admin/products"
	"github.com/billcycle/billcycle/api/v1/admin/profile"
	adminprojects "github.com/billcycle/billcycle/api/v1/admin/projects"
	adminquotes "github.com/billcycle/billcycle/api/v1/admin/quotes"
	adminreports "github.com/billcycle/billcycle/api/v1/admin/reports"
	adminsearch "github.com/billcycle/billcycle/api/v1/admin/search"
	"github.com/billcycle/billcycle/api/v1/admin/server"
	"github.com/billcycle/billcycle/api/v1/admin/session"
	adminsettings "github.com/billcycle/billcycle/api/v1/admin/settings"
	"github.com/billcycle/billcycle/api/v1/admin/setup"
	adminsubscriptions "github.com/billcycle/billcycle/api/v1/admin/subscriptions"
	admintaxes "github.com/billcycle/billcycle/api/v1/admin/taxes"
	"github.com/billcycle/billcycle/api/v1/admin/team"
	admintime "github.com/billcycle/billcycle/api/v1/admin/timekeeping"
	"github.com/billcycle/billcycle/api/v1/business"
	"github.com/billcycle/billcycle/api/v1/dev"
	"github.com/billcycle/billcycle/api/v1/links"
	portalaccount "github.com/billcycle/billcycle/api/v1/portal/account"
	portalautopay "github.com/billcycle/billcycle/api/v1/portal/autopay"
	portalcreditnotes "github.com/billcycle/billcycle/api/v1/portal/creditnotes"
	portalemails "github.com/billcycle/billcycle/api/v1/portal/emails"
	portalinvoices "github.com/billcycle/billcycle/api/v1/portal/invoices"
	portalmethods "github.com/billcycle/billcycle/api/v1/portal/methods"
	portaloverview "github.com/billcycle/billcycle/api/v1/portal/overview"
	portalpay "github.com/billcycle/billcycle/api/v1/portal/pay"
	portalpayments "github.com/billcycle/billcycle/api/v1/portal/payments"
	portalpeople "github.com/billcycle/billcycle/api/v1/portal/people"
	portalquotes "github.com/billcycle/billcycle/api/v1/portal/quotes"
	portalsession "github.com/billcycle/billcycle/api/v1/portal/session"
	portalsignin "github.com/billcycle/billcycle/api/v1/portal/signingin"
	portalstatement "github.com/billcycle/billcycle/api/v1/portal/statement"
	portalsubscriptions "github.com/billcycle/billcycle/api/v1/portal/subscriptions"
	"github.com/billcycle/billcycle/api/v1/quotelinks"
	"github.com/billcycle/billcycle/api/v1/webhooks"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/home"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/search"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/status"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"
)

// Deps is everything the version needs, constructed in main and passed down.
//
// One struct rather than a parameter list, so adding a service does not change
// the signature of every level of route registration.
type Deps struct {
	// Part is which side of the API to mount: both, unless admin has an
	// address of its own.
	Part   Part
	Config config.Config
	Log    *slog.Logger
	DB     *gorm.DB
	// Staff signs staff in to admin, and keeps the team.
	Staff *staff.Service
	// Settings are what admin's Settings pages change while the server runs.
	Settings *settings.Service
	// Mail is the record of what was sent, and Sending mail's test.
	Mail *mail.Service
	// MailDomain checks the domain email is from, which Sending mail shows.
	MailDomain *maildomain.Checker
	// EmailTemplates are the templates staff write for emails, which
	// Settings › Email templates keeps.
	EmailTemplates *mail.Templates
	// Status is how the server stands, for Settings › Server and the dots in
	// the settings' side nav.
	Status *status.Service
	// Home is what admin's home page shows.
	Home *home.Service
	// Files keeps the files staff upload: the brand's pictures, and the
	// copies kept with an approval or an exemption.
	Files *files.Service
	// Brand is how the business looks to its customers.
	Brand *brand.Service
	// Customers are the business's customers, and the notes staff keep.
	Customers *customers.Service
	// CustomFields are the business's own fields, which Settings › Custom
	// fields keeps and every form that has them reads.
	CustomFields *customfields.Service
	// Activity reads the trail of who did what.
	Activity *activity.Service
	// Reports adds up the figures behind the business: revenue, aging, how
	// customers paid, the tax collected and the processing fees.
	Reports *reports.Service
	// Taxes keeps sales tax as Settings › Taxes sets it, and works out what
	// a customer pays.
	Taxes *taxes.Service
	// Products is the price list.
	Products *products.Service
	// Counters number documents, and keep the counts Settings › Invoices &
	// quotes raises.
	Counters *counters.Service
	// Invoices are the invoices: the drafts staff write, sending them, and
	// what an invoice's link opens.
	Invoices *invoices.Service
	// Payments are the money that came in, and what it paid.
	Payments *payments.Service
	// Portal signs customers in to the portal.
	Portal *portal.Service
	// Search is what admin's search box finds among the customers and the
	// invoices.
	Search *search.Service
	// Subscriptions keeps the subscriptions: what each invoice they make
	// bills, and how often.
	Subscriptions *subscriptions.Service
	// CreditNotes are the credit notes: issuing them, their PDFs and the
	// email that carries them, and the account credit customers hold.
	CreditNotes *creditnotes.Service
	// Quotes are the quotes: the drafts staff write, numbered as they are
	// first saved.
	Quotes *quotes.Service
	// Projects are the projects: by the hour, at a fixed price paid in
	// milestones, or the business's own, and the tasks there are to do on
	// each.
	Projects *projects.Service
	// Time is the time staff log, by the day or with a timer, on a project
	// or on none.
	Time *timekeeping.Service
	// Imports bring a business's records in from an import file, and take
	// them back out.
	Imports *imports.Service
	// Exports take everything back out of BillCycle, or a period of it for
	// the accountant.
	Exports *exports.Service
	// Connect tries Stripe's keys and PayPal's before Settings › Payments
	// saves them, and puts them in force once it has.
	Connect *connect.Service
	// DevPay is the development stand-in for the payment provider, on a
	// server run with BILLING_PROVIDER=dev, and nil on any other: what
	// answers for a customer's bank when it wants a payment approved, and
	// for Stripe's dashboard (api/v1/dev).
	DevPay *devpay.Provider
	// DevPayPal is the development stand-in for PayPal, likewise: what
	// answers for PayPal's approval page, and for PayPal settling a payment
	// it held back.
	DevPayPal *devpaypal.Provider
}

// RegisterRoutes mounts every v1 resource on g.
//
// The groups are the security model of the whole API, and they are
// expressed once: the site's in registerSite, down to on(g, s), and admin's in
// registerAdmin.
//
//	site      no credential at all, outside admin: the site's own pages'
//	visitor   site, under the portal, reading a portal session if there is
//	          one: signing in to the portal, and out of it
//	customer  a portal session: a person signed in for one of the
//	          customers they belong to, or staff viewing the portal as one of
//	          its people sees it
//	acting    customer, but not staff viewing it: switching between the
//	          customers a person signs in for, which every role may
//	may(c)    customer, and a role at the customer that allows c
//	          (services/portal/roles.go)
//	acts(c)   may(c), but not staff viewing it: whatever changes something
//	          in the portal
//	on(g, s)  g, while Settings › Customer portal lets customers do what
//	          the switch s names for themselves (settings.Switch)
//	public    no credential at all, under admin
//	unset     no credential, and only while BillCycle has no account at all:
//	          the setup page's, which make the first Admin
//	signedIn  an admin session, even one opened with a temporary password,
//	          or one still to take two-step sign-in's second step
//	typed     signedIn, with the code from the authenticator app typed, when
//	          two-step sign-in asked for one
//	ready     typed, with a password of its own: what setting two-step
//	          sign-in up at sign-in needs
//	chosen    ready, with two-step sign-in set up while it is on: a session
//	          that may do anything its role allows
//	can(p)    chosen, and a role that allows p (services/staff/roles.go)
//	recent(p) can(p), and the password typed in the last fifteen minutes
//
// Middleware goes on the group, never on the individual route. A new endpoint
// therefore inherits its access by where it is registered, and getting that
// wrong makes it stricter rather than more permissive.
//
// Beneath every group, each answer is marked never to be kept, and a browser's
// request that would change something is refused when another site sent it
// (middlewares.CrossOrigin).
//
// Where admin has an address of its own, each listener mounts its own side
// alone (Deps.Part): the other's addresses are not there to be asked, rather
// than refused.
func RegisterRoutes(g *gin.RouterGroup, d Deps) {
	api := g.Group("", middlewares.NoStore(), middlewares.CrossOrigin())
	if d.Part.Site() {
		registerSite(api.Group(""), d)
	}
	if d.Part.Admin() {
		registerAdmin(api.Group("/admin"), d)
	}
}

// registerSite mounts what the site's pages, the links in emails and the
// payment providers use, one line per resource package, on the groups it
// needs.
func registerSite(site *gin.RouterGroup, d Deps) {
	cookies := middlewares.Cookies{Secure: d.Config.App.SecureCookies()}
	// Staff who stop viewing the portal go back to admin: beside the site, or
	// at its own address.
	back := ui.AdminPath
	if d.Config.App.AdminApart() {
		back = d.Config.App.AdminURL()
	}

	visitor := site.Group("/portal", middlewares.OptionalCustomer(d.Portal, cookies))
	customer := site.Group("/portal", middlewares.RequireCustomer(d.Portal, cookies))
	acting := customer.Group("", middlewares.RefuseViewing())
	may := func(c portal.Capability) *gin.RouterGroup {
		return customer.Group("", middlewares.RequireCan(c))
	}
	acts := func(c portal.Capability) *gin.RouterGroup {
		return may(c).Group("", middlewares.RefuseViewing())
	}
	on := func(g *gin.RouterGroup, s settings.Switch) *gin.RouterGroup {
		return g.Group("", middlewares.RequireOn(d.Settings, s))
	}

	business.RegisterRoutes(site, businessHandler(d))
	links.RegisterRoutes(site, on(site, settings.SwitchPayFromLink), links.NewHandler(d.Invoices, d.Payments, d.Brand))
	quotelinks.RegisterRoutes(site, on(site, settings.SwitchApproveFromLink), quotelinks.NewHandler(d.Quotes, d.Brand))
	portalsession.RegisterRoutes(visitor, customer, acting, portalsession.NewHandler(d.Portal, d.Invoices, cookies, back))
	portaloverview.RegisterRoutes(may(portal.SeeInvoices), portaloverview.NewHandler(d.Invoices))
	portalinvoices.RegisterRoutes(may(portal.SeeInvoices), portalinvoices.NewHandler(d.Invoices, d.Brand))
	portalstatement.RegisterRoutes(may(portal.SeeInvoices), portalstatement.NewHandler(d.Invoices))
	portalcreditnotes.RegisterRoutes(may(portal.SeeInvoices), portalcreditnotes.NewHandler(d.CreditNotes))
	// What Settings › Customer portal turns off is refused on the routes
	// that do it, beneath the role's own refusal: a role that may not pay is
	// told so whatever the switch says. Reading what is there, undoing it,
	// and finishing what was begun stay with the role alone.
	portalpay.RegisterRoutes(on(may(portal.Pay), settings.SwitchPay), portalpay.NewHandler(d.Payments))
	portalpayments.RegisterRoutes(may(portal.SeePayments), on(acts(portal.Pay), settings.SwitchPay), acts(portal.Pay),
		portalpayments.NewHandler(d.Payments))
	// Whoever sees the subscriptions sees what autopay pays of them, as the
	// bookkeeper's overview says it; changing either is the account owners'.
	portalsubscriptions.RegisterRoutes(may(portal.SeeSubscriptions),
		on(acts(portal.ManageAccount), settings.SwitchCancel), acts(portal.ManageAccount),
		portalsubscriptions.NewHandler(d.Subscriptions))
	portalautopay.RegisterRoutes(may(portal.SeeSubscriptions), on(acts(portal.ManageMethods), settings.SwitchAutopay),
		portalautopay.NewHandler(d.Payments))
	portalquotes.RegisterRoutes(may(portal.AnswerQuotes), on(acts(portal.AnswerQuotes), settings.SwitchApprove),
		portalquotes.NewHandler(d.Quotes, d.Brand))
	portalmethods.RegisterRoutes(may(portal.ManageMethods), on(acts(portal.ManageMethods), settings.SwitchSaveMethods),
		acts(portal.ManageMethods), portalmethods.NewHandler(d.Payments))
	portalaccount.RegisterRoutes(may(portal.ManageAccount),
		on(acts(portal.ManageAccount), settings.SwitchCompanyDetails), acts(portal.ManageAccount),
		portalaccount.NewHandler(d.Customers))
	portalpeople.RegisterRoutes(may(portal.ManageAccount), on(acts(portal.ManageAccount), settings.SwitchPeople),
		portalpeople.NewHandler(d.Customers))
	portalsignin.RegisterRoutes(may(portal.OwnSignIn), acts(portal.OwnSignIn),
		on(acts(portal.OwnSignIn), settings.SwitchPasswords), portalsignin.NewHandler(d.Portal))
	portalemails.RegisterRoutes(may(portal.OwnSignIn), acts(portal.OwnSignIn),
		portalemails.NewHandler(d.Customers, d.Mail, d.Settings))

	webhooks.RegisterRoutes(site, webhooks.NewHandler(d.Payments))

	// The development stand-ins' bank and approval page, only on a server
	// whose payments they take, which production refuses. The two are made
	// together, under BILLING_PROVIDER=dev.
	if d.DevPay != nil && d.DevPayPal != nil {
		dev.RegisterSiteRoutes(site, devHandler(d))
	}
}

// registerAdmin mounts what admin's pages use, one line per resource package,
// on the groups it needs.
func registerAdmin(admin *gin.RouterGroup, d Deps) {
	cookies := middlewares.Cookies{Secure: d.Config.App.SecureAdminCookies()}

	public := admin.Group("", middlewares.OptionalStaff(d.Staff, cookies))
	unset := admin.Group("", middlewares.RequireSetupIncomplete(d.Staff))
	signedIn := admin.Group("", middlewares.RequireStaff(d.Staff, cookies))
	typed := signedIn.Group("", middlewares.RequireTypedCode())
	ready := typed.Group("", middlewares.RequireChosenPassword())
	chosen := ready.Group("", middlewares.RequireTwoStep())
	can := func(p staff.Permission) *gin.RouterGroup {
		return chosen.Group("", middlewares.RequirePermission(p))
	}
	recent := func(p staff.Permission) *gin.RouterGroup {
		return can(p).Group("", middlewares.RequireRecent(d.Staff))
	}

	business.RegisterRoutes(public, businessHandler(d))
	setup.RegisterRoutes(public, unset, setup.NewHandler(d.Staff, d.Status))
	session.RegisterRoutes(public, signedIn, typed, ready, ready.Group("", middlewares.RequireRecent(d.Staff)),
		chosen.Group("", middlewares.RequireRecent(d.Staff)), session.NewHandler(d.Staff, cookies))
	profile.RegisterRoutes(chosen, profile.NewHandler(d.Staff))
	adminhome.RegisterRoutes(chosen, adminhome.NewHandler(d.Home))
	team.RegisterRoutes(can(staff.SeeSettings), recent(staff.TeamSettings), recent(staff.ResetPasswords),
		team.NewHandler(d.Staff))
	adminsettings.RegisterRoutes(can(staff.SeeSettings), can(staff.BillingSettings), recent(staff.BillingSettings),
		can(staff.PaymentSettings), can(staff.ProviderSettings), can(staff.TeamSettings), can(staff.ServerSettings),
		adminsettings.NewHandler(d.Settings, d.Staff, d.Mail, d.Status, d.Customers, d.Connect, d.Payments,
			d.Invoices, d.Subscriptions, d.Portal, d.Files, d.Brand, d.MailDomain))
	admincounters.RegisterRoutes(can(staff.SeeSettings), can(staff.BillingSettings), admincounters.NewHandler(d.Counters))
	server.RegisterRoutes(can(staff.SeeSettings), server.NewHandler(d.Status))
	adminimports.RegisterRoutes(can(staff.ServerSettings), recent(staff.ServerSettings),
		adminimports.NewHandler(d.Imports))
	adminexports.RegisterRoutes(can(staff.ServerSettings), recent(staff.ServerSettings),
		adminexports.NewHandler(d.Exports))
	emailtemplates.RegisterRoutes(can(staff.SeeSettings), can(staff.BillingSettings),
		emailtemplates.NewHandler(d.EmailTemplates, d.Staff))
	emails.RegisterRoutes(can(staff.SeeRecords), can(staff.Resend),
		emails.NewHandler(d.Mail, d.Invoices, d.Subscriptions, d.Quotes, d.Payments))
	paymentevents.RegisterRoutes(can(staff.SeeRecords), can(staff.Resend),
		paymentevents.NewHandler(d.Payments, map[string]paymentevents.Webhooks{
			connect.Stripe: d.Connect, paypal.Name: d.Connect.PayPalHook(),
		}))
	admincustomers.RegisterRoutes(can(staff.SeeCustomers), can(staff.EditCustomers), can(staff.SendInvoices),
		can(staff.SeeRecords), can(staff.ViewAsCustomer), admincustomers.NewHandler(d.Customers, d.Taxes, d.Invoices,
			d.Portal, d.Subscriptions, d.Payments, middlewares.Cookies{Secure: d.Config.App.SecureCookies()},
			d.Config.App.AdminApart()))
	admincustomfields.RegisterRoutes(can(staff.SeeCustomers), can(staff.BillingSettings),
		admincustomfields.NewHandler(d.CustomFields))
	adminactivity.RegisterRoutes(can(staff.SeeRecords), adminactivity.NewHandler(d.Activity))
	adminreports.RegisterRoutes(can(staff.SeeRecords), adminreports.NewHandler(d.Reports))
	admintaxes.RegisterRoutes(can(staff.SeeSettings), can(staff.BillingSettings), can(staff.EditCustomers),
		admintaxes.NewHandler(d.Taxes, d.Reports))
	adminproducts.RegisterRoutes(can(staff.SeeCustomers), can(staff.EditProducts),
		adminproducts.NewHandler(d.Products, d.Subscriptions))
	adminprojects.RegisterRoutes(can(staff.SeeCustomers), can(staff.ManageProjects), can(staff.InvoiceTime),
		adminprojects.NewHandler(d.Projects, d.Time))
	admintime.RegisterRoutes(can(staff.LogTime), admintime.NewHandler(d.Time))
	adminquotes.RegisterRoutes(can(staff.SeeCustomers), can(staff.WriteDocuments), can(staff.SendQuotes),
		can(staff.SendInvoices), adminquotes.NewHandler(d.Quotes, d.Brand))
	adminfiles.RegisterRoutes(can(staff.SeeCustomers), adminfiles.NewHandler(d.Files))
	admininvoices.RegisterRoutes(can(staff.SeeCustomers), can(staff.WriteDocuments), can(staff.SendInvoices),
		can(staff.VoidInvoices), can(staff.Refund), can(staff.InvoiceTime),
		admininvoices.NewHandler(d.Invoices, d.Counters, d.Brand, d.Projects))
	adminpayments.RegisterRoutes(can(staff.SeeCustomers), can(staff.RecordPayments), can(staff.Refund),
		can(staff.ChargeSaved), can(staff.TurnOnAutopay), adminpayments.NewHandler(d.Payments, d.Subscriptions, d.Portal))
	adminsearch.RegisterRoutes(can(staff.SeeCustomers), adminsearch.NewHandler(d.Search))
	adminsubscriptions.RegisterRoutes(can(staff.SeeCustomers), can(staff.SendInvoices),
		adminsubscriptions.NewHandler(d.Subscriptions))
	// Issuing a credit note refunded at once is issuing one and refunding
	// it, so it needs both.
	admincreditnotes.RegisterRoutes(can(staff.SeeCustomers), can(staff.VoidInvoices), can(staff.SendInvoices),
		can(staff.Refund), can(staff.VoidInvoices).Group("", middlewares.RequirePermission(staff.Refund)),
		admincreditnotes.NewHandler(d.CreditNotes))

	// The development stand-ins' dashboards, and the morning's subscription
	// runs, milestones' drafts and autopay's charges made when asked, only
	// where the stand-ins take the payments.
	if d.DevPay != nil && d.DevPayPal != nil {
		dev.RegisterAdminRoutes(can(staff.ProviderSettings), can(staff.Resend), can(staff.SendInvoices),
			can(staff.ChargeSaved), can(staff.InvoiceTime), devHandler(d))
	}
}

// businessHandler answers the business's public facts, which the site's pages
// and admin's each ask their own API for.
func businessHandler(d Deps) *business.Handler {
	return business.NewHandler(d.Settings, d.Brand, d.Payments, d.Config.App.Version, d.Config.App.PublicSite())
}

// devHandler answers for the development stand-ins, on both sides.
func devHandler(d Deps) *dev.Handler {
	return dev.NewHandler(d.DevPay, d.DevPayPal, d.Payments, d.Subscriptions, d.Invoices, d.Projects)
}
