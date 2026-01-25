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

package mail

import (
	"io/fs"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/settings"
)

// fjordWorks is the settings of Fjord Works's server after first start.
func fjordWorks() settings.Values {
	v := settings.FromConfig(config.Config{App: config.AppConfig{LogLevel: slog.LevelInfo}})
	g := &v.General
	g.BusinessName, g.BillingEmail, g.TimeZone = "Fjord Works", "billing@fjord.example", "America/New_York"
	g.Address = "200 Main Street, Suite 4\nSpringfield, VT 05156"
	return v
}

// samples are parameters each template can be written with.
var samples = map[string]map[string]any{
	TemplateTest: {"by": "Sam Ortiz", "server": "mail.fjord.example:587", "log": false, "from": "Fjord Works <billing@fjord.example>"},
	TemplatePasswordReset: {"name": "Lee Chen", "username": "lchen", "minutes": 15, "by": "",
		"link": "https://billing.fjord.example/admin/reset#bG9uZy1yYW5kb20tdG9rZW4"},
}

func newRenderer(t *testing.T, v settings.Values) *Renderer {
	t.Helper()
	r, err := NewRenderer("https://billing.fjord.example", func() settings.Values { return v })
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Every email is written in every language, with a subject on one line, and
// the business in its footer.
func TestEveryTemplateRenders(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, lang := range settings.Languages {
		for _, name := range templates {
			t.Run(lang+"/"+name, func(t *testing.T) {
				params, ok := samples[name]
				if !ok {
					t.Fatalf("no sample parameters for %s", name)
				}
				got, err := r.Render(lang, name, params)
				if err != nil {
					t.Fatal(err)
				}
				if got.Subject == "" || strings.ContainsAny(got.Subject, "\r\n") {
					t.Fatalf("subject %q", got.Subject)
				}
				foot := "Fjord Works · 200 Main Street, Suite 4, Springfield, VT 05156 · "
				for _, part := range []string{got.Text, got.HTML} {
					if !strings.Contains(part, foot) || !strings.Contains(part, "billing.fjord.example") {
						t.Fatalf("no footer in %q", part)
					}
				}
				if !strings.HasPrefix(got.HTML, "<!DOCTYPE html>") || !strings.Contains(got.HTML, "<title>"+got.Subject+"</title>") {
					t.Fatalf("html %q", got.HTML)
				}
			})
		}
	}
}

func TestTheTestEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	params := map[string]any{"by": "<b>Sam</b>", "server": "mail.fjord.example:587", "log": false, "from": "Fjord Works <billing@fjord.example>"}
	got, err := r.Render("en", TemplateTest, params)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "A test from BillCycle" {
		t.Fatalf("subject %q", got.Subject)
	}
	// What came from outside is escaped in the HTML, and kept as it is in
	// the text.
	if !strings.Contains(got.HTML, "&lt;b&gt;Sam&lt;/b&gt; sent this test") || strings.Contains(got.HTML, "<b>Sam") {
		t.Fatalf("html %q", got.HTML)
	}
	if !strings.Contains(got.Text, "<b>Sam</b> sent this test") || !strings.Contains(got.Text, "Server:   mail.fjord.example:587") {
		t.Fatalf("text %q", got.Text)
	}

	// A language BillCycle does not write in is English.
	if other, err := r.Render("fr", TemplateTest, params); err != nil || other.Text != got.Text {
		t.Fatalf("in French: %+v, %v", other, err)
	}

	// Written to the server's log, it says so where the server would be.
	logged := maps.Clone(params)
	logged["server"], logged["log"] = "", true
	if got, err := r.Render("en", TemplateTest, logged); err != nil || !strings.Contains(got.Text, "through the server's log.") ||
		!strings.Contains(got.HTML, "the server&#39;s log (MAIL_SENDER=log)") {
		t.Fatalf("to the log: %+v, %v", got, err)
	}

	// A parameter left out fails, rather than telling somebody "<no value>".
	if _, err := r.Render("en", TemplateTest, map[string]any{"by": "Sam Ortiz"}); err == nil {
		t.Fatal("written without the server")
	}
	if _, err := r.Render("en", "no_such_email", params); err == nil {
		t.Fatal("written from no template")
	}

	// Before first start there is no business to name: the email is from
	// BillCycle, and its footer says only why it was sent.
	early := newRenderer(t, settings.FromConfig(config.Config{}))
	got, err = early.Render("en", TemplateTest, samples[TemplateTest])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.HTML, ">BillCycle</div>") || !strings.Contains(got.Text, "--\nSent because a test was asked for") {
		t.Fatalf("before first start: %q", got.Text)
	}
}

func TestThePasswordResetEmail(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	link := "https://billing.fjord.example/admin/reset#bG9uZy1yYW5kb20tdG9rZW4"
	asked, err := r.Render("en", TemplatePasswordReset, samples[TemplatePasswordReset])
	if err != nil {
		t.Fatal(err)
	}
	if asked.Subject != "Choose a new password for BillCycle" {
		t.Fatalf("subject %q", asked.Subject)
	}
	// The link, whole, in both parts: in the text on a line of its own, so
	// that no mail program wraps it, and behind the button in the HTML.
	if !strings.Contains(asked.Text, "\n"+link+"\n") || !strings.Contains(asked.HTML, `href="`+link+`"`) {
		t.Fatalf("no link in %q", asked.Text)
	}
	for _, part := range []string{asked.Text, asked.HTML} {
		for _, want := range []string{"Somebody asked on the sign-in page", "Fjord Works billing", "lchen", "within 15 minutes",
			"your password stays as it is"} {
			if !strings.Contains(part, want) {
				t.Fatalf("%q is not in %q", want, part)
			}
		}
	}

	// Sent by an Admin, it says who, and who to ask.
	params := maps.Clone(samples[TemplatePasswordReset])
	params["by"] = "Sam Ortiz"
	sent, err := r.Render("en", TemplatePasswordReset, params)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sent.Text, "Sam Ortiz sent you this link") || !strings.Contains(sent.Text, "Ask Sam Ortiz why") ||
		strings.Contains(sent.Text, "Somebody asked") {
		t.Fatalf("sent by an Admin: %q", sent.Text)
	}
}

// templatesWith is the embedded templates with each file named in change put
// in place of its own, or taken away when its text is "".
func templatesWith(t *testing.T, change map[string]string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	err := fs.WalkDir(templateFiles, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(templateFiles, path)
		fsys[path] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, text := range change {
		if text == "" {
			delete(fsys, path)
			continue
		}
		fsys[path] = &fstest.MapFile{Data: []byte(text)}
	}
	return fsys
}

// rendererOver is a renderer over fsys, which must parse.
func rendererOver(t *testing.T, fsys fs.FS) *Renderer {
	t.Helper()
	r, err := rendererFrom(fsys, "https://billing.fjord.example", fjordWorks)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// A template that is broken, or missing, stops the server at startup, saying
// which, rather than the first time somebody needs that email.
func TestABrokenTemplateStopsTheServer(t *testing.T) {
	// The embedded templates are what the others are made from, so they must
	// parse as they are.
	rendererOver(t, templatesWith(t, nil))

	tests := []struct {
		name   string
		change map[string]string
		says   string
	}{
		{"an email that does not parse", map[string]string{"templates/en/test.html": `{{define "content"}}{{.Params.by`},
			"parse the test email in en: "},
		{"an email's text that does not parse", map[string]string{"templates/en/test.txt": `{{define "subject"}}{{if}}{{end}}`},
			"parse the test email's text in en: "},
		{"an email's text with no subject", map[string]string{"templates/en/test.txt": `{{define "content"}}Hello{{end}}`},
			"the test email's text in en has no subject"},
		{"an email missing", map[string]string{"templates/en/password_reset.html": ""},
			"parse the password_reset email in en: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := rendererFrom(templatesWith(t, tt.change), "https://billing.fjord.example", fjordWorks)
			if err == nil || !strings.Contains(err.Error(), tt.says) || r != nil {
				t.Fatalf("got %v, %v; want it refused, saying %q", r, err, tt.says)
			}
		})
	}
}

// A subject is written from what the email was queued with, and one that
// needs what it was not given is not written: not when queued, and not when
// sent.
func TestASubjectNeedsWhatItSays(t *testing.T) {
	r := rendererOver(t, templatesWith(t, map[string]string{
		"templates/en/test.txt": `{{define "subject"}}A test from {{.Params.by}}{{end}}{{define "content"}}{{.Params.by}}{{end}}` +
			`{{define "why"}}A test.{{end}}`,
	}))
	if got, err := r.Subject("en", TemplateTest, samples[TemplateTest]); err != nil || got != "A test from Sam Ortiz" {
		t.Fatalf("with what it says: %q, %v", got, err)
	}
	want := `write the test email's subject: `
	if _, err := r.Subject("en", TemplateTest, map[string]any{"server": "mail.fjord.example:587"}); err == nil ||
		!strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), `map has no entry for key "by"`) {
		t.Fatalf("Subject without it: %v, want it to say %q", err, want)
	}
	if _, err := r.Render("en", TemplateTest, map[string]any{"server": "mail.fjord.example:587"}); err == nil ||
		!strings.Contains(err.Error(), want) {
		t.Fatalf("Render without it: %v, want it to say %q", err, want)
	}
}

// An email that needs no parameters for its subject has it written with none:
// none is not a failure.
func TestASubjectWithNoParameters(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	if got, err := r.Subject("en", TemplateTest, nil); err != nil || got != "A test from BillCycle" {
		t.Fatalf("Subject = %q, %v", got, err)
	}
}

// The HTML is written as surely as the text: an email whose HTML needs a
// parameter its text does not is refused whole, not sent with its text alone.
func TestTheHTMLNeedsWhatItSaysToo(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	// Written to the log, the test's text never names the server, and its
	// HTML always does.
	params := map[string]any{"by": "Sam Ortiz", "log": true, "from": "Fjord Works <billing@fjord.example>"}
	got, err := r.Render("en", TemplateTest, params)
	if err == nil || !strings.Contains(err.Error(), "write the test email: ") ||
		!strings.Contains(err.Error(), `map has no entry for key "server"`) || got != (Rendered{}) {
		t.Fatalf("got %+v, %v; want the email refused for its HTML", got, err)
	}
}

// facts pairs labels with their values, and refuses a label without one.
func TestFactsComeInPairs(t *testing.T) {
	got, err := facts("Server", "mail.fjord.example:587", "Sent by", "Sam Ortiz")
	if err != nil || len(got) != 2 || got[0] != (Fact{Label: "Server", Value: "mail.fjord.example:587"}) ||
		got[1] != (Fact{Label: "Sent by", Value: "Sam Ortiz"}) {
		t.Fatalf("facts = %+v, %v", got, err)
	}
	if got, err := facts("Server", "mail.fjord.example:587", "Sent by"); err == nil ||
		err.Error() != "facts takes a label and a value, in pairs, not 3 arguments" || got != nil {
		t.Fatalf("a label without a value: %+v, %v", got, err)
	}
}
