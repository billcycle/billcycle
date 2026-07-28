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
	"regexp"
	"slices"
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
//     (refused), no attribute that runs a script (on…), no <meta> that
//     refreshes or redirects, and no address but http, https, mailto, tel and
//     cid.
//
// The escaping is html/template's, so a value can never become any of
// these: Check refuses what the template's own text says.
func Check(subject, src string, vocab Vocabulary, required []string) error {
	if strings.TrimSpace(subject) == "" {
		return &Refusal{Part: PartSubject, Problem: "an email needs a subject"}
	}
	if _, err := ParseSubject(subject, vocab); err != nil {
		return err
	}
	if _, err := ParseTemplate("check", src, vocab); err != nil {
		return err
	}
	outer, lifted := lift(src)
	written := map[string]bool{}
	nodes, _ := parse(PartHTML, outer, 1)
	variables(nodes, written)
	for _, c := range lifted {
		inner, _ := parse(PartHTML, c.inside, c.line)
		variables(inner, written)
	}
	for _, name := range required {
		if !written[name] {
			return &Refusal{Part: PartHTML, Problem: fmt.Sprintf("the email must have {{%s}} in it", name)}
		}
	}
	if err := checkHTML(src, 1); err != nil {
		return err
	}
	for _, c := range lifted {
		if err := checkHTML(c.inside, c.line); err != nil {
			return err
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

// refusedElements are the elements a script, a form, a frame or another
// document comes in, none of which an email may hold.
var refusedElements = []string{
	"script", "iframe", "frame", "frameset", "object", "embed", "applet", "form", "input", "button", "select",
	"textarea", "base", "link", "svg", "math",
}

// urlAttributes are the attributes whose value is an address.
var urlAttributes = []string{
	"href", "src", "action", "formaction", "background", "cite", "poster", "data", "longdesc", "lowsrc", "dynsrc",
	"usemap", "codebase", "classid", "profile", "manifest", "icon", "ping", "archive", "xlink:href",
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
		refuse := func(format string, args ...any) error {
			return &Refusal{Part: PartHTML, Line: line, Problem: fmt.Sprintf(format, args...)}
		}
		switch tt {
		case html.TextToken:
			text := string(z.Text())
			if style {
				if err := checkCSS(text); err != nil {
					return refuse("%s", err)
				}
				continue
			}
			if strings.Contains(raw, "<{{") || strings.Contains(raw, "</{{") {
				return refuse("a variable or a section cannot start a tag")
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			if strings.Contains(string(name), "{") {
				return refuse("a variable or a section cannot be part of a tag's name")
			}
			style = false
		case html.StartTagToken, html.SelfClosingTagToken:
			bname, more := z.TagName()
			name := string(bname)
			style = name == "style" && tt == html.StartTagToken
			if strings.Contains(name, "{") {
				return refuse("a variable or a section cannot be part of a tag's name")
			}
			if slices.Contains(refusedElements, name) {
				return refuse("<%s> cannot be in an email", name)
			}
			for more {
				var bkey, bval []byte
				bkey, bval, more = z.TagAttr()
				key, val := string(bkey), string(bval)
				switch {
				case strings.Contains(key, "{"):
					return refuse("a variable or a section cannot be part of an attribute's name")
				case strings.HasPrefix(key, "on"):
					return refuse("%s on <%s> would run a script, and nothing in an email may", key, name)
				case name == "meta" && key == "http-equiv":
					return refuse("a <meta> with http-equiv cannot be in an email")
				case slices.Contains(urlAttributes, key):
					if err := checkURL(val); err != nil {
						return refuse("%s on <%s>: %s", key, name, err)
					}
				case key == "srcset":
					for candidate := range strings.SplitSeq(val, ",") {
						if f := strings.Fields(candidate); len(f) > 0 {
							if err := checkURL(f[0]); err != nil {
								return refuse("srcset on <%s>: %s", name, err)
							}
						}
					}
				case key == "style":
					if err := checkCSS(val); err != nil {
						return refuse("the style of <%s>: %s", name, err)
					}
				}
			}
		}
	}
	return nil
}

// templateComment is a comment of the language, which writes nothing.
var templateComment = regexp.MustCompile(`\{\{![^}]*\}\}`)

// checkURL refuses an address unless it leads somewhere an email may: a
// scheme of schemes, or none, written out before any variable in it, or a
// variable alone, which html/template keeps from being anything else.
func checkURL(val string) error {
	val = templateComment.ReplaceAllString(val, "")
	if strings.Contains(val, "{{#") || strings.Contains(val, "{{^") || strings.Contains(val, "{{/") {
		return fmt.Errorf("a section cannot be inside an address: put it around the whole link")
	}
	prefix := val
	at := strings.Index(val, "{{")
	if at >= 0 {
		prefix = val[:at]
	}
	prefix = addressOf(prefix)
	if at >= 0 && prefix == "" {
		if !wholeVariable.MatchString(val) {
			return fmt.Errorf("an address that starts with a variable is that variable alone, as {{invoice.pay_url}}")
		}
		return nil
	}
	end := strings.IndexAny(prefix, ":/?#")
	switch {
	case end >= 0 && prefix[end] == ':':
		scheme := strings.ToLower(prefix[:end])
		if !slices.Contains(schemes, scheme) {
			return fmt.Errorf("%s: is not an address an email may have: they are http, https, mailto, tel and cid", scheme)
		}
	case end < 0 && at >= 0:
		return fmt.Errorf("an address must say where it leads, as https: or mailto:, before a variable in it")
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

// cssURL is an address in CSS, in url() or after @import.
var cssURL = regexp.MustCompile(`(?i)url\(\s*(?:"([^"]*)"|'([^']*)'|([^)]*))\s*\)|@import\s+(?:"([^"]*)"|'([^']*)')`)

// checkCSS refuses CSS whose addresses lead anywhere checkURL refuses, or
// that has an expression, which an old browser runs.
func checkCSS(css string) error {
	if strings.Contains(strings.ToLower(css), "expression(") {
		return fmt.Errorf("expression() cannot be in an email's CSS")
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
