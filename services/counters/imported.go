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

package counters

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// forms are the patterns numbers written in each form are read with, made
// once a form is first read.
var forms sync.Map

// pattern is the pattern numbers written in form are read with: the form's
// own words as they are, {year} as four digits and {number} as digits.
func pattern(form string) *regexp.Regexp {
	if re, ok := forms.Load(form); ok {
		return re.(*regexp.Regexp)
	}
	re := regexp.MustCompile("^" + strings.NewReplacer(`\{year\}`, `(?P<year>\d{4})`, `\{number\}`, `(?P<number>\d+)`).
		Replace(regexp.QuoteMeta(form)) + "$")
	forms.Store(form, re)
	return re
}

// Fit reads number as form writes numbers with digits: the year it names,
// 0 when the form names none, and its place in the count. A number fits
// when the form writes it at some place from 1 to MaxNext, the zeros in
// front included, in some year: INV-2025-0418 fits INV-{year}-{number} at
// 4 digits, and INV-2025-418 and 2025/418 do not.
func Fit(form string, digits int, number string) (int, int64, bool) {
	re := pattern(form)
	m := re.FindStringSubmatch(number)
	if m == nil {
		return 0, 0, false
	}
	year := 0
	if i := re.SubexpIndex("year"); i > 0 {
		year, _ = strconv.Atoi(m[i])
	}
	seq, err := strconv.ParseInt(m[re.SubexpIndex("number")], 10, 64)
	if err != nil || seq < 1 || seq > MaxNext || Format(form, digits, year, seq) != number {
		return 0, 0, false
	}
	return year, seq, true
}

// Held is a number a document an import brought holds, and the day the
// document is dated, in the business's time.
type Held struct {
	Number string
	On     string
}

// Moved is where Imported moved a count, for the import to say and to put
// back.
type Moved struct {
	Kind string `json:"kind"`
	// Before and After are the count as it was and as the import left it.
	Before Count `json:"before"`
	After  Count `json:"after"`
	// Last is the highest number held that fits the form, by year and
	// place, and empty when none does; Next is the number the next
	// document takes.
	Last string `json:"last"`
	Next string `json:"next"`
	// Misfits are how many numbers held do not fit the form, and the first
	// and last of them in the order they were held in.
	Misfits     int    `json:"misfits"`
	FirstMisfit string `json:"first_misfit,omitempty"`
	LastMisfit  string `json:"last_misfit,omitempty"`
}

// place is a number that fits, read.
type place struct {
	year int
	seq  int64
	on   string
}

// Imported moves the count of the kind named on from held, the numbers the
// documents an import brought hold, through tx, the import's transaction.
// The numbers are kept as written, so the count goes on after them and
// never gives one again. It is not a raise: a raise books what it passes
// over as skipped on purpose, and refuses to go down.
//
//   - A number that fits the form set under Invoices & quotes (Fit) moves
//     the count; one that does not is kept and leaves it alone.
//   - Next becomes the place after the highest that fits, this year's where
//     counts start again each year, and is never lowered.
//   - Issued becomes the numbers that fit given this year: those of this
//     year where counts start again each year, else those of the documents
//     dated this year.
//   - Skipped becomes the places below Next this year that no document
//     holds: counted from 1 where counts start again each year, else from
//     the lowest place given this year.
//
// A count a number of a later year moves into that year, as a count ahead
// of the calendar is (rolled).
func (s *Service) Imported(ctx context.Context, tx *gorm.DB, name string, held []Held) (Moved, error) {
	k, err := kindNamed(name)
	if err != nil {
		return Moved{}, err
	}
	v, now := s.settings.Current(), s.now()
	restart := v.Invoicing.RestartEachYear
	c, err := locked(ctx, tx, k, yearIn(now, v.General.TimeZone), restart, now)
	if err != nil {
		return Moved{}, err
	}
	form, digits := k.form(v.Invoicing)
	moved := Moved{Kind: k.name, Before: countOf(c)}
	var fits []place
	for _, h := range held {
		year, seq, ok := Fit(form, digits, h.Number)
		if !ok {
			if moved.Misfits == 0 {
				moved.FirstMisfit = h.Number
			}
			moved.Misfits, moved.LastMisfit = moved.Misfits+1, h.Number
			continue
		}
		fits = append(fits, place{year, seq, h.On})
	}
	if len(fits) > 0 {
		top := fits[0]
		for _, p := range fits {
			if p.year > top.year || (p.year == top.year && p.seq > top.seq) {
				top = p
			}
		}
		moved.Last = Format(form, digits, top.year, top.seq)
		if restart && top.year > c.Year {
			c = rolled(c, top.year, restart)
		}
		c = moveOn(c, fits, restart)
		c.UpdatedAt = now
		if err := save(ctx, tx, c, k); err != nil {
			return Moved{}, err
		}
	}
	moved.After, moved.Next = countOf(c), Format(form, digits, c.Year, c.Next)
	return moved, nil
}

// moveOn is c moved on from fits, the numbers that fit, as Imported says.
// A count that no number this year moves keeps what it has given and
// skipped, its own or a raise's.
func moveOn(c models.Counter, fits []place, restart bool) models.Counter {
	this := strconv.Itoa(c.Year)
	given := map[int64]bool{}
	var dated []int64
	for _, p := range fits {
		switch {
		case restart && p.year == c.Year:
			given[p.seq] = true
			dated = append(dated, p.seq)
		case !restart:
			given[p.seq] = true
			if strings.HasPrefix(p.on, this) {
				dated = append(dated, p.seq)
			}
		}
	}
	for seq := range given {
		c.Next = max(c.Next, seq+1)
	}
	if len(dated) == 0 {
		return c
	}
	lowest := int64(1)
	if !restart {
		lowest = slices.Min(dated)
	}
	c.Issued, c.Skipped = int64(len(dated)), c.Next-lowest
	for seq := range given {
		if seq >= lowest {
			c.Skipped--
		}
	}
	return c
}

// PutBack puts the count an import moved, m, back as it was before the
// import, through tx, the undo's transaction, while it stands where the
// import left it; and reports whether it did. A count that moved since, by
// a document given its number or by a raise, stays where it is, so that
// no number given since is ever given again.
func (s *Service) PutBack(ctx context.Context, tx *gorm.DB, m Moved) (bool, error) {
	k, err := kindNamed(m.Kind)
	if err != nil {
		return false, err
	}
	c, err := lockedRow(ctx, tx, k.name)
	if err != nil {
		return false, fmt.Errorf("read the %s count: %w", k.word, err)
	}
	if a := m.After; c.Year != a.Year || c.Next != a.Next || c.Issued != a.Issued || c.Skipped != a.Skipped {
		return false, nil
	}
	b := m.Before
	c.Year, c.Next, c.Issued, c.Skipped, c.RaisedAt, c.RaisedBy, c.UpdatedAt = b.Year, b.Next, b.Issued, b.Skipped,
		b.RaisedAt, b.RaisedBy, s.now()
	if err := save(ctx, tx, c, k); err != nil {
		return false, err
	}
	return true, nil
}
