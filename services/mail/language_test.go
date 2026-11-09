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
	htmltemplate "html/template"
	"strings"
	"testing"
)

// words is the vocabulary the language's tests write with: values, yes or
// no, a list of invoices, a link and a code that open something, and HTML
// BillCycle writes.
var words = Vocabulary{
	"customer.name":    {},
	"invoice.number":   {},
	"invoice.title":    {},
	"invoice.pay_url":  {Opens: true},
	"invoice.paid":     {},
	"brand.accent":     {},
	"support.code":     {Opens: true},
	"email.message":    {HTML: true},
	"autopay.invoices": {Fields: map[string]Shape{"number": {}, "amount": {}, "first": {}}},
}

// The language writes each variable where it stands, escaped; a section
// shows what it holds when its value is set, and repeats it for each item of
// a list, whose fields are named by themselves inside; an inverted section
// shows what it holds when it is not; and a comment writes nothing.
func TestATemplateWrites(t *testing.T) {
	invoices := []map[string]any{
		{"number": "INV-1", "amount": "$10.00", "first": true},
		{"number": "INV-2", "amount": "$20.00", "first": false},
	}
	for _, tt := range []struct {
		name, src string
		values    Values
		want      string
	}{
		{"a variable", "<p>{{invoice.number}}</p>", Values{"invoice.number": "INV-1"}, "<p>INV-1</p>"},
		{"spaces in the braces", "<p>{{ invoice.number }}</p>", Values{"invoice.number": "INV-1"}, "<p>INV-1</p>"},
		{"a value escaped", "<p>{{customer.name}}</p>", Values{"customer.name": "Harbor & <b>Pine</b>"},
			"<p>Harbor &amp; &lt;b&gt;Pine&lt;/b&gt;</p>"},
		{"HTML BillCycle writes, as it is", "<div>{{email.message}}</div>",
			Values{"email.message": htmltemplate.HTML("<p>Hi,</p>")}, "<div><p>Hi,</p></div>"},
		{"a section set", "{{#invoice.title}}for {{invoice.title}}{{/invoice.title}}",
			Values{"invoice.title": "Hosting"}, "for Hosting"},
		{"a section not set", "a{{#invoice.title}}for {{invoice.title}}{{/invoice.title}}b",
			Values{"invoice.title": ""}, "ab"},
		{"a section on yes", "{{#invoice.paid}}Paid{{/invoice.paid}}", Values{"invoice.paid": true}, "Paid"},
		{"a section on no", "{{#invoice.paid}}Paid{{/invoice.paid}}", Values{"invoice.paid": false}, ""},
		{"an inverted section not set", "{{^invoice.paid}}Due{{/invoice.paid}}", Values{"invoice.paid": false}, "Due"},
		{"an inverted section set", "{{^invoice.paid}}Due{{/invoice.paid}}", Values{"invoice.paid": true}, ""},
		{
			"a list repeated, its items' fields by name",
			"{{#autopay.invoices}}<tr><td style=\"padding:{{#first}}14px{{/first}}{{^first}}4px{{/first}}\">" +
				"{{number}}</td><td>{{amount}} of {{customer.name}}</td></tr>{{/autopay.invoices}}",
			Values{"autopay.invoices": invoices, "customer.name": "Ada"},
			`<tr><td style="padding:14px">INV-1</td><td>$10.00 of Ada</td></tr>` +
				`<tr><td style="padding:4px">INV-2</td><td>$20.00 of Ada</td></tr>`,
		},
		{"an empty list", "{{#autopay.invoices}}x{{/autopay.invoices}}{{^autopay.invoices}}none{{/autopay.invoices}}",
			Values{"autopay.invoices": []map[string]any{}}, "none"},
		{"a comment", "a{{! a comment, }} with braces }}b", Values{}, "a with braces }}b"},
		{"a comment over lines", "a{{! one\ntwo }}b", Values{}, "ab"},
		{"an HTML comment dropped", "a<!-- staff only -->b", Values{}, "ab"},
		{
			"Outlook's conditional comment kept, its values escaped",
			`<p>{{customer.name}}</p><!--[if mso]><v:roundrect href="{{invoice.pay_url}}">{{customer.name}}</v:roundrect><![endif]-->`,
			Values{"customer.name": "A & B", "invoice.pay_url": "https://x.example/i/1"},
			`<p>A &amp; B</p><!--[if mso]><v:roundrect href="https://x.example/i/1">A &amp; B</v:roundrect><![endif]-->`,
		},
		{
			"a link in a conditional comment held as any",
			`<!--[if mso]><v:roundrect href="{{invoice.pay_url}}"></v:roundrect><![endif]-->`,
			Values{"invoice.pay_url": "javascript:alert(1)"},
			`<!--[if mso]><v:roundrect href="#ZgotmplZ"></v:roundrect><![endif]-->`,
		},
		{
			"the comments that show what Outlook does not, kept",
			`<!--[if !mso]><!--><p>{{invoice.number}}</p><!--<![endif]-->`,
			Values{"invoice.number": "INV-1"},
			`<!--[if !mso]><!--><p>INV-1</p><!--<![endif]-->`,
		},
		{
			"a conditional comment in a section",
			`{{#invoice.paid}}<!--[if mso]>paid<![endif]-->{{/invoice.paid}}`,
			Values{"invoice.paid": false}, ``,
		},
		{"a comment that is not one of Outlook's, dropped", "<!x><p>Hi</p><!-- [if mso]> -->", Values{}, "&lt;!x><p>Hi</p>"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := ParseTemplate("t", tt.src, words)
			if err != nil {
				t.Fatal(err)
			}
			values := sample(words)
			for k, v := range tt.values {
				values[k] = v
			}
			got, err := tmpl.Write(values)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// A value can never be anything but a value: a customer named as a script is
// words, a link that would run a script leads nowhere, and an accent that
// would end the style is refused, wherever each lands.
func TestEscapingInEachContext(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		values    Values
		want      string
	}{
		{"text", "<p>{{customer.name}}</p>", Values{"customer.name": "<script>alert(1)</script>"},
			"<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>"},
		{"an attribute", `<img alt="{{customer.name}}">`, Values{"customer.name": `"><script>alert(1)</script>`},
			`<img alt="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;">`},
		{"a link", `<a href="{{invoice.pay_url}}">Pay</a>`, Values{"invoice.pay_url": "javascript:alert(1)"},
			`<a href="#ZgotmplZ">Pay</a>`},
		{"a link's address", `<a href="{{invoice.pay_url}}">Pay</a>`,
			Values{"invoice.pay_url": `https://x.example/i/1?a="b"`}, `<a href="https://x.example/i/1?a=%22b%22">Pay</a>`},
		{"CSS", `<td style="background:{{brand.accent}};">x</td>`, Values{"brand.accent": "red;}"},
			`<td style="background:ZgotmplZ;">x</td>`},
		{"CSS in a style element", `<style>a{color:{{brand.accent}}}</style>`, Values{"brand.accent": "red;}</style>"},
			`<style>a{color:ZgotmplZ}</style>`},
		{"HTML BillCycle writes, in an attribute", `<img alt="{{email.message}}">`,
			Values{"email.message": htmltemplate.HTML(`<p onclick="x">Hi</p>`)}, `<img alt="Hi">`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tmpl, err := ParseTemplate("t", tt.src, words)
			if err != nil {
				t.Fatal(err)
			}
			got, err := tmpl.Write(tt.values)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// What the language does not have, and what html/template cannot place, is
// refused, with the line it is on.
func TestATemplateRefused(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		line      int
		problem   string
	}{
		{"a NUL", "<p>\n\x00</p>", 2, "NUL"},
		{"triple braces", "<p>{{{customer.name}}}</p>", 1, "{{{ is not part of the language"},
		{"a partial", "<p>\n{{> footer}}</p>", 2, "is a partial"},
		{"other delimiters", "{{=<% %>=}}", 1, "changes the delimiters"},
		{"an unescaped value", "{{& customer.name}}", 1, "unescaped"},
		{"an unclosed tag", "<p>{{customer.name</p>", 1, "never closed with }}"},
		{"a name in capitals", "{{Customer.Name}}", 1, "is not a variable"},
		{"a function", "{{printf \"%s\" customer.name}}", 1, "is not a variable"},
		{"an unknown variable", "<p>\n\n{{invoice.amount}}</p>", 3, "{{invoice.amount}} is not a variable this email knows"},
		{"an item's field outside its list", "{{number}}", 1, "a field of a list's item"},
		{"an item's field its list lacks", "{{#autopay.invoices}}{{due}}{{/autopay.invoices}}", 1, "{{due}} is not a variable"},
		{"a list written as a value", "{{autopay.invoices}}", 1, "is a list"},
		{"a section never closed", "{{#invoice.title}}\nx", 1, "is never closed"},
		{"a section closed that was never opened", "x\n{{/invoice.title}}", 2, "never opened"},
		{"sections closed out of turn", "{{#invoice.title}}{{#invoice.paid}}\n{{/invoice.title}}{{/invoice.paid}}", 2,
			"closes {{#invoice.paid}}"},
		{"a section never closed in a conditional comment", "<p>x</p>\n<!--[if mso]>\n{{#invoice.title}}<![endif]-->", 3,
			"is never closed"},
		{"an unknown variable in a conditional comment", "<p>x</p>\n<!--[if mso]>\n{{invoice.amount}}<![endif]-->", 3,
			"is not a variable"},
		{"an inverted section never closed", "{{^invoice.title}}\nx", 1, "{{^invoice.title}} is never closed"},
		{"an unknown section", "x\n{{#invoice.amount}}x{{/invoice.amount}}", 2, "{{invoice.amount}} is not a variable"},
		{"a tag left open", "<p>\n<a href=\"{{invoice.pay_url}}", 2, "ends inside a tag"},
		{"a comment left open", "<p>x</p>\n\n<!-- staff only", 3, "ends inside a tag, an attribute or a comment"},
		{"a style left open", "<p>x</p>\n<style>\np{color:red}", 2, "ends inside"},
		{"an attribute left open in a conditional comment", "<p>x</p>\n<!--[if mso]>\n<a title=\"x<![endif]-->", 3, "ends inside"},
		{"a section across a tag", "<a {{#invoice.paid}}title=\"x\">{{/invoice.paid}}</a>", 1, "a section ends"},
		{"a list's section across a tag", "<p>\n{{#autopay.invoices}}<b title=\"{{number}}{{/autopay.invoices}}\">", 2, "a section ends"},
		{
			"a section across a tag in a conditional comment",
			"<p>x</p>\n<!--[if mso]>\n<p {{#invoice.paid}}title=\"x\">{{/invoice.paid}}</p><![endif]-->", 3, "a section ends",
		},
		{
			"a variable that may or may not be in an address",
			`<a href="https://x.example/{{#invoice.paid}}a{{/invoice.paid}}{{^invoice.paid}}b?q={{/invoice.paid}}{{invoice.number}}">x</a>`,
			1, "could be part of an address or not",
		},
		{"a quote in a bare attribute", "<p>x</p>\n\n<p title=a\"b {{invoice.number}}>", 3, `"\"" in unquoted attr`},
		{"an attribute with no name", "<p>x</p>\n<a =foo {{invoice.number}}>", 2, "expected space, attr name, or end of tag"},
		{"a quote in an attribute's name", "<p>\n<p a\"b=\"{{invoice.number}}\">", 2, "in attribute name"},
		{"too long", strings.Repeat("x", MaxTemplate+1), 0, "a template is at most 32 KB"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseTemplate("t", tt.src, words)
			var r *Refusal
			if !errors.As(err, &r) {
				t.Fatalf("got %v, want a refusal", err)
			}
			if r.Part != PartHTML || r.Line != tt.line || !strings.Contains(r.Problem, tt.problem) {
				t.Errorf("got %+v, want line %d saying %q", r, tt.line, tt.problem)
			}
			if !strings.Contains(r.Error(), r.Problem) {
				t.Errorf("the error %q does not say the problem", r.Error())
			}
		})
	}
}

// Where html/template names no line for a problem, the line is found from
// what it says: the tag, comment or element the document ends inside, or the
// text it quotes.
func TestWhereAProblemIs(t *testing.T) {
	for _, tt := range []struct {
		name string
		got  int
		want int
	}{
		{"a document finished", unfinished("<p>x</p>\n<style>p{}</style>"), 0},
		{"a tag left open", unfinished("<p>x</p>\n<a href=\"x"), 2},
		{"a comment left open", unfinished("<p>x</p>\n\n<!-- x"), 3},
		{"a title left open", unfinished("<title>\nx"), 1},
		{"the text quoted", quotedAt("a\nb\nc=d", 0, `"=" in unquoted attr: "c=d"`), 3},
		{"the text quoted, from where it is", quotedAt("c=d\nc=d", 2, `"=" in unquoted attr: "c=d"`), 2},
		{"the text quoted, not found", quotedAt("abc", 0, `"=" in unquoted attr: "x=y"`), 0},
		{"nothing quoted", quotedAt("abc", 0, "it is wrong"), 0},
		{"nothing quoted at the end", quotedAt("abc", 0, `"abc" is wrong`), 0},
		{"an empty text quoted", quotedAt("abc", 0, `wrong: ""`), 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got line %d, want %d", tt.got, tt.want)
			}
		})
	}
}

// A subject is words on one line, its spaces folded, with nothing escaped:
// it is not HTML.
func TestASubjectWrites(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		values    Values
		want      string
	}{
		{"a variable, not escaped", "New invoice from {{customer.name}}", Values{"customer.name": "A & B"},
			"New invoice from A & B"},
		{"spaces folded", "  Invoice\n {{invoice.number}}  ", Values{"invoice.number": "INV-1"}, "Invoice INV-1"},
		{"a section", "{{#invoice.title}}New invoice: {{invoice.title}}{{/invoice.title}}" +
			"{{^invoice.title}}New invoice {{invoice.number}}{{/invoice.title}}",
			Values{"invoice.title": "", "invoice.number": "INV-1"}, "New invoice INV-1"},
		{"a list", "Due: {{#autopay.invoices}}{{number}} {{/autopay.invoices}}",
			Values{"autopay.invoices": []map[string]any{{"number": "INV-1"}, {"number": "INV-2"}}}, "Due: INV-1 INV-2"},
		{"yes or no as html/template writes it", "{{invoice.paid}}", Values{"invoice.paid": true}, "true"},
		{"a section on yes", "{{#invoice.paid}}Paid{{/invoice.paid}}", Values{"invoice.paid": true}, "Paid"},
		{"a section on no", "{{#invoice.paid}}Paid{{/invoice.paid}}", Values{"invoice.paid": false}, ""},
		{"a section on HTML", "{{#email.message}}With a message{{/email.message}}",
			Values{"email.message": htmltemplate.HTML("<p>Hi</p>")}, "With a message"},
		{"a section on no value", "{{#invoice.title}}x{{/invoice.title}}", Values{}, ""},
		{"an empty list", "{{#autopay.invoices}}x{{/autopay.invoices}}{{^autopay.invoices}}None due{{/autopay.invoices}}",
			Values{"autopay.invoices": []map[string]any{}}, "None due"},
		{"HTML as its words", "{{email.message}}", Values{"email.message": htmltemplate.HTML("Hi")}, "Hi"},
		{"no value", "a{{invoice.title}}b", Values{}, "ab"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, err := ParseSubject(tt.src, words)
			if err != nil {
				t.Fatal(err)
			}
			if got := s.Write(tt.values); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// A subject is refused as an email's HTML is.
func TestASubjectRefused(t *testing.T) {
	for _, tt := range []struct {
		name, src, problem string
	}{
		{"a NUL", "a\x00", "NUL"},
		{"an unknown variable", "{{invoice.amount}}", "is not a variable"},
		{"a section never closed", "{{#invoice.title}}", "never closed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseSubject(tt.src, words)
			var r *Refusal
			if !errors.As(err, &r) || r.Part != PartSubject || !strings.Contains(r.Problem, tt.problem) {
				t.Errorf("got %v, want a refusal of the subject saying %q", err, tt.problem)
			}
		})
	}
}

// What a template's values cannot be written with is an error, not a
// refusal: a list where a value should be is BillCycle's own fault.
func TestAValueOfTheWrongShape(t *testing.T) {
	tmpl, err := ParseTemplate("t", "{{#autopay.invoices}}{{number}}{{/autopay.invoices}}", words)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tmpl.Write(Values{"autopay.invoices": "not a list"}); err == nil {
		t.Error("a list written from a string")
	}
	var r *Refusal
	if errors.As(refusal(errors.New("plain"), ""), &r) {
		t.Error("a plain error made a refusal")
	}
}

// A refusal with no line names its part alone.
func TestARefusalWithoutALine(t *testing.T) {
	r := &Refusal{Part: PartHTML, Problem: "the email must have {{invoice.pay_url}} in it"}
	if got := r.Error(); got != "html: the email must have {{invoice.pay_url}} in it" {
		t.Errorf("got %q", got)
	}
}
