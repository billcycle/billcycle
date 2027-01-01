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

// Package customfields keeps the business's own fields, for what BillCycle
// has no place for: a PO number on invoices, an account manager on
// customers. Each field is on one kind of record (customers, invoices,
// quotes, payments or projects), of one of six types, and says where it
// shows beyond admin, whether the customer may change it in the portal, and
// whether it is required, always or while the customer holds yes in a
// yes-or-no field of theirs.
//
// The fields themselves are Settings › Custom fields', through the Service.
// What each record holds in them travels with the record: the services that
// keep customers, invoices, quotes, payments and projects check and keep the
// values typed with them through the functions here (Set, Missing, Frozen,
// Forget), in their own transactions, so that a record is never saved
// without its values, or the other way about.
//
// Who may do what is the route groups' to say (api/v1/routes.go); the
// service takes who did it, for the trail.
package customfields

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
)

// The actions the trail records, under Settings.
const (
	ActionAdded   = "settings.field_added"
	ActionChanged = "settings.field_changed"
	ActionRemoved = "settings.field_removed"
)

// Records are the records a field can be on, in the order the list groups
// them and the window offers them.
func Records() []string {
	return []string{
		models.FieldOnCustomer, models.FieldOnInvoice, models.FieldOnQuote, models.FieldOnPayment,
		models.FieldOnProject,
	}
}

// Kinds are the types of field, in the order the window offers them.
func Kinds() []string {
	return []string{
		models.FieldText, models.FieldNumber, models.FieldDate, models.FieldYesNo, models.FieldOneOf,
		models.FieldSeveralOf,
	}
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Templates are the email templates staff wrote; nil is none.
	Templates Templates
}

// Templates are the email templates staff wrote under Settings › Email
// templates (services/mail), which say a field's variable once it has In
// emails ticked. A field one says is not taken out of emails, or away,
// under it: the template would no longer compile, and BillCycle's own
// would be sent in its place without anybody having asked for it.
type Templates interface {
	// Writing is the kind and the language of a template that writes the
	// variable ({{invoice.po_number}}), read through tx, or "" when none
	// does.
	Writing(ctx context.Context, tx *gorm.DB, variable string) (kind, lang string, err error)
}

// Service keeps the fields.
type Service struct {
	db        *gorm.DB
	now       func() time.Time
	templates Templates
	log       *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, now: now, templates: opts.Templates, log: log.With("component", "customfields")}
}
