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
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
)

func TestTheSettings(t *testing.T) {
	var got []string
	for _, f := range fields {
		got = append(got, f.whole+" "+f.kind())
	}
	want := []string{
		"general.business_name text", "general.legal_name text", "general.address text", "general.tax_number text",
		"general.billing_email text", "general.phone text", "general.website text",
		"general.time_zone text", "general.date_format text", "general.week_start text",
		"general.customers_choose_currency boolean", "general.currency text", "general.currencies_offered text",
		"general.language text",
		"general.languages_offered text",
		"branding.logo integer", "branding.logo_dark integer", "branding.icon integer", "branding.accent text",
		"invoicing.invoice_format text", "invoicing.invoice_digits integer", "invoicing.restart_each_year boolean",
		"invoicing.payment_format text", "invoicing.payment_digits integer",
		"invoicing.credit_note_format text", "invoicing.credit_note_digits integer",
		"invoicing.quote_format text", "invoicing.quote_digits integer", "invoicing.payment_terms integer",
		"invoicing.quote_days integer", "invoicing.quote_deposit integer", "invoicing.quote_terms text",
		"invoicing.invoice_note text", "invoicing.paper_size text",
		"invoicing.attach_pdf boolean", "invoicing.pdf_name text", "invoicing.stamps boolean",
		"taxes.tax_by text", "taxes.tax_prices text", "taxes.tax_rounding text", "taxes.tax_show_rates boolean",
		"taxes.tax_invoice_heading boolean", "taxes.tax_counts text",
		"taxes.tax_ask_certificate boolean", "taxes.tax_late_fees boolean",
		"taxes.tax_eu_vat boolean", "taxes.tax_eu_number text", "taxes.tax_eu_consumers text",
		"taxes.tax_eu_reverse_charge boolean",
		"payments.offer_cards boolean", "payments.offer_bank_accounts boolean", "payments.card_fee boolean",
		"payments.card_fee_percent number", "payments.card_fee_fixed integer", "payments.card_fee_wording text",
		"payments.offer_paypal boolean", "payments.paypal_saving boolean", "payments.paypal_fee boolean",
		"payments.paypal_fee_percent number", "payments.paypal_fee_fixed integer", "payments.paypal_fee_wording text",
		"payments.part_payments boolean", "payments.part_payment_least integer", "payments.hand_methods text",
		"stripe.stripe_publishable_key text", "stripe.stripe_secret_key text", "stripe.stripe_webhook_secret text",
		"stripe.stripe_account text", "stripe.stripe_account_name text",
		"paypal.paypal_client_id text", "paypal.paypal_secret text", "paypal.paypal_live boolean",
		"paypal.paypal_webhook_id text", "paypal.paypal_account_name text", "paypal.paypal_account_email text",
		"paypal.paypal_vault boolean",
		"autopay.support_code boolean", "autopay.agreement text", "autopay.bank_accounts boolean",
		"autopay.charge_on text", "autopay.email_before boolean", "autopay.email_before_days integer",
		"autopay.retry_days text", "autopay.email_failed boolean", "autopay.after_last text",
		"autopay.pause_subscription boolean", "autopay.tell_staff boolean", "autopay.expiry_reminder integer",
		"late_fees.remind_before boolean", "late_fees.remind_before_days integer", "late_fees.remind_after text",
		"late_fees.skip_autopay boolean", "late_fees.skip_clearing boolean", "late_fees.add_fees boolean",
		"late_fees.fee_percent number", "late_fees.fee_least integer", "late_fees.fee_after integer",
		"late_fees.fee_every integer", "late_fees.fee_most integer", "late_fees.tell_customer boolean",
		"portal.pay boolean", "portal.approve boolean", "portal.save_methods boolean", "portal.autopay boolean",
		"portal.company_details boolean", "portal.people boolean", "portal.cancel boolean", "portal.tell_staff_at text",
		"portal.invite boolean", "portal.link_for duration", "portal.passwords boolean", "portal.stay_for duration",
		"portal.links_for duration", "portal.approve_from_link boolean", "portal.pay_from_link boolean",
		"portal.notice text", "portal.notice_from text", "portal.notice_until text",
		"mail.from_name text", "mail.from_address text", "mail.reply_to text", "mail.copy_to text",
		"mail.smtp_host text", "mail.smtp_port integer", "mail.smtp_security text", "mail.smtp_username text",
		"mail.smtp_password text", "mail.smtp_timeout duration", "mail.keep_trying duration", "mail.dkim_selector text",
		"mail.bounce_address text", "mail.bounces boolean", "mail.imap_host text", "mail.imap_port integer",
		"mail.imap_security text", "mail.imap_username text", "mail.imap_password text", "mail.imap_folder text",
		"signin.directory boolean", "signin.directory_servers text", "signin.directory_ca text",
		"signin.bind_dn text", "signin.bind_password text", "signin.base_dn text", "signin.user_filter text",
		"signin.directory_groups text",
		"signin.password_length integer", "signin.refuse_common boolean", "signin.lock_tries integer",
		"signin.lock_minutes integer", "signin.reset_link_lasts duration", "signin.two_step boolean",
		"signin.idle_after duration", "signin.session_lasts duration",
		"server.log_level text", "server.debug_for text",
		"server.subscriptions_at text", "server.milestones_at text", "server.autopay_at text",
		"server.reminders_at text", "server.domain_check_at text", "server.card_expiry_at text",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fields = %q, want %q", got, want)
	}
	// Each setting the environment may decide is one this version has, so a
	// variable is never read for nothing.
	for whole, variable := range config.SettingVariables {
		section, name, _ := strings.Cut(whole, ".")
		if _, ok := findField(section, name); !ok {
			t.Errorf("%s pins %s, which is not a setting", variable, whole)
		}
	}
	// Each setting is said in a sentence by what it is called, and each with
	// choices offers some.
	for _, f := range fields {
		if _, ok := labels[f.whole]; !ok {
			t.Errorf("%s has no label", f.whole)
		}
	}
	for whole, list := range choices {
		section, name, _ := strings.Cut(whole, ".")
		if _, ok := findField(section, name); !ok || len(list) == 0 {
			t.Errorf("choices for %s, which is not a setting or has none", whole)
		}
	}
	// Each secret bound to a server, and each setting that names where it
	// goes, is one there is: apply finds them by name, and a name that found
	// nothing would keep the secret from following a new server in name only.
	for secret, servers := range addresses {
		for _, whole := range append([]string{secret}, servers...) {
			if _, ok := findWhole(whole); !ok {
				t.Errorf("addresses names %s, which is not a setting", whole)
			}
		}
	}
	if f, ok := findWhole("mail.smtp_hostname"); ok {
		t.Errorf("findWhole found %+v for a setting there is not", f)
	}
}

// A setting without a label, as one added without its words would be, is
// still said in a sentence, by its own name.
func TestWords(t *testing.T) {
	if got := words("server.log_level"); got != "The log level" {
		t.Errorf("words(server.log_level) = %q, want its label", got)
	}
	if got := words("server.notice"); got != "notice" {
		t.Errorf("words(server.notice) = %q, want its own name", got)
	}
}

// A length of time is sent with its unit: "90" could be seconds or minutes,
// so it is refused rather than guessed at.
func TestALengthOfTimeIsSentWithItsUnit(t *testing.T) {
	for _, raw := range []string{`"90"`, `"soon"`} {
		var s sample
		rv := reflect.ValueOf(&s).Elem().FieldByName("Wait")
		if err := fromJSON(rv, json.RawMessage(raw)); !errors.Is(err, errWrongType) {
			t.Errorf("fromJSON(%s) = %v, want errWrongType", raw, err)
		}
		if s.Wait != 0 {
			t.Errorf("fromJSON(%s) set the length to %v", raw, s.Wait)
		}
	}
}

func TestRequiredSettings(t *testing.T) {
	var got []string
	for _, f := range fields {
		if f.required {
			got = append(got, f.whole)
		}
	}
	want := []string{"general.business_name", "general.billing_email", "general.time_zone", "general.currency"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("required = %q, want %q", got, want)
	}
}

func TestSecretAndRecentSettings(t *testing.T) {
	var secret, recent []string
	for _, f := range fields {
		if f.secret {
			secret = append(secret, f.whole)
		}
		if f.recent {
			recent = append(recent, f.whole)
		}
	}
	if want := []string{
		"stripe.stripe_secret_key", "stripe.stripe_webhook_secret", "paypal.paypal_secret", "mail.smtp_password", "mail.imap_password",
		"signin.bind_password",
	}; !reflect.DeepEqual(secret, want) {
		t.Fatalf("secret = %q, want %q", secret, want)
	}
	if want := []string{
		"stripe.stripe_publishable_key", "stripe.stripe_secret_key", "stripe.stripe_webhook_secret",
		"paypal.paypal_client_id", "paypal.paypal_secret",
		"portal.link_for", "portal.stay_for", "portal.links_for",
		"mail.smtp_host", "mail.smtp_password", "mail.imap_host", "mail.imap_password",
		"signin.directory", "signin.directory_servers", "signin.directory_ca", "signin.bind_dn",
		"signin.bind_password", "signin.base_dn", "signin.user_filter", "signin.directory_groups",
		"signin.password_length", "signin.refuse_common", "signin.lock_tries", "signin.lock_minutes",
		"signin.reset_link_lasts", "signin.two_step", "signin.idle_after", "signin.session_lasts",
	}; !reflect.DeepEqual(recent, want) {
		t.Fatalf("recent = %q, want %q", recent, want)
	}
	// Each secret bound to a server is a secret, and each setting it is
	// bound to a setting of its section, so that both are in the one edit
	// that changes them.
	for secret, servers := range addresses {
		sf, ok := findWhole(secret)
		for _, address := range servers {
			af, found := findWhole(address)
			if !ok || !found || !sf.secret || sf.section != af.section {
				t.Errorf("%s is bound to %s", secret, address)
			}
		}
	}
}

func TestTheLogLevel(t *testing.T) {
	for _, level := range []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError} {
		t.Run(level.String(), func(t *testing.T) {
			v := FromConfig(config.Config{App: config.AppConfig{LogLevel: level}})
			if err := check(SectionServer, v); err != nil {
				t.Fatalf("the environment's %s does not pass: %v", level, err)
			}
			if got := v.Server.Level(); got != level {
				t.Fatalf("%s came back as %s", level, got)
			}
		})
	}

	tests := []struct {
		saved string
		want  string // "" when refused
	}{
		{"debug", "debug"},
		{" DEBUG ", "debug"},
		{"Warning", "warn"},
		{"error", "error"},
		{"loud", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.saved), func(t *testing.T) {
			s := defaults().Server
			s.LogLevel = tt.saved
			v := tidy(Values{Server: s})
			err := check(SectionServer, v)
			if tt.want == "" {
				if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation {
					t.Fatalf("check = %v, want a validation error", err)
				}
				return
			}
			if err != nil || v.Server.LogLevel != tt.want {
				t.Fatalf("kept as %q (%v), want %q", v.Server.LogLevel, err, tt.want)
			}
		})
	}
}

// sample has a field of each kind a setting may be, for the conversions to be
// tried on before any setting is of it.
type sample struct {
	Text  string
	Count int
	Share float64
	On    bool
	Wait  time.Duration
}

func TestConversions(t *testing.T) {
	tests := []struct {
		field     string
		value     any
		text      string
		json      string
		shown     any
		badText   string
		wrongJSON string
	}{
		{"Text", "hello", "hello", `"hello"`, "hello", "", `3`},
		{"Count", 42, "42", `42`, 42, "forty-two", `1.5`},
		{"Share", 2.5, "2.5", `2.5`, 2.5, "half", `"2.5"`},
		{"On", true, "true", `true`, true, "yes", `"true"`},
		{"Wait", 90 * time.Minute, "1h30m", `" 1h30m "`, "1h30m", "90", `5400`},
	}
	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			var s sample
			rv := reflect.ValueOf(&s).Elem().FieldByName(tt.field)
			rv.Set(reflect.ValueOf(tt.value))
			if got := toText(rv); got != tt.text {
				t.Errorf("toText = %q, want %q", got, tt.text)
			}
			if got := shown(rv); got != tt.shown {
				t.Errorf("shown = %v, want %v", got, tt.shown)
			}

			// What the table holds and what the API sends both come back as
			// the value.
			for _, read := range []func(reflect.Value) error{
				func(rv reflect.Value) error { return fromText(rv, tt.text) },
				func(rv reflect.Value) error { return fromJSON(rv, json.RawMessage(tt.json)) },
			} {
				var back sample
				brv := reflect.ValueOf(&back).Elem().FieldByName(tt.field)
				if err := read(brv); err != nil || brv.Interface() != tt.value {
					t.Errorf("read back %v (%v), want %v", brv.Interface(), err, tt.value)
				}
			}

			if tt.badText != "" {
				if err := fromText(rv, tt.badText); err == nil {
					t.Errorf("fromText(%q) was read", tt.badText)
				}
			}
			for _, raw := range []string{tt.wrongJSON, `null`, ` null `, ``} {
				if err := fromJSON(rv, json.RawMessage(raw)); !errors.Is(err, errWrongType) {
					t.Errorf("fromJSON(%q) = %v, want errWrongType", raw, err)
				}
			}
			if got := rv.Interface(); got != tt.value {
				t.Errorf("what was refused changed the value to %v", got)
			}
		})
	}
}

func TestATypeTheTableCannotHold(t *testing.T) {
	var s struct{ Tags []string }
	rv := reflect.ValueOf(&s).Elem().Field(0)
	if err := fromText(rv, "a,b"); err == nil {
		t.Error("fromText took a list")
	}
	if err := fromJSON(rv, json.RawMessage(`["a"]`)); !errors.Is(err, errWrongType) {
		t.Errorf("fromJSON = %v, want errWrongType", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("toText wrote a list as text")
		}
	}()
	toText(rv)
}

func TestFormatDuration(t *testing.T) {
	for in, want := range map[time.Duration]string{
		10 * time.Minute: "10m", time.Hour: "1h", 90 * time.Minute: "1h30m", 15 * time.Second: "15s",
		90 * time.Second: "1m30s", 0: "0s", time.Hour + 30*time.Second: "1h0m30s",
	} {
		if got := formatDuration(in); got != want {
			t.Errorf("formatDuration(%s) = %q, want %q", in, got, want)
		}
	}
}

// A setting declared wrongly stops the server's tests, rather than being
// left out of the settings without a word.
func TestSettingsDeclaredWrongly(t *testing.T) {
	type Section struct {
		A string `setting:"a"`
	}
	tests := []struct {
		name string
		typ  reflect.Type
		want string
	}{
		{"a section without its tag", reflect.TypeFor[struct{ S Section }](), "section tag"},
		{"a section that is not a struct", reflect.TypeFor[struct {
			S string `section:"s"`
		}](), "section tag"},
		{"a field without a setting tag", reflect.TypeFor[struct {
			S struct{ A string } `section:"s"`
		}](), "setting tag"},
		{"an option that is not one", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a,optional"`
			} `section:"s"`
		}](), "not one"},
		{"options without a name", reflect.TypeFor[struct {
			S struct {
				A string `setting:",required"`
			} `section:"s"`
		}](), "setting tag"},
		{"a dot in a name", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a.b"`
			} `section:"s"`
		}](), "setting tag"},
		{"a type the table cannot hold", reflect.TypeFor[struct {
			S struct {
				A []string `setting:"a"`
			} `section:"s"`
		}](), "cannot hold"},
		{"a secret that is not text", reflect.TypeFor[struct {
			S struct {
				A int `setting:"a,secret"`
			} `section:"s"`
		}](), "secret"},
		{"a secret that cannot be removed", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a,secret,required"`
			} `section:"s"`
		}](), "secret"},
		{"two settings with one name", reflect.TypeFor[struct {
			S struct {
				A string `setting:"a"`
				B string `setting:"a"`
			} `section:"s"`
		}](), "two settings"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if p, _ := recover().(string); !strings.Contains(p, tt.want) {
					t.Fatalf("panicked with %q, want it to mention %q", p, tt.want)
				}
			}()
			listFields(tt.typ)
		})
	}

	got := listFields(reflect.TypeFor[struct {
		S Section `section:"s"`
		T struct {
			B string `setting:"b,required"`
		} `section:"t"`
	}]())
	if len(got) != 2 || got[0].whole != "s.a" || got[0].required || got[1].whole != "t.b" || !got[1].required {
		t.Fatalf("sections declared rightly gave %+v", got)
	}
}
