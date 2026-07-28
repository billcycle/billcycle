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
<!--[if mso]><v:roundrect href="{{invoice.pay_url}}" style="width:200px">Pay</v:roundrect><![endif]-->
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
		{"a bad address in a style element", "x", "<style>\n@import 'javascript:x';</style>", nil, PartHTML, 1,
			"javascript: is not"},
		{"a CSS expression", "x", "<style>a{width:expression(alert(1))}</style>", nil, PartHTML, 1, "expression()"},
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
