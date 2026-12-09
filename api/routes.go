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

// Package api registers everything this server answers on.
//
// Routing is written at three levels, and each level knows only about the one
// below it:
//
//	api/routes.go                what exists outside a version — /health, /metrics, /brand/, the fallback
//	api/v1/routes.go             which resource packages make up v1, and their tiers
//	api/v1/<resource>/routes.go  the paths of one resource
//
// Reading the top file tells you the shape of the server; reading a resource
// file tells you the shape of that resource. Neither requires holding the other
// in your head.
package api

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/api/metrics"
	"github.com/billcycle/billcycle/api/ui"
	v1 "github.com/billcycle/billcycle/api/v1"
	"github.com/billcycle/billcycle/build"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/earlier"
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

// Part is which of BillCycle's two sides a listener serves: both of them at one
// address, or the site and admin each at its own.
type Part = v1.Part

// The parts there are.
const (
	Both      = v1.Both
	SiteOnly  = v1.SiteOnly
	AdminOnly = v1.AdminOnly
)

// Deps is everything the API needs, constructed in main and passed in.
type Deps struct {
	// Part is which side the listener serves, which is both unless admin has
	// an address of its own.
	Part     Part
	Config   config.Config
	Log      *slog.Logger
	Metrics  *metrics.Registry
	DB       *gorm.DB
	Staff    *staff.Service
	Settings *settings.Service
	Mail     *mail.Service
	// MailDomain checks the domain email is from, for Sending mail.
	MailDomain *maildomain.Checker
	// EmailTemplates are the templates staff write for emails.
	EmailTemplates *mail.Templates
	Status         *status.Service
	Home           *home.Service
	// Brand answers the brand's pictures at /brand/.
	Brand *brand.Service
	// Files keeps the files staff upload.
	Files     *files.Service
	Customers *customers.Service
	// CustomFields are the business's own fields.
	CustomFields *customfields.Service
	Activity     *activity.Service
	Taxes        *taxes.Service
	Products     *products.Service
	Counters     *counters.Service
	Invoices     *invoices.Service
	Payments     *payments.Service
	Portal       *portal.Service
	Search       *search.Service
	// Subscriptions keeps the subscriptions, and what each invoice they
	// make bills.
	Subscriptions *subscriptions.Service
	// CreditNotes are the credit notes, and the account credit customers
	// hold.
	CreditNotes *creditnotes.Service
	// Quotes are the quotes.
	Quotes *quotes.Service
	// Projects are the projects, and the tasks there are to do on each.
	Projects *projects.Service
	// Time is the time staff log, and the timers running.
	Time *timekeeping.Service
	// Imports bring a business's records in from an import file, and take
	// them back out.
	Imports *imports.Service
	// Exports take everything back out, or a period of it for the
	// accountant.
	Exports *exports.Service
	// Earlier finds where the earlier links an import kept lead, which the
	// site answers.
	Earlier *earlier.Service
	// Reports adds up the figures behind the business.
	Reports *reports.Service
	// Connect tries Stripe's keys and PayPal's, and puts them in force.
	Connect *connect.Service
	// DevPay is the development stand-in for the payment provider, nil but
	// on a server run with BILLING_PROVIDER=dev.
	DevPay *devpay.Provider
	// DevPayPal is the development stand-in for PayPal, likewise.
	DevPayPal *devpaypal.Provider
}

// RegisterAPI mounts everything that is not the fallback. /health and the
// brand's pictures are on every listener; the metrics, which are the whole
// server's, are on the site's, where a scraper finds them whether or not admin
// has an address of its own.
func RegisterAPI(r *gin.Engine, d Deps) {
	r.GET("/health", healthHandler(d))
	r.GET(brand.Path+":name", brandPicture(d.Brand))

	if d.Metrics != nil && d.Part.Site() {
		r.GET("/metrics", metrics.RequireToken(d.Config.Server.MetricsToken), d.Metrics.Handler())
	}

	v1.RegisterRoutes(r.Group("/api/v1"), v1.Deps{
		Part:           d.Part,
		Config:         d.Config,
		Log:            d.Log,
		DB:             d.DB,
		Staff:          d.Staff,
		Settings:       d.Settings,
		Mail:           d.Mail,
		MailDomain:     d.MailDomain,
		EmailTemplates: d.EmailTemplates,
		Status:         d.Status,
		Home:           d.Home,
		Files:          d.Files,
		Brand:          d.Brand,
		Customers:      d.Customers,
		CustomFields:   d.CustomFields,
		Activity:       d.Activity,
		Taxes:          d.Taxes,
		Products:       d.Products,
		Counters:       d.Counters,
		Invoices:       d.Invoices,
		Payments:       d.Payments,
		Portal:         d.Portal,
		Search:         d.Search,
		Connect:        d.Connect,
		Subscriptions:  d.Subscriptions,
		CreditNotes:    d.CreditNotes,
		Quotes:         d.Quotes,
		Projects:       d.Projects,
		Time:           d.Time,
		Imports:        d.Imports,
		Exports:        d.Exports,
		Reports:        d.Reports,
		DevPay:         d.DevPay,
		DevPayPal:      d.DevPayPal,
	})
}

// RegisterFallback mounts the web interface, which answers every path the
// router did not match: admin's pages under /admin, and the site's at every
// other address, but for the earlier links an import kept, which the site
// sends on to the links they lead to. Where admin has an address of its own,
// its pages are at the root there, and nowhere on the site.
//
// It must be called last: it claims Gin's NoRoute handler, and anything
// registered afterwards would be unreachable for paths the router does not
// match.
func RegisterFallback(r *gin.Engine, d Deps) {
	pages := ui.Pages{Site: d.Part.Site()}
	switch d.Part {
	case Both:
		pages.AdminBase = ui.AdminPath + "/"
	case AdminOnly:
		pages.AdminBase, pages.SiteURL = "/", d.Config.App.PublicURL
	}
	if d.Brand != nil {
		// The site's page carries the business's look; a nil service would
		// be an interface that is not nil, which the page would call.
		pages.Looks = d.Brand
	}
	if d.Earlier != nil {
		// Likewise.
		pages.Earlier = d.Earlier
	}
	if d.Settings != nil {
		pages.Languages = func() ([]string, string) {
			g := d.Settings.Current().General
			return g.Written(), g.Language
		}
	}
	ui.RegisterRoutes(r, d.Log, pages)
}

// healthResponse is what /health returns.
//
// It reports the pieces separately rather than a single boolean, because the
// failure modes need different responses from whoever is looking: a database
// that is unreachable is an outage, and an interface that was not compiled in
// is a build problem.
type healthResponse struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	Database string `json:"database"`
	UI       bool   `json:"ui"`
}

func healthHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		resp := healthResponse{
			Status:   "ok",
			Version:  d.Config.App.Version,
			Database: "ok",
			UI:       build.HasSPA(),
		}

		status := http.StatusOK
		if d.DB == nil {
			resp.Status, resp.Database, status = "degraded", "not configured", http.StatusServiceUnavailable
		} else if sqlDB, err := d.DB.DB(); err != nil {
			resp.Status, resp.Database, status = "degraded", "unavailable", http.StatusServiceUnavailable
		} else if err := sqlDB.PingContext(c.Request.Context()); err != nil {
			resp.Status, resp.Database, status = "degraded", "unreachable", http.StatusServiceUnavailable
		}

		// The probe must never be answered from a cache. An intermediary that
		// held this for even a few seconds would report a dead server as
		// healthy for exactly as long as it mattered.
		c.Header("Cache-Control", "no-store")
		c.JSON(status, resp)
	}
}
