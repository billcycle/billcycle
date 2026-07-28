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
	htmltemplate "html/template"
	"regexp"
	"strconv"
	"strings"
)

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
}

// textEscaper escapes text as html/template does in an element's text and
// in a quoted attribute, so that the HTML BillCycle writes reads as the
// template's own values do.
var textEscaper = strings.NewReplacer("\x00", "\uFFFD", `"`, "&#34;", "&", "&amp;", "'", "&#39;", "+", "&#43;",
	"<", "&lt;", ">", "&gt;")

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
	n := c.t("attached.pages", "n", strconv.Itoa(pages))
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
