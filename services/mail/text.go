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

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// The plain text an email carries beside its HTML is made from the HTML, as
// it was written, so that a template is the HTML alone and the two parts
// never say different things:
//
//   - a heading, a paragraph, a list and a table are blocks, a blank line
//     apart, and a line break is one;
//   - a link is its words and then its address, "View invoice: https://…",
//     but a link whose words are its address, as an email address is, is its
//     words alone;
//   - an item of a list is a line, "- item";
//   - a row of a table is a line, its cells "label: value", which is how the
//     facts under an email's message read;
//   - a picture is the words that stand for it (alt);
//   - the head, styles and anything hidden say nothing.

// textOf is the plain text of the email whose HTML is doc.
func textOf(doc string) string {
	// html.Parse fails only when its reader does, and a string's never
	// does.
	root, _ := html.Parse(strings.NewReader(doc))
	var w textWriter
	w.walk(root)
	return w.String()
}

// textWriter writes text as a mail app would show it in plain text: words
// with a space between them, and the breaks blocks ask for.
type textWriter struct {
	b strings.Builder
	// breaks are how many line ends are owed before the next word, and
	// space whether a space is.
	breaks int
	space  bool
	// cell is what goes between this cell's first word and the words of the
	// cell before it, on the same line.
	cell string
	// marked is whether a list item's dash has just been written, after
	// which the item's first word follows with nothing between.
	marked bool
	pre    int
}

// blocks are the elements that stand apart from what is around them by a
// blank line.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true,
	atom.H6: true, atom.Ul: true, atom.Ol: true, atom.Dl: true, atom.Table: true, atom.Blockquote: true,
	atom.Pre: true, atom.Hr: true, atom.Section: true, atom.Article: true, atom.Header: true, atom.Footer: true,
	atom.Nav: true, atom.Aside: true, atom.Address: true, atom.Figure: true, atom.Center: true, atom.Main: true,
}

// silent are the elements that say nothing in plain text.
var silent = map[atom.Atom]bool{
	atom.Head: true, atom.Title: true, atom.Style: true, atom.Script: true, atom.Template: true, atom.Noscript: true,
	atom.Svg: true, atom.Math: true, atom.Object: true, atom.Iframe: true,
}

func (w *textWriter) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.text(n.Data)
		return
	case html.ElementNode:
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.walk(c)
		}
		return
	}
	if silent[n.DataAtom] || hidden(n) {
		return
	}
	switch n.DataAtom {
	case atom.Br:
		w.lineBreak(1)
		return
	case atom.Img:
		w.text(attr(n, "alt"))
		return
	case atom.Tr:
		w.lineBreak(1)
		w.children(n)
		w.lineBreak(1)
		return
	case atom.Td, atom.Th:
		if w.b.Len() > 0 && w.breaks == 0 {
			w.cell = ": "
		}
		w.children(n)
		w.cell = ""
		return
	case atom.Li:
		w.lineBreak(1)
		w.owe()
		w.b.WriteString("- ")
		w.marked = true
		w.children(n)
		w.lineBreak(1)
		return
	case atom.A:
		w.link(n)
		return
	case atom.Pre:
		w.lineBreak(2)
		w.pre++
		w.children(n)
		w.pre--
		w.lineBreak(2)
		return
	}
	if blocks[n.DataAtom] {
		w.lineBreak(2)
		w.children(n)
		w.lineBreak(2)
		return
	}
	w.children(n)
}

func (w *textWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.walk(c)
	}
}

// link writes a link's words, then its address, unless the words are the
// address: an email address, a telephone number, or the address itself. A
// link that leads nowhere is its words alone.
func (w *textWriter) link(n *html.Node) {
	start := w.b.Len()
	w.children(n)
	words := strings.Join(fields(w.b.String()[start:]), " ")
	href := strings.TrimSpace(attr(n, "href"))
	if href == "" || strings.HasPrefix(href, "#") {
		return
	}
	for _, scheme := range []string{"", "mailto:", "tel:"} {
		if strings.EqualFold(href, scheme+words) {
			return
		}
	}
	if words == "" {
		w.text(href)
		return
	}
	w.b.WriteString(": ")
	w.b.WriteString(href)
}

// text writes words as a browser shows them: each run of spaces and line
// breaks one space, but in <pre>.
func (w *textWriter) text(s string) {
	if w.pre > 0 {
		w.owe()
		w.b.WriteString(s)
		return
	}
	words := fields(s)
	if len(words) == 0 {
		if s != "" {
			w.space = true
		}
		return
	}
	if isSpace(rune(s[0])) {
		w.space = true
	}
	for i, word := range words {
		if i > 0 {
			w.space = true
		}
		w.owe()
		w.b.WriteString(word)
	}
	w.space = isSpace(rune(s[len(s)-1]))
}

// owe writes what is owed before the next word: the line ends a block asked
// for, or what goes between two cells, or a space.
func (w *textWriter) owe() {
	switch {
	case w.b.Len() == 0 || w.marked:
	case w.breaks > 0:
		w.b.WriteString(strings.Repeat("\n", w.breaks))
	case w.cell != "":
		w.b.WriteString(w.cell)
	case w.space:
		w.b.WriteString(" ")
	}
	w.breaks, w.space, w.cell, w.marked = 0, false, "", false
}

// lineBreak owes at least n line ends before the next word.
func (w *textWriter) lineBreak(n int) {
	w.breaks = max(w.breaks, n)
	w.space, w.cell = false, ""
}

// String is the text, each line without the spaces at its end, ending with a
// line end.
func (w *textWriter) String() string {
	lines := strings.Split(w.b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	out := strings.TrimSpace(strings.Join(lines, "\n"))
	if out == "" {
		return ""
	}
	return out + "\n"
}

// fields are the words of s, between runs of the spaces HTML collapses: a
// no-break space is not one of them.
func fields(s string) []string {
	return strings.FieldsFunc(s, isSpace)
}

func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' }

// attr is n's attribute key, or "".
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// hidden reports whether n is hidden from whoever reads the email, as the
// line a mail app previews beside a subject often is.
func hidden(n *html.Node) bool {
	style := strings.ToLower(strings.ReplaceAll(attr(n, "style"), " ", ""))
	if strings.Contains(style, "display:none") || strings.Contains(style, "mso-hide:all") {
		return true
	}
	for _, a := range n.Attr {
		if a.Key == "hidden" {
			return true
		}
	}
	return false
}
