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

package testsupport

import (
	"context"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
)

// HoldWrite starts a transaction of db.WithTx on gdb that stays open until
// release is called, as a long write such as an import's does, and returns
// once the transaction holds what it holds: on SQLite, the process's write
// lock, and on the other engines nothing another statement waits for. The
// transaction writes nothing, and ends when the test does at the latest.
func HoldWrite(t testing.TB, gdb *gorm.DB) (release func()) {
	t.Helper()
	holding, done, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		_ = db.WithTx(context.Background(), gdb, 0, func(*gorm.DB) error {
			close(holding)
			<-done
			return nil
		})
	}()
	<-holding
	release = sync.OnceFunc(func() {
		close(done)
		<-ended
	})
	t.Cleanup(release)
	return release
}
