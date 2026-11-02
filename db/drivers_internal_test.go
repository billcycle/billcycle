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
	"testing"

	"github.com/go-sql-driver/mysql"
)

// MySQL's driver is told to send each statement whole, whatever the DSN says
// of it, and the rest stays as the DSN has it, a password with a DSN's own
// marks in it too. One that does not read is left as it was, so that opening
// it says what is wrong with it.
func TestOpenMySQLSendsStatementsWhole(t *testing.T) {
	const at = "billcycle:p@ss:w/rd?@tcp(db.example:3307)/billcycle"
	for _, dsn := range []string{
		at,
		at + "?charset=utf8mb4&parseTime=True&loc=UTC&timeout=5s&readTimeout=30s&writeTimeout=30s",
		at + "?interpolateParams=false&parseTime=True",
	} {
		t.Run(dsn[len(at):], func(t *testing.T) {
			want, err := mysql.ParseDSN(dsn)
			if err != nil {
				t.Fatal(err)
			}
			want.InterpolateParams = true
			got, err := mysql.ParseDSN(OpenMySQL(dsn).(mysqlDialector).DSN)
			if err != nil {
				t.Fatal(err)
			}
			if got.FormatDSN() != want.FormatDSN() || got.Passwd != "p@ss:w/rd?" {
				t.Fatalf("opened with %q, want %q", got.FormatDSN(), want.FormatDSN())
			}
		})
	}
	if got := OpenMySQL("nowhere").(mysqlDialector).DSN; got != "nowhere" {
		t.Fatalf("a DSN that does not read is opened as %q", got)
	}
}
