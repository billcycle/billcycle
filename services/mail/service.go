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
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// ActionTested is the Activity page's action for a test of Sending mail.
const ActionTested = "mail.tested"

// Service is what admin asks of email: a test of Sending mail as typed, and
// the record of what was sent.
type Service struct {
	db       *gorm.DB
	renderer *Renderer
	worker   *Worker
	// sender and publicURL are MAIL_SENDER and PUBLIC_URL, which decide how
	// a test leaves as they decide how every email does.
	sender    string
	publicURL string
	now       func() time.Time
	log       *slog.Logger
}

// ServiceOptions configure the service.
type ServiceOptions struct {
	// Sender is MAIL_SENDER, and PublicURL is PUBLIC_URL.
	Sender    string
	PublicURL string
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// NewService returns the service. w is the worker, asked whether it is
// holding the outbox.
func NewService(gdb *gorm.DB, r *Renderer, w *Worker, opts ServiceOptions, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, renderer: r, worker: w, sender: opts.Sender, publicURL: opts.PublicURL, now: now,
		log: log.With("component", "mail")}
}

// TestResult is what came of a test.
type TestResult struct {
	Sent bool
	// Server is the server and port the test went through; "" when Log.
	Server string
	// Log is a test written to the server's log under MAIL_SENDER=log, as
	// in development, rather than sent.
	Log bool
	// Reply is what the server answered when it took the test.
	Reply string
	// Problem is why it was not sent, in words, and Setting the setting it
	// points to, or "to" for the address the test was sent to.
	Problem string
	Setting string
	// Took is how long the server took to answer, or to fail.
	Took time.Duration
}

// Test sends Settings › Sending mail's test, at once, through the server v
// names, to the address to, and records on the Activity page what came of
// it. Nothing is saved, and the test is not an email of the outbox's: v is
// what admin has typed, which only a save makes what the server goes by. It
// is written in l, the language of whoever asked for it.
//
// A test that the server would not take is a result, not an error: saying
// why is the point of trying.
func (s *Service) Test(ctx context.Context, l utils.Locale, v settings.Values, to string, by audit.Actor,
) (TestResult, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(to))
	if err != nil || addr.Name != "" {
		return TestResult{}, apierr.Validation("Send the test to an email address, such as you@example.com.").
			WithDetails(map[string]any{"setting": "to"})
	}
	d := DeliveryFor(s.sender, s.publicURL, v, s.log)
	switch {
	case d.Sender == nil:
		return TestResult{}, apierr.Validation("Type the mail server to send the test through.").
			WithDetails(map[string]any{"setting": "smtp_host"})
	case d.From.Address == "":
		return TestResult{}, apierr.Validation("Type the address email is from, or the billing email under General.").
			WithDetails(map[string]any{"setting": "from_address"})
	}
	_, logged := d.Sender.(LogSender)
	server := ""
	if !logged {
		server = net.JoinHostPort(v.Mail.SMTPHost, strconv.Itoa(v.Mail.SMTPPort))
	}
	written, err := s.renderer.Render(ctx, l.Language(), TemplateTest, map[string]any{
		"by": by.Name, "server": server, "log": logged, "from": display(d.From),
	})
	if err != nil {
		return TestResult{}, fmt.Errorf("write the test email: %w", err)
	}

	started := time.Now()
	receipt, sendErr := d.Sender.Send(ctx, Envelope{
		From: d.From, ReplyTo: d.ReplyTo, BounceTo: d.BounceTo, To: *addr, Subject: written.Subject, Text: written.Text,
		HTML: written.HTML,
	})
	result := TestResult{Server: server, Log: logged, Took: time.Since(started)}
	details := map[string]any{"to": addr.Address, "server": server, "log": logged}
	if sendErr == nil {
		result.Sent, result.Reply = true, receipt.Reply
		details["sent"], details["reply"] = true, receipt.Reply
	} else {
		result.Problem, result.Setting = sendErr.Error(), settingAt(stepOf(sendErr))
		details["sent"], details["problem"] = false, sendErr.Error()
	}
	// Recorded even when the request has gone: the test went, or did not.
	// One that cannot be recorded is answered all the same, and the failure
	// logged: the test has happened, and an error would say it had not,
	// sending whoever tried it to try again and send another.
	if err := audit.Record(context.WithoutCancel(ctx), s.db, s.now().UTC(),
		audit.Event{Actor: by, Action: ActionTested, Details: details}); err != nil {
		s.log.Error("a test of Sending mail could not be written on the Activity page", "sent", result.Sent, "error", err)
	}
	s.log.Info("mail tested", "server", server, "sent", result.Sent, "by", by.Name)
	return result, nil
}

// Tested reports whether the last test of Sending mail went through, one
// written to the server's log included (MAIL_SENDER=log), for admin's home to
// say so beside setting up mail. Only the last counts: a test that went
// through and a later one that did not is a server that no longer takes mail.
func (s *Service) Tested(ctx context.Context) (bool, error) {
	var last []models.Activity
	if err := s.db.WithContext(ctx).Where("action = ?", ActionTested).
		Order("occurred_at DESC").Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return false, fmt.Errorf("find the last test of mail: %w", err)
	}
	if len(last) == 0 {
		return false, nil
	}
	var details struct {
		Sent bool `json:"sent"`
	}
	if err := json.Unmarshal([]byte(last[0].Details), &details); err != nil {
		return false, fmt.Errorf("read the last test of mail: %w", err)
	}
	return details.Sent, nil
}

// display is an address as people write it, without the quotes a header
// puts around a name.
func display(a mail.Address) string {
	if a.Name == "" {
		return a.Address
	}
	return a.Name + " <" + a.Address + ">"
}

// settingAt is the setting a failure at step points to.
func settingAt(step string) string {
	switch step {
	case stepConnect:
		return "smtp_host"
	case stepPrivate:
		return "smtp_security"
	case stepSignIn:
		return "smtp_password"
	case stepFrom:
		return "from_address"
	case stepBounce:
		return "bounce_address"
	case stepTo:
		return "to"
	}
	return ""
}

// Held reports whether the outbox is held for want of a mail server, or of
// an address to send from, which is why Emails' outbox says so.
func (s *Service) Held() bool { return s.worker.Held() }

// ListOptions say which emails to list.
type ListOptions struct {
	// Status is one of the models' statuses, or "" for every email. Failed
	// is the failures nobody has dealt with yet: one sent again, or marked
	// handled, is listed with every email, and no longer with them.
	Status string
	// Templates are the kinds of email listed, or none for every kind: the
	// reminders are two, before the due date and after it.
	Templates []string
	// Query is found in the subject, the address, the name it went to or the
	// customer's, as typed.
	Query string
	// Since is the earliest an email may have been queued; zero for any.
	Since time.Time
	// Limit and Offset are the page.
	Limit, Offset int
}

// Counts are how many emails there are on each of Emails' tabs: every one
// of the period Sent lists, those waiting to send, and the failures nobody
// has dealt with yet.
type Counts struct {
	All    int64
	Queued int64
	Failed int64
}

// List is a page of the emails options describe, the newest first, each with
// what it is about, and how many there are in all.
func (s *Service) List(ctx context.Context, o ListOptions) ([]Listed, int64, error) {
	q := s.db.WithContext(ctx).Table("emails")
	switch o.Status {
	case "":
	case models.EmailQueued, models.EmailSent:
		q = q.Where("emails.status = ?", o.Status)
	case models.EmailFailed:
		q = q.Where("emails.status = ? AND emails.handled_at IS NULL", o.Status)
	default:
		return nil, 0, apierr.Validation("There is no status %q: it is queued, sent or failed.", o.Status)
	}
	if len(o.Templates) > 0 {
		q = q.Where("emails.template IN ?", o.Templates)
	}
	text := strings.TrimSpace(o.Query)
	if text != "" {
		q = db.Search(q, text, "emails.subject", "emails.to_address", "emails.to_name", "customers.name")
	}
	if !o.Since.IsZero() {
		q = q.Where("emails.created_at >= ?", o.Since.UTC())
	}
	// A session from here, so the count and the page each start from the
	// conditions rather than one from what the other left.
	q = q.Session(&gorm.Session{})
	// Only a search needs the customers to count by. What an email is about
	// changes no count, and not every engine leaves out a join that cannot:
	// with years of emails, joining it all would be most of the page's time.
	counted := q
	if text != "" {
		counted = q.Joins(joinCustomer)
	}
	var total int64
	if err := counted.Count(&total).Error; err != nil {
		return nil, 0, fmt.Errorf("count the emails: %w", err)
	}
	out := []Listed{}
	if err := listedFrom(q).Select(listedColumns).Order("emails.created_at DESC").Order("emails.id DESC").
		Limit(o.Limit).Offset(o.Offset).Scan(&out).Error; err != nil {
		return nil, 0, fmt.Errorf("list the emails: %w", err)
	}
	return out, total, nil
}

// Counts is how many emails there are on each of Emails' tabs, Sent
// counting those queued since since, as its When filter lists them, or
// every one when since is zero. The Outbox and the failures are counted
// whenever they were queued, as their tabs list them.
func (s *Service) Counts(ctx context.Context, since time.Time) (Counts, error) {
	var rows []struct {
		Status   string
		N        int64
		Handled  int64
		InPeriod int64
	}
	// The period's count is taken in the same statement as the others, so
	// that the tabs agree with each other however emails are being sent.
	period, args := "COUNT(*)", []any{}
	if !since.IsZero() {
		period, args = "COUNT(CASE WHEN created_at >= ? THEN 1 END)", []any{since.UTC()}
	}
	if err := s.db.WithContext(ctx).Model(&models.Email{}).
		Select("status, COUNT(*) AS n, COUNT(handled_at) AS handled, "+period+" AS in_period", args...).
		Group("status").Scan(&rows).Error; err != nil {
		return Counts{}, fmt.Errorf("count the emails: %w", err)
	}
	var c Counts
	for _, r := range rows {
		c.All += r.InPeriod
		switch r.Status {
		case models.EmailQueued:
			c.Queued = r.N
		case models.EmailFailed:
			c.Failed = r.N - r.Handled
		}
	}
	return c, nil
}
