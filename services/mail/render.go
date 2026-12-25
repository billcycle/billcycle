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
	"sync"

	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/settings"
)

// Each email is one whole HTML document in the template language
// (language.go), templates/<language>/<kind>.html, and its subject a line in
// templates/<language>/subjects.json. Its plain text is made from its HTML
// (text.go).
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
var typedSubjects = []string{TemplateInvoice, TemplateQuote, TemplateStatement}

// Renderer writes emails from their templates, in their language, with the
// business as the settings say it is when the email is written, and looking
// as it does then.
type Renderer struct {
	*builtIn
	public  string
	host    string
	current func() settings.Values
	looks   Looks
	// stored are the templates staff saved under Settings › Email
	// templates, compiled, by language and kind as html is: each takes the
	// place of BillCycle's own while it is there (use).
	mu     sync.RWMutex
	stored map[string]compiled
}

// builtIn is what BillCycle's own emails are written from. Nothing changes
// it once it is read, so renderers share one.
type builtIn struct {
	catalogs map[string]catalog
	// html and subjects are each kind's template and subject, by language
	// and kind: "en/invoice".
	html     map[string]*Template
	subjects map[string]*Subject
	// vocabs are each kind's variables, by kind.
	vocabs map[string]Vocabulary
	// sources are the templates as they are written, by language and kind
	// as html is, for the editor to start from and to put back.
	sources map[string]Source
}

// ours is what is embedded, read and compiled once: with every language's
// templates in it that is the slow part of making a renderer, and each of
// hundreds of tests makes one.
var ours = sync.OnceValues(func() (*builtIn, error) { return readBuiltIn(templateFiles) })

// Source is a template as it is written: its subject and its HTML.
type Source struct {
	Subject string
	HTML    string
}

// compiled is a template read for the variables of its kind: its subject
// and its HTML.
type compiled struct {
	subject *Subject
	html    *Template
}

// NewRenderer reads every template in every language, so a broken one stops
// the server at startup rather than the first time somebody needs that
// email. publicURL is the address BillCycle is reached at, current the
// settings as they stand (settings.Service.Current), and looks how the
// business looks; nil looks as BillCycle does.
func NewRenderer(publicURL string, current func() settings.Values, looks Looks) (*Renderer, error) {
	return rendererOf(ours, publicURL, current, looks)
}

// rendererOf is NewRenderer with the templates that read gives, so that a
// test can give it broken ones and see them refused: the embedded templates
// all parse, or no test would.
func rendererOf(read func() (*builtIn, error), publicURL string, current func() settings.Values, looks Looks) (*Renderer, error) {
	own, err := read()
	if err != nil {
		return nil, err
	}
	return &Renderer{
		builtIn: own,
		public:  strings.TrimSuffix(publicURL, "/"),
		host:    strings.TrimPrefix(strings.TrimPrefix(publicURL, "https://"), "http://"),
		current: current,
		looks:   looks,
		stored:  map[string]compiled{},
	}, nil
}

// readBuiltIn reads the catalogs, templates and subjects in fsys.
func readBuiltIn(fsys fs.FS) (*builtIn, error) {
	catalogs, err := loadCatalogs(fsys)
	if err != nil {
		return nil, err
	}
	own := &builtIn{
		catalogs: catalogs,
		html:     map[string]*Template{},
		subjects: map[string]*Subject{},
		vocabs:   map[string]Vocabulary{},
		sources:  map[string]Source{},
	}
	for _, name := range templates {
		k, _ := kindOf(name)
		own.vocabs[name] = k.Vocabulary()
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
			vocab := own.vocabs[name]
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
			own.html[lang+"/"+name], own.subjects[lang+"/"+name] = t, s
			own.sources[lang+"/"+name] = Source{Subject: subject, HTML: string(src)}
		}
	}
	return own, nil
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
	t, ok := r.chosen(lang, template)
	if !ok {
		return "", fmt.Errorf("no email template %q", template)
	}
	c := r.catalog(lang)
	switch {
	case block == "default_subject":
		f := r.fill(Shared{Business: r.business(), Language: lang}, template, params)
		return t.subject.Write(f.v), nil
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
// everything else: its subject, its HTML, and the plain text made from it,
// from the template staff saved for it in its language, or else
// BillCycle's own.
func (r *Renderer) write(s Shared, template string, params map[string]any) (Rendered, error) {
	s.Language = language(s.Language)
	t, ok := r.chosen(s.Language, template)
	if !ok {
		return Rendered{}, fmt.Errorf("no email template %q", template)
	}
	return t.writes(template, r.fill(s, template, params))
}

// writes is the email of kind template that t writes with the variables f
// holds: its subject, but for the subject typed in the window it was sent
// from, where its kind takes one; its HTML; and the plain text made from it.
func (t compiled) writes(template string, f *fill) (Rendered, error) {
	subject := t.subject.Write(f.v)
	if slices.Contains(typedSubjects, template) && f.is("subject") {
		subject = strings.Join(strings.Fields(f.text("subject")), " ")
	}
	f.set("email.subject", subject)
	doc, err := t.html.Write(f.v)
	if err != nil {
		return Rendered{}, fmt.Errorf("write the %s email: %w", template, err)
	}
	return Rendered{Subject: subject, Text: textOf(doc), HTML: doc}, nil
}

// chosen is the template an email of kind template is written from in
// lang: the one staff saved, or else BillCycle's own; and whether there is
// either.
func (r *Renderer) chosen(lang, template string) (compiled, bool) {
	key := lang + "/" + template
	r.mu.RLock()
	t, ok := r.stored[key]
	r.mu.RUnlock()
	if ok {
		return t, true
	}
	return r.own(lang, template)
}

// own is BillCycle's own template of kind template in lang, and whether
// there is one.
func (r *Renderer) own(lang, template string) (compiled, bool) {
	key := lang + "/" + template
	html, ok := r.html[key]
	return compiled{subject: r.subjects[key], html: html}, ok
}

// use puts t in the place of BillCycle's own template of kind template in
// lang, from the next email written; nil gives BillCycle's back.
func (r *Renderer) use(lang, template string, t *compiled) {
	key := lang + "/" + template
	r.mu.Lock()
	defer r.mu.Unlock()
	if t == nil {
		delete(r.stored, key)
		return
	}
	r.stored[key] = *t
}

// compile reads a template staff wrote for kind template, its subject and
// its HTML, for the variables the kind has and the custom fields named in
// custom ({{invoice.po_number}}), refusing what it cannot write. It does not
// hold it to what a template staff save must be (Check), as Templates does.
func (r *Renderer) compile(template, subject, html string, custom []string) (compiled, error) {
	vocab := r.vocabulary(template, custom)
	s, err := ParseSubject(subject, vocab)
	if err != nil {
		return compiled{}, err
	}
	t, err := ParseTemplate(template, html, vocab)
	if err != nil {
		return compiled{}, err
	}
	return compiled{subject: s, html: t}, nil
}

// vocabulary is every variable an email of kind template knows, with the
// custom fields named in custom, each a value of words. A custom field
// named as one of the kind's own variables is the kind's.
func (r *Renderer) vocabulary(template string, custom []string) Vocabulary {
	vocab := maps.Clone(r.vocabs[template])
	if vocab == nil {
		vocab = Vocabulary{}
	}
	for _, name := range custom {
		if _, own := vocab[name]; !own {
			vocab[name] = Shape{}
		}
	}
	return vocab
}

// fill is the variables of the email template written from params, with
// what s says of everything else.
func (r *Renderer) fill(s Shared, template string, params map[string]any) *fill {
	if params == nil {
		params = map[string]any{}
	}
	f := &fill{p: params, c: r.catalog(language(s.Language)), v: Values{}, host: r.host}
	sharedValues(s, f)
	f.set("email.settings_url", r.public+"/emails")
	// Of what emails share, each kind is given what it declares: an email
	// to staff has no contact, only some carry a file or a message, and
	// only those to a customer that the portal's choices reach link to
	// them.
	for name := range f.v {
		if _, ok := r.vocabs[template][name]; !ok {
			delete(f.v, name)
		}
	}
	if fn, ok := fills[template]; ok {
		fn(f)
	}
	for name, value := range s.Custom {
		if _, own := r.vocabs[template][name]; !own {
			f.set(name, value)
		}
	}
	return f
}

// fills read each kind's params into its variables.
var fills = func() map[string]fillFunc {
	out := map[string]fillFunc{}
	for _, group := range []map[string]fillFunc{invoiceFills, paymentFills, autopayFills, subscriptionFills, quoteFills,
		portalFills, projectFills, staffFills} {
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
