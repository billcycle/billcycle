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
	"bytes"
	"errors"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/testsupport"
)

// smtpPassword is the mail server's, as Fjord Works's Admin types it.
const smtpPassword = "correct horse battery"

// fjordMail is Settings › Sending mail with Fjord Works's server set.
func fjordMail() Mail {
	m := defaults().Mail
	m.SMTPHost, m.SMTPUsername, m.SMTPPassword = "mail.fjord.example", "billing@fjord.example", smtpPassword
	return m
}

// reading has m's bounced email read from a mailbox of Fjord Works's.
func reading(m *Mail) {
	m.Bounces, m.IMAPHost, m.IMAPUsername, m.IMAPPassword = true, "imap.fjord.example", "bounces@fjord.example", "correct horse"
}

// server is the edit that sets Fjord Works's server.
func server() map[string]any {
	return map[string]any{"smtp_host": "mail.fjord.example", "smtp_username": "billing@fjord.example", "smtp_password": smtpPassword}
}

// recent is e made with the password typed lately.
func recent(e Edit) Edit {
	e.Recent = true
	return e
}

// viewOf is one setting as admin is shown it.
func viewOf(t *testing.T, s *Service, section, name string) SettingView {
	t.Helper()
	for _, sv := range s.View().Sections {
		for _, set := range sv.Settings {
			if sv.Name == section && set.Name == name {
				return set
			}
		}
	}
	t.Fatalf("no setting %s.%s", section, name)
	return SettingView{}
}

func TestMailIsTidied(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Mail)
		want   func(Mail) bool
	}{
		{"spaces around the addresses", func(m *Mail) { m.FromAddress, m.CopyTo = " billing@fjord.example ", " books@fjord.example" },
			func(m Mail) bool {
				return m.FromAddress == "billing@fjord.example" && m.CopyTo == "books@fjord.example"
			}},
		{"a server in capitals, with DNS's dot", func(m *Mail) { m.SMTPHost = " Mail.Fjord.example. " },
			func(m Mail) bool { return m.SMTPHost == "mail.fjord.example" }},
		{"security in capitals", func(m *Mail) { m.SMTPSecurity = " STARTTLS" },
			func(m Mail) bool { return m.SMTPSecurity == "starttls" }},
		// Spaces may be part of a password, so it is kept as typed.
		{"a password with spaces around it", func(m *Mail) { m.SMTPPassword = " pass word " },
			func(m Mail) bool { return m.SMTPPassword == " pass word " }},
		{"a mailbox's server in capitals, with spaces around the rest", func(m *Mail) {
			m.IMAPHost, m.IMAPSecurity, m.IMAPUsername = "IMAP.Fjord.example.", " TLS ", " bounces@fjord.example "
			m.BounceAddress, m.IMAPFolder, m.IMAPPassword = " bounces@fjord.example ", " Mail/Bounces ", " pass word "
		}, func(m Mail) bool {
			return m.IMAPHost == "imap.fjord.example" && m.IMAPSecurity == "tls" && m.IMAPUsername == "bounces@fjord.example" &&
				m.BounceAddress == "bounces@fjord.example" && m.IMAPFolder == "Mail/Bounces" && m.IMAPPassword == " pass word "
		}},
		{"no folder", func(m *Mail) { m.IMAPFolder = " " }, func(m Mail) bool { return m.IMAPFolder == "INBOX" }},
		{"a selector in capitals", func(m *Mail) { m.DKIMSelector = " S1 " },
			func(m Mail) bool { return m.DKIMSelector == "s1" }},
		{"a selector pasted as the name its key is under", func(m *Mail) { m.DKIMSelector = "s1._domainkey.example.com" },
			func(m Mail) bool { return m.DKIMSelector == "s1" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			v.Mail = fjordMail()
			tt.change(&v.Mail)
			if got := tidy(v).Mail; !tt.want(got) {
				t.Fatalf("tidied to %+v", got)
			}
		})
	}
}

func TestMailIsChecked(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Mail)
		setting string // "" when it passes
	}{
		{"with Fjord Works's server", func(*Mail) {}, ""},
		{"no server yet", func(m *Mail) { *m = defaults().Mail }, ""},
		{"a from name on two lines", func(m *Mail) { m.FromName = "Fjord\nWorks" }, "from_name"},
		{"a from address that is not one", func(m *Mail) { m.FromAddress = "billing" }, "from_address"},
		{"a from address with a name", func(m *Mail) { m.FromAddress = "Billing <billing@fjord.example>" }, "from_address"},
		{"a reply-to address that is not one", func(m *Mail) { m.ReplyTo = "replies" }, "reply_to"},
		{"a copy address that is not one", func(m *Mail) { m.CopyTo = "books@" }, "copy_to"},
		{"a server with its scheme", func(m *Mail) { m.SMTPHost = "smtp://mail.fjord.example" }, "smtp_host"},
		{"a server with its port", func(m *Mail) { m.SMTPHost = "mail.fjord.example:587" }, "smtp_host"},
		{"a server with a space", func(m *Mail) { m.SMTPHost = "mail fjord.example" }, "smtp_host"},
		{"a server by its address", func(m *Mail) { m.SMTPHost = "192.0.2.25" }, ""},
		{"a server by its IPv6 address", func(m *Mail) { m.SMTPHost = "2001:db8::25" }, ""},
		{"a relay in a container network", func(m *Mail) {
			m.SMTPHost, m.SMTPSecurity, m.SMTPUsername, m.SMTPPassword = "smtp_relay", "none", "", ""
		}, ""},
		{"a server name longer than DNS allows", func(m *Mail) { m.SMTPHost = strings.Repeat("mail.", 51) + "io" }, "smtp_host"},
		{"a server with an empty label", func(m *Mail) { m.SMTPHost = "mail..fjord.example" }, "smtp_host"},
		{"a label longer than DNS allows", func(m *Mail) { m.SMTPHost = strings.Repeat("m", 64) + ".fjord.example" }, "smtp_host"},
		{"a label that starts with a hyphen", func(m *Mail) { m.SMTPHost = "-mail.fjord.example" }, "smtp_host"},
		{"a label that ends with a hyphen", func(m *Mail) { m.SMTPHost = "mail-.fjord.example" }, "smtp_host"},
		{"port 0", func(m *Mail) { m.SMTPPort = 0 }, "smtp_port"},
		{"a port beyond the last", func(m *Mail) { m.SMTPPort = 65536 }, "smtp_port"},
		{"security that is not one", func(m *Mail) { m.SMTPSecurity = "ssl" }, "smtp_security"},
		{"no security with a password", func(m *Mail) { m.SMTPSecurity = "none" }, "smtp_security"},
		{"a username without its password", func(m *Mail) { m.SMTPPassword = "" }, "smtp_password"},
		{"a password without its username", func(m *Mail) { m.SMTPUsername = "" }, "smtp_username"},
		{"a username on two lines", func(m *Mail) { m.SMTPUsername = "billing\n@fjord.example" }, "smtp_username"},
		{"a username too long", func(m *Mail) { m.SMTPUsername = strings.Repeat("x", maxLine+1) }, "smtp_username"},
		{"a password without a server", func(m *Mail) { m.SMTPHost = "" }, "smtp_host"},
		{"a username without a server", func(m *Mail) { m.SMTPHost, m.SMTPPassword = "", "" }, ""},
		{"a password too long", func(m *Mail) { m.SMTPPassword = strings.Repeat("x", maxSecret+1) }, "smtp_password"},
		{"a wait under a second", func(m *Mail) { m.SMTPTimeout = 500 * time.Millisecond }, "smtp_timeout"},
		{"a wait over five minutes", func(m *Mail) { m.SMTPTimeout = 6 * time.Minute }, "smtp_timeout"},
		{"trying for three days", func(m *Mail) { m.KeepTrying = 72 * time.Hour }, ""},
		{"trying for a week", func(m *Mail) { m.KeepTrying = 7 * 24 * time.Hour }, "keep_trying"},
		{"a bounce address that is not one", func(m *Mail) { m.BounceAddress = "bounces" }, "bounce_address"},
		{"bounces read", func(m *Mail) { reading(m) }, ""},
		{"bounces read by STARTTLS, from a folder of their own", func(m *Mail) {
			reading(m)
			m.IMAPSecurity, m.IMAPPort, m.IMAPFolder = "starttls", 143, "Mail/Unzustellbar & Zurück"
		}, ""},
		{"bounces read from this server, in the clear", func(m *Mail) {
			reading(m)
			m.IMAPHost, m.IMAPSecurity = "127.0.0.1", "none"
		}, ""},
		{"bounces read from this server by name", func(m *Mail) {
			reading(m)
			m.IMAPHost, m.IMAPSecurity = "localhost", "none"
		}, ""},
		{"a mailbox elsewhere, in the clear", func(m *Mail) {
			reading(m)
			m.IMAPSecurity = "none"
		}, "imap_security"},
		{"a mailbox with its port", func(m *Mail) { m.IMAPHost = "imap.fjord.example:993" }, "imap_host"},
		{"a mailbox's port 0", func(m *Mail) { m.IMAPPort = 0 }, "imap_port"},
		{"a mailbox's port beyond the last", func(m *Mail) { m.IMAPPort = 65536 }, "imap_port"},
		{"a mailbox's security that is not one", func(m *Mail) { m.IMAPSecurity = "ssl" }, "imap_security"},
		{"a mailbox's username on two lines", func(m *Mail) { m.IMAPUsername = "bounces\n@fjord.example" }, "imap_username"},
		{"a folder too long", func(m *Mail) { m.IMAPFolder = strings.Repeat("x", maxLine+1) }, "imap_folder"},
		{"a mailbox's password too long", func(m *Mail) { m.IMAPPassword = strings.Repeat("x", maxSecret+1) }, "imap_password"},
		{"a mailbox's password without its server", func(m *Mail) { m.IMAPPassword = "correct horse" }, "imap_host"},
		{"bounces read from nowhere", func(m *Mail) { m.Bounces = true }, "imap_host"},
		{"bounces read by nobody", func(m *Mail) {
			reading(m)
			m.IMAPUsername = ""
		}, "imap_username"},
		{"bounces read without a password", func(m *Mail) {
			reading(m)
			m.IMAPPassword = ""
		}, "imap_password"},
		{"a selector", func(m *Mail) { m.DKIMSelector = "s1" }, ""},
		{"a selector of two labels", func(m *Mail) { m.DKIMSelector = "2026.mail" }, ""},
		{"a selector with a space", func(m *Mail) { m.DKIMSelector = "s 1" }, "dkim_selector"},
		{"a selector with an empty label", func(m *Mail) { m.DKIMSelector = "s1..mail" }, "dkim_selector"},
		{"a selector longer than its key's name has room for", func(m *Mail) {
			m.DKIMSelector = strings.Repeat("s.", maxSelector/2) + "s"
		}, "dkim_selector"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := fjordMail()
			tt.change(&m)
			err := checkMail(m)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting {
				t.Fatalf("check = %v, want %s refused", err, tt.setting)
			}
		})
	}
}

// Mail is from the business, by its name and billing email, until Sending
// mail says otherwise.
func TestFrom(t *testing.T) {
	v := defaults()
	v.General = business()
	if got := v.From(); got != (mail.Address{Name: "Fjord Works", Address: "billing@fjord.example"}) {
		t.Fatalf("from = %+v", got)
	}
	v.Mail.FromName, v.Mail.FromAddress = "Fjord Works Billing", "invoices@fjord.example"
	if got := v.From(); got != (mail.Address{Name: "Fjord Works Billing", Address: "invoices@fjord.example"}) {
		t.Fatalf("from = %+v", got)
	}
}

func TestSecretsAreSealed(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	if _, err := s.Save(ctx, recent(edit(SectionMail, server()))); err != nil {
		t.Fatal(err)
	}

	// The server goes by the password as typed, which the table keeps sealed
	// for its own row.
	if got := s.Current().Mail.SMTPPassword; got != smtpPassword {
		t.Fatalf("the password gone by is %q", got)
	}
	r := rows(t, gdb)["mail.smtp_password"]
	if r.Value == "" || strings.Contains(r.Value, smtpPassword) || r.UpdatedBy != "Sam Ortiz" {
		t.Fatalf("row = %+v", r)
	}
	if opened, err := keys(t).OpenSetting(r.Value, "mail.smtp_password"); err != nil || opened != smtpPassword {
		t.Fatalf("the row opens to %q, %v", opened, err)
	}
	if other := newService(t, gdb, Options{}); other.Current().Mail.SMTPPassword != smtpPassword {
		t.Fatal("another instance could not open the password")
	}

	// Admin is told there is one and who saved it, and nothing more, and the
	// Activity page that one was typed.
	if pw := viewOf(t, s, SectionMail, "smtp_password"); !pw.Secret || !pw.Set || pw.Value != nil || pw.Default != nil ||
		pw.Changed == nil || pw.Changed.By != "Sam Ortiz" {
		t.Fatalf("view = %+v", pw)
	}
	log := entries(t, gdb)
	if len(log) != 1 || strings.Contains(log[0].Details, smtpPassword) ||
		!strings.Contains(log[0].Details, `{"secret":"typed","setting":"smtp_password"}`) {
		t.Fatalf("activity = %+v", log)
	}

	// Sent as null, as the form sends what it never had, it is kept.
	saved, err := s.Save(ctx, recent(edit(SectionMail, map[string]any{
		"smtp_password": nil, "smtp_port": 465, "smtp_security": "tls",
	})))
	if err != nil || strings.Join(saved.Changed, ",") != "smtp_port,smtp_security" || s.Current().Mail.SMTPPassword != smtpPassword {
		t.Fatalf("Save = %+v, %v", saved, err)
	}

	// Sent as "", it is removed, with the username it goes with.
	saved, err = s.Save(ctx, recent(edit(SectionMail, map[string]any{"smtp_password": "", "smtp_username": ""})))
	if err != nil || strings.Join(saved.Changed, ",") != "smtp_username,smtp_password" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	if _, ok := rows(t, gdb)["mail.smtp_password"]; ok {
		t.Fatal("a removed password is still a row")
	}
	if pw := viewOf(t, s, SectionMail, "smtp_password"); pw.Set || pw.Changed != nil {
		t.Fatalf("view = %+v", pw)
	}
	if log := entries(t, gdb); !strings.Contains(log[len(log)-1].Details, `{"secret":"removed","setting":"smtp_password"}`) {
		t.Fatalf("activity = %+v", log[len(log)-1])
	}
}

// unsealable cannot seal, as a sealer whose source of randomness has failed
// cannot, and opens as the development key does.
type unsealable struct{ Sealer }

func (unsealable) SealSetting(string, string) (string, error) {
	return "", errors.New("no randomness to seal with")
}

// A secret that cannot be sealed is never written as it was typed: the change
// it came with is not made at all.
func TestASecretThatCannotBeSealedIsNotSaved(t *testing.T) {
	gdb := openDB(t)
	s := newServiceWith(t, gdb, unsealable{keys(t)}, Options{}, testsupport.Logger())
	_, err := s.Save(t.Context(), recent(edit(SectionMail, server())))
	if err == nil || !strings.Contains(err.Error(), "seal mail.smtp_password") {
		t.Fatalf("Save = %v, want the password it could not seal named", err)
	}
	if got := rows(t, gdb); len(got) != 0 {
		t.Fatalf("the table holds %+v, want nothing", got)
	}
	if got := s.Current().Mail; got.HasServer() || got.SMTPPassword != "" {
		t.Fatalf("the server goes by %+v, want no mail server", got)
	}
}

// A secret sealed with another SECRET_KEY cannot be opened, and is left out:
// the server goes on, its mail at the defaults (no server) until Sending mail
// is saved again.
func TestASecretThatCannotBeOpenedIsLeftOut(t *testing.T) {
	gdb := openDB(t)
	other, err := secrets.New(bytes.Repeat([]byte("o"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := other.SealSetting(smtpPassword, "mail.smtp_password")
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"mail.smtp_host": "mail.fjord.example", "mail.smtp_username": "billing@fjord.example", "mail.smtp_password": sealed,
	} {
		if err := gdb.Create(&models.Setting{Name: name, Value: value, UpdatedAt: at, UpdatedBy: "Sam Ortiz"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := newService(t, gdb, Options{})
	if m := s.Current().Mail; m != defaults().Mail {
		t.Fatalf("mail gone by: %+v", m)
	}

	// Typed again, it is sealed with this server's key.
	if _, err := s.Save(t.Context(), recent(edit(SectionMail, server()))); err != nil {
		t.Fatal(err)
	}
	if m := s.Current().Mail; m.SMTPPassword != smtpPassword || m.SMTPHost != "mail.fjord.example" {
		t.Fatalf("mail gone by: %+v", m)
	}
}

// A password kept from before goes only to the server it was typed for, in a
// save and in a try alike.
func TestAKeptPasswordGoesOnlyToItsServer(t *testing.T) {
	ctx := t.Context()
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	if _, err := s.Save(ctx, recent(edit(SectionMail, server()))); err != nil {
		t.Fatal(err)
	}

	moved := recent(edit(SectionMail, map[string]any{"smtp_host": "smtp.example.com"}))
	_, saveErr := s.Save(ctx, moved)
	_, tryErr := s.Preview(moved)
	for _, err := range []error{saveErr, tryErr} {
		e := wantCode(t, err, apierr.CodeValidation)
		if e.Details["setting"] != "smtp_password" || !strings.Contains(e.Message, "typed for the server before it changed") {
			t.Fatalf("refused with %+v", e)
		}
	}
	if s.Current().Mail.SMTPHost != "mail.fjord.example" {
		t.Fatal("a refused edit was made")
	}

	// The same server, written another way, is the same server.
	saved, err := s.Save(ctx, recent(edit(SectionMail, map[string]any{"smtp_host": " Mail.Fjord.example. "})))
	if err != nil || len(saved.Changed) != 0 || s.Current().Mail.SMTPPassword != smtpPassword {
		t.Fatalf("Save = %+v, %v", saved, err)
	}

	// With a new password, it moves.
	saved, err = s.Save(ctx, recent(edit(SectionMail, map[string]any{
		"smtp_host": "smtp.example.com", "smtp_password": "a new one",
	})))
	if err != nil || len(saved.Cleared) != 0 || s.Current().Mail.SMTPPassword != "a new one" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}

	// To a relay on this server, which needs neither, the password goes, and
	// both the answer and the Activity page say so.
	saved, err = s.Save(ctx, recent(edit(SectionMail, map[string]any{
		"smtp_host": "localhost", "smtp_port": 25, "smtp_security": "none", "smtp_username": "",
	})))
	if err != nil || strings.Join(saved.Cleared, ",") != "smtp_password" || s.Current().Mail.SMTPPassword != "" {
		t.Fatalf("Save = %+v, %v", saved, err)
	}
	if log := entries(t, gdb); !strings.Contains(log[len(log)-1].Details, `"cleared":["smtp_password"]`) {
		t.Fatalf("activity = %+v", log[len(log)-1])
	}
}

// The server and its password are changed only with the password typed
// lately, as whoever decides where mail goes decides where a reset link goes.
func TestRecentSettingsAskForThePassword(t *testing.T) {
	ctx := t.Context()
	s := newService(t, openDB(t), Options{})

	tests := []struct {
		name   string
		values map[string]any
		code   apierr.Code // "" when it is saved without
	}{
		{"who mail is from", map[string]any{"from_name": "Fjord Works Billing"}, ""},
		{"the port and the wait", map[string]any{"smtp_port": 2525, "smtp_timeout": "30s"}, ""},
		{"the server", server(), apierr.CodeRecentSignInRequired},
		// A change that would be refused anyway says why before the password
		// is asked for.
		{"a server that is not one", map[string]any{"smtp_host": "smtp example"}, apierr.CodeValidation},
		// The whole form, sent with the server as it is, asks for nothing.
		{"the server unchanged", map[string]any{"smtp_host": "", "smtp_password": nil, "copy_to": "books@fjord.example"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Save(ctx, edit(SectionMail, tt.values))
			if tt.code == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			e := wantCode(t, err, tt.code)
			if tt.code == apierr.CodeRecentSignInRequired && e.Message != "For this, type your password again." {
				t.Fatalf("refused with %q", e.Message)
			}
		})
	}
	if s.Current().Mail.HasServer() {
		t.Fatal("the server was set without a recent password")
	}

	// With it, the server is set, and then the password alone asks again.
	if _, err := s.Save(ctx, recent(edit(SectionMail, server()))); err != nil {
		t.Fatal(err)
	}
	_, err := s.Save(ctx, edit(SectionMail, map[string]any{"smtp_password": "a new one"}))
	wantCode(t, err, apierr.CodeRecentSignInRequired)
}
