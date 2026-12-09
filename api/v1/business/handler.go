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

// Package business is what the foot of every page says of the business and of
// BillCycle: the business's name and how to reach it, the version running, and
// the address customers sign in at, which a quote tells them they can answer
// it at; the time zone it keeps, which every page writes its times in; the
// languages it writes to customers in, which the site's pages can be read in;
// how the business looks, its logo and accent, which those pages show; what
// Settings › Customer portal lets customers do there, and how long their
// sign-in and links last, which the portal's pages follow; and whether
// customers can pay online, which the portal's sign-in says.
//
// It is public, because the pages it is for are the ones open to anybody: the
// sign-in pages, setup, the pages a link in an email opens, and the system's
// own pages. Nothing in it is more than every invoice and email the business
// sends already prints, or its pages show to whoever opens them, and the
// version is what /health reports to anybody who asks.
package business

import (
	"fmt"
	"time"

	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/settings"
)

// Handler serves the business's public facts.
type Handler struct {
	settings *settings.Service
	brand    *brand.Service
	payments *payments.Service
	version  string
	site     string
}

// NewHandler returns the handler. version is the build's, as main stamped it,
// and site the public address as people type it (config.AppConfig.PublicSite).
func NewHandler(s *settings.Service, b *brand.Service, p *payments.Service, version, site string) *Handler {
	return &Handler{settings: s, brand: b, payments: p, version: version, site: site}
}

// businessResponse is the foot of a page. Before setup has named the business
// its name and how to reach it are empty, and the page shows only what there
// is.
type businessResponse struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Phone   string `json:"phone"`
	Version string `json:"version"`
	Site    string `json:"site"`
	// TimeZone is Settings › General's time zone, by its IANA name, which
	// every page writes its times in, wherever the browser reading it is, as
	// the emails and the PDFs do: every page but admin's, for staff who chose
	// another (session.StaffResponse). It is always a zone: UTC until the
	// business has chosen one.
	TimeZone string `json:"time_zone"`
	// Language is the language a new customer starts in, which a page of the
	// site is in when neither who reads it nor their browser says another,
	// and Languages those the business writes to customers in, it among them,
	// which every page of the site can be read in.
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
	// Brand is how the business looks; null when it could not be read, and
	// the page is BillCycle's.
	Brand *brandResponse `json:"brand"`
	// Portal is what customers can do in the portal, and how long their
	// sign-in and links last, as Settings › Customer portal has it now.
	Portal portalResponse `json:"portal"`
	// Notice is the portal's notice while it shows, which a customer's page
	// shows under its bar, and "" while it does not (settings.Service.Notice).
	Notice string `json:"notice"`
	// CanPay is whether customers can pay online now: a way to pay goes
	// through a provider that takes payments, and Settings › Customer portal
	// lets them pay (payments.Service.CanPay). The portal's sign-in says
	// what customers sign in to do by it, as every invoice's note on paying
	// already says whether it can be paid online.
	CanPay bool `json:"can_pay"`
}

// portalResponse is Settings › Customer portal as the portal's pages follow
// it: each switch of what customers can do, whether passwords are taken and
// new customers invited, what an emailed link may do, and the three lengths
// as lengths of time are written ("15m", "720h"). Where staff are told of a
// cancellation is staff's own, and is left out.
type portalResponse struct {
	Pay             bool   `json:"pay"`
	Approve         bool   `json:"approve"`
	SaveMethods     bool   `json:"save_methods"`
	Autopay         bool   `json:"autopay"`
	CompanyDetails  bool   `json:"company_details"`
	People          bool   `json:"people"`
	Cancel          bool   `json:"cancel"`
	Invite          bool   `json:"invite"`
	Passwords       bool   `json:"passwords"`
	LinkFor         string `json:"link_for"`
	StayFor         string `json:"stay_for"`
	LinksFor        string `json:"links_for"`
	ApproveFromLink bool   `json:"approve_from_link"`
	PayFromLink     bool   `json:"pay_from_link"`
}

func newPortalResponse(p settings.Portal) portalResponse {
	return portalResponse{
		Pay: p.Pay, Approve: p.Approve, SaveMethods: p.SaveMethods, Autopay: p.Autopay, CompanyDetails: p.CompanyDetails,
		People: p.People, Cancel: p.Cancel, Invite: p.Invite, Passwords: p.Passwords, LinkFor: length(p.LinkFor),
		StayFor: length(p.StayFor), LinksFor: length(p.LinksFor), ApproveFromLink: p.ApproveFromLink,
		PayFromLink: p.PayFromLink,
	}
}

// length is a length of time as the settings write one: "15m", "1h", "720h".
func length(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", d/time.Hour)
	}
	return fmt.Sprintf("%dm", d/time.Minute)
}

// brandResponse is how the business looks, as the site's pages show it:
// where its logo is served, BillCycle's until it has its own (own), the
// light version of it for dark grounds and its icon, "" for none, Powered
// by BillCycle, and the accent with its partners.
type brandResponse struct {
	Logo      string         `json:"logo"`
	LogoDark  string         `json:"logo_dark"`
	Icon      string         `json:"icon"`
	Own       bool           `json:"own"`
	PoweredBy string         `json:"powered_by"`
	Accent    accentResponse `json:"accent"`
}

// accentResponse is the accent on light pages and the shade of it on dark
// ones, each with the colour of text on it (brand.Accent).
type accentResponse struct {
	Light   string `json:"light"`
	OnLight string `json:"on_light"`
	Dark    string `json:"dark"`
	OnDark  string `json:"on_dark"`
}

func newBrandResponse(b brand.Brand) *brandResponse {
	return &brandResponse{
		Logo: b.Logo.Path, LogoDark: b.LogoDark.Path, Icon: b.Icon.Path, Own: b.Own, PoweredBy: b.PoweredBy.Path,
		Accent: accentResponse{Light: b.Accent.Light, OnLight: b.Accent.OnLight, Dark: b.Accent.Dark,
			OnDark: b.Accent.OnDark},
	}
}
