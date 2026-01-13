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

package settings

import (
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/utils"
)

// The sections, by the names admin and the settings table have for them.
const (
	SectionGeneral = "general"
	SectionServer  = "server"
)

// Sections is every section, in the order admin shows them.
var Sections = []string{SectionGeneral, SectionServer}

// Values is every setting, as the server goes by it now.
//
// Each field of a section is one setting, named by its setting tag, and the
// section tags are the sections' names. A setting's whole name, as the table
// and config.SettingVariables have it, is the two joined by a dot. After the
// name, a tag may give options:
//
//	required  it can be changed but never emptied, and it has no default to
//	          go back to: what the business is called is typed in at first
//	          start, and is never "nothing" again.
//
// Values is copied whole by assignment, which is how Current and the hooks
// each get a copy of their own. listFields allows settings of a few plain
// kinds only, none of which a copy shares with what it was copied from: a
// list is kept as text, its items separated by commas.
type Values struct {
	General General `section:"general"`
	Server  Server  `section:"server"`
}

// General is the business itself, as its documents, its emails and the
// portal show it: what it is called and where it is, how customers reach it,
// the time it keeps, and the currency and language its customers are billed
// and written to in.
type General struct {
	BusinessName string `setting:"business_name,required"`
	// LegalName is printed on documents above the address.
	LegalName string `setting:"legal_name"`
	Address   string `setting:"address"`
	// TaxNumber is the sales tax account number or EIN printed under the
	// address, when there is one.
	TaxNumber string `setting:"tax_number"`

	// BillingEmail is where replies to BillCycle's emails go, unless Sending
	// mail says otherwise.
	BillingEmail string `setting:"billing_email,required"`
	Phone        string `setting:"phone"`
	// Website is the address without its scheme ("fjord.example"), which
	// admin draws after https://.
	Website string `setting:"website"`

	// TimeZone is the zone every time of day follows, by its IANA name: a
	// due date ends at its midnight, the morning's work runs at its hours,
	// and every time BillCycle shows is in it.
	TimeZone string `setting:"time_zone,required"`
	// DateFormat is how dates are written in English, one of DateFormats.
	// Each other language writes them its own way.
	DateFormat string `setting:"date_format"`
	// WeekStart is the first day of a week on timesheets and reports, one of
	// WeekStarts.
	WeekStart string `setting:"week_start"`

	// CustomersChoose lets each customer choose their currency, from those
	// offered, until their first invoice. Off, every customer is billed in
	// Currency, and staff cannot choose another for one.
	CustomersChoose bool `setting:"customers_choose_currency"`
	// Currency is the one every customer is billed in, or, when customers
	// choose, the one a new customer starts in.
	Currency string `setting:"currency,required"`
	// CurrenciesOffered are what customers choose from, in admin's order,
	// with Currency always among them. It is kept while customers do not
	// choose, so that letting them again offers what was offered before.
	CurrenciesOffered string `setting:"currencies_offered"`
	// Language is a new customer's, for their documents, emails and portal.
	Language string `setting:"language"`
}

// Offered is CurrenciesOffered as a list.
func (g General) Offered() []string { return splitList(g.CurrenciesOffered) }

// Server is about the server itself.
type Server struct {
	// LogLevel is how much the server logs: debug, info, warn or error.
	LogLevel string `setting:"log_level"`
}

// Level is LogLevel as the logger takes it. The setting passed its checks to
// be here, so anything else is not met.
func (s Server) Level() slog.Level {
	switch s.LogLevel {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

// The choices of the settings that have a fixed few. Their names are API
// contract, which admin has words for: add freely, never repurpose.
var (
	// DateFormats are Dec 7, 2026; 7 Dec 2026; 12/07/2026; and 2026-12-07.
	DateFormats = []string{"month_day_year", "day_month_year", "numeric", "iso"}
	// WeekStarts are the days a week may start on.
	WeekStarts = []string{"monday", "sunday"}
	// Languages are those BillCycle writes in. More come with their
	// translations.
	Languages = []string{"en"}
	// LogLevels are how much the server may log, from the most.
	LogLevels = []string{"debug", "info", "warn", "error"}
)

// choices are the settings that take one of a fixed few, by whole name, for
// admin to offer and for the checks to hold to. A setting whose choices are
// the currencies offers every one BillCycle bills in.
var choices = map[string][]string{
	"general.date_format": DateFormats,
	"general.week_start":  WeekStarts,
	"general.currency":    utils.Currencies(),
	"general.language":    Languages,
	"server.log_level":    LogLevels,
}

// FromConfig is the settings with nothing saved: what each variable says, or
// its default.
//
// What the business is called and how it is reached are left empty: first
// start asks for them. The time zone is UTC until then, the clock a server
// keeps when nobody has said otherwise, and the currency US dollars.
func FromConfig(cfg config.Config) Values {
	return Values{
		General: General{
			TimeZone:   "UTC",
			DateFormat: "month_day_year",
			WeekStart:  "monday",
			Currency:   "USD",
			Language:   "en",
		},
		Server: Server{LogLevel: levelName(cfg.App.LogLevel)},
	}
}

// levelName is the setting's word for a level config has read.
func levelName(l slog.Level) string {
	switch l {
	case slog.LevelDebug:
		return "debug"
	case slog.LevelWarn:
		return "warn"
	case slog.LevelError:
		return "error"
	}
	return "info"
}

// tidy is the settings as they are kept: spaces trimmed, and a word with more
// than one spelling given one.
func tidy(v Values) Values {
	g := &v.General
	for _, s := range []*string{&g.BusinessName, &g.LegalName, &g.TaxNumber, &g.BillingEmail, &g.Phone, &g.TimeZone} {
		*s = strings.TrimSpace(*s)
	}
	g.Address = tidyLines(g.Address)
	g.Website = tidyWebsite(g.Website)
	for _, s := range []*string{&g.DateFormat, &g.WeekStart, &g.Language} {
		*s = strings.ToLower(strings.TrimSpace(*s))
	}
	g.Currency = utils.NormalizeCurrency(g.Currency)
	g.CurrenciesOffered = tidyOffered(g.CurrenciesOffered, g.Currency, g.CustomersChoose)

	level := strings.ToLower(strings.TrimSpace(v.Server.LogLevel))
	if level == "warning" {
		// LOG_LEVEL takes either spelling, so what is saved does too.
		level = "warn"
	}
	v.Server.LogLevel = level
	return v
}

// tidyLines trims each line of an address and drops the empty ones, so that
// what is printed has no gaps a stray Return left.
func tidyLines(s string) string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// tidyWebsite is a website as it is kept, without the scheme admin draws in
// front of it or a slash at its end, so that https://fjord.example/ and
// fjord.example are the same address.
func tidyWebsite(s string) string {
	s = strings.TrimSpace(s)
	for _, scheme := range []string{"https://", "http://"} {
		if len(s) >= len(scheme) && strings.EqualFold(s[:len(scheme)], scheme) {
			s = s[len(scheme):]
			break
		}
	}
	return strings.TrimRight(s, "/")
}

// tidyOffered is the currencies offered as they are kept: codes as ISO writes
// them, each once, in the order given, with the starting currency first when
// customers choose, as it is always offered.
func tidyOffered(s, currency string, choose bool) string {
	var out []string
	if choose && currency != "" {
		out = append(out, currency)
	}
	for _, code := range splitList(s) {
		if code = utils.NormalizeCurrency(code); code != "" && !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	return strings.Join(out, ",")
}

// splitList is a list kept as text: its items, separated by commas.
func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// check says what is wrong with one section, in words for admin.
func check(section string, v Values) error {
	switch section {
	case SectionGeneral:
		return checkGeneral(v.General)
	case SectionServer:
		return checkServer(v.Server)
	}
	return fmt.Errorf("settings: no section %q", section)
}

// The longest each kind of text may be: room for any real one, and a limit
// on what a document has to fit.
const (
	maxLine    = 200
	maxAddress = 500
	maxEmail   = 254
	maxPhone   = 40
	maxTaxID   = 64
)

func checkGeneral(g General) error {
	lines := []struct {
		name, value string
		limit       int
	}{
		{"business_name", g.BusinessName, maxLine},
		{"legal_name", g.LegalName, maxLine},
		{"tax_number", g.TaxNumber, maxTaxID},
		{"billing_email", g.BillingEmail, maxEmail},
		{"phone", g.Phone, maxPhone},
		{"website", g.Website, maxLine},
	}
	for _, l := range lines {
		if strings.ContainsAny(l.value, "\r\n") || utf8.RuneCountInString(l.value) > l.limit {
			return invalid(SectionGeneral, l.name, "%s is one line, of at most %d characters.", l.limit)
		}
	}
	if utf8.RuneCountInString(g.Address) > maxAddress {
		return invalid(SectionGeneral, "address", "%s is at most %d characters.", maxAddress)
	}
	if g.BillingEmail != "" && !isAddress(g.BillingEmail) {
		return invalid(SectionGeneral, "billing_email", "%s must be an email address, such as billing@example.com.")
	}
	if g.Website != "" && !isWebsite(g.Website) {
		return invalid(SectionGeneral, "website", "%s must be an address, such as example.com.")
	}
	if !isZone(g.TimeZone) {
		return invalid(SectionGeneral, "time_zone", "%s must be one by its name, such as America/New_York.")
	}
	// In the order the page shows them, so an edit with two mistakes is
	// always told about the same one first.
	for _, c := range []struct{ name, value string }{
		{"date_format", g.DateFormat}, {"week_start", g.WeekStart}, {"currency", g.Currency}, {"language", g.Language},
	} {
		if err := oneOf(SectionGeneral, c.name, c.value); err != nil {
			return err
		}
	}
	for _, code := range g.Offered() {
		if !utils.IsCurrency(code) {
			return invalid(SectionGeneral, "currencies_offered", "%s include %s, which is not a currency BillCycle bills in.", code)
		}
	}
	if g.CustomersChoose && len(g.Offered()) < 2 {
		return invalid(SectionGeneral, "currencies_offered",
			"%s are fewer than two: offer at least two for customers to choose from, or bill everyone in one.")
	}
	return nil
}

func checkServer(s Server) error {
	return oneOf(SectionServer, "log_level", s.LogLevel)
}

// oneOf refuses a value that is not one of its setting's choices.
func oneOf(section, name, value string) error {
	allowed := choices[section+"."+name]
	if slices.Contains(allowed, value) {
		return nil
	}
	return invalid(section, name, "%s must be one of: %s.", strings.Join(allowed, ", "))
}

// invalid is a setting that does not pass, named in the details for admin to
// say so beside it. format starts with %s, which is what the setting is
// called (words), and args are what follows.
func invalid(section, setting, format string, args ...any) *apierr.Error {
	return apierr.Validation(format, append([]any{words(section + "." + setting)}, args...)...).
		WithDetails(map[string]any{"setting": setting})
}

// labels are the settings as a sentence starts with them, by whole name.
var labels = map[string]string{
	"general.business_name":             "The business name",
	"general.legal_name":                "The legal name",
	"general.address":                   "The address",
	"general.tax_number":                "The tax number",
	"general.billing_email":             "The billing email",
	"general.phone":                     "The phone number",
	"general.website":                   "The website",
	"general.time_zone":                 "The time zone",
	"general.date_format":               "The date format",
	"general.week_start":                "The first day of the week",
	"general.customers_choose_currency": "Whether customers choose their currency",
	"general.currency":                  "The currency",
	"general.currencies_offered":        "The currencies offered",
	"general.language":                  "The language",
	"server.log_level":                  "The log level",
}

// words is what a setting is called at the start of a sentence: its label,
// or its name for one without.
func words(whole string) string {
	if l, ok := labels[whole]; ok {
		return l
	}
	return whole[strings.IndexByte(whole, '.')+1:]
}

// isAddress reports whether s is an email address alone, with no name in
// front of it: what is kept is the address mail goes to.
func isAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s
}

// isWebsite reports whether s, after https://, is an address with a host that
// has a dot in it and nothing that is not part of an address.
func isWebsite(s string) bool {
	u, err := url.Parse("https://" + s)
	return err == nil && u.User == nil && strings.Contains(u.Hostname(), ".") &&
		!strings.ContainsAny(s, " \t") && u.RawQuery == "" && u.Fragment == ""
}

// isZone reports whether name is a time zone by its IANA name. Go loads an
// empty name and "Local" as zones of their own, which are not a business's.
func isZone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	_, err := time.LoadLocation(name)
	return err == nil
}
