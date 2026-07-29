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
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/settings"
)

// Each email is one whole HTML document in the template language
// (language.go), templates/<language>/<kind>.html, and its subject a line in
// templates/<language>/subjects.json. Its plain text is made from its HTML
// (text.go). A kind not written so yet is still a pair of templates
// (legacy.go).
//
//go:embed templates words/*.json
var templateFiles embed.FS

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

// typedSubjects are the kinds whose subject is the one typed in the window
// they are sent from, the param subject: the template's subject is the one
// that window offers.
var typedSubjects = []string{TemplateInvoice, TemplateQuote}

// Renderer writes emails from their templates, in their language, with the
// business as the settings say it is when the email is written, and looking
// as it does then.
type Renderer struct {
	public   string
	host     string
	current  func() settings.Values
	looks    Looks
	catalogs map[string]catalog
	// html and subjects are each kind's template and subject, by language
	// and kind: "en/invoice".
	html     map[string]*Template
	subjects map[string]*Subject
	// vocabs are each kind's variables, by kind.
	vocabs map[string]Vocabulary
	// legacy is the kinds still written from pairs of templates.
	legacy legacy
}

// NewRenderer reads every template in every language, so a broken one stops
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
		html:     map[string]*Template{},
		subjects: map[string]*Subject{},
		vocabs:   map[string]Vocabulary{},
	}
	for _, name := range templates {
		k, _ := kindOf(name)
		r.vocabs[name] = k.Vocabulary()
	}
	if r.legacy, err = legacyFrom(fsys); err != nil {
		return nil, err
	}
	for _, lang := range settings.Languages {
		dir := "templates/" + lang + "/"
		b, err := fs.ReadFile(fsys, dir+"subjects.json")
		if err != nil {
			return nil, fmt.Errorf("read the emails' subjects in %s: %w", lang, err)
		}
		var subjects map[string]string
		if err := json.Unmarshal(b, &subjects); err != nil {
			return nil, fmt.Errorf("read the emails' subjects in %s: %w", lang, err)
		}
		for _, name := range templates {
			if paired(fsys, dir+name) {
				continue
			}
			vocab := r.vocabs[name]
			src, err := fs.ReadFile(fsys, dir+name+".html")
			if err != nil {
				return nil, fmt.Errorf("read the %s email in %s: %w", name, lang, err)
			}
			t, err := ParseTemplate(name, string(src), vocab)
			if err != nil {
				return nil, fmt.Errorf("the %s email in %s: %w", name, lang, err)
			}
			subject, ok := subjects[name]
			if !ok {
				return nil, fmt.Errorf("the %s email in %s has no subject", name, lang)
			}
			s, err := ParseSubject(subject, vocab)
			if err != nil {
				return nil, fmt.Errorf("the %s email's subject in %s: %w", name, lang, err)
			}
			r.html[lang+"/"+name], r.subjects[lang+"/"+name] = t, s
		}
	}
	return r, nil
}

// catalog is the words of lang, or English's.
func (r *Renderer) catalog(lang string) catalog {
	if c, ok := r.catalogs[lang]; ok {
		return c
	}
	return r.catalogs["en"]
}

// Block is a part of an email that the window it is sent from offers to
// change before it goes, written in the email's language from params:
// default_subject, the subject its template writes; default_message, the
// message the person sending it may rewrite; and run_subject, the subject of
// an invoice a subscription's run sends.
func (r *Renderer) Block(lang, template, block string, params map[string]any) (string, error) {
	lang = language(lang)
	if _, ok := r.legacy.text[lang+"/"+template]; ok {
		return r.legacyBlock(lang, template, block, params)
	}
	if _, ok := r.html[lang+"/"+template]; !ok {
		return "", fmt.Errorf("no email template %q", template)
	}
	c := r.catalog(lang)
	switch {
	case block == "default_subject":
		f := r.fill(Shared{Business: r.business(), Language: lang}, template, params)
		return r.subjects[lang+"/"+template].Write(f.v), nil
	case block == "default_message" && slices.Contains(typedSubjects, template):
		f := &fill{p: params, c: c}
		greeting := c.t("greeting.unnamed")
		if f.is("first") {
			greeting = c.t("greeting.named", "first", f.text("first"))
		}
		key := template + ".message"
		if f.is("title") {
			key += "_titled"
		}
		return c.t(key, "greeting", greeting, "number", f.text("number"), "title", f.text("title")), nil
	case block == "run_subject" && template == TemplateInvoice:
		return c.t("invoice.run_subject", "month", (&fill{p: params}).text("month")), nil
	}
	return "", fmt.Errorf("the %s email has no %s", template, block)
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
	return r.write(Shared{Business: r.business(), Brand: b, Language: language(lang)}, template, params)
}

// write writes the email template from params, with what s says of
// everything else: its subject, its HTML, and the plain text made from it.
func (r *Renderer) write(s Shared, template string, params map[string]any) (Rendered, error) {
	s.Language = language(s.Language)
	key := s.Language + "/" + template
	if _, ok := r.legacy.html[key]; ok {
		return r.legacyWrite(s, template, params)
	}
	t, ok := r.html[key]
	if !ok {
		return Rendered{}, fmt.Errorf("no email template %q", template)
	}
	f := r.fill(s, template, params)
	subject := r.subjects[key].Write(f.v)
	if slices.Contains(typedSubjects, template) && f.is("subject") {
		subject = strings.Join(strings.Fields(f.text("subject")), " ")
	}
	f.set("email.subject", subject)
	doc, err := t.Write(f.v)
	if err != nil {
		return Rendered{}, fmt.Errorf("write the %s email: %w", template, err)
	}
	return Rendered{Subject: subject, Text: textOf(doc), HTML: doc}, nil
}

// fill is the variables of the email template written from params, with
// what s says of everything else.
func (r *Renderer) fill(s Shared, template string, params map[string]any) *fill {
	if params == nil {
		params = map[string]any{}
	}
	f := &fill{p: params, c: r.catalog(language(s.Language)), v: Values{}, host: r.host}
	sharedValues(s, f)
	// Of what emails share, each kind is given what it declares: an email
	// to staff has no contact, and only some carry a file or a message.
	for name := range f.v {
		if _, ok := r.vocabs[template][name]; !ok {
			delete(f.v, name)
		}
	}
	if fn, ok := fills[template]; ok {
		fn(f)
	}
	return f
}

// fills read each kind's params into its variables.
var fills = func() map[string]fillFunc {
	out := map[string]fillFunc{}
	for _, group := range []map[string]fillFunc{invoiceFills, paymentFills, autopayFills, subscriptionFills, quoteFills,
		portalFills, staffFills} {
		maps.Copy(out, group)
	}
	return out
}()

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
