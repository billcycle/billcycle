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
	"strings"
	"testing"
)

// fine is a template Check takes: a whole document with a link to pay, a
// picture, styles, a mailto, a list and a conditional comment.
const fine = `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>{{invoice.number}}</title>
<style>@media (max-width:600px){.card{padding:8px!important}} .logo{background:url("https://x.example/a.png")}</style>
</head>
<body style="margin:0">
<img src="cid:logo" alt="{{customer.name}}" srcset="https://x.example/a.png 1x, https://x.example/b.png 2x">
<p>Hello {{customer.name}}, <a href="mailto:billing@x.example?subject={{invoice.number}}">write</a> or
<a href="tel:+18025550100">call</a>.</p>
{{#autopay.invoices}}<p>{{number}}</p>{{/autopay.invoices}}
<a href="{{invoice.pay_url}}" style="background:{{brand.accent}}">Pay</a>
<a href=" https://x.example/i/{{invoice.number}}">Open</a>
<!--[if mso]><v:rect style="width:200px"><a href="{{invoice.pay_url}}">Pay</a></v:rect><![endif]-->
</body>
</html>`

// A template that holds to the rules is taken.
func TestCheckTakesATemplate(t *testing.T) {
	if err := Check("Invoice {{invoice.number}}", fine, words, []string{"invoice.pay_url"}); err != nil {
		t.Fatal(err)
	}
}

// Check refuses each thing a template may not be or say, naming the line.
func TestCheckRefuses(t *testing.T) {
	for _, tt := range []struct {
		name, subject, html string
		required            []string
		part                string
		line                int
		problem             string
	}{
		{"no subject", " ", fine, nil, PartSubject, 0, "needs a subject"},
		{"a subject not in the language", "{{nope}}", fine, nil, PartSubject, 1, "is not a variable"},
		{"HTML not in the language", "x", "<p>\n{{invoice.amount}}</p>", nil, PartHTML, 2, "is not a variable"},
		{"a required variable missing", "x", "<p>{{#invoice.pay_url}}x{{/invoice.pay_url}}</p>",
			[]string{"invoice.pay_url"}, PartHTML, 0, "must have {{invoice.pay_url}} in it"},
		{"a script", "x", "<p>\n<script>alert(1)</script></p>", nil, PartHTML, 2, "<script> cannot be in an email"},
		{"an iframe", "x", "<iframe src=\"https://x.example\"></iframe>", nil, PartHTML, 1, "<iframe> cannot"},
		{"a frame", "x", "<frameset><frame src=\"https://x.example\"></frameset>", nil, PartHTML, 1, "<frameset> cannot"},
		{"an object", "x", "<object data=\"https://x.example/a.swf\"></object>", nil, PartHTML, 1, "<object> cannot"},
		{"an embed", "x", "<embed src=\"https://x.example/a.swf\">", nil, PartHTML, 1, "<embed> cannot"},
		{"a form", "x", "<form action=\"https://x.example\"></form>", nil, PartHTML, 1, "<form> cannot"},
		{"an input", "x", "<input name=\"card\">", nil, PartHTML, 1, "<input> cannot"},
		{"a button", "x", "<button>Pay</button>", nil, PartHTML, 1, "<button> cannot"},
		{"a select", "x", "<select></select>", nil, PartHTML, 1, "<select> cannot"},
		{"a textarea", "x", "<textarea></textarea>", nil, PartHTML, 1, "<textarea> cannot"},
		{"a base", "x", "<base href=\"https://x.example/\">", nil, PartHTML, 1, "<base> cannot"},
		{"a link", "x", "<link rel=\"stylesheet\" href=\"https://x.example/a.css\">", nil, PartHTML, 1, "<link> cannot"},
		{"an SVG", "x", "<svg><a href=\"javascript:x\"></a></svg>", nil, PartHTML, 1, "<svg> cannot"},
		{"MathML", "x", "<math></math>", nil, PartHTML, 1, "<math> cannot"},
		{"a refresh", "x", "<meta http-equiv=\"refresh\" content=\"0;url=https://x.example\">", nil, PartHTML, 1,
			"http-equiv"},
		{"an event handler", "x", "<p>\n\n<img src=\"https://x.example/a.png\" onerror=\"alert(1)\"></p>", nil, PartHTML, 3,
			"onerror on <img> would run a script"},
		{"a script's address", "x", "<a href=\"javascript:alert(1)\">x</a>", nil, PartHTML, 1, "javascript: is not an address"},
		{"a script's address, hidden", "x", "<a href=\" JaVa&#x09;Script:alert(1)\">x</a>", nil, PartHTML, 1,
			"javascript: is not"},
		{"a data address", "x", "<img src=\"data:image/png;base64,AAAA\">", nil, PartHTML, 1, "data: is not"},
		{"a bad address in a srcset", "x", "<img srcset=\"https://x.example/a.png 1x, javascript:x 2x\">", nil, PartHTML, 1,
			"srcset on <img>: javascript: is not"},
		{"a bad address in a style", "x", "<td style=\"background:url('javascript:x')\">x</td>", nil, PartHTML, 1,
			"the style of <td>: javascript: is not"},
		{"a bad address in a style element", "x", "<style>\n.a{background:url(javascript:x)}</style>", nil, PartHTML, 1,
			"javascript: is not"},
		{"a bad address in a style element closed in itself", "x", "<style/>.a{background:url(javascript:x)}</style>", nil,
			PartHTML, 1, "javascript: is not"},
		{"a CSS expression", "x", "<style>a{width:expression(alert(1))}</style>", nil, PartHTML, 1, "expression()"},
		{"CSS from somewhere else", "x", "<style>\n@import url(https://x.example/a.css);</style>", nil, PartHTML, 1,
			"@import cannot be in an email's CSS"},
		{"CSS from somewhere else, escaped", "x", "<style>@\\69\r\nmp\\ort 'https://x.example/a.css';</style>", nil,
			PartHTML, 1, "@import cannot"},
		{"an address told where a link leads", "x", "<p>\n<a href=\"https://x.example\" ping=\"https://x.example/a\">x</a></p>",
			nil, PartHTML, 2, "ping on <a> would tell another address where it leads"},
		{"what a mail app with no scripts shows", "x", "<noscript><p>x</p></noscript>", nil, PartHTML, 1, "<noscript> cannot"},
		{"a variable then more, starting an address", "x", "<a href=\"{{invoice.pay_url}}script:x\">x</a>", nil, PartHTML,
			1, "that variable alone"},
		{"a variable before the scheme", "x", "<a href=\"java{{invoice.number}}script:x\">x</a>", nil, PartHTML, 1,
			"must say where it leads"},
		{"a section in an address", "x", "<a href=\"https://x.example/{{#invoice.paid}}a{{/invoice.paid}}\">x</a>", nil,
			PartHTML, 1, "a section cannot be inside an address"},
		{"a variable in a tag's name", "x", "<scr{{invoice.number}}ipt></scr{{invoice.number}}ipt>", nil, PartHTML, 1,
			"part of a tag's name"},
		{"a variable in an end tag's name", "x", "<p></p{{invoice.number}}>", nil, PartHTML, 1, "part of a tag's name"},
		{"a variable starting a tag", "x", "<{{invoice.number}}>", nil, PartHTML, 1, "cannot start a tag"},
		{"a section in an attribute's name", "x", "<p {{#invoice.paid}}title{{/invoice.paid}}=\"x\">x</p>", nil, PartHTML,
			1, "part of an attribute's name"},
		{"a script in a conditional comment", "x", "<p>x</p>\n<!--[if mso]>\n<script>x</script><![endif]-->", nil, PartHTML,
			3, "<script> cannot"},
		{"a script after a comment that is not written", "x", "<p title=\"{{! \"> }}\"><script>x</script></p>", nil, PartHTML, 1,
			"<script> cannot"},
		{"an address in a tag a comment ends in the source alone", "x", "<a title=\"{{! \"> }}\" href=\"javascript:x\">x</a>", nil,
			PartHTML, 0, "javascript: is not"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			subject := tt.subject
			err := Check(subject, tt.html, words, tt.required)
			var r *Refusal
			if !errors.As(err, &r) {
				t.Fatalf("got %v, want a refusal", err)
			}
			if r.Part != tt.part || r.Line != tt.line || !strings.Contains(r.Problem, tt.problem) {
				t.Errorf("got %+v, want %s line %d saying %q", r, tt.part, tt.line, tt.problem)
			}
		})
	}
}

// A link that opens something, and a code, stand where whoever gets the email
// reads them, as words, and a link where they follow it, as the whole address
// of an <a>, on either side of a section, in a list or in a conditional
// comment.
func TestWhatOpensSomethingIsReadOrFollowed(t *testing.T) {
	for _, tt := range []struct{ name, html string }{
		{"as words", "<p>Copy {{invoice.pay_url}} or read {{support.code}}</p>"},
		{"followed", `<a href="{{invoice.pay_url}}">Pay</a>`},
		{"followed, quoted otherwise", `<A HREF='{{invoice.pay_url}}'>Pay</A><a href={{invoice.pay_url}}>Pay</a>`},
		{"followed, with spaces around it", `<a href=" {{ invoice.pay_url }} ">Pay</a>`},
		{"followed, among other attributes", `<a class="x" href="{{invoice.pay_url}}" title="{{invoice.number}}">Pay</a>`},
		{
			"on either side of a section",
			`{{#invoice.paid}}<a href="{{invoice.pay_url}}">See it</a>{{/invoice.paid}}` +
				`{{^invoice.paid}}<a href="{{invoice.pay_url}}">Pay</a>{{/invoice.paid}}`,
		},
		{"asked about by a section", `<p title="{{#invoice.pay_url}}Open{{/invoice.pay_url}}">x</p>`},
		{
			"in a list",
			`{{#autopay.invoices}}{{#first}}<a href="{{invoice.pay_url}}">{{number}}</a>{{/first}}{{/autopay.invoices}}`,
		},
		{"in a conditional comment", `<!--[if mso]><a href="{{invoice.pay_url}}">{{invoice.pay_url}}</a><![endif]-->`},
		{"followed from a button of Outlook's",
			`<!--[if mso]><v:roundrect href="{{invoice.pay_url}}">Pay</v:roundrect><![endif]-->`},
		{"in a comment, which is not written", `<!-- https://x.example/{{invoice.pay_url}} --><p>x</p>`},
		{"after a style of its own", `<style>.a{color:red}</style><p>{{support.code}}</p>`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if err := Check("x", tt.html, words, nil); err != nil {
				t.Error(err)
			}
		})
	}
}

// Anywhere else, the link or the code would go somewhere beside whoever the
// email is for: Check refuses it, naming the variable and the line it is on,
// however the template is written.
func TestWhatOpensSomethingGoesNowhereElse(t *testing.T) {
	const (
		link = "{{invoice.pay_url}} can stand only as words, or as the whole address of an <a>, so that nobody else gets it"
		code = "{{support.code}} can stand only as words, so that nobody else gets it"
	)
	for _, tt := range []struct {
		name, html string
		line       int
		problem    string
	}{
		{"the end of an address", "<p>\n<a href=\"https://x.example/?to={{invoice.pay_url}}\">Pay</a></p>", 2, link},
		{"the end of an address, on a line of its own", "<p>\n<a href=\"https://x.example/\n{{invoice.pay_url}}\">Pay</a></p>", 3, link},
		{"the start of an address told of it by its words", `<a href="mailto:a@x.example?body={{support.code}}">Write</a>`, 1, code},
		{"a code as an address", `<a href="{{support.code}}">Pay</a>`, 1, code},
		{"a picture", "<p>x</p>\n\n<img src=\"{{invoice.pay_url}}\">", 3, link},
		{"part of a picture's address", `<img src="https://x.example/{{support.code}}.png">`, 1, code},
		{"a picture's other addresses", `<img srcset="{{invoice.pay_url}} 1x, https://x.example/b.png 2x">`, 1, link},
		{"the last of a picture's other addresses", `<img srcset="https://x.example/{{support.code}} 2x">`, 1, code},
		{"a background", `<td background="{{invoice.pay_url}}">x</td>`, 1, link},
		{"an area of a picture", `<map name="m"><area href="{{invoice.pay_url}}"></map>`, 1, link},
		{"a picture of Outlook's", `<!--[if mso]><v:imagedata src="{{invoice.pay_url}}"/><![endif]-->`, 1, link},
		{"part of the address of a button of Outlook's",
			`<!--[if mso]><v:roundrect href="https://x.example/?{{invoice.pay_url}}">Pay</v:roundrect><![endif]-->`, 1, link},
		{"another attribute of an <a>", `<a href="{{invoice.pay_url}}" title="{{invoice.pay_url}}">Pay</a>`, 1, link},
		{"a picture's words", `<img src="https://x.example/a.png" alt="{{support.code}}">`, 1, code},
		{"an attribute's name", `<p title="{{! "> }}" {{support.code}}="x">x</p>`, 1, code},
		{"a <meta>", `<meta name="x" content="{{support.code}}">`, 1, code},
		{"an address in a style", `<td style="background:url('{{invoice.pay_url}}')">x</td>`, 1, link},
		{"a value in a style", `<td style="width:{{support.code}}">x</td>`, 1, code},
		{"CSS", "<style>\n.a{background:url(\"https://x.example/{{invoice.pay_url}}\")}</style>", 2, link},
		{"CSS after a <style> closed in itself", "<style/>.a{width:{{support.code}}}</style>", 1, code},
		{"an end tag", `<p>x</p title="{{support.code}}">`, 1, code},
		{"the document's type", "<!DOCTYPE html \"{{support.code}}\"><p>x</p>", 1, code},
		{"the second of two", `<a href="{{invoice.pay_url}}">Pay</a><img src="{{invoice.pay_url}}">`, 1, link},
		{
			"one side of a section",
			"{{#invoice.paid}}<p>x</p>{{/invoice.paid}}\n{{^invoice.paid}}<img src=\"{{invoice.pay_url}}\">{{/invoice.paid}}", 2, link,
		},
		{"a list", "{{#autopay.invoices}}\n<img src=\"{{invoice.pay_url}}\">{{/autopay.invoices}}", 2, link},
		{"a conditional comment", "<p>x</p>\n<!--[if mso]>\n<img src=\"{{invoice.pay_url}}\"><![endif]-->", 3, link},
		{
			"an address after a comment that is not written",
			"<a title=\"{{! \"> }}\"\nhref=\"https://x.example/{{invoice.pay_url}}\">Pay</a>", 2, link,
		},
		{
			"an address with a comment that is not written",
			"<a href=\"https://x.example/{{! \"> }}{{invoice.pay_url}}\">Pay</a>", 1, link,
		},
		{
			"an address with a conditional comment in it",
			`<a title="{{! "> }}" href="https://x.example/{{! "> }}<!--[if mso]>{{invoice.pay_url}}<![endif]-->">Pay</a>`, 1, link,
		},
		{"a tag after what only looks like a comment", `<!x <img src="https://x.example/{{support.code}}">`, 1, code},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := Check("x", tt.html, words, nil)
			var r *Refusal
			if !errors.As(err, &r) {
				t.Fatalf("got %v, want a refusal", err)
			}
			if *r != (Refusal{Part: PartHTML, Line: tt.line, Problem: tt.problem}) {
				t.Errorf("got %+v, want line %d saying %q", r, tt.line, tt.problem)
			}
		})
	}
	for _, subject := range []string{
		"Pay at {{invoice.pay_url}}", "{{#invoice.pay_url}}Pay{{/invoice.pay_url}}", "{{^invoice.pay_url}}x{{/invoice.pay_url}}",
		"{{#invoice.paid}}Paid{{/invoice.paid}}{{^invoice.paid}}Pay at {{invoice.pay_url}}{{/invoice.paid}}",
	} {
		err := Check(subject, fine, words, nil)
		var r *Refusal
		if !errors.As(err, &r) || *r != (Refusal{Part: PartSubject, Line: 1,
			Problem: "{{invoice.pay_url}} cannot be in the subject, which Emails lists: put it in the HTML"}) {
			t.Errorf("%q: got %v, want it refused in the subject", subject, err)
		}
	}
}

// A template that could not be run to be read is refused as it would be when
// it was compiled, not taken.
func TestATemplateThatCannotBeRunIsRefused(t *testing.T) {
	d, err := read("<p>x</p>\n<p", words)
	if err != nil {
		t.Fatal(err)
	}
	var r *Refusal
	if err := checkWritten(d, words); !errors.As(err, &r) || r.Part != PartHTML || r.Line != 2 {
		t.Errorf("got %v, want a refusal on line 2", err)
	}
}
