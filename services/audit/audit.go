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

// Package audit records who did what, for admin's Activity page.
//
// An entry is written through the transaction that makes the change it
// describes, so the trail can neither claim something that was rolled back nor
// miss something that was not. Its details never hold a secret: a setting that
// is one is named as replaced, never shown.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// Actor is who did something.
type Actor struct {
	// Kind is one of the models.Actor constants.
	Kind string
	// ID is the staff member's or the customer's, and nil for the system.
	ID *uint64
	// Name is who they are, as the page shows them.
	Name string
}

// System is BillCycle itself: a worker, or a command run on the server.
var System = Actor{Kind: models.ActorSystem, Name: "BillCycle"}

// Staff is a member of staff signed in to admin.
func Staff(id uint64, name string) Actor { return Actor{Kind: models.ActorStaff, ID: &id, Name: name} }

// Event is one thing that happened.
type Event struct {
	Actor  Actor
	Action string
	// Details are what the page says beyond the action, as a JSON object.
	Details map[string]any
}

type requestKey struct{}

// request is where a request came from, as the entries recorded during it are
// stamped.
type request struct {
	id, ip string
}

// WithRequest returns ctx carrying the request's ID and the address it came
// from, which every entry recorded under it is stamped with: the ID meets the
// entry with the log, and the address is the page's "From".
func WithRequest(ctx context.Context, id, ip string) context.Context {
	return context.WithValue(ctx, requestKey{}, request{id: id, ip: ip})
}

// Record writes e through tx, which is the transaction making the change.
func Record(ctx context.Context, tx *gorm.DB, now time.Time, e Event) error {
	details := "{}"
	if len(e.Details) > 0 {
		b, err := json.Marshal(e.Details)
		if err != nil {
			return fmt.Errorf("encode the details of %s: %w", e.Action, err)
		}
		details = string(b)
	}
	from, _ := ctx.Value(requestKey{}).(request)
	row := models.Activity{
		OccurredAt: now.UTC(),
		ActorKind:  e.Actor.Kind,
		ActorID:    e.Actor.ID,
		ActorName:  truncate(e.Actor.Name, 255),
		Action:     e.Action,
		Details:    details,
		IPAddress:  truncate(from.ip, 45),
		RequestID:  truncate(from.id, 64),
	}
	if err := tx.WithContext(ctx).Create(&row).Error; err != nil {
		return fmt.Errorf("record %s: %w", e.Action, err)
	}
	return nil
}

// truncate keeps s to n bytes, never cutting a character in two: a name or an
// address too long for its column is kept as far as it fits rather than lose
// the entry.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
