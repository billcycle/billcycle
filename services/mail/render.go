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
	"context"
	"embed"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"maps"
	"slices"
	"strings"
	texttemplate "text/template"

	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/settings"
)

//go:embed templates words/*.json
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
	// Brand is how the business looks in the email.
	Brand Brand
	// Attached is the line that names the file the email carries, as a mail
	// app shows one under the message, or the mark that stands for it until
	// the email is sent (values.go); empty for none.
	Attached htmltemplate.HTML
}

// Brand is how an email looks, as Settings › Branding has the business look
// when it is written. Its pictures are at absolute addresses, as a mail app
// reads the email far from the server, with the size they are shown at, so
// that a mail app that ignores a picture's style still keeps its shape.
type Brand struct {
	// Logo is the logo the email heads with: the business's own, or
	// BillCycle's until it uploads one.
	Logo                  string
	LogoWidth, LogoHeight int
	// PoweredBy is the Powered by BillCycle line at the foot, once the logo
	// is the business's own; "" while it is BillCycle's, which would say the
	// same thing twice.
	PoweredBy                       string
	PoweredByWidth, PoweredByHeight int
	// Accent is the colour of the button and the links, and OnAccent that of
	// the words on the button: the accent's partners on light pages, as an
	// email is light.
	Accent, OnAccent string
}

// The logo heads an email 28 pixels tall, as it heads the portal's bar, but
// no wider than a sheet lets it be; Powered by BillCycle is 20 pixels tall,
// as at a document's foot.
const (
	logoTall, logoWidest = 28, 320
	poweredTall          = 20
)

// Looks say how the business looks now (services/brand).
type Looks interface {
	Current(ctx context.Context) (brand.Brand, error)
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
// business as the settings say it is when the email is written, and looking
// as it does then.
type Renderer struct {
	public   string
	host     string
	current  func() settings.Values
	looks    Looks
	catalogs map[string]catalog
	html     map[string]*htmltemplate.Template
	text     map[string]*texttemplate.Template
}

// NewRenderer parses every template in every language, so a broken one stops
// the server at startup rather than the first time somebody needs that
// email. publicURL is the address BillCycle is reached at, current the
// settings as they stand (settings.Service.Current), and looks how the
// business looks; nil looks as BillCycle does.
func NewRenderer(publicURL string, current func() settings.Values, looks Looks) (*Renderer, error) {
	return rendererFrom(templateFiles, publicURL, current, looks)
}

// rendererFrom is NewRenderer over the templates in fsys, so that a test can
// give it broken ones and see them refused: the embedded templates all parse,
// or no test would.
func rendererFrom(fsys fs.FS, publicURL string, current func() settings.Values, looks Looks) (*Renderer, error) {
	catalogs, err := loadCatalogs(fsys)
	if err != nil {
		return nil, err
	}
	r := &Renderer{
		public:   strings.TrimSuffix(publicURL, "/"),
		host:     strings.TrimPrefix(strings.TrimPrefix(publicURL, "https://"), "http://"),
		current:  current,
		looks:    looks,
		catalogs: catalogs,
		html:     map[string]*htmltemplate.Template{},
		text:     map[string]*texttemplate.Template{},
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
	return r.subject(Shared{Business: r.business(), Language: lang}, template, params)
}

// subject is the subject of an email, with what s says of everything else.
func (r *Renderer) subject(s Shared, template string, params map[string]any) (string, error) {
	t, ok := r.text[language(s.Language)+"/"+template]
	if !ok {
		return "", fmt.Errorf("no email template %q", template)
	}
	var b bytes.Buffer
	if err := t.ExecuteTemplate(&b, "subject", r.data(s, "", params)); err != nil {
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
	if err := t.ExecuteTemplate(&b, block, r.data(Shared{Business: r.business(), Language: lang}, "", params)); err != nil {
		return "", fmt.Errorf("write the %s email's %s: %w", template, block, err)
	}
	return strings.TrimSpace(b.String()), nil
}

// Render writes an email: its subject, plain text and HTML, looking as the
// business does now.
func (r *Renderer) Render(ctx context.Context, lang, template string, params map[string]any) (Rendered, error) {
	b, err := r.Brand(ctx)
	if err != nil {
		return Rendered{}, err
	}
	return r.RenderWith(b, lang, template, params)
}

// Brand is how an email looks now. Reading it may fail where writing the
// email with it never would, so the worker reads it first, and tries again
// later when it cannot.
func (r *Renderer) Brand(ctx context.Context) (Brand, error) {
	b := brand.Default()
	if r.looks != nil {
		var err error
		if b, err = r.looks.Current(ctx); err != nil {
			return Brand{}, fmt.Errorf("read how the business looks: %w", err)
		}
	}
	// Lower case, as the templates write every other colour.
	out := Brand{Logo: r.public + b.Logo.Path, Accent: strings.ToLower(b.Accent.Light),
		OnAccent: strings.ToLower(b.Accent.OnLight)}
	out.LogoWidth, out.LogoHeight = shown(b.Logo, logoTall, logoWidest)
	if b.Own {
		out.PoweredBy = r.public + b.PoweredBy.Path
		out.PoweredByWidth, out.PoweredByHeight = shown(b.PoweredBy, poweredTall, logoWidest)
	}
	return out, nil
}

// shown is the size p is shown at: tall pixels tall and as wide as that
// makes it, or, were that wider than widest, widest wide and as tall as that
// makes it; each to the nearest pixel.
func shown(p brand.Picture, tall, widest int) (width, height int) {
	w, h := max(p.Width, 1), max(p.Height, 1)
	width = (2*tall*w + h) / (2 * h)
	if width <= widest {
		return width, tall
	}
	return widest, max((2*widest*h+w)/(2*w), 1)
}

// RenderWith writes an email as Render does, looking as b says.
func (r *Renderer) RenderWith(b Brand, lang, template string, params map[string]any) (Rendered, error) {
	return r.write(Shared{Business: r.business(), Brand: b, Language: lang}, template, params)
}

// write writes the email template from params, with what s says of
// everything else: its subject, its plain text and its HTML.
func (r *Renderer) write(s Shared, template string, params map[string]any) (Rendered, error) {
	key := language(s.Language) + "/" + template
	h, ok := r.html[key]
	if !ok {
		return Rendered{}, fmt.Errorf("no email template %q", template)
	}
	subject, err := r.subject(s, template, params)
	if err != nil {
		return Rendered{}, err
	}
	d := r.data(s, subject, params)
	var tb, hb bytes.Buffer
	if err := r.text[key].Execute(&tb, d); err != nil {
		return Rendered{}, fmt.Errorf("write the %s email's text: %w", template, err)
	}
	if err := h.Execute(&hb, d); err != nil {
		return Rendered{}, fmt.Errorf("write the %s email: %w", template, err)
	}
	return Rendered{Subject: subject, Text: strings.TrimSpace(tb.String()) + "\n", HTML: hb.String()}, nil
}

// data is what the template sees: params, with what s says of everything
// else.
func (r *Renderer) data(s Shared, subject string, params map[string]any) Data {
	if params == nil {
		params = map[string]any{}
	}
	return Data{
		Subject:  subject,
		Language: language(s.Language),
		Params:   params,
		Host:     r.host,
		Business: s.Business,
		Brand:    s.Brand,
		Attached: s.Attached,
	}
}

// business is the business as Settings › General says it is now.
func (r *Renderer) business() Business {
	g := r.current().General
	return Business{
		Name:    g.BusinessName,
		Address: strings.ReplaceAll(g.Address, "\n", ", "),
		Email:   g.BillingEmail,
		Phone:   g.Phone,
		Website: g.Website,
	}
}

// catalog is the words of lang, or English's.
func (r *Renderer) catalog(lang string) catalog {
	if c, ok := r.catalogs[lang]; ok {
		return c
	}
	return r.catalogs["en"]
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

// Button is a call to action, drawn by the layout's "button" template in the
// email's accent.
type Button struct {
	URL   string
	Label string
	Brand Brand
}

// withButton adds btn, which a template passes to {{template "button"}},
// giving it the email ($) whose accent it takes. The address goes through
// the HTML template's own escaping, which also refuses anything but http(s).
func withButton(f htmltemplate.FuncMap) htmltemplate.FuncMap {
	f["btn"] = func(d Data, url any, label string) Button {
		return Button{URL: fmt.Sprint(url), Label: label, Brand: d.Brand}
	}
	return f
}
