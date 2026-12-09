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

// Package settings is the settings admin's Settings pages change while the
// server runs, a section at a time: each page reads every setting, and saves
// its own section's together. A setting the environment decides is shown
// locked, with the variable that does. Sending mail, and the directory staff
// sign in with, can also be tried, as typed, before they are saved.
package settings

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/services/portal"
	settingsvc "github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/status"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the settings.
type Handler struct {
	settings *settingsvc.Service
	// staff says whether the password was typed lately, which some settings
	// ask for: the settings service decides which, setting by setting.
	staff *staff.Service
	// mail sends Sending mail's test.
	mail *mail.Service
	// status says how the sections that report on something stand, for the
	// dots in the side nav.
	status *status.Service
	// customers says how many customers each currency and language has,
	// which General says beside them.
	customers *customers.Service
	// connect tries Stripe's keys and PayPal's before they are saved.
	connect *connect.Service
	// payments lists the saved cards that expire soon, which Autopay &
	// retries shows under the reminder sent before they do, says when staff
	// last turned autopay on with a support code, and counts the payments
	// that came through PayPal this year, which Payments says under it; and
	// says whether customers can save a PayPal account, and counts those
	// autopay charges, which Autopay & retries says beside what changes it.
	payments *payments.Service
	// invoices adds up the late fees added this year, and finds the invoice
	// Late fees works its rule out on.
	invoices *invoices.Service
	// subscriptions finds the one a customer cancelled last, which Customer
	// portal says under the switch that lets them.
	subscriptions *subscriptions.Service
	// portal revokes every link sent to customers at once, and says when it
	// last did, which Customer portal says beside Revoke every link.
	portal *portal.Service
	// files keeps the pictures Branding uploads, and brand finds where
	// those it names are served.
	files *files.Service
	brand *brand.Service
	// domain checks the domain email is from, which Sending mail shows as
	// Your domain, and checks it again at Check again.
	domain *maildomain.Checker
}

// NewHandler returns the handler.
func NewHandler(s *settingsvc.Service, st *staff.Service, m *mail.Service, ss *status.Service,
	cs *customers.Service, cn *connect.Service, ps *payments.Service, inv *invoices.Service,
	subs *subscriptions.Service, ptl *portal.Service, fs *files.Service, b *brand.Service,
	md *maildomain.Checker) *Handler {
	return &Handler{
		settings: s, staff: st, mail: m, status: ss, customers: cs, connect: cn, payments: ps, invoices: inv,
		subscriptions: subs, portal: ptl, files: fs, brand: b, domain: md,
	}
}

// expiringWithin is how many days ahead the saved cards that expire are
// listed: two months, as the page says.
const expiringWithin = 62

// settingsResponse is every setting, a section at a time, in the order admin
// shows them, and how the sections that connect to something stand.
type settingsResponse struct {
	Sections []sectionResponse `json:"sections"`
	// Health is, by section, "ok", "warn" or "danger", for the dot beside it
	// in the settings' side nav: mail warns while the outbox is held for want
	// of a server or an address to send from, and fails while the mail server
	// does; the server warns or fails with mail, or with any worker that is
	// late or failing (services/status).
	//
	// After a save it is null when it could not be read: the save stands,
	// and the page keeps the dots it had.
	Health map[string]string `json:"health"`
	// DebugEndsAt is when debug logging goes back to the default level on
	// its own, which Settings › Server says beside the level; null when the
	// level is not debug, or debug lasts until it is changed.
	DebugEndsAt *time.Time `json:"debug_ends_at"`
	// InUse is how many customers on the lists are billed in each currency,
	// and written to in each language, by its code, and how many are on
	// each payment terms: General and Invoices & quotes say so under each,
	// so that whoever changes them knows who they reach. After a save it is
	// null when it could not be read, as Health is.
	InUse *inUseResponse `json:"in_use"`
	// Stripe is what Settings › Payments shows for pasting into Stripe, and
	// PayPal what it shows for adding to the app in PayPal.
	Stripe stripeResponse `json:"stripe"`
	PayPal paypalResponse `json:"paypal"`
	// Online is whether payments are taken online now, by card and bank
	// account (connect.Ready) or through PayPal: without either, autopay
	// charges nobody, which Settings › Autopay & retries says above its
	// rules.
	Online bool `json:"online"`
	// Paying is how an invoice sent now in the business's currency says it
	// can be paid online (payments.Paying), which Settings › Invoices &
	// quotes shows as How to pay, as Payments and General have it; null
	// while it could not be.
	Paying *sheet.Paying `json:"paying"`
	// Expiring are the saved cards that stop working in the next two
	// months, the soonest first, which Autopay & retries lists. After a
	// save it is null when it could not be read, as Health is.
	Expiring []expiringResponse `json:"expiring"`
	// LastCode is the last time staff turned a customer's autopay on with a
	// support code, which Autopay & retries says under its switch; null
	// before the first, and after a save when it could not be read.
	LastCode *lastCodeResponse `json:"last_code"`
	// ChargeDays is how many customers autopay charges on each day now,
	// which Autopay & retries says under When to charge. After a save it is
	// null when it could not be read, as Health is.
	ChargeDays *chargeDaysResponse `json:"charge_days"`
	// BankAutopay is how many customers' autopay charges a bank account now,
	// which Autopay & retries says under the switch that lets it, as it says
	// of PayPal accounts (paypalResponse.Autopay). After a save it is null
	// when it could not be read, as Health is.
	BankAutopay *int64 `json:"bank_autopay"`
	// LateFeeFigures are the late fees added this year, and the invoice Late
	// fees works its rule out on. After a save they are null when they could
	// not be read, as Health is.
	LateFeeFigures *lateFeeFiguresResponse `json:"late_fee_figures"`
	// Pictures are where the pictures Settings › Branding names are served.
	// After a save they are null when they could not be read, as Health is.
	Pictures *picturesResponse `json:"pictures"`
}

// chargeDaysResponse is how many customers on the lists autopay charges on
// the issue date now, and how many on the due date (payments.AutopayCounts):
// the day each chose, or the one an Admin fixes for everyone.
type chargeDaysResponse struct {
	Issued int64 `json:"issued"`
	Due    int64 `json:"due"`
}

// count has r say how many customers autopay charges now: on each day, and
// to a bank account and to a PayPal account.
func (r *settingsResponse) count(n payments.AutopayCounts) {
	r.ChargeDays = &chargeDaysResponse{Issued: n.Issued, Due: n.Due}
	r.BankAutopay, r.PayPal.Autopay = &n.Banks, &n.PayPal
}

// portalFactsResponse is what Settings › Customer portal says beside its
// settings, read from what customers have done.
type portalFactsResponse struct {
	// Customers are the customers on the lists by how far into the portal
	// they have come, counted per customer from its people, as the list of
	// customers filters them (Signing in's Who has signed in).
	Customers portalUseResponse `json:"customers"`
	// LastCancelled is the subscription a customer cancelled last, said
	// under the switch that lets them; null before the first.
	LastCancelled *lastCancelledResponse `json:"last_cancelled"`
	// LastRevoked is when every link was last revoked, and by whom, said
	// beside Revoke every link; null before the first.
	LastRevoked *revokedResponse `json:"last_revoked"`
}

// revocationRequest is why every link is revoked, which is required, and
// which Activity keeps.
type revocationRequest struct {
	Reason string `json:"reason"`
}

// revokedResponse is every link revoked at once: when, by whom, and how many
// stopped, the links to invoices, quotes and receipts, and the sign-in links
// not yet used.
type revokedResponse struct {
	At          time.Time `json:"at"`
	By          string    `json:"by"`
	Links       int64     `json:"links"`
	SignInLinks int64     `json:"sign_in_links"`
}

// portalUseResponse is how many customers on the lists any of whose people
// has signed in to the portal, how many have been sent a way in and not
// used it, and how many neither. An archived customer is in none.
type portalUseResponse struct {
	SignedIn int64 `json:"signed_in"`
	Invited  int64 `json:"invited"`
	Never    int64 `json:"never"`
}

// lastCancelledResponse is a subscription its customer cancelled: which,
// whose, when, and the last day it runs, or ran, to (2006-01-02). Ended is
// whether that day has passed, and the subscription with it.
type lastCancelledResponse struct {
	ID       uint64                   `json:"id"`
	Name     string                   `json:"name"`
	Customer expiringCustomerResponse `json:"customer"`
	At       time.Time                `json:"at"`
	EndsOn   string                   `json:"ends_on"`
	Ended    bool                     `json:"ended"`
}

// picturesResponse is where each picture Settings › Branding names is
// served, by setting: "" for BillCycle's, or none.
type picturesResponse struct {
	Logo     string `json:"logo"`
	LogoDark string `json:"logo_dark"`
	Icon     string `json:"icon"`
}

// lastCodeResponse is a customer's autopay turned on with a support code:
// who took the code, for which customer, and when.
type lastCodeResponse struct {
	By       string                   `json:"by"`
	Customer expiringCustomerResponse `json:"customer"`
	At       time.Time                `json:"at"`
}

// lastCode is used as the page says it.
func lastCode(used *payments.CodeUsed) *lastCodeResponse {
	if used == nil {
		return nil
	}
	return &lastCodeResponse{
		By: used.By, Customer: expiringCustomerResponse{Slug: used.Customer.Slug, Name: used.Customer.Name}, At: used.At,
	}
}

// expiringResponse is a saved card that stops working soon, and whose it is.
type expiringResponse struct {
	ID       uint64                   `json:"id"`
	Customer expiringCustomerResponse `json:"customer"`
	// Brand is the card's brand in the payment provider's word ("visa").
	Brand    string `json:"brand"`
	Last4    string `json:"last4"`
	ExpMonth int    `json:"exp_month"`
	ExpYear  int    `json:"exp_year"`
	// EndsOn is the last day it works, the end of its month, as 2006-01-02.
	EndsOn string `json:"ends_on"`
}

type expiringCustomerResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// expiring is cards as the page lists them.
func expiring(cards []payments.ExpiringCard) []expiringResponse {
	out := make([]expiringResponse, 0, len(cards))
	for _, e := range cards {
		out = append(out, expiringResponse{
			ID: e.Method.ID, Customer: expiringCustomerResponse{Slug: e.Customer.Slug, Name: e.Customer.Name},
			Brand: e.Method.CardBrand, Last4: e.Method.Last4, ExpMonth: e.Method.ExpMonth, ExpYear: e.Method.ExpYear,
			EndsOn: e.EndsOn,
		})
	}
	return out
}

type stripeResponse struct {
	// WebhookURL is where Stripe sends its payment events, and Events the
	// events it must send there.
	WebhookURL string   `json:"webhook_url"`
	Events     []string `json:"events"`
	// LastEventAt is when Stripe's last event came, which says its events
	// reach BillCycle; null before the first, and after a save when it could
	// not be read.
	LastEventAt *time.Time `json:"last_event_at"`
	// Wallets is how Apple Pay and Google Pay stand at this server's
	// address; null until Stripe has been asked, and where there is nothing
	// to ask it.
	Wallets *walletsResponse `json:"wallets"`
}

type walletsResponse struct {
	Domain string `json:"domain"`
	// Problem is what stands in the way of either, in words for staff; empty
	// when nothing does.
	Problem string `json:"problem"`
}

// newWallets is the response for w, null for none.
func newWallets(l utils.Locale, w *connect.Wallets) *walletsResponse {
	if w == nil {
		return nil
	}
	return &walletsResponse{Domain: w.Domain, Problem: apierr.Retold(l, w.Problem)}
}

type stripeCheckResponse struct {
	Account stripeAccountResponse `json:"account"`
	// Problems are what stands in the way of Stripe's payment events, in
	// words for staff; empty when nothing does.
	Problems []string `json:"problems"`
	// Wallets is how Apple Pay and Google Pay stand, looked at again; null
	// for keys that are not saved, as only those in force are asked with.
	Wallets *walletsResponse `json:"wallets"`
}

type stripeAccountResponse struct {
	// ID and Name are empty for a restricted key, which may not read the
	// account it belongs to.
	ID   string `json:"id"`
	Name string `json:"name"`
	// Live is whether the keys move real money.
	Live bool `json:"live"`
}

type paypalResponse struct {
	// WebhookURL is where PayPal sends its payment events, and Events the
	// events the app's webhook must send there.
	WebhookURL string   `json:"webhook_url"`
	Events     []string `json:"events"`
	// LastEventAt is when PayPal's last event came, as Stripe's says; null
	// before the first, and after a save when it could not be read.
	LastEventAt *time.Time `json:"last_event_at"`
	// Payments is how many payments came through PayPal this year, which
	// the page says under PayPal's name once it is connected; null after a
	// save when it could not be read.
	Payments *int64 `json:"payments"`
	// Ready is whether payments are taken through PayPal now, which
	// Autopay & retries says of PayPal accounts; Saving whether a customer
	// billed in the business's currency can save one now, for autopay to
	// charge, which BillCycle's words for the agreement name while they
	// can; and Autopay how many customers' autopay charges one now, null
	// after a save when it could not be read.
	Ready   bool   `json:"ready"`
	Saving  bool   `json:"saving"`
	Autopay *int64 `json:"autopay"`
}

type paypalCheckResponse struct {
	Account paypalAccountResponse `json:"account"`
	// WebhookID is the ID PayPal gave the app's webhook at this server's
	// address, which a save keeps; "" when the app has none there.
	WebhookID string `json:"webhook_id"`
	// Problems are what stands in the way of PayPal's payment events, in
	// words for staff; empty when nothing does.
	Problems []string `json:"problems"`
}

type paypalAccountResponse struct {
	// Name and Email are the business's, as PayPal names it to the app;
	// either is empty when PayPal does not say.
	Name  string `json:"name"`
	Email string `json:"email"`
	// Live is whether the keys move real money, and Vault whether PayPal
	// lets the business save its customers' accounts.
	Live  bool `json:"live"`
	Vault bool `json:"vault"`
}

type inUseResponse struct {
	Currencies map[string]int64 `json:"currencies"`
	Languages  map[string]int64 `json:"languages"`
	// Terms are keyed by the days given to pay, as text, which is all a
	// JSON key can be.
	Terms map[string]int64 `json:"terms"`
}

type sectionResponse struct {
	Name     string            `json:"name"`
	Settings []settingResponse `json:"settings"`
}

// settingResponse is one setting: its value and default, what it may be, and
// where its value came from.
type settingResponse struct {
	Name string `json:"name"`
	// Kind is text, integer, number, boolean or duration, which a duration
	// is written in as text such as "10m".
	Kind string `json:"kind"`
	// Value and Default are null for a secret, which is never sent.
	Value   any `json:"value"`
	Default any `json:"default"`
	// Secret is a setting sealed on the server, such as the mail server's
	// password, and Set whether it holds one; Set is false for any other.
	Secret bool `json:"secret"`
	Set    bool `json:"set"`
	// Recent is a setting changed only with the password typed in the last
	// fifteen minutes, which admin marks beside it.
	Recent bool `json:"recent"`
	// Choices are what a setting that takes one of a fixed few may be; null
	// for any other.
	Choices []string `json:"choices"`
	// Required is a setting that can be changed but never emptied: typed in
	// at first start, it has no default to go back to.
	Required bool `json:"required"`
	// Pinned is the variable that decides it, or "".
	Pinned string `json:"pinned"`
	// Changed is who changed it from its default, and when; null while it is
	// at its default or pinned.
	Changed *changeResponse `json:"changed"`
}

type changeResponse struct {
	At time.Time `json:"at"`
	By string    `json:"by"`
}

// fileResponse is a picture uploaded for a setting, before the setting is
// saved with it: the ID the page saves it by, what it is for, what it was
// called, its type and size in bytes, and its size in pixels.
type fileResponse struct {
	ID          uint64 `json:"id"`
	Purpose     string `json:"purpose"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

func newFileResponse(f *models.StoredFile) fileResponse {
	return fileResponse{
		ID: f.ID, Purpose: f.Purpose, Name: f.Name, ContentType: f.ContentType, Bytes: f.ByteCount, Width: f.Width,
		Height: f.Height,
	}
}

// savedResponse is what a save changed, by the settings' own names, and every
// setting as it now stands.
type savedResponse struct {
	Changed []string `json:"changed"`
	// Cleared are the secrets removed because the server they were typed
	// for changed, for admin to say so.
	Cleared []string `json:"cleared"`
	// Answered are the directory's servers that answered a save of Staff
	// sign-in that tried them, for admin to say which.
	Answered []string         `json:"answered,omitempty"`
	Settings settingsResponse `json:"settings"`
}

// directoryTestRequest is Test with my account as Settings › Staff sign-in
// holds it: the directory username and password of whoever tests, and the
// section's settings, unsaved, by their own names. A setting left out is as
// saved, and so is the bind password sent as null, which goes only to the
// servers it was saved for.
type directoryTestRequest struct {
	Username string                     `json:"username"`
	Password string                     `json:"password"`
	Settings map[string]json.RawMessage `json:"settings"`
}

// directoryTestResponse is how far a Test came, step by step: each server's
// steps (reach, bind, base), then the person's (person, password, groups);
// the step a sign-in would not get past, or null for none; the servers
// that answered all they were asked; and who was found.
type directoryTestResponse struct {
	Steps    []directoryStepResponse  `json:"steps"`
	Stopped  *directoryStepResponse   `json:"stopped"`
	Answered []string                 `json:"answered"`
	TookMS   int64                    `json:"took_ms"`
	Person   *directoryPersonResponse `json:"person"`
	// LocalHasUsername is that a local account has the username the
	// directory found, so the person could not sign in with the directory.
	LocalHasUsername bool `json:"local_has_username"`
	// YouAreLocal is that whoever tested signs in with a local account,
	// which stays as it is whatever the Test found.
	YouAreLocal bool `json:"you_are_local"`
}

// directoryStepResponse is one step of a Test: its name, the server asked,
// how it went (not_reached, passed, failed), why it failed, as
// services/directory names the reasons, and what the directory said.
type directoryStepResponse struct {
	Name   string `json:"name"`
	Server string `json:"server"`
	State  string `json:"state"`
	Why    string `json:"why"`
	Detail string `json:"detail"`
	TookMS int64  `json:"took_ms"`
}

func stepResponse(s directory.Step) directoryStepResponse {
	return directoryStepResponse{
		Name: s.Name, Server: s.Server, State: string(s.State), Why: string(s.Why), Detail: s.Detail,
		TookMS: s.Took.Milliseconds(),
	}
}

// directoryPersonResponse is who a Test found: the directory's username for
// them, their name and email, the role their groups give ("" for none) and
// the DN of the group that gave it.
type directoryPersonResponse struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Group    string `json:"group"`
}

// signInFactsResponse is what Settings › Staff sign-in says beside the
// directory's settings: the certificates saved, and the names of those who
// signed in with the role each group gives, by the group's DN.
type signInFactsResponse struct {
	Certificates []certificateResponse `json:"certificates"`
	SignedIn     map[string][]string   `json:"signed_in"`
	// TwoStep is how many of the staff who can sign in have set two-step
	// sign-in up, of how many.
	TwoStep twoStepCountResponse `json:"two_step"`
}

// twoStepCountResponse is Two-step sign-in's "Set up: 4 of 4 staff".
type twoStepCountResponse struct {
	SetUp int `json:"set_up"`
	Of    int `json:"of"`
}

// certificateResponse is a certificate by whom it is for, and when it
// expires.
type certificateResponse struct {
	Subject   string    `json:"subject"`
	ExpiresAt time.Time `json:"expires_at"`
}

// mailTestRequest is a test of Sending mail as the page holds it: the address
// to send the test to, and the section's settings, unsaved, by their own
// names. A setting left out is as saved, and so is the password sent as null,
// which goes only to the server it was saved for.
type mailTestRequest struct {
	To       string                     `json:"to"`
	Settings map[string]json.RawMessage `json:"settings"`
}

// mailTestResponse is what came of a test, sent or not: a server that would
// not take it is an answer too, which says why.
type mailTestResponse struct {
	Sent bool `json:"sent"`
	// Server is the server and port it went through; "" when Log.
	Server string `json:"server"`
	// Log is a test written to the server's log under MAIL_SENDER=log, as
	// in development, rather than sent.
	Log bool `json:"log"`
	// Reply is what the server answered when it took the test.
	Reply string `json:"reply"`
	// Problem is why it was not sent, and Setting the setting to look at for
	// it, by its own name: "to" is the address the test went to, and "" is
	// none in particular.
	Problem string `json:"problem"`
	Setting string `json:"setting"`
	// TookMS is how long the server took to answer, in milliseconds.
	TookMS int64 `json:"took_ms"`
}

// bouncesTestRequest is a try at the mailbox bounced email is read from, as
// the page holds it: the section's settings, unsaved, by their own names, as
// a test of the mail server has them.
type bouncesTestRequest struct {
	Settings map[string]json.RawMessage `json:"settings"`
}

// bouncesTestResponse is what came of a try, signed in or not: a server that
// would not let BillCycle in is an answer too, which says why.
type bouncesTestResponse struct {
	SignedIn bool `json:"signed_in"`
	// Server is the server and port that was tried, and Folder the folder
	// opened there, which holds Messages.
	Server   string `json:"server"`
	Folder   string `json:"folder"`
	Messages int    `json:"messages"`
	// Problem is why it could not be read, and Setting the setting to look
	// at for it, by its own name; "" for none in particular.
	Problem string `json:"problem"`
	Setting string `json:"setting"`
	// TookMS is how long the server took to answer, in milliseconds.
	TookMS int64 `json:"took_ms"`
}

// mailDomainResponse is the check of the domain email is from, which
// Settings › Sending mail shows as Your domain: whether the domain lets the
// mail server send for it, as the servers that receive the email check it.
// Each part's result and why are services/maildomain's, which admin has
// words for, and its state how its dot is drawn: "ok", "warn", "danger", or
// "" for neither, when it could not be told.
type mailDomainResponse struct {
	// State is "checked", or why nothing was: "no_server" with no mail
	// server, "no_from" with no address to send from.
	State string `json:"state"`
	// From is the address email is from, Domain its domain, and Server the
	// mail server it leaves through.
	From   string `json:"from"`
	Domain string `json:"domain"`
	Server string `json:"server"`
	// CheckedAt is when the check was made.
	CheckedAt time.Time `json:"checked_at"`
	// StandIn is whether the development stand-in answered rather than DNS,
	// as it does under MAIL_SENDER=log.
	StandIn bool          `json:"stand_in"`
	SPF     spfResponse   `json:"spf"`
	DKIM    dkimResponse  `json:"dkim"`
	DMARC   dmarcResponse `json:"dmarc"`
}

// spfResponse is what the SPF record says of the mail server, of the domain
// it is told email comes from (Of), which is another than the from address's
// when bounced email goes to an address elsewhere: the term that decided it,
// in the record of the domain named, for the server's address named when its
// addresses came to different results, or what DNS said when it did not
// answer.
type spfResponse struct {
	Of      string `json:"of"`
	Result  string `json:"result"`
	State   string `json:"state"`
	Why     string `json:"why"`
	Term    string `json:"term"`
	Domain  string `json:"domain"`
	Address string `json:"address"`
	Problem string `json:"problem"`
}

// dkimResponse is whether DNS holds DKIM's key under the selector, at Name.
type dkimResponse struct {
	Result   string `json:"result"`
	State    string `json:"state"`
	Selector string `json:"selector"`
	Name     string `json:"name"`
	Problem  string `json:"problem"`
}

// dmarcResponse is the policy the DMARC record asks for, and the domain whose
// record it is.
type dmarcResponse struct {
	Result  string `json:"result"`
	State   string `json:"state"`
	Domain  string `json:"domain"`
	Problem string `json:"problem"`
}

func newMailDomainResponse(c maildomain.Check) mailDomainResponse {
	return mailDomainResponse{
		State: c.State, From: c.From, Domain: c.Domain, Server: c.Server, CheckedAt: c.At, StandIn: c.StandIn,
		SPF: spfResponse{
			Of: c.SPF.Of, Result: c.SPF.Result, State: c.SPF.State(), Why: c.SPF.Why, Term: c.SPF.Term, Domain: c.SPF.Domain,
			Address: c.SPF.Address, Problem: c.SPF.Problem,
		},
		DKIM: dkimResponse{
			Result: c.DKIM.Result, State: c.DKIM.State(), Selector: c.DKIM.Selector, Name: c.DKIM.Name,
			Problem: c.DKIM.Problem,
		},
		DMARC: dmarcResponse{
			Result: c.DMARC.Result, State: c.DMARC.State(), Domain: c.DMARC.Domain, Problem: c.DMARC.Problem,
		},
	}
}

// byDays is counts by days, keyed as text.
func byDays(counts map[int]int64) map[string]int64 {
	out := make(map[string]int64, len(counts))
	for days, n := range counts {
		out[strconv.Itoa(days)] = n
	}
	return out
}

// view is every setting as admin shows it.
func (h *Handler) view(ctx context.Context, l utils.Locale) (settingsResponse, error) {
	dots, err := h.status.Dots(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	inUse, err := h.customers.InUse(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	last, err := h.status.LastEvent(ctx, stripe.Name)
	if err != nil {
		return settingsResponse{}, err
	}
	lastPayPal, err := h.status.LastEvent(ctx, paypal.Name)
	if err != nil {
		return settingsResponse{}, err
	}
	viaPayPal, err := h.payments.ThroughThisYear(ctx, paypal.Name)
	if err != nil {
		return settingsResponse{}, err
	}
	charged, err := h.payments.AutopayCounts(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	cards, err := h.payments.Expiring(ctx, expiringWithin)
	if err != nil {
		return settingsResponse{}, err
	}
	used, err := h.payments.LastCodeUsed(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	fees, err := h.invoices.LateFeeFigures(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	pictures, err := h.pictures(ctx)
	if err != nil {
		return settingsResponse{}, err
	}
	out := h.values(l)
	out.Pictures = pictures
	out.LateFeeFigures = lateFeeFigures(fees)
	out.LastCode = lastCode(used)
	out.Health = dots
	out.InUse = &inUseResponse{Currencies: inUse.Currencies, Languages: inUse.Languages, Terms: byDays(inUse.Terms)}
	out.Stripe.LastEventAt = last
	out.PayPal.LastEventAt, out.PayPal.Payments = lastPayPal, &viaPayPal
	out.count(charged)
	out.Expiring = expiring(cards)
	return out, nil
}

// afterSave is every setting as a save has left it, with the dots and the
// counts beside them when they can be read. They are read from the
// database, as the settings are not, and failing to read them is no reason
// to answer a save that stands with an error, which a page would take for
// one that did not: the page keeps those it had (settingsResponse).
func (h *Handler) afterSave(c *gin.Context) settingsResponse {
	ctx := c.Request.Context()
	out := h.values(response.Locale(c))
	if dots, err := h.status.Dots(ctx); err == nil {
		out.Health = dots
	} else {
		middlewares.Logger(c).Warn("settings saved, but how the sections stand could not be read", "error", err)
	}
	if inUse, err := h.customers.InUse(ctx); err == nil {
		out.InUse = &inUseResponse{Currencies: inUse.Currencies, Languages: inUse.Languages, Terms: byDays(inUse.Terms)}
	} else {
		middlewares.Logger(c).Warn("settings saved, but who each one reaches could not be read", "error", err)
	}
	if last, err := h.status.LastEvent(ctx, stripe.Name); err == nil {
		out.Stripe.LastEventAt = last
	} else {
		middlewares.Logger(c).Warn("settings saved, but when Stripe's last event came could not be read", "error", err)
	}
	if last, err := h.status.LastEvent(ctx, paypal.Name); err == nil {
		out.PayPal.LastEventAt = last
	} else {
		middlewares.Logger(c).Warn("settings saved, but when PayPal's last event came could not be read", "error", err)
	}
	if n, err := h.payments.ThroughThisYear(ctx, paypal.Name); err == nil {
		out.PayPal.Payments = &n
	} else {
		middlewares.Logger(c).Warn("settings saved, but the payments through PayPal could not be counted", "error", err)
	}
	if charged, err := h.payments.AutopayCounts(ctx); err == nil {
		out.count(charged)
	} else {
		middlewares.Logger(c).Warn("settings saved, but the customers autopay charges could not be counted",
			"error", err)
	}
	if cards, err := h.payments.Expiring(ctx, expiringWithin); err == nil {
		out.Expiring = expiring(cards)
	} else {
		middlewares.Logger(c).Warn("settings saved, but the saved cards that expire could not be read", "error", err)
	}
	if used, err := h.payments.LastCodeUsed(ctx); err == nil {
		out.LastCode = lastCode(used)
	} else {
		middlewares.Logger(c).Warn("settings saved, but when a support code was last used could not be read",
			"error", err)
	}
	if fees, err := h.invoices.LateFeeFigures(ctx); err == nil {
		out.LateFeeFigures = lateFeeFigures(fees)
	} else {
		middlewares.Logger(c).Warn("settings saved, but the late fees added could not be read", "error", err)
	}
	if pictures, err := h.pictures(ctx); err == nil {
		out.Pictures = pictures
	} else {
		middlewares.Logger(c).Warn("settings saved, but where the brand's pictures are could not be read", "error", err)
	}
	return out
}

// pictures are where the pictures Settings › Branding names are served. A
// picture no longer kept, for which BillCycle's stands in, is served
// nowhere.
func (h *Handler) pictures(ctx context.Context) (*picturesResponse, error) {
	b := h.settings.Current().Branding
	out := &picturesResponse{}
	for _, p := range []struct {
		id    int
		where *string
	}{{b.Logo, &out.Logo}, {b.LogoDark, &out.LogoDark}, {b.Icon, &out.Icon}} {
		if p.id <= 0 {
			continue
		}
		pic, found, err := h.brand.Kept(ctx, uint64(p.id))
		if err != nil {
			return nil, err
		}
		if found {
			*p.where = pic.Path
		}
	}
	return out, nil
}

// values is every setting as the server goes by it, which is kept in memory
// and cannot fail to be read.
func (h *Handler) values(l utils.Locale) settingsResponse {
	v := h.settings.View()
	currency := h.settings.Current().General.Currency
	out := settingsResponse{
		Sections: make([]sectionResponse, 0, len(v.Sections)),
		Stripe: stripeResponse{
			WebhookURL: h.connect.WebhookURL(), Events: h.connect.Events(), Wallets: newWallets(l, h.connect.Wallets()),
		},
		PayPal: paypalResponse{
			WebhookURL: h.connect.PayPalWebhookURL(), Events: h.connect.PayPalEvents(),
			Ready: h.connect.PayPalReady(), Saving: h.payments.SavesPayPal(currency),
		},
		Online: h.connect.Ready() || h.connect.PayPalReady(),
		Paying: sheet.NewPaying(h.payments.Paying(currency)),
	}
	if ends, ok := h.settings.DebugEnds(); ok {
		out.DebugEndsAt = &ends
	}
	for _, s := range v.Sections {
		sr := sectionResponse{Name: s.Name, Settings: make([]settingResponse, 0, len(s.Settings))}
		for _, set := range s.Settings {
			r := settingResponse{
				Name: set.Name, Kind: set.Kind, Value: set.Value, Default: set.Default,
				Secret: set.Secret, Set: set.Set, Recent: set.Recent,
				Choices: set.Choices, Required: set.Required, Pinned: set.Pinned,
			}
			if set.Changed != nil {
				r.Changed = &changeResponse{At: set.Changed.At, By: set.Changed.By}
			}
			sr.Settings = append(sr.Settings, r)
		}
		out.Sections = append(out.Sections, sr)
	}
	return out
}

// save saves the changes to section the request sends, the settings by their
// own names, and answers what changed. A setting left out stays as it is.
func (h *Handler) save(c *gin.Context, section string) {
	h.saveChecked(c, section, nil)
}

// checker is asked about a change before it is saved by p, with the
// settings before and after it, and refuses it, or names what it tried
// that answered, for the answer to say.
type checker func(ctx context.Context, p *staff.Principal, before, after settingsvc.Values) ([]string, error)

// saveChecked is save, with check asked first when there is one.
func (h *Handler) saveChecked(c *gin.Context, section string, check checker) {
	var values map[string]json.RawMessage
	if !response.Bind(c, &values) {
		return
	}
	p, _ := middlewares.Staff(c)
	edit := settingsvc.Edit{Section: section, Actor: p.Actor(), Values: values, Recent: h.staff.RequireRecent(p) == nil}
	var answered []string
	if check != nil {
		edit.Check = func(ctx context.Context, before, after settingsvc.Values) error {
			var err error
			answered, err = check(ctx, p, before, after)
			return err
		}
	}
	saved, err := h.settings.Save(c.Request.Context(), edit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, savedResponse{
		Changed: orEmpty(saved.Changed), Cleared: orEmpty(saved.Cleared), Answered: answered, Settings: h.afterSave(c),
	})
}

// orEmpty is list, or an empty one for none, which JSON writes as [] rather
// than null.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
