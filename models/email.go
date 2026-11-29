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

package models

import "time"

// What became of an email.
const (
	// EmailQueued is waiting in the outbox: for its first try, for a try
	// again after the mail server did not take it, or for a mail server.
	EmailQueued = "queued"
	// EmailSent was taken by the mail server, which delivers it from there,
	// and has not come back.
	EmailSent = "sent"
	// EmailFailed will not be tried again: refused for good, given up on,
	// carrying a link that ran out before it could go, or taken and then
	// sent back by a mail server further on (BouncedAt).
	EmailFailed = "failed"
)

// The most of each sized text an email's row holds, as its column tags say.
// A name or subject longer than its column is cut to fit when the email is
// queued, rather than the email refused: SQLite holds no column to its size,
// but PostgreSQL, MySQL and MariaDB refuse the row.
const (
	MaxToName = 200
	// MaxToAddress is the longest an address can be and still be delivered
	// to (RFC 5321), so it is never cut, only refused.
	MaxToAddress = 254
	MaxSubject   = 255
	// MaxAttachedName is the longest the name of a file an email carried is
	// kept: a customer's long name in a long file name is cut to fit.
	MaxAttachedName = 255
)

// Email is one email BillCycle sends, from the moment it is queued, which is
// in the same transaction as the change it is about, to the end of its
// delivery. The row is kept after that, as the record Emails shows.
//
// What the email's template needs is sealed while it waits (services/secrets)
// and cleared once the email is done with: a reset link does not stay at rest
// a moment longer than it must. What it says without what opens anything is
// kept beside it from the start (Kept), so that it can be shown as it was
// sent.
type Email struct {
	ID uint64 `gorm:"column:id;primaryKey;autoIncrement"`
	// Template is which email it is (services/mail), and Language the one it
	// is written in.
	Template string `gorm:"column:template;size:64;not null;index:idx_emails_template,priority:1"`
	Language string `gorm:"column:language;size:16;not null"`
	// ToName and ToAddress are who it goes to, at most MaxToName bytes of
	// the name and an address of at most MaxToAddress.
	ToName    string `gorm:"column:to_name;size:200;not null"`
	ToAddress string `gorm:"column:to_address;size:254;not null"`
	// StaffID is the member of staff it was sent to, when it was; the
	// account may since have been removed.
	StaffID *uint64 `gorm:"column:staff_id;index:idx_emails_staff_id"`
	// Subject is the subject as written when it was queued, at most
	// MaxSubject bytes of it: a subject never carries anything the email must
	// not keep.
	Subject string `gorm:"column:subject;size:255;not null"`
	// ParamsSealed is what the template needs, sealed, until it is sent.
	ParamsSealed string `gorm:"column:params_sealed;type:text;not null"`
	// DedupeKey makes an email that must go once per change go once,
	// however many times the change is made.
	DedupeKey *string `gorm:"column:dedupe_key;size:191;uniqueIndex:uidx_emails_dedupe_key"`
	// ExpiresAt is when what it carries stops working, such as a reset link:
	// it is not sent after then, as it would be no use.
	ExpiresAt *time.Time `gorm:"column:expires_at"`

	// Status is one of the Email states above. Its index goes on to the times
	// that Emails' tabs are ordered and counted by, so that counting reads
	// none of the emails themselves, which after a few years are the most
	// rows there are.
	Status string `gorm:"column:status;size:16;not null;index:idx_emails_status,priority:1;index:idx_emails_template,priority:2"`
	// Attempts are the tries made, each recorded as an EmailAttempt.
	Attempts int `gorm:"column:attempts;not null"`
	// NextAttemptAt is when it is next tried; nil once it is done with.
	NextAttemptAt *time.Time `gorm:"column:next_attempt_at;index:idx_emails_next_attempt_at"`
	// LastError is why the last try did not send it, as the server said.
	LastError string `gorm:"column:last_error;type:text;not null"`
	// MessageID is the Message-ID it was sent with, for finding it in the
	// mail server's logs, and by which a notice that it could not be
	// delivered finds it.
	MessageID string     `gorm:"column:message_id;size:255;not null;index:idx_emails_message_id"`
	SentAt    *time.Time `gorm:"column:sent_at;index:idx_emails_sent_at"`
	// BouncedAt is when the notice came that a server further on could not
	// deliver an email the mail server had taken, which makes it a failed
	// one, LastError what that server said; nil for any other.
	BouncedAt *time.Time `gorm:"column:bounced_at"`

	CreatedAt time.Time `gorm:"column:created_at;not null;index:idx_emails_created_at;index:idx_emails_status,priority:2"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`

	// CustomerID is the customer the email is about, and DocumentKind and
	// DocumentID the document, when it is about one (LinkInvoice, or
	// LinkReceipt, whose DocumentID is the payment's):
	// what Emails names it by, and what Resend sends again. An email to
	// staff has neither, and so has one sent before they were kept.
	CustomerID   *uint64 `gorm:"column:customer_id;index:idx_emails_customer_id"`
	DocumentKind string  `gorm:"column:document_kind;size:16;not null;default:'';index:idx_emails_document,priority:1"`
	DocumentID   *uint64 `gorm:"column:document_id;index:idx_emails_document,priority:2"`
	// Kept is what the template was given, but for what opens anything (a
	// reset link, the link to an invoice: mail's secret params), for showing
	// the email as it was sent. Nil for an email from before it was kept.
	Kept map[string]any `gorm:"column:kept;type:text;serializer:json"`
	// FromName and FromAddress are who it was from when it was last tried,
	// as Settings › Sending mail said then: the From its message shows.
	FromName    string `gorm:"column:from_name;size:200;not null;default:''"`
	FromAddress string `gorm:"column:from_address;size:254;not null;default:''"`
	// HandledAt and HandledBy are when a failed email was dealt with, and by
	// whom, so that it no longer waits on Failed for somebody to; ResentAs
	// is the email that sent it again, when that is how it was.
	HandledAt *time.Time `gorm:"column:handled_at;index:idx_emails_status,priority:3"`
	HandledBy string     `gorm:"column:handled_by;size:255;not null;default:''"`
	ResentAs  *uint64    `gorm:"column:resent_as"`
	// AttachPDF is whether the email carries its document's PDF, drawn when
	// it goes, as the send window or Settings › Invoices & quotes said; and
	// AttachedName and AttachedPages the file it carried, once it went, for
	// showing the email as it was sent.
	AttachPDF     bool   `gorm:"column:attach_pdf;not null;default:false"`
	AttachedName  string `gorm:"column:attached_name;size:255;not null;default:''"`
	AttachedPages int    `gorm:"column:attached_pages;not null;default:0"`
	// Written is the email as it goes, written once, when it was queued,
	// with the templates, the business and the look of that moment: sealed,
	// as it holds the links and codes that open anything, opened only by
	// the worker that sends it, and cleared once it is sent or given up.
	// Shown is the same email as See the message shows it, each of those
	// standing in, and the file it carries named where its template says.
	// Both are deflated, so that the most an email can be fits a MySQL TEXT
	// with room. An email queued before emails were written has neither: it
	// is written from its params as it goes, and shown from what was kept.
	Written *string `gorm:"column:written;type:text"`
	Shown   *string `gorm:"column:shown;type:text"`
}

// TableName is the emails table.
func (Email) TableName() string { return "emails" }

// Done reports whether the email will not be tried again.
func (e Email) Done() bool { return e.Status != EmailQueued }

// Unhandled reports whether the email failed and nobody has dealt with it
// yet, by sending it again or marking it handled: what Failed lists.
func (e Email) Unhandled() bool { return e.Status == EmailFailed && e.HandledAt == nil }

// What came of a try.
const (
	// AttemptSent is a try the mail server took.
	AttemptSent = "sent"
	// AttemptRetry is a try the mail server did not take, to be made again.
	AttemptRetry = "retry"
	// AttemptFailed is the try after which the email was given up on.
	AttemptFailed = "failed"
	// AttemptCopied is the blind copy staff asked for of the email, which
	// the mail server took after it, and AttemptNotCopied one that did not
	// go: neither changes what became of the email itself.
	AttemptCopied    = "copied"
	AttemptNotCopied = "not_copied"
	// AttemptDelayed is a notice that a server further on has not delivered
	// the email yet and keeps trying, and AttemptBounced one that it has
	// given up, or never could.
	AttemptDelayed = "delayed"
	AttemptBounced = "bounced"
)

// EmailAttempt is one try at handing an email to the mail server, the
// decision not to try again, what came of its copy to staff, or what a mail
// server further on wrote back about it: the delivery timeline Emails shows.
//
// It has no foreign key to emails, which are never deleted while their
// attempts are kept.
type EmailAttempt struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	EmailID     uint64    `gorm:"column:email_id;not null;index:idx_email_attempts_email_id"`
	AttemptedAt time.Time `gorm:"column:attempted_at;not null"`
	// Result is one of the Attempt results above.
	Result string `gorm:"column:result;size:16;not null"`
	// Reply is what the mail server answered, or why it could not be asked;
	// for a copy that went, the address it went to; and for a notice, what
	// the server that wrote it says it was answered.
	Reply string `gorm:"column:reply;type:text;not null"`
}

// TableName is the email attempts table.
func (EmailAttempt) TableName() string { return "email_attempts" }
