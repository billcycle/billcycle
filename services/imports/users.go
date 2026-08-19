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

package imports

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/billcycle/billcycle/models"
)

// member is a member of staff as a record names them: their ID, and their
// name, which is what a record that keeps only a name keeps.
type member struct {
	id   uint64
	name string
}

// readTeam reads Team, by username, which is kept in lower case.
func (w *work) readTeam(ctx context.Context) error {
	var staff []models.Staff
	if err := w.s.db.WithContext(ctx).Find(&staff).Error; err != nil {
		return fmt.Errorf("read the team: %w", err)
	}
	w.team = make(map[string]member, len(staff))
	for _, a := range staff {
		w.team[a.Username] = member{a.ID, a.Name}
	}
	return nil
}

// user is the member of staff a record names by username, matched without
// regard to case, or the importing Admin when it names nobody, or nobody on
// Team, which the dry run says.
func (w *work) user(username string) member {
	if username == "" {
		return w.importer()
	}
	key := strings.ToLower(username)
	if m, ok := w.team[key]; ok {
		return m
	}
	if !slices.ContainsFunc(w.unknown, func(u string) bool { return strings.ToLower(u) == key }) {
		w.unknown = append(w.unknown, username)
	}
	return w.importer()
}

// importer is the Admin who imports.
func (w *work) importer() member {
	var id uint64
	if w.by.ID != nil {
		id = *w.by.ID
	}
	return member{id, w.by.Name}
}

// warnUnknown says which usernames are not on Team, once every record has
// been read.
func (w *work) warnUnknown() {
	if len(w.unknown) == 0 {
		return
	}
	x := w.warn(WarnUsers)
	x.Values = map[string]string{"name": w.by.Name}
	for _, u := range w.unknown {
		x.example(map[string]string{"username": u})
	}
}
