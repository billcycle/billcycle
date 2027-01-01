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

package bounces

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	netmail "net/mail"
	"net/textproto"
	"regexp"
	"strings"

	"github.com/billcycle/billcycle/services/mail"
)

// judgedBy are the headers that say whether a message is a notice from a mail
// server, which is all that is read of one that is not.
var judgedBy = []string{"Content-Type", "From", "X-Failed-Recipients"}

// isNotice reports whether a message with the headers h is a mail server's
// about an email it could not deliver: a delivery status notification (RFC
// 3464), as nearly every server writes, or what an older one writes in words
// of its own, from its mailer-daemon. An answer from a person, or from their
// out-of-office reply, is neither, and nor is a receipt that an email was
// read, or a complaint about one, which are reports of other kinds.
func isNotice(h textproto.MIMEHeader) bool {
	kind, params, _ := mime.ParseMediaType(h.Get("Content-Type"))
	if kind == "multipart/report" {
		return strings.EqualFold(params["report-type"], "delivery-status")
	}
	from := h.Get("From")
	if a, err := netmail.ParseAddress(from); err == nil {
		from = a.Address
	}
	name, _, _ := strings.Cut(strings.ToLower(from), "@")
	return h.Get("X-Failed-Recipients") != "" || strings.Trim(name, "<> ") == "mailer-daemon"
}

// read is what the notice raw says, and whether it says anything: which
// email it is about and that it could not be delivered, or not yet. A notice
// that does not say which email, or that says it was delivered, says nothing
// of use. raw may be cut short, as a notice carries the email it is about,
// attachments and all, at its end.
func read(raw []byte) (mail.Bounce, bool) {
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return mail.Bounce{}, false
	}
	var b mail.Bounce
	var said bool
	kind, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if kind == "multipart/report" {
		b, said = readReport(m.Body, params["boundary"])
	} else {
		b, said = readWords(m)
	}
	return b, said && b.MessageID != ""
}

// readReport reads a delivery status notification: the part that says, for
// each address, what became of the email, and the one that carries the email
// back, or its headers.
func readReport(body io.Reader, boundary string) (mail.Bounce, bool) {
	var b mail.Bounce
	var id string
	said := false
	parts := multipart.NewReader(body, boundary)
	for {
		p, err := parts.NextPart()
		if err != nil {
			break // its end, or where it was cut short
		}
		kind, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		switch kind {
		case "message/delivery-status", "message/global-delivery-status":
			b, said = readStatus(contents(p))
		case "message/rfc822", "message/global", "text/rfc822-headers", "message/global-headers":
			id = emailNamed(contents(p))
		}
	}
	b.MessageID = id
	return b, said
}

// contents is what is there of the part p. Quoted-printable is undone by the
// reader of the parts, and base64 here.
func contents(p *multipart.Part) []byte {
	var r io.Reader = p
	if strings.EqualFold(p.Header.Get("Content-Transfer-Encoding"), "base64") {
		r = base64.NewDecoder(base64.StdEncoding, p)
	}
	// What could be read is what there is to go by: a part cut short still
	// says what it says.
	out, _ := io.ReadAll(r)
	return out
}

// maxBlocks is the most blocks of a status that are read: far more than an
// email to one address has.
const maxBlocks = 100

// readStatus reads what became of an email from the fields of a delivery
// status (RFC 3464): a block about the email, and one for each address, of
// which BillCycle sends an email to one. An alias may stand for several, and
// one of them it could not be delivered to is what is told, before one that
// is late.
func readStatus(fields []byte) (mail.Bounce, bool) {
	var late *mail.Bounce
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(fields)))
	for range maxBlocks {
		// A line that is no field ends its block early, and the rest is read
		// as the next.
		h, err := r.ReadMIMEHeader()
		b := mail.Bounce{Address: strings.Trim(afterType(h.Get("Final-Recipient")), "<>"),
			Reply: oneLine(afterType(h.Get("Diagnostic-Code")))}
		status := h.Get("Status")
		if b.Reply == "" && status != "" {
			b.Reply = "status " + status
		}
		switch became(h.Get("Action"), status) {
		case "failed":
			return b, true
		case "delayed":
			if late == nil {
				b.Delayed = true
				late = &b
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	if late == nil {
		return mail.Bounce{}, false
	}
	return *late, true
}

// became is what a status says became of an email: "failed", "delayed", or
// anything else for one that got somewhere. A server that leaves the action
// out says it by its status, 5 for good and 4 for now.
func became(action, status string) string {
	if word, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(action)), " "); word != "" {
		return word
	}
	switch {
	case strings.HasPrefix(status, "5."):
		return "failed"
	case strings.HasPrefix(status, "4."):
		return "delayed"
	}
	return ""
}

// afterType is a field's value after the type it begins with, such as
// "rfc822; dana@harborpine.example" or "smtp; 550 5.1.1 No such user".
func afterType(field string) string {
	if _, value, ok := strings.Cut(field, ";"); ok {
		field = value
	}
	return strings.TrimSpace(field)
}

// code is what a server's answer begins with: its reply code and its status.
var code = regexp.MustCompile(`^([45]\d\d)[ -]([45]\.\d{1,3}\.\d{1,3})\b`)

// oneLine is a server's answer on one line. An answer of several lines has
// its codes before each ("550-5.1.1 The account does not 550 5.1.1 exist"),
// which are said once.
func oneLine(reply string) string {
	reply = strings.Join(strings.Fields(reply), " ")
	m := code.FindStringSubmatch(reply)
	if m == nil {
		return reply
	}
	rest := strings.NewReplacer(" "+m[1]+"-"+m[2], "", " "+m[1]+" "+m[2], "").Replace(reply[len(m[0]):])
	return m[1] + " " + m[2] + rest
}

var (
	// ours is the header BillCycle's emails say who they are with, and
	// anyones the one every email does, for a relay that takes ours out.
	ours    = regexp.MustCompile(`(?im)^` + mail.EmailHeader + `:\s*(<[^<>\s]+>)`)
	anyones = regexp.MustCompile(`(?im)^Message-ID:\s*(<[^<>\s]+>)`)
	// original is a line that the email sent back begins with, in a notice
	// that has it under its own words.
	original = regexp.MustCompile(`(?im)^(Return-Path|Received|DKIM-Signature|From|To|Subject|Date|Message-ID|` +
		mail.EmailHeader + `): `)
	// refused is a mail server's answer that says no for good, and coded a
	// line that ends in such a status, as qmail writes its own.
	refused = regexp.MustCompile(`\b5\d\d[ -][^\r\n]*`)
	coded   = regexp.MustCompile(`[^\r\n]*\(#5\.\d{1,3}\.\d{1,3}\)`)
	// before is an address on a line of its own before what is said of it.
	before = regexp.MustCompile(`(?m)^<([^<>\s]+@[^<>\s]+)>:`)
)

// emailNamed is the Message-ID of the email whose headers text begins with;
// "" when it says none. BillCycle's own header is what it goes by, as some
// relays give an email a Message-ID of their own as they take it.
func emailNamed(text []byte) string {
	for _, header := range []*regexp.Regexp{ours, anyones} {
		if m := header.FindSubmatch(text); m != nil {
			return string(m[1])
		}
	}
	return ""
}

// readWords reads a notice written in words, as qmail writes them and Exim
// once did: what the server said, and under it the email. Only one that says
// the email failed for good is taken for more than it is.
func readWords(m *netmail.Message) (mail.Bounce, bool) {
	text, _ := io.ReadAll(m.Body)
	b := mail.Bounce{MessageID: emailNamed(text)}
	if at := original.FindIndex(text); at != nil {
		text = text[:at[0]]
	}
	b.Address, _, _ = strings.Cut(m.Header.Get("X-Failed-Recipients"), ",")
	if found := before.FindSubmatch(text); b.Address == "" && found != nil {
		b.Address = string(found[1])
	}
	reply := refused.Find(text)
	if reply == nil {
		reply = coded.Find(text)
	}
	b.Address, b.Reply = strings.TrimSpace(b.Address), oneLine(string(reply))
	return b, reply != nil || m.Header.Get("X-Failed-Recipients") != ""
}
