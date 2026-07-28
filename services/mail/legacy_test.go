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
	"strings"
	"testing"
	"testing/fstest"
)

// stillPaired reports whether the kind name is still a pair of templates in
// English, which the checks and goldens of the template language do not
// reach.
func stillPaired(name string) bool { return paired(templateFiles, "templates/en/"+name) }

// The test email as a pair of templates again, for the pairs to be tested
// on whatever kinds are still pairs: its subject needs by, its text log,
// and its HTML server.
const (
	pairHTML = `{{define "content"}}<p>{{.Params.by}} on {{.Params.server}}</p>{{end}}{{define "why"}}A test.{{end}}`
	pairText = `{{define "subject"}}A test from {{.Params.by}}{{end}}` +
		`{{define "content"}}{{.Params.by}}{{if .Params.log}}, to the log{{end}}{{end}}{{define "why"}}A test.{{end}}` +
		`{{define "default_message"}}Hello {{.Params.by}},{{end}}`
)

// pairedTest is the embedded templates with the test email the pair html
// and text.
func pairedTest(t *testing.T, html, text string) fstest.MapFS {
	t.Helper()
	return templatesWith(t, map[string]string{"templates/en/test.html": html, "templates/en/test.txt": text})
}

// A pair of templates that is broken, or without its HTML, stops the server
// at startup, saying which, as a template in the language does.
func TestABrokenPairStopsTheServer(t *testing.T) {
	tests := []struct {
		name, html, text, says string
	}{
		{"its HTML does not parse", `{{define "content"}}{{.Params.by`, pairText, "parse the test email in en: "},
		{"its text does not parse", pairHTML, `{{define "subject"}}{{if}}{{end}}`, "parse the test email's text in en: "},
		{"its text has no subject", pairHTML, `{{define "content"}}Hello{{end}}`, "the test email's text in en has no subject"},
		{"its HTML is missing", "", pairText, "parse the test email in en: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := rendererFrom(pairedTest(t, tt.html, tt.text), "https://billing.fjord.example", fjordWorks, nil)
			if err == nil || !strings.HasPrefix(err.Error(), tt.says) || r != nil {
				t.Fatalf("got %v, %v; want it refused, saying %q", r, err, tt.says)
			}
		})
	}
}

// A kind still a pair is written from it: its subject on one line from its
// text, its text and its HTML, each needing what it says, so that an email
// queued without it fails rather than saying "<no value>"; and the window it
// is sent from is offered the blocks its text defines.
func TestAPairWrites(t *testing.T) {
	r := rendererOver(t, pairedTest(t, pairHTML, pairText))
	s := Shared{Business: r.business(), Language: "en"}
	got, err := r.write(s, TemplateTest, samples[TemplateTest])
	if err != nil || got.Subject != "A test from Sam Ortiz" || !strings.Contains(got.HTML, "<p>Sam Ortiz on mail.fjord.example:587</p>") ||
		!strings.HasPrefix(got.Text, "Sam Ortiz\n") {
		t.Fatalf("got %+v, %v", got, err)
	}
	tests := []struct {
		name   string
		params map[string]any
		says   string
	}{
		{"without what its subject needs", map[string]any{"server": "mail.fjord.example:587", "log": true},
			"write the test email's subject: "},
		{"without what its text needs", map[string]any{"by": "Sam Ortiz", "server": "mail.fjord.example:587"},
			"write the test email's text: "},
		{"without what its HTML needs", map[string]any{"by": "Sam Ortiz", "log": true}, "write the test email: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.write(s, TemplateTest, tt.params)
			if err == nil || !strings.HasPrefix(err.Error(), tt.says) || !strings.Contains(err.Error(), "map has no entry for key") ||
				got != (Rendered{}) {
				t.Fatalf("got %+v, %v; want it refused, saying %q", got, err, tt.says)
			}
		})
	}

	if got, err := r.Block("en", TemplateTest, "default_message", samples[TemplateTest]); err != nil || got != "Hello Sam Ortiz," {
		t.Errorf("default_message = %q, %v", got, err)
	}
	if _, err := r.Block("en", TemplateTest, "no_such_block", nil); err == nil || !strings.Contains(err.Error(), "has no no_such_block") {
		t.Errorf("a block the template has not = %v, want it refused", err)
	}
	if _, err := r.Block("en", TemplateTest, "default_message", nil); err == nil ||
		!strings.HasPrefix(err.Error(), "write the test email's default_message: ") {
		t.Errorf("a block without what it needs = %v, want it refused", err)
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

// someFacts leaves out the facts with nothing to say, and refuses an odd
// number of arguments as facts does.
func TestSomeFacts(t *testing.T) {
	got, err := someFacts("Customer", "Wildflower Florist", "Their reason", "", "Nothing", nil, "Ends", "Dec 31")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Label != "Customer" || got[1].Label != "Ends" {
		t.Fatalf("got %+v", got)
	}
	if _, err := someFacts("Customer"); err == nil {
		t.Fatal("an odd number of arguments was taken")
	}
}

// join writes a list out with the word between its items, whether it was
// queued just now or read back from the outbox, and anything else as it is.
func TestJoin(t *testing.T) {
	tests := []struct {
		list any
		want string
	}{
		{[]string{"Dec 2", "Dec 5"}, "Dec 2 and Dec 5"},
		{[]any{"Dec 2", "Dec 5", "Dec 9"}, "Dec 2 and Dec 5 and Dec 9"},
		{[]string{}, ""},
		{"Dec 2", "Dec 2"},
	}
	for _, tt := range tests {
		if got := join(tt.list, " and "); got != tt.want {
			t.Errorf("join(%v) = %q, want %q", tt.list, got, tt.want)
		}
	}
}
