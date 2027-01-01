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

// Package settings is what an Admin changes under Settings while the server
// runs.
//
// Each setting is a row of the settings table, written only when it differs
// from its default, so the table is also the list of what was changed. A
// setting the environment sets is pinned: the variable wins, nothing is
// written for it, and a change to it is refused with the variable's name
// (config.SettingVariables).
//
// A secret, such as the mail server's password, is sealed before it is
// written (services/secrets), opened when it is read, and never shown: admin
// is told only whether there is one.
//
// What the server goes by is held here, and read at the point of use through
// Current. A change is saved together with its entry on the Activity page,
// read back, and handed to whoever registered for its section with OnChange,
// which is how it takes effect without a restart. Run reads the table again
// every little while, so a change made through another instance reaches this
// one too.
package settings

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// defaultPoll is how often the table is read for changes made elsewhere. A
// change made here applies at once; one made through another instance takes
// up to this long, which is short beside how often settings change.
const defaultPoll = 15 * time.Second

// Sealer seals the secrets settings hold, bound to their names, and opens
// them again: services/secrets.
type Sealer interface {
	SealSetting(value, name string) (string, error)
	OpenSetting(sealed, name string) (string, error)
}

// Keeper keeps the file a setting names, uploaded for purpose, in the
// transaction that saves it, so that the one is never saved without the
// other: services/files. It refuses a file that is not there, or was
// uploaded for something else.
type Keeper interface {
	Keep(ctx context.Context, tx *gorm.DB, purpose string, id uint64) error
}

// Options configure the service.
type Options struct {
	// Defaults is every setting with nothing saved: what the environment
	// says, or the built-in default (FromConfig).
	Defaults Values
	// Pins are the settings the environment decides, by whole name, each with
	// the variable that does (config.Config.SettingPins).
	Pins map[string]string
	// Poll is how often the table is read for other instances' changes; zero
	// is 15 seconds.
	Poll time.Duration
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
	// Files keeps the files Settings › Branding names. Without it, a file
	// cannot be named.
	Files Keeper
}

// Service holds the settings.
type Service struct {
	db   *gorm.DB
	keys Sealer
	log  *slog.Logger
	opts Options
	now  func() time.Time

	// mu guards what was last read. Readers far outnumber the rare change.
	mu      sync.RWMutex
	current Values
	stamps  map[string]Stamp
	seen    string

	// reloading lets one reload run at a time, so two cannot read the table
	// in one order and apply what they read in the other.
	reloading sync.Mutex
	// saving lets one save run at a time in this process: each starts from
	// what the last one left.
	saving sync.Mutex

	hooksMu sync.Mutex
	hooks   map[string][]func(Values)
}

// New returns the service, holding the defaults until Load reads the table.
// keys seals and opens the secret settings.
func New(gdb *gorm.DB, keys Sealer, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	if opts.Poll <= 0 {
		opts.Poll = defaultPoll
	}
	if opts.Pins == nil {
		opts.Pins = map[string]string{}
	}
	opts.Defaults = tidy(opts.Defaults)
	return &Service{
		db: gdb, keys: keys, log: log.With("component", "settings"), opts: opts, now: now,
		current: opts.Defaults, hooks: map[string][]func(Values){},
	}
}

// Load reads the table, at startup, before anything is built from the
// settings.
//
// It fails only when the environment's own values do not pass, which is a
// mistake in a variable that whoever set it must put right. A saved section
// that does not pass is logged and set aside for the environment's instead
// (see compose).
func (s *Service) Load(ctx context.Context) error {
	for _, section := range Sections {
		if err := check(section, s.opts.Defaults); err != nil {
			return fmt.Errorf("settings: the environment's %s settings: %w", section, err)
		}
	}
	return s.reload(ctx)
}

// Current is every setting as the server goes by it now. The caller has its
// own copy.
func (s *Service) Current() Values {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current
}

// OnChange registers fn to be called with every setting each time a setting
// in section changes, whoever changed it and through whichever instance.
//
// It is called after the change is saved, one call at a time, and must not
// block for long or save settings itself: the next change waits for it.
func (s *Service) OnChange(section string, fn func(Values)) {
	s.hooksMu.Lock()
	defer s.hooksMu.Unlock()
	s.hooks[section] = append(s.hooks[section], fn)
}

// Run reads the table every Poll until ctx ends, so a change made through
// another instance applies here as well, and ends debug logging once it has
// lasted as long as it was chosen for.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(s.opts.Poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.reload(ctx); err != nil && ctx.Err() == nil {
				s.log.Warn("could not read the settings again; the server goes by the last ones read", "error", err)
			}
			s.endDebug(ctx)
		}
	}
}

// levelSetting is the log level, by whole name.
const levelSetting = "server.log_level"

// DebugEnds is when debug logging goes back to the level's default on its
// own: as long after it was chosen as Settings › Server says it lasts. There
// is no such time (false) when the level is not debug, when debug lasts until
// it is changed, or when LOG_LEVEL decides the level, which only the
// environment changes.
func (s *Service) DebugEnds() (time.Time, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	server := s.current.Server
	stamp, chosen := s.stamps[levelSetting]
	lasts, ends := server.DebugLasts()
	if server.LogLevel != "debug" || !chosen || !ends || s.opts.Pins[levelSetting] != "" {
		return time.Time{}, false
	}
	return stamp.At.Add(lasts), true
}

// endDebug puts the level back to its default once debug logging has lasted
// as long as it was chosen for. The change is BillCycle's own, saved and
// recorded on the Activity page as any other is, and made through whichever
// instance gets there first: the others find it made.
func (s *Service) endDebug(ctx context.Context) {
	ends, ok := s.DebugEnds()
	if !ok || s.now().Before(ends) {
		return
	}
	level := s.opts.Defaults.Server.LogLevel
	quoted, _ := json.Marshal(level) // a string always marshals
	// Recent: BillCycle has no password to type, and needs none to undo what
	// an Admin chose for a while.
	saved, err := s.Save(ctx, Edit{Section: SectionServer, Actor: audit.System, Recent: true,
		Values: map[string]json.RawMessage{"log_level": quoted}})
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("could not end debug logging; it is tried again at the next read", "error", err)
		}
		return
	}
	// Another instance may have ended it first, which leaves nothing changed.
	if len(saved.Changed) > 0 {
		s.log.Info("debug logging ended, as long after it was chosen as Settings › Server says", "level", level)
	}
}

// reload reads the table and, when it holds something new, makes it current
// and tells whoever asked about each section that changed.
func (s *Service) reload(ctx context.Context) error {
	s.reloading.Lock()
	defer s.reloading.Unlock()

	var rows []models.Setting
	if err := s.db.WithContext(ctx).Order("name").Find(&rows).Error; err != nil {
		return fmt.Errorf("read the settings: %w", err)
	}
	seen := fingerprint(rows)
	s.mu.RLock()
	same := seen == s.seen
	s.mu.RUnlock()
	if same {
		return nil
	}
	next, stamps := s.compose(rows)

	s.mu.Lock()
	prev := s.current
	s.current, s.stamps, s.seen = next, stamps, seen
	s.mu.Unlock()

	var changed []string
	for _, section := range Sections {
		if !sameSection(section, prev, next) {
			changed = append(changed, section)
		}
	}
	if len(changed) > 0 {
		s.log.Info("settings changed", "sections", changed)
	}
	for _, section := range changed {
		s.hooksMu.Lock()
		hooks := append([]func(Values){}, s.hooks[section]...)
		s.hooksMu.Unlock()
		for _, fn := range hooks {
			fn(next)
		}
	}
	return nil
}

// compose is the settings as they stand: the defaults, then what the table
// holds for each setting the environment leaves alone, tidied and checked a
// section at a time. With them come who changed each setting that the table
// decides, and when.
//
// A row that cannot be read (edited by hand, written by a version that kept
// the setting differently, or a secret sealed with another SECRET_KEY) is
// skipped, and a section whose saved values do not pass together (a rule
// tightened since they were saved) is the environment's instead. Both are logged as errors. A server that refused to
// start over a setting could not be reached to put it right in admin.
//
// A row for a setting this version does not have, which a newer version
// running beside it during an upgrade may have written, is left alone.
func (s *Service) compose(rows []models.Setting) (Values, map[string]Stamp) {
	saved := make(map[string]models.Setting, len(rows))
	for _, r := range rows {
		saved[r.Name] = r
	}
	v := s.opts.Defaults
	stamps := map[string]Stamp{}
	for _, f := range fields {
		r, ok := saved[f.whole]
		if !ok || s.opts.Pins[f.whole] != "" {
			continue
		}
		value := r.Value
		if f.secret {
			opened, err := s.keys.OpenSetting(r.Value, f.whole)
			if err != nil {
				s.log.Error("a saved secret cannot be opened, so SECRET_KEY may have changed; it is left out until it is typed again",
					"setting", f.whole, "error", err)
				continue
			}
			value = opened
		}
		if err := f.setText(&v, value); err != nil {
			s.log.Error("a saved setting cannot be read; it is left out until it is saved again",
				"setting", f.whole, "error", err)
			continue
		}
		stamps[f.whole] = Stamp{At: r.UpdatedAt.UTC(), By: r.UpdatedBy}
	}
	v = tidy(v)
	for _, section := range Sections {
		if err := check(section, v); err != nil {
			s.log.Error("the saved settings do not pass; the server goes by the environment's until they are saved again",
				"section", section, "problem", err.Error())
			for _, f := range fieldsOf(section) {
				f.copySetting(&v, s.opts.Defaults)
				delete(stamps, f.whole)
			}
		}
	}
	return v, stamps
}

// fingerprint says whether the table holds anything new since it was last
// read. Each row's time changes at every save, and a secret's sealed form
// too, so a save always shows, even one that puts back a value the setting
// had before.
func fingerprint(rows []models.Setting) string {
	// Writing to a hash never fails, so the errors are dropped.
	h := sha256.New()
	for _, r := range rows {
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%d\x00%s\n", r.Name, r.Value, r.UpdatedAt.UnixNano(), r.UpdatedBy)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// sameSection reports whether a and b agree on every setting in section.
func sameSection(section string, a, b Values) bool {
	for _, f := range fieldsOf(section) {
		if f.text(a) != f.text(b) {
			return false
		}
	}
	return true
}

// Stamp is who changed a setting from its default, and when.
type Stamp struct {
	At time.Time
	By string
}

// View is every setting as admin shows it, a section at a time, in the order
// admin shows them.
type View struct {
	Sections []SectionView
}

// SectionView is one section's settings, in the order Values declares them.
type SectionView struct {
	Name     string
	Settings []SettingView
}

// SettingView is one setting as admin shows it: its value and its default,
// what it may be, and where its value came from. A secret's value never
// leaves the server: Set says whether there is one.
type SettingView struct {
	Name string
	// Kind is the API's word for its type: text, integer, number, boolean or
	// duration.
	Kind string
	// Value and Default are as the API shows them: a length of time as text
	// such as "10m", anything else as itself. Both are nil for a secret.
	Value   any
	Default any
	// Secret is a setting sealed in the table, and Set whether it holds one.
	Secret bool
	Set    bool
	// Recent is a setting changed only with the password typed lately.
	Recent bool
	// Choices are what it may be, for a setting that takes one of a fixed
	// few; nil for any other.
	Choices []string
	// Required is a setting that can be changed but never emptied, with no
	// default to go back to (Values).
	Required bool
	// Pinned is the variable that decides it, or "".
	Pinned string
	// Changed is who changed it from its default, and when; nil while it is
	// at its default or pinned.
	Changed *Stamp
}

// Stamp is who changed the setting whose whole name is whole from its
// default, and when, as View gives it: false while it is at its default or
// pinned, and for a name that is no setting. It is for the pages beyond
// Settings that say since when something is on, such as the sign-in page
// of two-step sign-in.
func (s *Service) Stamp(whole string) (Stamp, bool) {
	s.mu.RLock()
	stamps := s.stamps
	s.mu.RUnlock()
	st, ok := stamps[whole]
	return st, ok
}

// View is the settings as admin shows them.
func (s *Service) View() View {
	s.mu.RLock()
	cur, stamps := s.current, s.stamps
	s.mu.RUnlock()

	out := View{Sections: make([]SectionView, 0, len(Sections))}
	for _, section := range Sections {
		sv := SectionView{Name: section}
		for _, f := range fieldsOf(section) {
			set := SettingView{
				Name: f.name, Kind: f.kind(), Secret: f.secret, Recent: f.recent,
				Choices: slices.Clone(choices[f.whole]), Required: f.required, Pinned: s.opts.Pins[f.whole],
			}
			if f.secret {
				set.Set = f.text(cur) != ""
			} else {
				set.Value, set.Default = f.shown(cur), f.shown(s.opts.Defaults)
			}
			// The map is replaced whole at each read, never changed in place,
			// so it is safe to read here without the lock.
			if st, ok := stamps[f.whole]; ok {
				set.Changed = &st
			}
			sv.Settings = append(sv.Settings, set)
		}
		out.Sections = append(out.Sections, sv)
	}
	return out
}

// Notice is what the portal's notice says now, by the service's clock, while
// it shows (Values.Shows), and "" while it does not: every page a customer
// sees shows it under its bar, from the start of its first day to the end of
// its last, where the business is.
func (s *Service) Notice() string {
	v := s.Current()
	if !v.Shows(s.now()) {
		return ""
	}
	return v.Portal.Notice
}
