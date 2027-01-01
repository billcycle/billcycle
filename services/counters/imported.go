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
	fits := moved.read(form, digits, held)
	if len(fits) > 0 {
		c = moved.top(c, fits, form, digits, restart)
		c = moveOn(c, fits, restart)
		c.UpdatedAt = now
		if err := save(ctx, tx, c, k); err != nil {
			return Moved{}, err
		}
	}
	moved.After, moved.Next = countOf(c), Format(form, digits, c.Year, c.Next)
	return moved, nil
}

// read is the numbers among held that fit form at digits, each read; m
// counts those that do not, with the first and the last.
func (m *Moved) read(form string, digits int, held []Held) []place {
	var fits []place
	for _, h := range held {
		year, seq, ok := Fit(form, digits, h.Number)
		if !ok {
			if m.Misfits == 0 {
				m.FirstMisfit = h.Number
			}
			m.Misfits, m.LastMisfit = m.Misfits+1, h.Number
			continue
		}
		fits = append(fits, place{year, seq, h.On})
	}
	return fits
}

// top notes in m the highest of fits, by year and place, and is c moved
// into its year, where counts start again each year and it is later.
func (m *Moved) top(c models.Counter, fits []place, form string, digits int, restart bool) models.Counter {
	top := fits[0]
	for _, p := range fits {
		if p.year > top.year || (p.year == top.year && p.seq > top.seq) {
			top = p
		}
	}
	m.Last = Format(form, digits, top.year, top.seq)
	if restart && top.year > c.Year {
		return rolled(c, top.year, restart)
	}
	return c
}

// Beside moves the count of the kind named on past held, the numbers of
// the documents an import of a CSV file brought beside those BillCycle
// numbered itself, through tx, the import's transaction; then it gives
// the next give numbers, in order, to the documents the import numbers
// itself, as Issue gives one to a document recorded by hand. What the
// count gave already stays counted as it was:
//
//   - A number that fits the form moves Next past it, where it is beyond
//     Next, which is never lowered; one that does not fit leaves the count
//     alone, as Imported has it.
//   - Each number of this year's count, as Imported counts the year's, is
//     counted given; one below where Next stood takes a place passed over
//     before, which is no longer counted skipped. Each place the count
//     passes over that no number holds is counted skipped.
func (s *Service) Beside(ctx context.Context, tx *gorm.DB, name string, held []Held, give int) (Moved, []string,
	error) {
	k, err := kindNamed(name)
	if err != nil {
		return Moved{}, nil, err
	}
	v, now := s.settings.Current(), s.now()
	restart := v.Invoicing.RestartEachYear
	c, err := locked(ctx, tx, k, yearIn(now, v.General.TimeZone), restart, now)
	if err != nil {
		return Moved{}, nil, err
	}
	form, digits := k.form(v.Invoicing)
	moved := Moved{Kind: k.name, Before: countOf(c)}
	fits := moved.read(form, digits, held)
	if len(fits) > 0 {
		c = moveBeside(moved.top(c, fits, form, digits, restart), fits, restart)
	}
	given := make([]string, give)
	for i := range given {
		given[i] = Format(form, digits, c.Year, c.Next)
		c.Next, c.Issued = c.Next+1, c.Issued+1
	}
	if len(fits) > 0 || give > 0 {
		c.UpdatedAt = now
		if err := save(ctx, tx, c, k); err != nil {
			return Moved{}, nil, err
		}
	}
	moved.After, moved.Next = countOf(c), Format(form, digits, c.Year, c.Next)
	return moved, given, nil
}

// moveBeside is c moved on past fits, the numbers that fit, as Beside says.
func moveBeside(c models.Counter, fits []place, restart bool) models.Counter {
	this := strconv.Itoa(c.Year)
	from := c.Next
	var taken, filled int64
	given := map[int64]bool{}
	for _, p := range fits {
		// An earlier year's number is no place in a count that starts
		// again each year.
		if (restart && p.year != c.Year) || given[p.seq] {
			continue
		}
		given[p.seq] = true
		c.Next = max(c.Next, p.seq+1)
		if p.seq >= from {
			taken++
		}
		if restart || strings.HasPrefix(p.on, this) {
			c.Issued++
			if p.seq < from {
				filled++
			}
		}
	}
	c.Skipped = max(0, c.Skipped-filled) + (c.Next - from - taken)
	return c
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
		return false, fmt.Errorf("read the %s count: %w", k.words(), err)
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
