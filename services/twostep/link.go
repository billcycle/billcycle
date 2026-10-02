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

package twostep

import (
	"strconv"
	"strings"
)

// maxLabel is the most characters either half of a link's label keeps. An
// app shows far fewer, and a business name may be 200 characters, which
// percent-encoded twice over would not always fit in a QR code.
const maxLabel = 64

// Link is the otpauth link a QR code gives an authenticator app, in Google's
// Key Uri Format, which every app reads:
//
//	otpauth://totp/ISSUER:ACCOUNT?secret=…&issuer=ISSUER&algorithm=SHA1&digits=6&period=30
//
// The app lists the code under issuer, the business's name, and account, the
// username. An issuer left blank is BillCycle, so that an app always says
// whose code it is. The issuer is in the label and the issuer parameter
// both, as the format asks, for apps that read only one of them; the
// algorithm, digits and period are the ones apps assume, said all the same.
func Link(issuer, account string, secret []byte) string {
	issuer, account = labelPart(issuer), labelPart(account)
	if issuer == "" {
		issuer = "BillCycle"
	}
	return "otpauth://totp/" + escape(issuer) + ":" + escape(account) +
		"?secret=" + base32Key.EncodeToString(secret) + "&issuer=" + escape(issuer) +
		"&algorithm=SHA1&digits=" + strconv.Itoa(digits) + "&period=" + strconv.Itoa(stepSeconds)
}

// labelPart is s made fit to be half of a link's label, "issuer:account".
// An app splits the label at its colon, and decodes the percent-encoding
// first, so a colon in either half would move the split, encoded or not:
// each colon becomes a space, and every run of space is folded into one, so
// that "Acme: Billing" is "Acme Billing". What is left is cut to maxLabel
// characters.
func labelPart(s string) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, ":", " ")), " ")
	n := 0
	for i := range s {
		if n == maxLabel {
			return strings.TrimSpace(s[:i])
		}
		n++
	}
	return s
}

// escape is s percent-encoded as RFC 3986 says: its unreserved characters,
// the letters, digits, "-", ".", "_" and "~", as they are, and every other
// byte as "%" and two capital hex digits. A space is "%20", never "+": a plus
// is a space only in HTML forms, and an app may read it as a plus.
func escape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '-', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}
