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
	"fmt"
	htmltemplate "html/template"
	"regexp"
	"strconv"
	"strings"

	"github.com/billcycle/billcycle/services/brand"
)

// An email is written from its params, the facts it was queued with
// (outbox.go names each kind's), as the variables its kind declares
// (variables.go): a fill for each kind reads its params into its own
// variables, and the variables every email has (business, brand, customer,
// contact and email) are filled here.

// fill is what writing one email from its params needs: the params, the
// catalog of its language, the variables written so far, and the
// address the email is reached at.
type fill struct {
	p    map[string]any
	c    catalog
	v    Values
	host string
}

// fillFunc reads one kind's params into its variables.
type fillFunc func(f *fill)

// why sets the line at the email's foot that says why it came: the
// catalog's sentence under key, with the business, the customer and the
// address BillCycle is reached at, and any other names and values args
// gives.
func (f *fill) why(key string, args ...string) {
	business, _ := f.v["business.name"].(string)
	all := append([]string{"business", business, "customer", f.text("customer"), "host", f.host}, args...)
	f.set("email.why", f.c.t(key, all...))
}

// set gives the variable name the value v.
func (f *fill) set(name string, v any) { f.v[name] = v }

// text is the param name as the old templates wrote it, and as a mail app
// reads it: nothing for none, and a number as fmt writes one, as JSON gives
// it back.
func (f *fill) text(name string) string {
	switch v := f.p[name].(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

// length is the param name, a length of time in minutes, in the words of a
// sentence, as the pages say a length: whole hours in hours, one of them as
// "an hour", and anything else in minutes. A param that is no whole number
// of minutes is written as it is.
func (f *fill) length(name string) string {
	minutes, err := strconv.Atoi(f.text(name))
	switch {
	case err != nil:
		return f.text(name)
	case minutes == 60:
		return f.c.t("length.hour")
	case minutes > 0 && minutes%60 == 0:
		return f.c.count(minutes/60, "length.hours", "n", strconv.Itoa(minutes/60))
	case minutes == 1:
		return f.c.t("length.minute")
	}
	return f.c.count(minutes, "length.minutes", "n", strconv.Itoa(minutes))
}

// counted is the sentence under key in the form for the param name, a whole
// number, which args name too.
func (f *fill) counted(name, key string, args ...string) string {
	n, _ := strconv.Atoi(f.text(name))
	return f.c.count(n, key, args...)
}

// every is the param name, what a subscription bills, with how often it
// does, which the params beside it say (name_unit and name_every): "$125.00
// a month", "$300.00 every 3 months". An email queued before they were
// params of their own says it all in one.
func (f *fill) every(name string) string {
	unit := f.text(name + "_unit")
	if unit == "" {
		return f.text(name)
	}
	return f.c.t("per.amount", "amount", f.text(name),
		"per", f.counted(name+"_every", "per."+unit, "n", f.text(name+"_every")))
}

// is reports whether the param name is set, as a template's if takes it:
// not there, false, empty, zero and an empty list are not.
func (f *fill) is(name string) bool { return truth(f.p[name]) }

// truth is v as a template's if takes it.
func truth(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0
	case int:
		return v != 0
	case []any:
		return len(v) > 0
	case []string:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	case []map[string]any:
		return len(v) > 0
	}
	return true
}

// list is the param name as a list of words: a list read back from the
// outbox is []any, and one queued just now []string.
func (f *fill) list(name string) []string {
	switch l := f.p[name].(type) {
	case []string:
		return l
	case []any:
		out := make([]string, len(l))
		for i, v := range l {
			out[i] = fmt.Sprint(v)
		}
		return out
	}
	return nil
}

// copyText sets each variable to the param it is named for, as text: the
// pairs are variable then param.
func (f *fill) copyText(pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		f.set(pairs[i], f.text(pairs[i+1]))
	}
}

// copyIs sets each variable to whether the param it is named for is set:
// the pairs are variable then param.
func (f *fill) copyIs(pairs ...string) {
	for i := 0; i+1 < len(pairs); i += 2 {
		f.set(pairs[i], f.is(pairs[i+1]))
	}
}

// Shared are the facts every email is written with beside its params: who
// the business is and how it looks, the email's language, who it is to,
// and what BillCycle writes into it as HTML.
type Shared struct {
	Business Business
	Brand    Brand
	Language string
	// ToName is who the email is to, as its address names them.
	ToName string
	// Attached is the line that names the file the email carries, as a
	// mail app shows one under the message, or the mark that stands for it
	// until the email is sent; empty for none.
	Attached htmltemplate.HTML
	// Custom are the business's own fields the email can say, by variable
	// (custom.go).
	Custom map[string]string
}

// sharedValues are the variables every email has.
func sharedValues(s Shared, f *fill) {
	name := s.Business.Name
	if name == "" {
		// Before Settings › General names the business, an email says it is
		// BillCycle's, as its logo does.
		name = "BillCycle"
	}
	f.set("business.name", name)
	f.set("business.address", s.Business.Address)
	f.set("business.email", s.Business.Email)
	f.set("business.phone", s.Business.Phone)
	f.set("business.website", s.Business.Website)
	f.set("business.logo_url", s.Brand.Logo)
	f.set("business.logo_width", strconv.Itoa(s.Brand.LogoWidth))
	f.set("business.logo_height", strconv.Itoa(s.Brand.LogoHeight))
	f.set("brand.accent", s.Brand.Accent)
	f.set("brand.on_accent", s.Brand.OnAccent)
	f.set("brand.powered_by", poweredBy(s.Brand))
	f.set("customer.name", f.text("customer"))
	f.set("customer.language", s.Language)
	f.set("contact.name", s.ToName)
	f.set("contact.first_name", f.text("first"))
	f.set("email.attached", s.Attached)
	f.set("email.message", htmltemplate.HTML(""))
	f.set("email.why", "")
}

// poweredBy is the Powered by BillCycle picture at the foot of an email,
// which leads to the project's page, as HTML BillCycle writes, or nothing
// while the logo is BillCycle's own. Where a mail app keeps pictures back,
// the words that stand for it look as they would with no link round them.
func poweredBy(b Brand) htmltemplate.HTML {
	if b.PoweredBy == "" {
		return ""
	}
	//nolint:gosec // BillCycle's own address and sizes, escaped as text in an attribute
	return htmltemplate.HTML(fmt.Sprintf(`<a href="%s" style="color:#596074;text-decoration:none;">`+
		`<img src="%s" width="%d" height="%d" alt="Powered by BillCycle" `+
		`style="display:inline-block;border:0;color:#596074;font-size:12px;"></a>`,
		brand.ProjectURL, textEscaper.Replace(b.PoweredBy), b.PoweredByWidth, b.PoweredByHeight))
}

// textEscaper escapes text as html/template does in an element's text and
// in a quoted attribute, so that the HTML BillCycle writes reads as the
// template's own values do.
var textEscaper = strings.NewReplacer("\x00", "\uFFFD", `"`, "&#34;", "&", "&amp;", "'", "&#39;", "+", "&#43;",
	"<", "&lt;", ">", "&gt;")

// paragraphsHTML is text as HTML BillCycle writes: each of its paragraphs
// (paragraphs) a <p>, its lines kept apart with <br>, each followed by
// after.
func paragraphsHTML(text any, after string) htmltemplate.HTML {
	if text == nil {
		return ""
	}
	var b strings.Builder
	for _, para := range paragraphs(text) {
		b.WriteString(`<p style="margin:0 0 16px 0;">`)
		for i, line := range para {
			if i > 0 {
				b.WriteString("<br>")
			}
			b.WriteString(textEscaper.Replace(line))
		}
		b.WriteString("</p>" + after)
	}
	return htmltemplate.HTML(b.String()) //nolint:gosec // each line escaped above
}

// The file an email carries is named under its message as a mail app shows
// one, in See the message and in a preview: never in the email itself, which
// carries the file. Its picture is Bootstrap's paperclip, its link leads
// nowhere for the page to point it at the PDF (MailFrame.vue), and it is in
// the accent the email was written in.
const (
	attachedOpen = `<p style="margin:16px 0 0 0;font-size:13px;line-height:1.5;"><svg xmlns="http://www.w3.org/2000/svg" ` +
		`width="13" height="13" fill="currentColor" viewBox="0 0 16 16" style="vertical-align:-2px;" aria-hidden="true">` +
		`<path d="M4.5 3a2.5 2.5 0 0 1 5 0v9a1.5 1.5 0 0 1-3 0V5a.5.5 0 0 1 1 0v7a.5.5 0 0 0 1 0V3a1.5 1.5 0 1 0-3 0v9a2.5 ` +
		`2.5 0 0 0 5 0V5a.5.5 0 0 1 1 0v7a3.5 3.5 0 1 1-7 0z"/></svg> <a href="#" data-attachment style="color:`
	// attachedMark stands for the line while the email waits to be sent,
	// with the accent it was written in: a comment, which no template can
	// write, as html/template drops every one.
	attachedMark = "<!--attached:"
)

// accent is a colour as BillCycle keeps one, which is all an attached
// line's mark may carry.
var accent = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// attachedLine is the line that names the file an email carried: its name
// and how many pages it has, in the accent given, in the words of the
// catalog c.
func attachedLine(c catalog, accentColour, name string, pages int) htmltemplate.HTML {
	n := c.count(pages, "attached.pages", "n", strconv.Itoa(pages))
	if pages == 1 {
		n = c.t("attached.page")
	}
	//nolint:gosec // the name escaped, the accent one BillCycle keeps
	return htmltemplate.HTML(attachedOpen + accentColour + `;text-decoration:none;">` + textEscaper.Replace(name) +
		"</a> · " + textEscaper.Replace(n) + "</p>\n")
}

// attachedMarkOf is the mark that stands for the attached line in an email
// written in accentColour, until it is sent.
func attachedMarkOf(accentColour string) htmltemplate.HTML {
	return htmltemplate.HTML(attachedMark + accentColour + "-->") //nolint:gosec // a colour BillCycle keeps
}

// withAttached is doc, an email as it was written to be shown, with its
// mark (attachedMarkOf) made the line that names the file it carried, or
// taken out when it carried none (name is "").
func withAttached(doc string, c catalog, name string, pages int) string {
	at := strings.Index(doc, attachedMark)
	if at < 0 {
		return doc
	}
	end := strings.Index(doc[at:], "-->")
	if end < 0 {
		return doc
	}
	colour := doc[at+len(attachedMark) : at+end]
	line := ""
	if name != "" && accent.MatchString(colour) {
		line = string(attachedLine(c, colour, name, pages))
	}
	return doc[:at] + line + doc[at+end+len("-->"):]
}
