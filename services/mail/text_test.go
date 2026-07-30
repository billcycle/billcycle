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

import "testing"

// The plain text of an email is made from its HTML: blocks a blank line
// apart, a link as its words and its address, a list's items and a table's
// rows a line each, a picture as its words, and nothing of the head or of
// what is hidden.
func TestTheTextOfAnEmail(t *testing.T) {
	for _, tt := range []struct {
		name, html, want string
	}{
		{"nothing", "", ""},
		{"a heading and paragraphs", "<h1>Your invoice</h1><p>Hi Dana,</p><p>Here it is.</p>",
			"Your invoice\n\nHi Dana,\n\nHere it is.\n"},
		{"spaces folded", "<p>  Here\n   it\tis. </p>", "Here it is.\n"},
		{"a space between elements", "<p><b>Here</b> <i>it is</i></p>", "Here it is\n"},
		{"a no-break space kept", "<p>a\u00a0b</p>", "a\u00a0b\n"},
		{"a line break", "<p>Thank you,<br>Fjord Works</p>", "Thank you,\nFjord Works\n"},
		{"a link", `<p>Open <a href="https://x.example/i/1">your invoice</a> now.</p>`,
			"Open your invoice: https://x.example/i/1 now.\n"},
		{"a link whose words are its address", `<p>Write to <a href="mailto:a@x.example">a@x.example</a>.</p>`,
			"Write to a@x.example.\n"},
		{"a telephone number", `<a href="tel:+18025550100">+18025550100</a>`, "+18025550100\n"},
		{"a link that is its address", `<a href="https://x.example">https://x.example</a>`, "https://x.example\n"},
		{"a link to nowhere", `<p><a href="#">View invoice</a></p>`, "View invoice\n"},
		{"a link with no words", `<p><a href="https://x.example/a"></a></p>`, "https://x.example/a\n"},
		{"a link that is a picture", `<a href="https://x.example"><img alt="Fjord Works" src="a.png"></a>`,
			"Fjord Works: https://x.example\n"},
		{"a list", "<p>Due:</p><ul><li>INV-1</li><li> INV-2 </li></ul>", "Due:\n\n- INV-1\n- INV-2\n"},
		{
			"a table of facts",
			`<table><tr><td>Invoice</td><td>INV-1</td></tr><tr><td>Due</td><td>Dec 8</td></tr></table><p>Thanks</p>`,
			"Invoice: INV-1\nDue: Dec 8\n\nThanks\n",
		},
		{"an empty cell", `<table><tr><td></td><td>INV-1</td></tr></table>`, "INV-1\n"},
		{
			"a table that lays out blocks",
			`<table><tr><td><p>One</p><table><tr><td><a href="https://x.example">Pay</a></td></tr></table></td></tr>` +
				`<tr><td>Foot</td></tr><tr><td><img alt="Powered by BillCycle"></td></tr></table>`,
			"One\n\nPay: https://x.example\n\nFoot\nPowered by BillCycle\n",
		},
		{"a picture", `<img src="a.png" alt="Fjord Works"><h1>Hi</h1>`, "Fjord Works\n\nHi\n"},
		{"a picture with no words", `<p>a<img src="a.png">b</p>`, "ab\n"},
		{
			"the head, a style and a script say nothing",
			`<html><head><title>Subject</title><style>p{color:red}</style></head><body><script>x</script><p>Hi</p></body></html>`,
			"Hi\n",
		},
		{"hidden", `<div style="display: none">preview</div><span hidden>x</span><p style="mso-hide:all">y</p><p>Hi</p>`,
			"Hi\n"},
		{"pre", "<pre>a\n  b</pre><p>c</p>", "a\n  b\n\nc\n"},
		{"words around a block", "a<div>b</div>c", "a\n\nb\n\nc\n"},
		{"entities", "<p>Harbor &amp; Pine &lt;3</p>", "Harbor & Pine <3\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := textOf(tt.html); got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}
