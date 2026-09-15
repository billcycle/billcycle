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

package db

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// The handle is opened with gorm.Config{TranslateError: true}, which is what
// turns each driver's own error for these three conditions into one shared
// sentinel. Without it, a duplicate key is a *pq.Error on PostgreSQL, a
// *mysql.MySQLError on MySQL and a bare string on SQLite, and every caller
// wanting to answer "was that a conflict?" has to know all three.

// IsNotFound reports whether err is GORM's record-not-found error.
func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

// IsDuplicateKey reports whether err is a unique-constraint violation.
//
// This is what separates a 409 from a 500 on every create and rename in the
// API, so it is worth being exact about: it means the row conflicts with one
// that already exists, not that the request was malformed.
func IsDuplicateKey(err error) bool {
	return errors.Is(err, gorm.ErrDuplicatedKey)
}

// expectDuplicate is the key of ExpectDuplicate's mark on a context.
type expectDuplicate struct{}

// ExpectDuplicate returns ctx marked as the context of statements whose
// caller answers a duplicate key itself: an insert that keeps a row once
// however often it is offered, as a provider's event sent again, or a claim
// that one holder at a time wins, refused to the rest by a unique index.
//
// The server's database logger does not count such a statement's duplicate
// key as an error (DuplicateExpected). It is how the caller learns the row
// is there already, as it does every time an event comes twice, and an
// error line for each would bury the ones that are not. A duplicate key met
// without the mark is still logged as an error: nothing said to expect it.
func ExpectDuplicate(ctx context.Context) context.Context {
	return context.WithValue(ctx, expectDuplicate{}, true)
}

// DuplicateExpected reports whether ctx was marked by ExpectDuplicate.
func DuplicateExpected(ctx context.Context) bool {
	expected, _ := ctx.Value(expectDuplicate{}).(bool)
	return expected
}

// IsForeignKeyViolation reports whether err is a foreign-key violation.
//
// In practice this is almost always a delete that would orphan something — a
// row still referenced by another — and it deserves a message naming what is
// still pointing at it rather than a generic conflict.
func IsForeignKeyViolation(err error) bool {
	return errors.Is(err, gorm.ErrForeignKeyViolated)
}
