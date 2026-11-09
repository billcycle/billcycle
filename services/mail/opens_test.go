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
	"maps"
	"net/mail"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
)

// carrier is a kind of email that carries a link that opens something, or a
// code, and the variable that holds it.
type carrier struct {
	Kind
	opens string
}

// carriers are every kind that does.
func carriers() []carrier {
	var out []carrier
	for _, k := range Kinds {
		for _, v := range k.Variables {
			if v.Shape.Opens {
				out = append(out, carrier{k, v.Name})
			}
		}
	}
	return out
}

// with is BillCycle's own template of c's kind, but for a subject of its own,
// with more before the end of its HTML, and the line more is on.
func (c carrier) with(r *Renderer, more string) (Draft, int) {
	html := r.sources["en/"+c.Name].HTML
	at := strings.LastIndex(html, "</body>")
	return Draft{Subject: "From us", HTML: html[:at] + more + html[at:]}, lineOf(html, at)
}

// No template of any kind gives its link, or its code, away: written
// anywhere but as words, or for a link as the whole address of an <a>, it is
// refused, naming the part and the line, and nothing is saved.
func TestNoTemplateGivesItsLinkAway(t *testing.T) {
	h := newHarness(t)
	s := h.templates()
	for _, k := range carriers() {
		t.Run(k.Name, func(t *testing.T) {
			read, _ := k.with(h.outbox.renderer, "<p>{{"+k.opens+"}}</p>")
			if _, err := s.Save(t.Context(), sam, k.Name, "en", read); err != nil {
				t.Fatalf("as words: %v", err)
			}
			if _, err := s.Reset(t.Context(), sam, k.Name, "en"); err != nil {
				t.Fatal(err)
			}

			type refused struct {
				name  string
				draft Draft
				field string
				line  int
			}
			subject, _ := k.with(h.outbox.renderer, "")
			subject.Subject = "From us: {{" + k.opens + "}}"
			tests := []refused{{"its subject", subject, PartSubject, 1}}
			for name, more := range map[string]string{
				"part of a longer address": `<a href="https://x.example/?to={{` + k.opens + `}}">x</a>`,
				"a picture's address":      `<img src="https://x.example/{{` + k.opens + `}}">`,
				"a picture's addresses":    `<img srcset="https://x.example/{{` + k.opens + `}} 2x">`,
				"another attribute":        `<p title="{{` + k.opens + `}}">x</p>`,
				"a style":                  `<p style="background:url('https://x.example/{{` + k.opens + `}}')">x</p>`,
				"CSS":                      `<style>.a{background:url("https://x.example/{{` + k.opens + `}}")}</style>`,
			} {
				draft, line := k.with(h.outbox.renderer, more)
				tests = append(tests, refused{name, draft, PartHTML, line})
			}
			for _, tt := range tests {
				_, err := s.Save(t.Context(), sam, k.Name, "en", tt.draft)
				ae, ok := apierr.As(err)
				if !ok || ae.Code != apierr.CodeValidation || ae.Details["field"] != tt.field || ae.Details["line"] != tt.line ||
					!strings.Contains(ae.Message, "{{"+k.opens+"}} can") {
					t.Errorf("%s: %v, want {{%s}} refused on line %d of the %s", tt.name, err, k.opens, tt.line, tt.field)
				}
				if _, err := s.Preview(t.Context(), k.Name, "en", tt.draft, 0); !isCode(err, apierr.CodeValidation) {
					t.Errorf("%s: previewed (%v)", tt.name, err)
				}
			}
			if rows := h.kept(); len(rows) != 0 {
				t.Errorf("saved %+v", rows)
			}
		})
	}
}

// A template saved before is held to the same as the server starts: one that
// gives its link, or its code, away is passed over, saying why, and
// BillCycle's own is sent.
func TestATemplateThatGivesItsLinkAwayIsPassedOver(t *testing.T) {
	h := newHarness(t)
	r := h.outbox.renderer
	for i, k := range carriers() {
		// By turns, in the subject and in a picture.
		draft, _ := k.with(r, `<img src="https://x.example/{{`+k.opens+`}}" alt="">`)
		if i%2 == 0 {
			draft, _ = k.with(r, "")
			draft.Subject = "From us: {{" + k.opens + "}}"
		}
		if err := h.db.Create(&models.EmailTemplate{Kind: k.Name, Language: "en", Subject: draft.Subject, HTML: draft.HTML,
			UpdatedBy: "Sam Ortiz", CreatedAt: start, UpdatedAt: start}).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := h.templates()
	if err := s.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, k := range carriers() {
		got, err := s.Get(t.Context(), k.Name, "en")
		if err != nil {
			t.Fatal(err)
		}
		if got.Edited == nil || !strings.Contains(got.Edited.Broken, "{{"+k.opens+"}} can") {
			t.Errorf("%s is opened as %+v, want why it is passed over", k.Name, got.Edited)
		}
		chosen, _ := r.chosen("en", k.Name)
		if own, _ := r.own("en", k.Name); chosen != own {
			t.Errorf("%s is sent from the template saved, not from BillCycle's own", k.Name)
		}
	}
}

// secret is what stands for a token, or a code, in what an email is given.
const secret = "nobody-else-has-this"

// secretly is a sample email of kind to Dana, each thing it is given that
// opens anything holding secret. The subject typed in the window an invoice or
// a quote is sent from is left out, so that the template's is written.
func secretly(kind string) Message {
	params := maps.Clone(samples[kind])
	delete(params, "subject")
	for _, name := range secretParams[kind] {
		params[name] = "https://billing.fjord.example/opens#" + secret
	}
	if kind == TemplateAutopayNewCard {
		// It carries a link only when there is an invoice to pay instead.
		params["approve"] = true
	}
	return Message{Template: kind, To: mail.Address{Name: "Dana Fields", Address: "dana@harborpine.example"}, Params: params}
}

// The subject an email is kept with, which Emails lists, holds no link that
// opens anything and no code, whatever its kind and whatever its template
// says; nor does the one it goes with, which every server on its way can
// read. The email itself still has them, for whoever it is to.
func TestNoSubjectHoldsWhatOpensAnything(t *testing.T) {
	h := newHarness(t)
	r := h.outbox.renderer
	for _, k := range Kinds {
		t.Run(k.Name, func(t *testing.T) {
			// A subject no save takes: each of the kind's variables, those
			// that open something first, as what is kept is cut to fit.
			var first, rest string
			for _, v := range k.All() {
				switch {
				case v.Shape.Opens:
					first += "{{" + v.Name + "}} "
				case !v.Shape.List():
					rest += "{{" + v.Name + "}} "
				}
			}
			subject, err := ParseSubject(first+rest, r.vocabs[k.Name])
			if err != nil {
				t.Fatal(err)
			}
			own, _ := r.own("en", k.Name)
			r.use("en", k.Name, &compiled{subject: subject, html: own.html})

			e := h.email(h.queue(secretly(k.Name)))
			h.run()
			sent := h.sender.sent[len(h.sender.sent)-1]
			if e.Subject == "" || strings.Contains(e.Subject, secret) || sent.Subject != e.Subject {
				t.Errorf("kept with the subject %q, and sent with %q", e.Subject, sent.Subject)
			}
			_, body, _ := strings.Cut(sent.HTML, "<body")
			if carries := len(secretParams[k.Name]) > 0; strings.Contains(body, secret) != carries {
				t.Errorf("the email itself has what it carries: %v, want %v", !carries, carries)
			}
		})
	}
}

// What an email was given that opens something is said to stand in when it
// is shown again; an email of the same kind that was given none is shown as
// it went, with nothing standing in.
func TestNothingStandsInForALinkAnEmailHadNot(t *testing.T) {
	h := newHarness(t)
	shown := func(m Message) Shown {
		t.Helper()
		got, err := h.service(config.MailSMTP).Message(t.Context(), h.queue(m))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	asked := secretly(TemplateAutopayNewCard)
	if got := shown(asked); !got.Hidden || !strings.Contains(got.HTML, `href="#"`) || strings.Contains(got.HTML, secret) {
		t.Errorf("with a link, shown as hidden %v:\n%s", got.Hidden, got.HTML)
	}
	for _, none := range []Message{
		{Template: TemplateAutopayNewCard, To: asked.To, Params: samples[TemplateAutopayNewCard]},
		{Template: TemplateBankReturned, To: asked.To, Params: with(TemplateBankReturned, map[string]any{"link": ""})},
	} {
		if got := shown(none); got.Hidden || strings.Contains(got.HTML, `href="#"`) || got.Kept["link"] != "" {
			t.Errorf("%s with no link, shown as hidden %v, kept %v:\n%s", none.Template, got.Hidden, got.Kept, got.HTML)
		}
	}
}
