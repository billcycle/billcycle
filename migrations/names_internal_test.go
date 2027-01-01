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

package migrations

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/testsupport/databases"
)

// reserved are the words that one of the four engines will not take as a
// bare name: PostgreSQL's reserved key words, MySQL 8.4's and MariaDB's
// reserved words, and the words SQLite never takes as a name. A word only
// some of them reserve is in the list all the same, since each query is
// written once, for all four.
var reserved = strings.Fields(`
	accessible add all alter analyse analyze and any array as asc asensitive asymmetric authorization
	autoincrement before between bigint binary blob both by call cascade case cast change char character
	check collate collation column commit concurrently condition constraint continue convert create cross
	cube cume_dist current_catalog current_date current_role current_schema current_time current_timestamp
	current_user cursor database databases day_hour day_microsecond day_minute day_second dec decimal
	declare default deferrable delayed delete delete_domain_id dense_rank desc describe deterministic
	distinct distinctrow div do do_domain_ids double drop dual each else elseif empty enclosed end escape
	escaped except exists exit explain false fetch first_value float float4 float8 for force foreign freeze
	from full fulltext function general generated get grant group grouping groups having high_priority
	hour_microsecond hour_minute hour_second if ignore ignore_domain_ids ignore_server_ids ilike in index
	infile initially inner inout insensitive insert int int1 int2 int3 int4 int8 integer intersect interval
	into io_after_gtids io_before_gtids is isnull iterate join json_table key keys kill lag last_value
	lateral lead leading leave left like limit linear lines load localtime localtimestamp lock long
	longblob longtext loop low_priority manual master_bind master_heartbeat_period
	master_ssl_verify_server_cert match maxvalue mediumblob mediumint mediumtext middleint
	minute_microsecond minute_second mod modifies natural not notnull no_write_to_binlog nth_value ntile
	null numeric of offset on only optimize optimizer_costs option optionally or order out outer outfile
	over overlaps page_checksum parallel parse_vcol_expr partition percent_rank placing precision primary
	procedure purge qualify range rank read reads read_write real recursive ref_system_id references regexp
	release rename repeat replace require resignal restrict return returning revoke right rlike row
	row_number rows schema schemas second_microsecond select sensitive separator session_user set show
	signal similar slow smallint some spatial specific sql sqlexception sqlstate sqlwarning sql_big_result
	sql_calc_found_rows sql_small_result ssl starting stats_auto_recalc stats_persistent
	stats_sample_pages stored straight_join symmetric system system_user table tablesample terminated then
	tinyblob tinyint tinytext to trailing transaction trigger true undo union unique unlock unsigned update
	usage use user using utc_date utc_time utc_timestamp values varbinary varchar varcharacter variadic
	varying verbose virtual when where while window with write xor year_month zerofill
`)

// No table or column is named with a word an engine reserves. Every query
// names them bare (a quoted name is a string to PostgreSQL), so a reserved one
// works on the engines that do not reserve it and fails on the one that does,
// and only when that engine runs the query.
func TestNoNameIsReserved(t *testing.T) {
	gdb := databases.Empty(t)
	words := make(map[string]bool, len(reserved))
	for _, w := range reserved {
		words[w] = true
	}
	for _, model := range expectedTables() {
		stmt := &gorm.Statement{DB: gdb}
		if err := stmt.Parse(model); err != nil {
			t.Fatalf("read %T: %v", model, err)
		}
		if words[stmt.Schema.Table] {
			t.Errorf("table %s is named with a reserved word", stmt.Schema.Table)
		}
		for _, f := range stmt.Schema.Fields {
			if f.DBName != "" && words[f.DBName] {
				t.Errorf("%s.%s is named with a reserved word", stmt.Schema.Table, f.DBName)
			}
		}
	}
}

// The list is the engines', so it holds the words most easily picked for a
// name; a list that lost them would pass names it should not.
func TestTheReservedWordsIncludeTheEverydayOnes(t *testing.T) {
	for _, w := range []string{"key", "group", "order", "user", "rank", "system"} {
		found := false
		for _, r := range reserved {
			found = found || r == w
		}
		if !found {
			t.Errorf("%q is not among the reserved words", w)
		}
	}
}
