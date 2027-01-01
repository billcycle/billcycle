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
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// Check holds a template a member of staff wrote, its subject and its HTML,
// to what an email of a kind whose variables are vocab may be, and refuses
// it, naming the line, unless:
//
//   - both are in the language, and every variable is one the kind knows;
//   - every variable in required is written somewhere in the HTML, such as
//     the link that opens the invoice, without which the email is no use;
//   - html/template can tell what every variable is, wherever it stands;
//   - nothing in the HTML runs or loads anything but a picture or a link:
//     none of the elements a script, a form or another document comes in
//     (refused), no attribute that runs a script (on…) or tells another
//     address where a link leads (ping), no <meta> that refreshes or
//     redirects, no CSS from anywhere else (@import), and no address but
//     http, https, mailto, tel and cid;
//   - a variable that opens something (Shape.Opens) stands only where
//     whoever gets the email reads it or follows it (checkWritten), and
//     never in the subject, which is kept with the email and listed.
//
// The escaping is html/template's, so a value can never become any of
// these: Check refuses what the template's own text says, naming its line,
// and then the same of what the template writes, which is what a mail app
// reads.
func Check(subject, src string, vocab Vocabulary, required []string) error {
	if strings.TrimSpace(subject) == "" {
		return refuse(PartSubject, 0, "an email needs a subject")
	}
	s, err := ParseSubject(subject, vocab)
	if err != nil {
		return err
	}
	if n := opening(s.nodes, vocab); n != nil {
		return refuse(PartSubject, n.line, "{{%s}} cannot be in the subject, which Emails lists: put it in the HTML",
			n.name)
	}
	if _, err := ParseTemplate("check", src, vocab); err != nil {
		return err
	}
	// ParseTemplate has read it once, so nothing here is refused again.
	d, _ := read(src, vocab)
	written := map[string]bool{}
	variables(d.nodes, written)
	for _, c := range d.comments {
		variables(c.nodes, written)
	}
	for _, name := range required {
		if !written[name] {
			return refuse(PartHTML, 0, "the email must have {{%s}} in it", name)
		}
	}
	if err := checkHTML(src, 1); err != nil {
		return err
	}
	for _, c := range d.comments {
		if err := checkHTML(c.inside, c.line); err != nil {
			return err
		}
	}
	return checkWritten(d, vocab)
}

// opening is the first variable of nodes that opens something, a section on
// one too, or nil when there is none.
func opening(nodes []*node, vocab Vocabulary) *node {
	for _, n := range nodes {
		if vocab[n.name].Opens {
			return n
		}
		if inside := opening(n.children, vocab); inside != nil {
			return inside
		}
	}
	return nil
}

// variables adds the name of every variable nodes write to found.
func variables(nodes []*node, found map[string]bool) {
	for _, n := range nodes {
		switch n.kind {
		case varNode:
			found[n.name] = true
		case sectionNode, invertedNode:
			variables(n.children, found)
		}
	}
}

// checkWritten holds what the template d writes to what Check says of it, as
// a mail app reads it. A variable that opens something is words in the
// email, or the whole address of an <a>, which whoever gets it follows:
// anywhere else, in part of a longer address, in another attribute or in
// CSS, it would be somebody else's to read as well. A refusal names the
// variable, and its line in the template.
//
// It reads what the template writes rather than its own text, as the two can
// differ: comments are in the text alone. So the template is run with every
// section shown and each such variable marked, and what it wrote is looked
// through for the marks, and held once more to all checkHTML says.
func checkWritten(d *document, vocab Vocabulary) error {
	m := &marking{vocab: maps.Clone(vocab), values: sample(vocab)}
	shown := &document{nodes: m.nodes(d.nodes, scope{})}
	for _, c := range d.comments {
		shown.comments = append(shown.comments, comment{raw: c.raw, nodes: m.nodes(c.nodes, scope{})})
	}
	out, err := shown.template("check", m.vocab).Write(m.values)
	if err != nil {
		return err
	}
	body, lifted := lift(out)
	parts := []string{body}
	for _, c := range lifted {
		parts = append(parts, c.inside)
	}
	for _, part := range parts {
		if err := m.check(part); err != nil {
			return err
		}
	}
	for _, part := range parts {
		var r *Refusal
		if errors.As(checkHTML(part, 1), &r) {
			// The lines of what is written are not the template's.
			return &Refusal{Part: r.Part, Problem: r.Problem}
		}
	}
	return nil
}

// marking is a template made ready to be run by checkWritten: its variables
// and their values, the marks' among them.
type marking struct {
	vocab  Vocabulary
	values Values
	// opens are the variables the marks stand for, by the marks' numbers.
	opens []*node
}

// mark is what the variable numbered i that opens something is written as:
// small letters and digits, which html/template leaves as they are wherever
// they stand, and no part of another's.
func mark(i int) string { return fmt.Sprintf("billcyclemark%dx", i) }

// nodes are in, which stand at s, with every section shown whatever its
// value, and its other side with it, a list's items once; and with a mark in
// place of each variable that opens something.
func (m *marking) nodes(in []*node, s scope) []*node {
	var out []*node
	for _, n := range in {
		shape, _, _ := s.lookup(m.vocab, n.name)
		switch {
		case n.kind == varNode && shape.Opens:
			// A name no template can write.
			name := "\x01mark." + strconv.Itoa(len(m.opens))
			m.vocab[name], m.values[name] = Shape{}, mark(len(m.opens))
			m.opens = append(m.opens, n)
			out = append(out, &node{kind: varNode, name: name, line: n.line})
		case n.kind == sectionNode && shape.List():
			list := *n
			list.children = m.nodes(n.children, s.inside(shape, ""))
			out = append(out, &list)
		case n.kind == sectionNode || n.kind == invertedNode:
			out = append(out, m.nodes(n.children, s)...)
		default:
			out = append(out, n)
		}
	}
	return out
}

// check refuses part, some of the HTML the template wrote, when a mark in it
// stands anywhere but in the words a mail app shows, or as the whole address
// of an <a>, or of Outlook's own buttons, which a code is not.
func (m *marking) check(part string) error {
	z := html.NewTokenizer(strings.NewReader(part))
	style := false
	for tt := z.Next(); tt != html.ErrorToken; tt = z.Next() {
		raw := string(z.Raw())
		var leads []string
		switch tt {
		case html.TextToken:
			if !style {
				continue
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			style = string(name) == "style"
			// A button drawn for Outlook, a v:roundrect in a conditional
			// comment, leads where its href says as an <a> does.
			for link := string(name) == "a" || strings.HasPrefix(string(name), "v:"); more; {
				var key, val []byte
				key, val, more = z.TagAttr()
				if link && string(key) == "href" {
					leads = append(leads, strings.TrimSpace(string(val)))
				}
			}
		case html.EndTagToken:
			style = false
		}
		for i, n := range m.opens {
			if !strings.Contains(raw, mark(i)) || isAddress(n.name) && slices.Contains(leads, mark(i)) {
				continue
			}
			if isAddress(n.name) {
				return refuse(PartHTML, n.line, "{{%s}} can stand only as words, or as the whole address of an <a>, "+
					"so that nobody else gets it", n.name)
			}
			return refuse(PartHTML, n.line, "{{%s}} can stand only as words, so that nobody else gets it", n.name)
		}
	}
	return nil
}

// isAddress reports whether the variable name holds an address, as its name
// says: invoice.pay_url.
func isAddress(name string) bool { return strings.HasSuffix(name, "url") }

// refusedElements are the elements a script, a form, a frame or another
// document comes in, and those whose insides one mail app reads as words and
// another as HTML, none of which an email may hold.
var refusedElements = []string{
	"script", "iframe", "frame", "frameset", "object", "embed", "applet", "form", "input", "button", "select",
	"textarea", "base", "link", "svg", "math", "noembed", "noframes", "noscript", "plaintext", "xmp",
}

// urlAttributes are the attributes whose value is an address.
var urlAttributes = []string{
	"href", "src", "action", "formaction", "background", "cite", "poster", "data", "longdesc", "lowsrc", "dynsrc",
	"usemap", "codebase", "classid", "profile", "manifest", "icon", "archive", "xlink:href",
}

// schemes are the only ones an address in an email may have.
var schemes = []string{"http", "https", "mailto", "tel", "cid"}

// checkHTML refuses what src, HTML whose first line is first, says that would
// run or load anything but a picture or a link.
func checkHTML(src string, first int) error {
	z := html.NewTokenizer(strings.NewReader(src))
	next, style := first, false
	for tt := z.Next(); tt != html.ErrorToken; tt = z.Next() {
		raw := string(z.Raw())
		line := next
		next += strings.Count(raw, "\n")
		wrong := func(format string, args ...any) error {
			return refuse(PartHTML, line, format, args...)
		}
		switch tt {
		case html.TextToken:
			text := string(z.Text())
			if style {
				if err := checkCSS(text); err != nil {
					return wrong("%s", err)
				}
				continue
			}
			if strings.Contains(raw, "<{{") || strings.Contains(raw, "</{{") {
				return wrong("a variable or a section cannot start a tag")
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if strings.Contains(string(name), "{") {
				return wrong("a variable or a section cannot be part of a tag's name")
			}
			style = false
		case html.StartTagToken, html.SelfClosingTagToken:
			bname, more := z.TagName()
			name := string(bname)
			// Closed in itself or not, what follows a <style> is its CSS.
			style = name == "style"
			if strings.Contains(name, "{") {
				return wrong("a variable or a section cannot be part of a tag's name")
			}
			if slices.Contains(refusedElements, name) {
				return wrong("<%s> cannot be in an email", name)
			}
			for more {
				var bkey, bval []byte
				bkey, bval, more = z.TagAttr()
				key, val := string(bkey), string(bval)
				switch {
				case strings.Contains(key, "{"):
					return wrong("a variable or a section cannot be part of an attribute's name")
				case strings.HasPrefix(key, "on"):
					return wrong("%s on <%s> would run a script, and nothing in an email may", key, name)
				case key == "ping":
					return wrong("ping on <%s> would tell another address where it leads, and nothing in an email may", name)
				case name == "meta" && key == "http-equiv":
					return wrong("a <meta> with http-equiv cannot be in an email")
				case slices.Contains(urlAttributes, key):
					if err := checkURL(val); err != nil {
						return wrong("%s on <%s>: %s", key, name, err)
					}
				case key == "srcset":
					for candidate := range strings.SplitSeq(val, ",") {
						if f := strings.Fields(candidate); len(f) > 0 {
							if err := checkURL(f[0]); err != nil {
								return wrong("srcset on <%s>: %s", name, err)
							}
						}
					}
				case key == "style":
					if err := checkCSS(val); err != nil {
						return wrong("the style of <%s>: %s", name, err)
					}
				}
			}
		}
	}
	return nil
}

// templateComment is a comment of the language, which writes nothing.
var templateComment = regexp.MustCompile(`\{\{![^}]*\}\}`)

// unfit is why an address or some CSS may not be in an email, as the refusal
// of what holds it ends.
func unfit(format string, args ...any) error { return fmt.Errorf(format, args...) }

// checkURL refuses an address unless it leads somewhere an email may: a
// scheme of schemes, or none, written out before any variable in it, or a
// variable alone, which html/template keeps from being anything else.
func checkURL(val string) error {
	val = templateComment.ReplaceAllString(val, "")
	if strings.Contains(val, "{{#") || strings.Contains(val, "{{^") || strings.Contains(val, "{{/") {
		return unfit("a section cannot be inside an address: put it around the whole link")
	}
	prefix := val
	at := strings.Index(val, "{{")
	if at >= 0 {
		prefix = val[:at]
	}
	prefix = addressOf(prefix)
	if at >= 0 && prefix == "" {
		if !wholeVariable.MatchString(val) {
			return unfit("an address that starts with a variable is that variable alone, as {{invoice.pay_url}}")
		}
		return nil
	}
	end := strings.IndexAny(prefix, ":/?#")
	switch {
	case end >= 0 && prefix[end] == ':':
		scheme := strings.ToLower(prefix[:end])
		if !slices.Contains(schemes, scheme) {
			return unfit("%s: is not an address an email may have: they are http, https, mailto, tel and cid", scheme)
		}
	case end < 0 && at >= 0:
		return unfit("an address must say where it leads, as https: or mailto:, before a variable in it")
	}
	return nil
}

// wholeVariable is a value that is one variable and nothing else.
var wholeVariable = regexp.MustCompile(`^\s*\{\{\s*[a-z0-9_.]+\s*\}\}\s*$`)

// addressOf is an address as a browser reads it: without the spaces and
// controls around it, and without the tabs and line breaks inside it.
func addressOf(s string) string {
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, s)
}

// cssURL is an address in CSS, in url().
var cssURL = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)]*))\s*\)`)

// cssEscape is a character CSS writes escaped: by its number, in
// hexadecimal, with the one space or line's end that may close it, or as
// itself.
var cssEscape = regexp.MustCompile(`\\(?:[0-9a-fA-F]{1,6}(?:\r\n|\s)?|.)`)

// checkCSS refuses CSS, as a mail app reads it, whose addresses lead
// anywhere checkURL refuses, that has an expression, which an old browser
// runs, or that loads more CSS, which could read the links in the email and
// which nobody has checked.
func checkCSS(css string) error {
	css = cssEscape.ReplaceAllStringFunc(css, func(escaped string) string {
		if n, err := strconv.ParseInt(strings.TrimSpace(escaped[1:]), 16, 32); err == nil {
			return string(rune(n))
		}
		return escaped[1:]
	})
	for _, refused := range []struct{ has, name string }{{"expression(", "expression()"}, {"@import", "@import"}} {
		if strings.Contains(strings.ToLower(css), refused.has) {
			return unfit("%s cannot be in an email's CSS", refused.name)
		}
	}
	for _, m := range cssURL.FindAllStringSubmatch(css, -1) {
		for _, address := range m[1:] {
			if address == "" {
				continue
			}
			if err := checkURL(address); err != nil {
				return err
			}
		}
	}
	return nil
}
