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
	"maps"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// An email that cannot be queued fails the change it is about, and leaves
// nothing in the outbox for the worker to be nudged about.
func TestAnEmailThatCannotBeQueued(t *testing.T) {
	tests := []struct {
		name    string
		message func() Message
		fault   *testsupport.Fault
		says    string
	}{
		{"parameters that cannot be kept", func() Message {
			m := test()
			m.Params = maps.Clone(m.Params)
			m.Params["total"] = math.Inf(1)
			return m
		}, nil, "queue the test email: encode its parameters: json: unsupported value: +Inf"},
		{"an outbox that will not take it", test, &testsupport.Fault{Op: testsupport.Create, Table: "emails"},
			"queue the test email: " + testsupport.ErrInjected.Error()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t)
			nudged := 0
			h.outbox.OnQueue(func() { nudged++ })
			if tt.fault != nil {
				testsupport.Fail(t, h.db, *tt.fault)
			}
			err := db.WithTx(t.Context(), h.db, db.DefaultRetries, func(tx *gorm.DB) error {
				return h.outbox.Queue(t.Context(), tx, tt.message())
			})
			if err == nil || err.Error() != tt.says {
				t.Fatalf("err = %v, want %q", err, tt.says)
			}
			if tt.fault != nil && !errors.Is(err, testsupport.ErrInjected) {
				t.Fatalf("err = %v, want the database's failure in it", err)
			}
			var n int64
			if err := h.db.Model(&models.Email{}).Count(&n).Error; err != nil || n != 0 {
				t.Fatalf("%d emails queued (%v)", n, err)
			}
			if nudged != 0 {
				t.Fatalf("the worker was nudged %d times about nothing", nudged)
			}
		})
	}
}

// An outbox, worker or service given no clock goes by the database's
// (db.Now): what each writes is stamped with the time it was written.
func TestTheDatabasesClockIsTheDefault(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	keys, r := h.worker.secrets, h.worker.renderer
	outbox := NewOutbox(keys, r, nil)
	worker := NewWorker(h.db, keys, r, WorkerOptions{}, testsupport.Logger())
	worker.Configure(h.delivery())
	service := NewService(h.db, r, worker, ServiceOptions{Sender: config.MailLog}, testsupport.Logger())
	templates := NewTemplates(h.db, r, worker, TemplatesOptions{}, testsupport.Logger())

	// A second either side, as an engine may keep no finer a time.
	before := time.Now().Add(-time.Second)
	if err := db.WithTx(ctx, h.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return outbox.Queue(ctx, tx, test())
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Test(ctx, utils.English, fjordWorks(), "ana@harborpine.example", sam); err != nil {
		t.Fatal(err)
	}
	saved, err := templates.Save(ctx, sam, TemplateReminder, "en", Draft{Subject: "Due soon",
		HTML: `<a href="{{invoice.pay_url}}">Pay</a>{{brand.powered_by}}`})
	if err != nil {
		t.Fatal(err)
	}
	after := time.Now().Add(time.Second)

	var e models.Email
	if err := h.db.First(&e).Error; err != nil {
		t.Fatal(err)
	}
	var a models.Activity
	if err := h.db.Where("action = ?", ActionTested).First(&a).Error; err != nil {
		t.Fatal(err)
	}
	if e.SentAt == nil {
		t.Fatalf("not sent: %+v", e)
	}
	for what, at := range map[string]time.Time{"queued": e.CreatedAt, "sent": *e.SentAt, "tested": a.OccurredAt,
		"template saved": saved.Edited.At} {
		if at.Before(before) || at.After(after) {
			t.Errorf("%s at %v, want between %v and %v", what, at, before, after)
		}
	}
}

// A member of staff's name is kept to 255 bytes (services/staff), and the
// emails table keeps 200 of the name an email goes to: the name is cut to fit
// when the email is queued, before a character that would not fit, so that
// the reset link to somebody with a longer name still goes. SQLite holds no
// column to its size; PostgreSQL, MySQL and MariaDB would refuse the row, and
// the reset with it, which the other engines' runs of this test show.
func TestAnEmailToTheLongestNameTheTeamTakes(t *testing.T) {
	h := newHarness(t)
	m := test()
	// "Ortíz " is 7 bytes, its í two of them, so 36 of them and "Sam" are the
	// 255 bytes the team takes. The 200th and 201st bytes are the 29th í, so
	// 200 bytes would end inside it: the name is cut at 199, before it.
	m.To.Name = strings.Repeat("Ortíz ", 36) + "Sam"
	if len(m.To.Name) != 255 {
		t.Fatalf("the name is %d bytes, want the 255 the team takes", len(m.To.Name))
	}
	e := h.email(h.queue(m))
	if e.ToName != m.To.Name[:199] || !utf8.ValidString(e.ToName) {
		t.Fatalf("kept the name as %q (%d bytes), want its first 199 bytes", e.ToName, len(e.ToName))
	}
	if e.Subject == "" {
		t.Fatal("the email was queued without its subject")
	}
}

// An address longer than any can be delivered to is refused, never cut, which
// would send it to somebody else. Staff addresses are held to that length
// when they are typed (services/staff), so only a mistake upstream meets it.
func TestAnAddressTooLongToDeliverTo(t *testing.T) {
	h := newHarness(t)
	m := test()
	m.To.Address = strings.Repeat("a", 64) + "@" + strings.Repeat("b", 186) + ".com"
	if len(m.To.Address) != 255 {
		t.Fatalf("the address is %d bytes, want 255", len(m.To.Address))
	}
	err := h.outbox.Queue(t.Context(), h.db, m)
	if err == nil || !strings.Contains(err.Error(), "too long for an address to be delivered to") {
		t.Fatalf("Queue = %v, want the address refused", err)
	}
}

// An email given nothing to fill its variables in with is written all the
// same, each of them blank: kept with nothing beside it, rather than as an
// email from before what emails say was kept, shown as it was written, and
// sent so.
func TestAnEmailGivenNothing(t *testing.T) {
	h := newHarness(t)
	m := test()
	m.Params = nil
	id := h.queue(m)
	queued := h.email(id)
	if queued.Subject == "" || queued.Written == nil || queued.Shown == nil || queued.Kept == nil ||
		len(queued.Kept) != 0 {
		t.Fatalf("queued %+v", queued)
	}
	written, err := openWritten(h.worker.secrets, *queued.Written)
	if err != nil {
		t.Fatal(err)
	}
	shown, err := h.service(config.MailSMTP).Message(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if shown.HTML != written.HTML || strings.Contains(written.HTML, "mail.fjord.example") {
		t.Errorf("shown\n%s\nwant it as written, with no server named\n%s", shown.HTML, written.HTML)
	}
	h.run()
	if h.sender.count() != 1 || h.sender.sent[0].HTML != written.HTML || h.sender.sent[0].Subject != queued.Subject {
		t.Fatalf("sent %d, want it as written", h.sender.count())
	}
}
