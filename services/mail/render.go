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
	"bytes"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"maps"
	"slices"
	"strings"
	texttemplate "text/template"

	"github.com/billcycle/billcycle/services/settings"
)

//go:embed templates
var templateFiles embed.FS

// Data is what a template sees.
type Data struct {
	Subject  string
	Language string
	// Params are what the email was queued with. Numbers come back from
	// JSON as float64.
	Params map[string]any
	// Business is who the email is from, as Settings › General says.
	Business Business
	// Host is the address BillCycle is reached at, without its scheme, as
	// the footer says it.
	Host string
}

// Business is the business an email is from, for its header and footer.
type Business struct {
	Name string
	// Address is on one line, as the footer prints it.
	Address string
	Email   string
	Phone   string
	Website string
}

// Rendered is an email ready to send.
type Rendered struct {
	Subject string
	Text    string
	HTML    string
}

// Renderer writes emails from their templates, in their language, with the
// business as the settings say it is when the email is written.
type Renderer struct {
	host    string
	current func() settings.Values
	html    map[string]*htmltemplate.Template
	text    map[string]*texttemplate.Template
}

// NewRenderer parses every template in every language, so a broken one stops
// the server at startup rather than the first time somebody needs that
// email. publicURL is the address BillCycle is reached at, and current the
// settings as they stand (settings.Service.Current).
func NewRenderer(publicURL string, current func() settings.Values) (*Renderer, error) {
	return rendererFrom(templateFiles, publicURL, current)
}

// rendererFrom is NewRenderer over the templates in fsys, so that a test can
// give it broken ones and see them refused: the embedded templates all parse,
// or no test would.
func rendererFrom(fsys fs.FS, publicURL string, current func() settings.Values) (*Renderer, error) {
	r := &Renderer{
		host:    strings.TrimPrefix(strings.TrimPrefix(publicURL, "https://"), "http://"),
		current: current,
		html:    map[string]*htmltemplate.Template{},
		text:    map[string]*texttemplate.Template{},
	}
	for _, lang := range settings.Languages {
		for _, name := range templates {
			dir := "templates/" + lang + "/"
			// missingkey=error, so an email queued without a parameter its
			// template needs fails loudly instead of telling somebody
			// "<no value>".
			h, err := htmltemplate.New("layout.html").Funcs(htmlFuncs).Option("missingkey=error").
				ParseFS(fsys, dir+"layout.html", dir+name+".html")
			if err != nil {
				return nil, fmt.Errorf("parse the %s email in %s: %w", name, lang, err)
			}
			t, err := texttemplate.New("layout.txt").Funcs(textFuncs).Option("missingkey=error").
				ParseFS(fsys, dir+"layout.txt", dir+name+".txt")
			if err != nil {
				return nil, fmt.Errorf("parse the %s email's text in %s: %w", name, lang, err)
			}
			if t.Lookup("subject") == nil {
				return nil, fmt.Errorf("the %s email's text in %s has no subject", name, lang)
			}
			r.html[lang+"/"+name], r.text[lang+"/"+name] = h, t
		}
	}
	return r, nil
}

// Subject is the subject of an email, as its text template writes it on one
// line. It is written when the email is queued, so it must say nothing the
// email may not keep.
func (r *Renderer) Subject(lang, template string, params map[string]any) (string, error) {
	t, ok := r.text[language(lang)+"/"+template]
	if !ok {
		return "", fmt.Errorf("no email template %q", template)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, "subject", r.data(lang, "", params)); err != nil {
		return "", fmt.Errorf("write the %s email's subject: %w", template, err)
	}
	return strings.Join(strings.Fields(b.String()), " "), nil
}

// Block is one named block of an email's text template, written out: what
// an email offers to be changed before it is sent, such as the message staff
// may rewrite, comes from the template, so that its words are the
// language's own. Blank lines inside it are kept; it is trimmed at either end.
func (r *Renderer) Block(lang, template, block string, params map[string]any) (string, error) {
	t, ok := r.text[language(lang)+"/"+template]
	if !ok {
		return "", fmt.Errorf("no email template %q", template)
	}
	if t.Lookup(block) == nil {
		return "", fmt.Errorf("the %s email has no %s", template, block)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, block, r.data(lang, "", params)); err != nil {
		return "", fmt.Errorf("write the %s email's %s: %w", template, block, err)
	}
	return strings.TrimSpace(b.String()), nil
}

// Render writes an email: its subject, plain text and HTML.
func (r *Renderer) Render(lang, template string, params map[string]any) (Rendered, error) {
	key := language(lang) + "/" + template
	h, ok := r.html[key]
	if !ok {
		return Rendered{}, fmt.Errorf("no email template %q", template)
	}
	subject, err := r.Subject(lang, template, params)
	if err != nil {
		return Rendered{}, err
	}
	d := r.data(lang, subject, params)
	var tb, hb bytes.Buffer
	if err := r.text[key].Execute(&tb, d); err != nil {
		return Rendered{}, fmt.Errorf("write the %s email's text: %w", template, err)
	}
	if err := h.Execute(&hb, d); err != nil {
		return Rendered{}, fmt.Errorf("write the %s email: %w", template, err)
	}
	return Rendered{Subject: subject, Text: strings.TrimSpace(tb.String()) + "\n", HTML: hb.String()}, nil
}

func (r *Renderer) data(lang, subject string, params map[string]any) Data {
	if params == nil {
		params = map[string]any{}
	}
	g := r.current().General
	return Data{
		Subject:  subject,
		Language: language(lang),
		Params:   params,
		Host:     r.host,
		Business: Business{
			Name:    g.BusinessName,
			Address: strings.ReplaceAll(g.Address, "\n", ", "),
			Email:   g.BillingEmail,
			Phone:   g.Phone,
			Website: g.Website,
		},
	}
}

// language is lang when BillCycle writes in it, and English otherwise.
func language(lang string) string {
	if slices.Contains(settings.Languages, lang) {
		return lang
	}
	return "en"
}

// paragraphs is a message as it was typed, in paragraphs, each its lines:
// a blank line ends a paragraph, and the lines of one are kept apart, as the
// person who typed them broke them. Space at either end of a line goes.
func paragraphs(text any) [][]string {
	var out [][]string
	var para []string
	for line := range strings.Lines(strings.ReplaceAll(fmt.Sprint(text), "\r\n", "\n")) {
		line = strings.TrimSpace(line)
		if line == "" {
			if para != nil {
				out, para = append(out, para), nil
			}
			continue
		}
		para = append(para, line)
	}
	if para != nil {
		out = append(out, para)
	}
	return out
}

// join is list written out with sep between its items, for a fact made of
// several: the days autopay tried an invoice, "Dec 2 and Dec 5", the word
// between them the template's. A list read back from the outbox is []any,
// and one queued just now []string; anything else is written as it is.
func join(list any, sep string) string {
	switch l := list.(type) {
	case []string:
		return strings.Join(l, sep)
	case []any:
		parts := make([]string, len(l))
		for i, v := range l {
			parts[i] = fmt.Sprint(v)
		}
		return strings.Join(parts, sep)
	}
	return fmt.Sprint(list)
}

// The helpers the templates use.
var (
	shared = map[string]any{
		"facts":      facts,
		"someFacts":  someFacts,
		"join":       join,
		"paragraphs": paragraphs,
	}
	// A copy, so that the button is the HTML's alone.
	htmlFuncs = withButton(htmltemplate.FuncMap(maps.Clone(shared)))
	textFuncs = texttemplate.FuncMap(shared)
)

// Fact is one line of the short list of facts under an email's message.
type Fact struct {
	Label string
	Value any
}

// facts pairs its arguments, label then value, for the layout's "facts"
// template: a template can hand another only one value.
func facts(pairs ...any) ([]Fact, error) {
	if len(pairs)%2 != 0 {
		return nil, fmt.Errorf("facts takes a label and a value, in pairs, not %d arguments", len(pairs))
	}
	out := make([]Fact, 0, len(pairs)/2)
	// i+1 < len rather than i < len, which is the same with an even number of
	// pairs, and says to the reader, and to gosec, that pairs[i+1] is there.
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Fact{Label: fmt.Sprint(pairs[i]), Value: pairs[i+1]})
	}
	return out, nil
}

// someFacts is facts without the pairs whose value is empty: for an email
// whose facts are there only sometimes, such as the reason a customer gave,
// which would otherwise take a template a branch for each way they fall.
func someFacts(pairs ...any) ([]Fact, error) {
	all, err := facts(pairs...)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, f := range all {
		if f.Value != nil && f.Value != "" {
			out = append(out, f)
		}
	}
	return out, nil
}

// Button is a call to action, drawn by the layout's "button" template.
type Button struct {
	URL   string
	Label string
}

// withButton adds btn, which a template passes to {{template "button"}}. The
// address goes through the HTML template's own escaping, which also refuses
// anything but http(s).
func withButton(f htmltemplate.FuncMap) htmltemplate.FuncMap {
	f["btn"] = func(url any, label string) Button { return Button{URL: fmt.Sprint(url), Label: label} }
	return f
}
