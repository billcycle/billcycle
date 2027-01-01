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

import "gorm.io/gorm"

// SavePoint marks a point called name in the transaction tx is in, which
// RollbackTo takes the transaction back to: for work at the end of a
// transaction that may fail without the rest of it failing, as the
// invitations an import sends as it ends.
//
// GORM's own SavePoint and RollbackTo pass over the error on SQLite and
// PostgreSQL, whose dialects return none, so that a savepoint never made
// would look made, and a transaction never taken back, taken back. These
// say.
func SavePoint(tx *gorm.DB, name string) error {
	return tx.Exec("SAVEPOINT " + name).Error
}

// RollbackTo takes the transaction tx is in back to its savepoint called
// name (SavePoint): what was written since is undone, and what was written
// before stands, to be committed or not with the rest. On PostgreSQL it is
// also what lets a transaction go on once a statement in it has failed.
func RollbackTo(tx *gorm.DB, name string) error {
	return tx.Exec("ROLLBACK TO SAVEPOINT " + name).Error
}
