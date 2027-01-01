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
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/billcycle/billcycle/models"
)

// Settings › Sending mail may name an address that is sent a blind copy of
// every email to customers. The copy goes once the mail server has taken the
// email, as a message of its own, for the links in the two differ: the
// customer's open their document without signing in, and count as the
// customer reading it, so that a member of staff who followed one would have
// it viewed, or a quote approved, in the customer's name. The copy's open the
// document in admin instead, which asks who is there.
//
// A copy is not an email of the outbox's: it is sent once, right after the
// email, and is not tried again. The email's timeline says that it went, or
// why it did not, and what became of the email is the same either way.

// documentPages are where admin has the documents emails link to, by the
// kind an email names: the table that holds the document's number, and the
// page's address up to it.
var documentPages = map[string]struct{ table, path string }{
	models.LinkInvoice: {"invoices", "/invoices/"},
	models.LinkReceipt: {"payments", "/payments/"},
	models.LinkQuote:   {"quotes", "/quotes/"},
}

// goesToStaffToo reports whether a copy of m goes to the address to: of an
// email to a customer, unless it is a way in, such as a sign-in link or a
// support code, which is the customer's alone, or went to that address
// already.
func goesToStaffToo(to string, m *models.Email) bool {
	k, known := kindOf(m.Template)
	return to != "" && known && k.Customer && k.Topic != TopicWayIn && !strings.EqualFold(to, m.ToAddress)
}

// copyToStaff sends the copy of m, which the server has just taken as env,
// to the address Sending mail names, when it names one and m is copied, and
// records in m's timeline what came of it.
func (w *Worker) copyToStaff(ctx context.Context, d *Delivery, m *models.Email, env Envelope, now time.Time) error {
	if !goesToStaffToo(d.CopyTo, m) {
		return nil
	}
	attempt := models.EmailAttempt{EmailID: m.ID, AttemptedAt: now, Result: models.AttemptCopied, Reply: d.CopyTo}
	if err := w.sendCopy(ctx, d, m, env); err != nil {
		w.log.Warn("the copy of an email to staff was not sent", "id", m.ID, "template", m.Template, "error", err)
		attempt.Result, attempt.Reply = models.AttemptNotCopied, clipped(err.Error())
	}
	// Recorded even when the server is stopping, as the email is.
	if err := w.db.WithContext(context.WithoutCancel(ctx)).Create(&attempt).Error; err != nil {
		return fmt.Errorf("record the copy of email %d in its history: %w", m.ID, err)
	}
	return nil
}

// sendCopy hands the server the copy of m: the email as See the message
// shows it, with what it carried, its links opening the document in admin.
func (w *Worker) sendCopy(ctx context.Context, d *Delivery, m *models.Email, env Envelope) error {
	if m.Shown == nil {
		return fmt.Errorf("it was queued before BillCycle kept what emails say")
	}
	doc, err := unpackShown(*m.Shown)
	if err != nil {
		return fmt.Errorf("read it as it was written: %w", err)
	}
	page, err := w.pageInAdmin(ctx, m)
	if err != nil {
		return err
	}
	if page != "" {
		page = html.EscapeString(page)
		doc = strings.NewReplacer(`href="#"`, `href="`+page+`"`, `href='#'`, `href='`+page+`'`).Replace(doc)
	}
	env.CopyFor, env.HTML, env.Text = d.CopyTo, doc, textOf(doc)
	_, err = d.Sender.Send(ctx, env)
	return err
}

// pageInAdmin is the page in admin of the document m is about; "" for an
// email about none that has a page there.
func (w *Worker) pageInAdmin(ctx context.Context, m *models.Email) (string, error) {
	at, ok := documentPages[m.DocumentKind]
	if !ok || m.DocumentID == nil {
		return "", nil
	}
	var numbers []string
	if err := w.db.WithContext(ctx).Table(at.table).Where("id = ? AND number IS NOT NULL", *m.DocumentID).
		Pluck("number", &numbers).Error; err != nil {
		return "", fmt.Errorf("find the document it is about: %w", err)
	}
	if len(numbers) == 0 {
		return "", nil
	}
	return w.admin + at.path + numbers[0], nil
}
