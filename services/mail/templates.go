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
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Settings › Email templates keeps the templates staff write: for each kind
// of email (Kinds), in each language BillCycle writes in, a subject and a
// whole HTML document in the template language, which take the place of
// BillCycle's own while they are saved. Reset takes one away, and
// BillCycle's own is sent again.
//
// Emails are written as they are queued (Outbox.Queue), so a template works
// from the next email queued: one queued already goes as it was written.
// The renderer holds every saved template compiled (Renderer.use): they are
// compiled once at startup (Load), and each again as it is saved, so that an
// email is never written from a template nobody has compiled.

// The actions the Activity page records for Settings › Email templates.
const (
	ActionTemplateChanged = "settings.template_changed"
	ActionTemplateReset   = "settings.template_reset"
)

// Templates keeps the templates staff write for emails.
type Templates struct {
	db       *gorm.DB
	renderer *Renderer
	worker   *Worker
	now      func() time.Time
	log      *slog.Logger
	// changing holds a save or a reset until the one before it has reached
	// the renderer, so that the renderer ends with the template the table
	// does, however two of them meet.
	changing sync.Mutex
	// broken are the saved templates that no longer compile, by language and
	// kind as the renderer keys them, each with why: BillCycle's own is sent
	// in their place until they are saved again or reset.
	mu     sync.RWMutex
	broken map[string]string
}

// TemplatesOptions configure the templates.
type TemplatesOptions struct {
	// Now is the clock; nil means db.Now.
	Now func() time.Time
}

// NewTemplates returns the templates, which emails are written from through
// r, and which a test is sent from through w's delivery, as Sending mail
// says email leaves. Load reads those saved.
func NewTemplates(gdb *gorm.DB, r *Renderer, w *Worker, opts TemplatesOptions, log *slog.Logger) *Templates {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Templates{db: gdb, renderer: r, worker: w, now: now, log: log.With("component", "mail"),
		broken: map[string]string{}}
}

// Edited is a template staff saved: its language, who saved it last and
// when, and, when it no longer compiles, why, BillCycle's own being sent in
// its place.
type Edited struct {
	Language string
	By       string
	At       time.Time
	Broken   string
}

// Listing is a kind of email as Settings › Email templates lists it: the
// kind, when one was last sent, and its templates staff saved, by language.
type Listing struct {
	Kind     Kind
	LastSent *time.Time
	Edited   []Edited
}

// Opened is a kind's template in one language as the editor opens it: the
// one staff saved (Edited), broken or not, so that it can be put right, or
// else BillCycle's own; with every variable it can write, the custom fields
// with In emails ticked on its records among them.
type Opened struct {
	Kind      Kind
	Language  string
	Subject   string
	HTML      string
	Edited    *Edited
	Variables []Variable
}

// Draft is a template as the editor sends it: its subject and its HTML.
type Draft struct {
	Subject string
	HTML    string
}

// Load compiles every template staff saved for the renderer to write emails
// from, each held to what a save is. One that no longer compiles, as when an
// upgrade took away a variable it writes, or that a save would now refuse, is
// passed over with a warning: BillCycle's own is sent in its place until it
// is fixed, and the list says so. So is one of a kind or a language
// BillCycle no longer writes, which nothing would send. Only failing to read
// them stops the server.
func (s *Templates) Load(ctx context.Context) error {
	var rows []models.EmailTemplate
	if err := s.db.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return fmt.Errorf("read the email templates: %w", err)
	}
	fields, err := customfields.ForEmails(ctx, s.db)
	if err != nil {
		return err
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	for _, row := range rows {
		k, ok := KindNamed(row.Kind)
		if !ok || !slices.Contains(settings.Languages, row.Language) {
			s.log.Warn("an email template is for an email BillCycle does not write, and is passed over",
				"kind", row.Kind, "language", row.Language)
			continue
		}
		t, err := s.held(k, Draft{Subject: row.Subject, HTML: row.HTML}, customNames(k, fields))
		if err != nil {
			s.markBroken(row.Language, k.Name, err.Error())
			s.log.Warn("an email template no longer works: BillCycle's own is sent until it is fixed",
				"kind", row.Kind, "language", row.Language, "error", err)
			continue
		}
		s.renderer.use(row.Language, k.Name, &t)
	}
	return nil
}

// List is every kind of email, in Kinds' order, each with when one was last
// sent and the templates staff saved for it.
func (s *Templates) List(ctx context.Context) ([]Listing, error) {
	var rows []models.EmailTemplate
	if err := s.db.WithContext(ctx).Order("language").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the email templates: %w", err)
	}
	last, err := s.lastSent(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Listing, 0, len(Kinds))
	for _, k := range Kinds {
		l := Listing{Kind: k, Edited: []Edited{}}
		if at, ok := last[k.Name]; ok {
			l.LastSent = &at
		}
		for _, row := range rows {
			if row.Kind == k.Name && slices.Contains(settings.Languages, row.Language) {
				l.Edited = append(l.Edited, s.edited(row))
			}
		}
		out = append(out, l)
	}
	return out, nil
}

// lastSent is when the newest email of each kind that was sent went, by
// kind. The newest is the last queued, the row with the highest id: an
// email held back by a retry may go a moment after one queued behind it,
// which a line saying when one was last sent can let pass. The ids are found
// first and their times read after, as MAX of a time is not a time on every
// engine.
func (s *Templates) lastSent(ctx context.Context) (map[string]time.Time, error) {
	var ids []uint64
	if err := s.db.WithContext(ctx).Model(&models.Email{}).Where("status = ?", models.EmailSent).
		Group("template").Pluck("MAX(id)", &ids).Error; err != nil {
		return nil, fmt.Errorf("find the emails last sent: %w", err)
	}
	out := make(map[string]time.Time, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var emails []models.Email
	if err := s.db.WithContext(ctx).Select("id", "template", "sent_at", "created_at").Where("id IN ?", ids).
		Find(&emails).Error; err != nil {
		return nil, fmt.Errorf("read the emails last sent: %w", err)
	}
	for _, e := range emails {
		// An email marked sent has the time it went; one that has not is
		// from before that was kept, and went about when it was queued.
		at := e.CreatedAt
		if e.SentAt != nil {
			at = *e.SentAt
		}
		out[e.Template] = at
	}
	return out, nil
}

// Get is kind's template in lang, as the editor opens it.
func (s *Templates) Get(ctx context.Context, kind, lang string) (Opened, error) {
	k, err := kindToEdit(kind, lang)
	if err != nil {
		return Opened{}, err
	}
	row, err := saved(ctx, s.db, k.Name, lang)
	if err != nil {
		return Opened{}, err
	}
	fields, err := customfields.ForEmails(ctx, s.db)
	if err != nil {
		return Opened{}, err
	}
	return s.opened(k, lang, row, fields), nil
}

// Save checks d and keeps it as kind's template in lang, in place of the
// one before it or BillCycle's own, and records on the Activity page who
// did; the next email of its kind is written from it. It is refused,
// naming the line, unless it is a template Check takes for the kind, its
// variables and the custom fields with In emails ticked on its records.
func (s *Templates) Save(ctx context.Context, by audit.Actor, kind, lang string, d Draft) (Opened, error) {
	k, err := kindToEdit(kind, lang)
	if err != nil {
		return Opened{}, err
	}
	if n := utf8.RuneCountInString(d.Subject); n > models.MaxTemplateSubject {
		return Opened{}, editorRefusal(refuse(PartSubject, 0,
			"a subject is at most %d characters, and this one is %d", models.MaxTemplateSubject, n))
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	var (
		t      compiled
		row    *models.EmailTemplate
		fields []models.CustomField
	)
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		// The fields are read in the transaction that keeps the template,
		// so that it is checked against the fields as they are kept with it.
		if fields, err = customfields.ForEmails(ctx, tx); err != nil {
			return err
		}
		if t, err = s.check(k, d, customNames(k, fields)); err != nil {
			return err
		}
		now := s.now().UTC()
		keep := models.EmailTemplate{Kind: k.Name, Language: lang, Subject: d.Subject, HTML: d.HTML,
			UpdatedBy: utils.Truncate(by.Name, models.MaxTemplateEditor), CreatedAt: now, UpdatedAt: now}
		if by.ID != nil {
			keep.UpdatedByID = *by.ID
		}
		// One statement whether it is the first or not, so that two saves
		// from two servers on one database cannot both find none and both
		// add one.
		if err := tx.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "kind"}, {Name: "language"}},
			DoUpdates: clause.AssignmentColumns([]string{"subject", "html", "updated_by_id", "updated_by",
				"updated_at"}),
		}).Create(&keep).Error; err != nil {
			return fmt.Errorf("save the %s email's template: %w", k.Name, err)
		}
		if row, err = saved(ctx, tx, k.Name, lang); err != nil {
			return err
		}
		return audit.Record(ctx, tx, now, audit.Event{Actor: by, Action: ActionTemplateChanged,
			Details: map[string]any{"template": k.Name, "language": lang}})
	})
	if err != nil {
		return Opened{}, err
	}
	s.renderer.use(lang, k.Name, &t)
	s.markBroken(lang, k.Name, "")
	s.log.Info("email template saved", "kind", k.Name, "language", lang, "by", by.Name)
	return s.opened(k, lang, row, fields), nil
}

// Reset takes away the template staff saved for kind in lang, and records on
// the Activity page who did: the next email of its kind is BillCycle's own.
// It answers with BillCycle's own, as the editor opens it again.
func (s *Templates) Reset(ctx context.Context, by audit.Actor, kind, lang string) (Opened, error) {
	k, err := kindToEdit(kind, lang)
	if err != nil {
		return Opened{}, err
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	var fields []models.CustomField
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		gone := tx.WithContext(ctx).Where("kind = ? AND language = ?", k.Name, lang).Delete(&models.EmailTemplate{})
		if gone.Error != nil {
			return fmt.Errorf("reset the %s email's template: %w", k.Name, gone.Error)
		}
		if gone.RowsAffected == 0 {
			return apierr.NotFound("BillCycle's own template is sent for this email already: there is none of yours to reset.")
		}
		var err error
		if fields, err = customfields.ForEmails(ctx, tx); err != nil {
			return err
		}
		return audit.Record(ctx, tx, s.now().UTC(), audit.Event{Actor: by, Action: ActionTemplateReset,
			Details: map[string]any{"template": k.Name, "language": lang}})
	})
	if err != nil {
		return Opened{}, err
	}
	s.renderer.use(lang, k.Name, nil)
	s.markBroken(lang, k.Name, "")
	s.log.Info("email template reset", "kind", k.Name, "language", lang, "by", by.Name)
	return s.opened(k, lang, nil, fields), nil
}

// check is held, with a refusal as the editor is told of it.
func (s *Templates) check(k Kind, d Draft, custom []string) (compiled, error) {
	t, err := s.held(k, d, custom)
	if err != nil {
		return compiled{}, editorRefusal(err)
	}
	return t, nil
}

// held compiles d for kind k, with the custom fields named in custom among
// its variables, and holds it to what a template staff save must be
// (Check). Compiled first, what the email could not be written from is
// refused before what it may not hold, as the editor reads a template from
// its first line.
func (s *Templates) held(k Kind, d Draft, custom []string) (compiled, error) {
	t, err := s.renderer.compile(k.Name, d.Subject, d.HTML, custom)
	if err != nil {
		return compiled{}, err
	}
	if err := Check(d.Subject, d.HTML, s.renderer.vocabulary(k.Name, custom), k.RequiredAll()); err != nil {
		return compiled{}, err
	}
	return t, nil
}

// opened is kind k's template in lang as the editor opens it: row, the one
// staff saved, or BillCycle's own when row is nil; with fields, the custom
// fields with In emails ticked.
func (s *Templates) opened(k Kind, lang string, row *models.EmailTemplate, fields []models.CustomField) Opened {
	o := Opened{Kind: k, Language: lang, Variables: append(k.All(), customVariables(k, fields)...)}
	if row == nil {
		own := s.renderer.sources[lang+"/"+k.Name]
		o.Subject, o.HTML = own.Subject, own.HTML
		return o
	}
	edited := s.edited(*row)
	o.Subject, o.HTML, o.Edited = row.Subject, row.HTML, &edited
	return o
}

// edited is what the list and the editor say of row, a saved template.
func (s *Templates) edited(row models.EmailTemplate) Edited {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Edited{Language: row.Language, By: row.UpdatedBy, At: row.UpdatedAt, Broken: s.broken[row.Language+"/"+row.Kind]}
}

// markBroken says why the template saved for kind in lang no longer works,
// or, with why "", that it does.
func (s *Templates) markBroken(lang, kind, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if why == "" {
		delete(s.broken, lang+"/"+kind)
		return
	}
	s.broken[lang+"/"+kind] = why
}

// saved is the template staff saved for kind in lang, read through tx, or
// nil when there is none.
func saved(ctx context.Context, tx *gorm.DB, kind, lang string) (*models.EmailTemplate, error) {
	var rows []models.EmailTemplate
	if err := tx.WithContext(ctx).Where("kind = ? AND language = ?", kind, lang).Limit(1).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the %s email's template: %w", kind, err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

// kindToEdit is the kind of email named kind, refused unless Settings ›
// Email templates offers it, in lang, a language BillCycle writes in.
func kindToEdit(kind, lang string) (Kind, error) {
	k, ok := KindNamed(kind)
	if !ok {
		return Kind{}, apierr.NotFound("There is no email %q.", kind)
	}
	if !slices.Contains(settings.Languages, lang) {
		return Kind{}, apierr.NotFound("BillCycle writes no emails in %q.", lang)
	}
	return k, nil
}

// customNames are the variables of the custom fields that kind k's template
// can write, of fields, those with In emails ticked: the fields on the
// records its emails are about.
func customNames(k Kind, fields []models.CustomField) []string {
	var out []string
	for _, v := range customVariables(k, fields) {
		out = append(out, v.Name)
	}
	return out
}

// customVariables are customNames as the editor lists them, each saying
// whose field it is. A field named as one of the kind's own variables is
// left out: in its template, that name is the kind's.
func customVariables(k Kind, fields []models.CustomField) []Variable {
	own := k.Vocabulary()
	var out []Variable
	for _, f := range fields {
		name := f.RecordKind + "." + f.VarName
		if _, taken := own[name]; taken || !slices.Contains(k.Records, f.RecordKind) {
			continue
		}
		out = append(out, Variable{Name: name, About: apierr.Phrase(apierr.English(
			"The custom field “%s”, as a document prints it, or nothing.", f.Name))})
	}
	return out
}

// editorRefusal is err, a template refused, as the editor is told of it: which
// part, the line and what is wrong there, for the page to say under the
// field it names.
func editorRefusal(err error) error {
	var r *Refusal
	if !errors.As(err, &r) {
		return err
	}
	problem := apierr.Kept(r.Problem)
	details := map[string]any{"field": r.Part, "line": r.Line, "problem": problem}
	switch {
	case r.Part == PartSubject && r.Line > 0:
		return apierr.Validation("The subject, line %d: %s.", r.Line, problem).WithDetails(details)
	case r.Part == PartSubject:
		return apierr.Validation("The subject: %s.", problem).WithDetails(details)
	case r.Line > 0:
		return apierr.Validation("The HTML, line %d: %s.", r.Line, problem).WithDetails(details)
	}
	return apierr.Validation("The HTML: %s.", problem).WithDetails(details)
}
