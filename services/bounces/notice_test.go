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
	"encoding/base64"
	"net/textproto"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/mail"
)

// lines is a message as it travels, with the line ends email has.
func lines(s string) []byte {
	return []byte(strings.ReplaceAll(strings.TrimPrefix(s, "\n"), "\n", "\r\n"))
}

const (
	sentAs = "<5f1c0e9a7b2d4c3e@fjord.example>"
	// theEmail is the email a notice carries back, as BillCycle sent it.
	theEmail = `From: "Fjord Works" <billing@fjord.example>
To: "Dana Fields" <dana@harborpine.example>
Subject: Invoice FJORD-2026-0042
Message-ID: ` + sentAs + `
X-BillCycle-Email: ` + sentAs + `
Content-Type: text/plain

Your invoice is attached.
`
)

// report is a delivery status notification with status as its status, about
// the email whose message, of the type kind, is email.
func report(status, kind, email string) string {
	return `
From: MAILER-DAEMON@mail.fjord.example (Mail Delivery System)
To: billing@fjord.example
Subject: Undelivered Mail Returned to Sender
Message-ID: <the-notices-own@mail.fjord.example>
MIME-Version: 1.0
Content-Type: multipart/report; report-type=delivery-status;
	boundary="A1B2/mail.fjord.example"

This is a MIME-encapsulated message.

--A1B2/mail.fjord.example
Content-Type: text/plain; charset=us-ascii

I'm sorry to have to inform you that your message could not be delivered.

--A1B2/mail.fjord.example
Content-Type: message/delivery-status

` + status + `
--A1B2/mail.fjord.example
Content-Type: ` + kind + `

` + email + `
--A1B2/mail.fjord.example--
`
}

const full = `Reporting-MTA: dns; mail.fjord.example
Arrival-Date: Mon,  7 Dec 2026 11:40:00 -0500 (EST)

Final-Recipient: rfc822; dana@harborpine.example
Original-Recipient: rfc822;dana@harborpine.example
Action: failed
Status: 5.2.2
Remote-MTA: dns; mx.harborpine.example
Diagnostic-Code: smtp; 552 5.2.2 Mailbox full
`

func TestReadingANotice(t *testing.T) {
	coded := strings.Replace(report("", "message/rfc822", theEmail), "message/delivery-status\n\n",
		"message/global-delivery-status\nContent-Transfer-Encoding: base64\n\n"+
			base64.StdEncoding.EncodeToString(lines(full)), 1)
	carried := report(full, "message/rfc822", theEmail+strings.Repeat("JVBERi0xLjcK\n", 2000))
	for _, tt := range []struct {
		name, notice string
		want         mail.Bounce
	}{
		{"a mailbox that is full", report(full, "message/rfc822", theEmail),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"only the headers sent back", report(full, "text/rfc822-headers", theEmail),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"its status in base64", coded,
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"cut short in what it carries", carried[:len(carried)/2],
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"late", report(`Reporting-MTA: dns; mail.fjord.example

Final-Recipient: rfc822; dana@harborpine.example
Action: delayed
Status: 4.2.2
Diagnostic-Code: smtp; 452 4.2.2 Mailbox full, try later
Will-Retry-Until: Sat, 12 Dec 2026 11:40:00 -0500 (EST)
`, "message/rfc822", theEmail),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "452 4.2.2 Mailbox full, try later", Delayed: true}},
		{"an answer of several lines", report(`Reporting-MTA: dns; googlemail.example

Final-Recipient: rfc822; <dana@harborpine.example>
Action: failed
Status: 5.1.1
Diagnostic-Code: smtp; 550-5.1.1 The email account that you tried to reach does not
 550-5.1.1 exist. Please try double-checking the address, or see
 550 5.1.1  https://support.example/no-such-user 41be03b0
`, "message/rfc822", theEmail),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example",
				Reply: "550 5.1.1 The email account that you tried to reach does not exist. Please try double-checking the address, or see https://support.example/no-such-user 41be03b0"}},
		{"by a relay that named the email itself", report(full, "message/rfc822",
			strings.Replace(theEmail, "Message-ID: "+sentAs, "Message-ID: <0100018f@relay.example>", 1)),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"by a relay that took BillCycle's header out", report(full, "message/rfc822",
			strings.Replace(theEmail, "X-BillCycle-Email: "+sentAs+"\n", "", 1)),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"the Message-ID on a line of its own", report(full, "message/rfc822",
			"Subject: Invoice\nmessage-id:\n "+sentAs+"\n\nHello\n"),
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "552 5.2.2 Mailbox full"}},
		{"one of several addresses", report(`Reporting-MTA: dns; mail.fjord.example

Final-Recipient: rfc822; ana@home.example
Action: relayed
Status: 2.0.0

Final-Recipient: rfc822; sam@home.example
Action: delayed
Status: 4.4.1

not a field at all

Final-Recipient: rfc822; dana@home.example
Action: Failed (for good)
Status: 5.1.1 (bad destination mailbox address)
`, "message/rfc822", theEmail),
			mail.Bounce{MessageID: sentAs, Address: "dana@home.example", Reply: "status 5.1.1 (bad destination mailbox address)"}},
		{"no action, by its status", report("Reporting-MTA: dns; mail.fjord.example\n\nStatus: 5.4.4\nDiagnostic-Code: no such host\n",
			"message/rfc822", theEmail), mail.Bounce{MessageID: sentAs, Reply: "no such host"}},
		{"no action, late by its status", report("Reporting-MTA: dns; mail.fjord.example\n\nStatus: 4.4.1\n",
			"message/rfc822", theEmail), mail.Bounce{MessageID: sentAs, Reply: "status 4.4.1", Delayed: true}},
		{"in words, as qmail writes them", `
From: MAILER-DAEMON@mail.fjord.example
Subject: failure notice

Hi. This is the qmail-send program at mail.fjord.example.
I'm afraid I wasn't able to deliver your message to the following addresses.

<dana@harborpine.example>:
192.0.2.25 does not like recipient.
Remote host said: 550 5.1.1 User unknown
Giving up on 192.0.2.25.

--- Below this line is a copy of the message.

Return-Path: <billing@fjord.example>
Received: (qmail 5512 invoked by uid 507); 7 Dec 2026 16:40:00 -0000
` + theEmail,
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "550 5.1.1 User unknown"}},
		{"in words, with the status at their end", `
From: <MAILER-DAEMON@mail.fjord.example>

<dana@harborpine.example>:
Sorry, no mailbox here by that name. (#5.1.1)

` + theEmail,
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example", Reply: "Sorry, no mailbox here by that name. (#5.1.1)"}},
		{"in words, with who in a header", `
From: Mail Delivery System <Mailer-Daemon@mail.fjord.example>
X-Failed-Recipients: dana@harborpine.example, ana@harborpine.example

A message that you sent could not be delivered: all relevant MX records point to non-existent hosts.

` + theEmail,
			mail.Bounce{MessageID: sentAs, Address: "dana@harborpine.example"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := read(lines(tt.notice))
			if !ok || got != tt.want {
				t.Errorf("read %+v, %v\nwant %+v", got, ok, tt.want)
			}
		})
	}
}

// What is no news of an email that came back: one that got there, one that
// is not named, words that do not say it failed for good, and what is not a
// message at all.
func TestANoticeThatSaysNothing(t *testing.T) {
	for name, notice := range map[string]string{
		"it was delivered":    report("Final-Recipient: rfc822; dana@harborpine.example\nAction: delivered\nStatus: 2.0.0\n", "message/rfc822", theEmail),
		"no action or status": report("Final-Recipient: rfc822; dana@harborpine.example\n", "message/rfc822", theEmail),
		"which email":         report(full, "message/rfc822", "Subject: Invoice\n\nHello\n"),
		"nothing sent back":   report(full, "text/plain", "The message was too large to send back."),
		"only late, in words": `
From: MAILER-DAEMON@mail.fjord.example
Subject: Warning: could not send message for past 4 hours

451 4.7.1 Try again later. It is still being tried.

` + theEmail,
		"no message": "not a header\n",
	} {
		if got, ok := read(lines(notice)); ok {
			t.Errorf("%s: read %+v", name, got)
		}
	}
}

func TestIsNotice(t *testing.T) {
	for _, tt := range []struct {
		name                 string
		kind, from, failedTo string
		want                 bool
	}{
		{"a report", `multipart/report; report-type="delivery-status"; boundary=x`, "postmaster@harborpine.example", "", true},
		{"a report, in capitals", "Multipart/Report; Report-Type=Delivery-Status; boundary=x", "", "", true},
		{"a receipt that it was read", "multipart/report; report-type=disposition-notification; boundary=x", "dana@harborpine.example", "", false},
		{"a complaint", "multipart/report; report-type=feedback-report; boundary=x", "MAILER-DAEMON@mail.example", "", false},
		{"a mailer-daemon's words", "text/plain", "Mail Delivery System <Mailer-Daemon@mail.example>", "", true},
		{"a mailer-daemon with no domain", "", "<MAILER-DAEMON>", "", true},
		{"who it failed for", "text/plain", "postmaster@mail.example", "dana@harborpine.example", true},
		{"a person", "text/plain; charset=utf-8", "Dana Fields <dana@harborpine.example>", "", false},
		{"nothing at all", "", "", "", false},
	} {
		h := textproto.MIMEHeader{}
		h.Set("Content-Type", tt.kind)
		h.Set("From", tt.from)
		h.Set("X-Failed-Recipients", tt.failedTo)
		if got := isNotice(h); got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
