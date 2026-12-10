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
	"errors"
	"fmt"
	htmltemplate "html/template"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

// An email's template is one whole HTML document, and its subject one line,
// in a small language of BillCycle's own, as a member of staff may write it:
//
//   - {{invoice.number}} is a variable, written out where it stands.
//   - {{#invoice.title}}…{{/invoice.title}} shows what is inside when the
//     value is set, and repeats it for each item of a list, whose fields are
//     named inside by themselves: {{number}}.
//   - {{^invoice.title}}…{{/invoice.title}} shows what is inside when the
//     value is not set.
//   - {{! …}} is a comment, which writes nothing.
//
// There is nothing else: no partials, no triple braces, no other
// delimiters, no functions. A template is translated into Go's html/template
// with delimiters of BillCycle's own, which hold a NUL that no template may,
// and compiled with no functions, so that nothing a template says can run
// anything: its every value is escaped as HTML text, an attribute, a URL or
// CSS, wherever it lands, and the data it is given is strings, yes or no,
// lists of those, and the HTML BillCycle itself writes.

// The delimiters of the html/template a template is translated into. A
// template holding a NUL is refused, so none of its text can be an action.
const (
	leftDelim  = "\x00{"
	rightDelim = "}\x00"
)

// MaxTemplate is the most an email's HTML may be: room for any email, and
// both copies of one that is queued fit a MySQL TEXT column with room to
// spare once deflated.
const MaxTemplate = 32 << 10

// Shape is what a variable holds, as a template may use it.
type Shape struct {
	// Fields are those of each item of a list, which a section repeats, by
	// their names; nil for a value.
	Fields map[string]Shape
	// HTML is a value BillCycle writes as HTML, which goes into the email as
	// it is, rather than escaped.
	HTML bool
	// Opens is a value that opens something for whoever has it: a link that
	// signs somebody in or shows a document, or a support code. A template
	// staff save may write one only where whoever gets the email reads it or
	// follows it (Check).
	Opens bool
}

// List reports whether the variable is a list.
func (s Shape) List() bool { return s.Fields != nil }

// Vocabulary is every variable a kind of email knows, by its dotted name.
type Vocabulary map[string]Shape

// Refusal is why a template cannot be used: the part of it (subject or
// html), the line, counted from 1, and what is wrong there, in words.
type Refusal struct {
	Part    string
	Line    int
	Problem string
}

func (r *Refusal) Error() string {
	if r.Line > 0 {
		return fmt.Sprintf("%s, line %d: %s", r.Part, r.Line, r.Problem)
	}
	return r.Part + ": " + r.Problem
}

// The parts of a template a refusal names.
const (
	PartSubject = "subject"
	PartHTML    = "html"
)

// node is one piece of a parsed template.
type node struct {
	kind nodeKind
	// text is a text's own words; name a variable's or a section's name.
	text, name string
	line       int
	// children are what a section holds.
	children []*node
	// lifted is the conditional comment a placeholder stands for.
	lifted int
	// newlines are how many lines a comment or a lifted conditional comment
	// took, kept so that the lines of what follows stay where they were.
	newlines int
}

type nodeKind int

const (
	textNode nodeKind = iota
	varNode
	sectionNode
	invertedNode
	commentNode
	liftedNode
)

// variableName is a variable's name: one or more words of lower-case letters,
// digits and underscores, joined by dots.
var variableName = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)

// parse reads src, the part of a template named part, into its pieces,
// refusing what the language does not have; first is the line src starts on.
// A NUL stands for a conditional comment lifted out of it, numbered as the
// placeholder says.
func parse(part, src string, first int) ([]*node, error) {
	p := &parser{part: part, src: src, line: first}
	root := &node{}
	stack := []*node{root}
	for p.pos < len(p.src) {
		n, err := p.next()
		if err != nil {
			return nil, err
		}
		top := stack[len(stack)-1]
		switch n.kind {
		case sectionNode, invertedNode:
			top.children = append(top.children, n)
			stack = append(stack, n)
		case closeKind:
			if len(stack) == 1 {
				return nil, p.refuse(n.line, "{{/%s}} closes a section that was never opened", n.name)
			}
			if top.name != n.name {
				return nil, p.refuse(n.line, "{{/%s}} closes {{%s%s}}, opened on line %d: close that first",
					n.name, opener(top), top.name, top.line)
			}
			stack = stack[:len(stack)-1]
		default:
			top.children = append(top.children, n)
		}
	}
	if len(stack) > 1 {
		top := stack[len(stack)-1]
		return nil, p.refuse(top.line, "{{%s%s}} is never closed: end it with {{/%s}}", opener(top), top.name, top.name)
	}
	return root.children, nil
}

// closeKind is a section's end, which parse matches with its start and
// keeps no node for.
const closeKind nodeKind = -1

func opener(n *node) string {
	if n.kind == invertedNode {
		return "^"
	}
	return "#"
}

type parser struct {
	part string
	src  string
	pos  int
	line int
}

func (p *parser) refuse(line int, format string, args ...any) error {
	return refuse(p.part, line, format, args...)
}

// refuse is the refusal of a template's part at line, 0 for none, for what
// format says with args in it, in English, which editorRefusal tells
// whoever edits it in the language they read.
func refuse(part string, line int, format string, args ...any) *Refusal {
	return &Refusal{Part: part, Line: line, Problem: fmt.Sprintf(format, args...)}
}

// next is the next piece of the template from where p is.
func (p *parser) next() (*node, error) {
	rest := p.src[p.pos:]
	if strings.HasPrefix(rest, "\x00") {
		// A lifted conditional comment: NUL, its number, NUL, the lines it
		// took, NUL.
		parts := strings.SplitN(rest[1:], "\x00", 3)
		lifted, _ := strconv.Atoi(parts[0])
		lines, _ := strconv.Atoi(parts[1])
		n := &node{kind: liftedNode, lifted: lifted, newlines: lines, line: p.line}
		p.pos += len(parts[0]) + len(parts[1]) + 3
		p.line += lines
		return n, nil
	}
	open := strings.Index(rest, "{{")
	if nul := strings.IndexByte(rest, 0); nul >= 0 && (open < 0 || nul < open) {
		open = -1
		rest = rest[:nul]
	}
	if open != 0 {
		text := rest
		if open > 0 {
			text = rest[:open]
		}
		n := &node{kind: textNode, text: text, line: p.line}
		p.pos += len(text)
		p.line += strings.Count(text, "\n")
		return n, nil
	}
	line := p.line
	body := rest[2:]
	if strings.HasPrefix(body, "{") {
		return nil, p.refuse(line, "{{{ is not part of the language: every variable is written as {{name}}, and escaped")
	}
	end := strings.Index(body, "}}")
	if end < 0 {
		return nil, p.refuse(line, "a {{ is never closed with }}")
	}
	tag := body[:end]
	p.pos += 2 + end + 2
	p.line += strings.Count(tag, "\n")
	if strings.HasPrefix(tag, "!") {
		return &node{kind: commentNode, line: line, newlines: strings.Count(tag, "\n")}, nil
	}
	kind, name := varNode, tag
	switch {
	case strings.HasPrefix(tag, "#"):
		kind, name = sectionNode, tag[1:]
	case strings.HasPrefix(tag, "^"):
		kind, name = invertedNode, tag[1:]
	case strings.HasPrefix(tag, "/"):
		kind, name = closeKind, tag[1:]
	case strings.HasPrefix(tag, ">"):
		return nil, p.refuse(line, "{{%s}} is a partial, which the language does not have", tag)
	case strings.HasPrefix(tag, "="):
		return nil, p.refuse(line, "{{%s}} changes the delimiters, which the language does not allow", tag)
	case strings.HasPrefix(tag, "&"):
		return nil, p.refuse(line, "{{%s}} would leave a value unescaped, which the language does not allow", tag)
	}
	name = strings.Trim(name, " \t")
	if !variableName.MatchString(name) {
		return nil, p.refuse(line, "{{%s}} is not a variable: a variable is named in lower case, as {{invoice.number}}", tag)
	}
	return &node{kind: kind, name: name, line: line}, nil
}

// scope is where a piece of a template stands: the lists it is inside,
// innermost last, each with the loop variable its items are named by.
type scope struct {
	lists []listScope
}

type listScope struct {
	shape Shape
	loop  string
}

// inside is where a list's section, which stands at s, puts what it holds:
// in one of the items of the list, of shape, named by loop.
func (s scope) inside(shape Shape, loop string) scope {
	return scope{lists: append(slices.Clone(s.lists), listScope{shape: shape, loop: loop})}
}

// lookup is the shape of the variable name where s is: a dotted name is the
// email's, and a name of one word a field of the item of the innermost list
// it is inside. ref is how the translated template reads it.
func (s scope) lookup(vocab Vocabulary, name string) (shape Shape, ref string, ok bool) {
	if strings.Contains(name, ".") {
		shape, ok = vocab[name]
		return shape, "index $ " + strconv.Quote(name), ok
	}
	if len(s.lists) == 0 {
		return Shape{}, "", false
	}
	in := s.lists[len(s.lists)-1]
	shape, ok = in.shape.Fields[name]
	return shape, "index " + in.loop + " " + strconv.Quote(name), ok
}

// check refuses each variable and section in nodes that vocab does not
// know, where it is.
func check(part string, nodes []*node, vocab Vocabulary, s scope) error {
	for _, n := range nodes {
		switch n.kind {
		case varNode:
			shape, _, ok := s.lookup(vocab, n.name)
			if !ok {
				return unknown(part, n, s)
			}
			if shape.List() {
				return refuse(part, n.line, "{{%s}} is a list: repeat what shows each item with {{#%s}}…{{/%s}}",
					n.name, n.name, n.name)
			}
		case sectionNode, invertedNode:
			shape, _, ok := s.lookup(vocab, n.name)
			if !ok {
				return unknown(part, n, s)
			}
			inner := s
			if shape.List() && n.kind == sectionNode {
				inner = s.inside(shape, "")
			}
			if err := check(part, n.children, vocab, inner); err != nil {
				return err
			}
		}
	}
	return nil
}

func unknown(part string, n *node, s scope) error {
	if !strings.Contains(n.name, ".") && len(s.lists) == 0 {
		return refuse(part, n.line, "{{%s}} is not a variable this email knows: a name of one word is a field of a "+
			"list's item, inside its section", n.name)
	}
	return refuse(part, n.line, "{{%s}} is not a variable this email knows", n.name)
}

// translate writes nodes as the source of an html/template, whose actions
// read each variable from the email's values. Lines stay where they were in
// the template, so that a problem html/template finds is on the template's
// own line.
func translate(b *strings.Builder, nodes []*node, vocab Vocabulary, s scope) {
	for _, n := range nodes {
		switch n.kind {
		case textNode:
			b.WriteString(n.text)
		case varNode:
			_, ref, _ := s.lookup(vocab, n.name)
			b.WriteString(leftDelim + ref + rightDelim)
		case commentNode:
			if n.newlines > 0 {
				b.WriteString(leftDelim + "/*" + strings.Repeat("\n", n.newlines) + "*/" + rightDelim)
			}
		case liftedNode:
			b.WriteString(leftDelim + "index $ " + strconv.Quote(liftedKey(n.lifted)) + rightDelim)
			if n.newlines > 0 {
				b.WriteString(leftDelim + "/*" + strings.Repeat("\n", n.newlines) + "*/" + rightDelim)
			}
		case sectionNode, invertedNode:
			shape, ref, _ := s.lookup(vocab, n.name)
			switch {
			case n.kind == invertedNode:
				b.WriteString(leftDelim + "if " + ref + rightDelim + leftDelim + "else" + rightDelim)
				translate(b, n.children, vocab, s)
			case shape.List():
				loop := "$item" + strconv.Itoa(len(s.lists)+1)
				b.WriteString(leftDelim + "range " + loop + " := " + ref + rightDelim)
				translate(b, n.children, vocab, s.inside(shape, loop))
			default:
				b.WriteString(leftDelim + "if " + ref + rightDelim)
				translate(b, n.children, vocab, s)
			}
			b.WriteString(leftDelim + "end" + rightDelim)
		}
	}
}

// liftedKey is where the values hold the conditional comment numbered i, as
// it is written: a key no variable can have.
func liftedKey(i int) string { return "\x01comment" + strconv.Itoa(i) }

// Values are what an email's template is given: each variable by its dotted
// name, with a string, yes or no (bool), a list ([]map[string]any, each
// item's fields by name) or HTML BillCycle writes (htmltemplate.HTML).
type Values map[string]any

// set reports whether v is set, as a section takes it: a value that is not
// empty, yes, or a list with items.
func set(v any) bool {
	switch v := v.(type) {
	case bool:
		return v
	case []map[string]any:
		return len(v) > 0
	}
	return written(v) != ""
}

// written is the value v as words, for a subject, as html/template writes
// it in an email: nothing for no value.
func written(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case htmltemplate.HTML:
		return string(v)
	}
	return fmt.Sprint(v)
}

// Subject is a subject in the language, parsed for the variables of a kind.
type Subject struct {
	nodes []*node
	vocab Vocabulary
}

// ParseSubject reads src as the subject of an email whose variables are
// vocab, refusing what it cannot write.
func ParseSubject(src string, vocab Vocabulary) (*Subject, error) {
	if strings.ContainsRune(src, 0) {
		return nil, refuse(PartSubject, lineOf(src, strings.IndexByte(src, 0)), "a NUL character cannot be in a subject")
	}
	nodes, err := parse(PartSubject, src, 1)
	if err != nil {
		return nil, err
	}
	if err := check(PartSubject, nodes, vocab, scope{}); err != nil {
		return nil, err
	}
	return &Subject{nodes: nodes, vocab: vocab}, nil
}

// Write is the subject with values, on one line, its spaces folded: a
// subject is words, not HTML, so nothing in it is escaped.
func (s *Subject) Write(values Values) string {
	var b strings.Builder
	s.write(&b, s.nodes, values, nil)
	return strings.Join(strings.Fields(b.String()), " ")
}

func (s *Subject) write(b *strings.Builder, nodes []*node, values Values, item map[string]any) {
	value := func(name string) any {
		if !strings.Contains(name, ".") {
			return item[name]
		}
		return values[name]
	}
	for _, n := range nodes {
		switch n.kind {
		case textNode:
			b.WriteString(n.text)
		case varNode:
			b.WriteString(written(value(n.name)))
		case sectionNode:
			v := value(n.name)
			if list, ok := v.([]map[string]any); ok {
				for _, it := range list {
					s.write(b, n.children, values, it)
				}
			} else if set(v) {
				s.write(b, n.children, values, item)
			}
		case invertedNode:
			if !set(value(n.name)) {
				s.write(b, n.children, values, item)
			}
		}
	}
}

// Template is an email's HTML in the language, compiled for the variables
// of a kind.
type Template struct {
	main *htmltemplate.Template
	// source is main's translation, which says the line of a problem
	// html/template finds without one.
	source string
	// comments are the conditional comments lifted out of it, by number.
	comments []liftedComment
	vocab    Vocabulary
}

// liftedComment is one of Outlook's conditional comments, which
// html/template would drop as it drops every comment: written as it was,
// with what it holds compiled on its own, its variables escaped as the rest
// of the email's are.
type liftedComment struct {
	// open and close are the comment's own words, "<!--[if mso]>" and
	// "<![endif]-->"; a comment with nothing inside is kept whole in open.
	open, close string
	inside      *htmltemplate.Template
	source      string
}

// conditional matches the start of one of Outlook's conditional comments:
// the condition, "[if mso]>" or "[if !mso]><!", and nothing else.
var conditional = regexp.MustCompile(`^\[if [^\]]*\](><!|>)`)

// ParseTemplate reads src as the HTML of an email whose variables are vocab,
// translates it into html/template and compiles it, refusing what it cannot
// write and naming the line. It does not hold the HTML to the refusals of a
// template staff save (Check): BillCycle's own templates are checked by
// their tests.
func ParseTemplate(name, src string, vocab Vocabulary) (*Template, error) {
	d, err := read(src, vocab)
	if err != nil {
		return nil, err
	}
	t := d.template(name, vocab)
	// html/template finds the context of every action the first time a
	// template runs: running it once now, with a value for every variable,
	// refuses here what would otherwise fail an email being written.
	if _, err := t.Write(sample(vocab)); err != nil {
		return nil, err
	}
	return t, nil
}

// document is an email's HTML read into its pieces: its own, and those of
// each of Outlook's conditional comments lifted out of it.
type document struct {
	nodes    []*node
	comments []comment
}

// comment is one of Outlook's conditional comments, as it is written and as
// the pieces of what it holds, none for one that is kept whole.
type comment struct {
	raw
	nodes []*node
}

// read reads src as the HTML of an email whose variables are vocab, into its
// pieces, refusing what the language does not have and what vocab does not
// know.
func read(src string, vocab Vocabulary) (*document, error) {
	if len(src) > MaxTemplate {
		return nil, refuse(PartHTML, 0, "the HTML is %d KB, and a template is at most %d KB", (len(src)+1023)>>10,
			MaxTemplate>>10)
	}
	if i := strings.IndexByte(src, 0); i >= 0 {
		return nil, refuse(PartHTML, lineOf(src, i), "a NUL character cannot be in an email")
	}
	outer, lifted := lift(src)
	pieces := func(src string, first int) ([]*node, error) {
		nodes, err := parse(PartHTML, src, first)
		if err != nil {
			return nil, err
		}
		return nodes, check(PartHTML, nodes, vocab, scope{})
	}
	d := &document{}
	var err error
	if d.nodes, err = pieces(outer, 1); err != nil {
		return nil, err
	}
	for _, c := range lifted {
		nodes, err := pieces(c.inside, c.line)
		if err != nil {
			return nil, err
		}
		d.comments = append(d.comments, comment{raw: c, nodes: nodes})
	}
	return d, nil
}

// template is d compiled for the variables of vocab.
func (d *document) template(name string, vocab Vocabulary) *Template {
	t := &Template{vocab: vocab}
	var b strings.Builder
	translate(&b, d.nodes, vocab, scope{})
	t.source = b.String()
	t.main = compile(name, t.source)
	for i, c := range d.comments {
		lc := liftedComment{open: c.open, close: c.close}
		if c.inside != "" || c.close != "" {
			var ib strings.Builder
			// Lines before it, so that a problem inside it is on its line.
			if c.line > 1 {
				ib.WriteString(leftDelim + "/*" + strings.Repeat("\n", c.line-1) + "*/" + rightDelim)
			}
			translate(&ib, c.nodes, vocab, scope{})
			lc.source = ib.String()
			lc.inside = compile(name+" comment "+strconv.Itoa(i), lc.source)
		}
		t.comments = append(t.comments, lc)
	}
	return t
}

// compile parses src, a translated template, with BillCycle's delimiters and
// no functions. A translation always parses: its text holds no NUL, so no
// delimiter, and its actions are the few translate writes, about names the
// parser has already held to the shape of a variable's. One that did not
// would be a fault of translate's, which is a panic, as a regular expression
// that does not compile is.
func compile(name, src string) *htmltemplate.Template {
	return htmltemplate.Must(htmltemplate.New(name).Delims(leftDelim, rightDelim).Parse(src))
}

// Write is the email the template writes with values.
func (t *Template) Write(values Values) (string, error) {
	data := make(map[string]any, len(values)+len(t.comments))
	maps.Copy(data, values)
	for i, c := range t.comments {
		if c.inside == nil {
			data[liftedKey(i)] = htmltemplate.HTML(c.open) //nolint:gosec // a comment of the template's own, kept as written
			continue
		}
		var b bytes.Buffer
		if err := c.inside.Execute(&b, data); err != nil {
			return "", refusal(err, c.source)
		}
		data[liftedKey(i)] = htmltemplate.HTML(c.open + b.String() + c.close) //nolint:gosec // its values were escaped as it ran
	}
	var b bytes.Buffer
	if err := t.main.Execute(&b, data); err != nil {
		return "", refusal(err, t.source)
	}
	return b.String(), nil
}

// refusal is what html/template said of a template translated as source, as
// a refusal naming its line where it can: html/template names the line of
// some problems, and of others only the action they are at.
func refusal(err error, source string) error {
	var te *htmltemplate.Error
	if !errors.As(err, &te) {
		return fmt.Errorf("write the email: %w", err)
	}
	// The node html/template names is where in source the problem is, or
	// the start of the text it is in.
	line, from := te.Line, 0
	if te.Node != nil {
		if at := int(te.Node.Position()); at >= 0 && at <= len(source) {
			from = at
			if line == 0 {
				line = lineOf(source, at)
			}
		}
	}
	said := refuse(PartHTML, 0, "%s", te.Description)
	switch te.ErrorCode {
	case htmltemplate.ErrEndContext:
		said = refuse(PartHTML, 0, "the HTML ends inside a tag, an attribute or a comment: close it")
		if line == 0 {
			line = unfinished(source)
		}
	case htmltemplate.ErrBranchEnd, htmltemplate.ErrRangeLoopReentry:
		said = refuse(PartHTML, 0, "a section ends somewhere other than where its other side does: put a section "+
			"around whole tags or whole values")
	case htmltemplate.ErrAmbigContext:
		said = refuse(PartHTML, 0, "a variable here could be part of an address or not: put it where it is one or "+
			"the other")
	case htmltemplate.ErrBadHTML:
		said = refuse(PartHTML, 0, "the HTML here does not parse: %s", te.Description)
		if at := quotedAt(source, from, te.Description); at > 0 {
			line = at
		}
	}
	said.Line = line
	return said
}

// rawText are the elements whose text html/template reads as their own, up
// to their end tag, which a document can end inside.
var rawText = map[string]bool{"script": true, "style": true, "textarea": true, "title": true}

// unfinished is the line on which the tag, comment or element of raw text
// that src ends inside starts, which html/template names no line for: 0 if
// it ends inside none, as a browser reads it.
func unfinished(src string) int {
	z := html.NewTokenizer(strings.NewReader(src))
	pos, open := 0, -1
	for {
		tt := z.Next()
		raw := z.Raw()
		switch {
		case tt == html.ErrorToken && len(raw) > 0:
			return lineOf(src, pos)
		case tt == html.ErrorToken && open >= 0:
			return lineOf(src, open)
		case tt == html.ErrorToken:
			return 0
		case tt == html.CommentToken && !bytes.HasSuffix(raw, []byte("-->")):
			return lineOf(src, pos)
		case tt == html.StartTagToken:
			if name, _ := z.TagName(); rawText[string(name)] {
				open = pos
			}
		case tt == html.EndTagToken:
			open = -1
		}
		pos += len(raw)
	}
}

// quotedAt is the line of src on which the text html/template quotes at the
// end of a problem with the HTML is found, from the byte from on: the text
// it names, if it names one, can hold many lines. 0 if it is not found.
func quotedAt(src string, from int, description string) int {
	for i := range len(description) {
		if description[i] != '"' {
			continue
		}
		q, err := strconv.QuotedPrefix(description[i:])
		if err != nil || i+len(q) != len(description) {
			continue
		}
		text, _ := strconv.Unquote(q)
		if at := strings.Index(src[from:], text); at >= 0 && text != "" {
			return lineOf(src, from+at)
		}
		return 0
	}
	return 0
}

// sample is a value for every variable of vocab, to run a template once as
// it is compiled.
func sample(vocab Vocabulary) Values {
	out := Values{}
	for name, shape := range vocab {
		out[name] = sampleOf(shape)
	}
	return out
}

func sampleOf(shape Shape) any {
	switch {
	case shape.List():
		item := map[string]any{}
		for name, field := range shape.Fields {
			item[name] = sampleOf(field)
		}
		return []map[string]any{item}
	case shape.HTML:
		return htmltemplate.HTML("<b>sample</b>")
	}
	return "sample"
}

// lineOf is the line, counted from 1, at which the byte at offset i of src
// is.
func lineOf(src string, i int) int { return 1 + strings.Count(src[:i], "\n") }

// raw is one of Outlook's conditional comments found in a template: where it
// starts and ends, the line what it holds starts on, what it opens and
// closes with, and what it holds.
type raw struct {
	start, end  int
	line        int
	open, close string
	inside      string
}

// lift takes Outlook's conditional comments out of src, which html/template
// would drop with every other comment, leaving in each one's place a NUL
// placeholder, numbered, with the lines it took; and returns what it took.
// A comment is found as a browser finds one, so "<!--" in an attribute's
// value is not one.
func lift(src string) (string, []raw) {
	var found []raw
	z := html.NewTokenizer(strings.NewReader(src))
	pos := 0
	// The tokenizer reads from a string, which ends it at its end and
	// nowhere else.
	for tt := z.Next(); tt != html.ErrorToken; tt = z.Next() {
		rawToken := z.Raw()
		start := pos
		pos += len(rawToken)
		if tt != html.CommentToken {
			continue
		}
		text := string(rawToken)
		data := strings.TrimSuffix(strings.TrimPrefix(text, "<!--"), "-->")
		if !strings.HasPrefix(text, "<!--") || !strings.HasSuffix(text, "-->") {
			continue
		}
		c := raw{start: start, end: pos, line: lineOf(src, start)}
		switch m := conditional.FindString(data); {
		case data == "<![endif]":
			c.open = text
		case m != "" && strings.HasSuffix(m, "<!"):
			c.open = text
		case m != "" && strings.HasSuffix(data, "<![endif]"):
			c.open = "<!--" + m
			c.close = "<![endif]-->"
			c.inside = strings.TrimSuffix(data[len(m):], "<![endif]")
			c.line = lineOf(src, start+len(c.open))
		default:
			// A plain comment, which html/template drops, as it does a
			// comment of the language.
			continue
		}
		found = append(found, c)
	}
	if len(found) == 0 {
		return src, nil
	}
	var b strings.Builder
	last := 0
	for i, c := range found {
		b.WriteString(src[last:c.start])
		fmt.Fprintf(&b, "\x00%d\x00%d\x00", i, strings.Count(src[c.start:c.end], "\n"))
		last = c.end
	}
	b.WriteString(src[last:])
	return b.String(), found
}
