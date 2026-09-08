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

package exports

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// The server writes a CSV file as the interface writes one when a list is
// exported, byte for byte: both are held to the same cases
// (frontend/src/utils/__tests__/csv.spec.ts reads them too), the cells a
// spreadsheet would work out as formulas among them.
func TestSheetWritesAsTheInterfaceDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/csv.json")
	if err != nil {
		t.Fatal(err)
	}
	var shared struct {
		Cases []struct {
			Name string     `json:"name"`
			Rows [][]string `json:"rows"`
			Text string     `json:"text"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &shared); err != nil {
		t.Fatal(err)
	}
	if len(shared.Cases) < 5 {
		t.Fatalf("read %d cases", len(shared.Cases))
	}
	for _, tt := range shared.Cases {
		t.Run(tt.Name, func(t *testing.T) {
			var b bytes.Buffer
			sh := newSheet(&b)
			for _, row := range tt.Rows {
				sh.row(row...)
			}
			if err := sh.close(); err != nil {
				t.Fatal(err)
			}
			if b.String() != tt.Text {
				t.Errorf("wrote %q, want %q", b.String(), tt.Text)
			}
		})
	}
}

// broken is a writer that takes n bytes and then fails.
type broken struct{ n int }

var errBroken = errors.New("broken")

func (b *broken) Write(p []byte) (int, error) {
	if len(p) > b.n {
		n := b.n
		b.n = 0
		return n, errBroken
	}
	b.n -= len(p)
	return len(p), nil
}

// A file that cannot be written says why as it is closed, and writes
// nothing more once a write has failed: at its byte order mark, at a row
// too long to be held back, or as what was held back is written.
func TestSheetThatCannotWrite(t *testing.T) {
	long := string(bytes.Repeat([]byte("a"), 8192))
	for _, tt := range []struct {
		name string
		at   int
		rows [][]string
	}{
		{"at the byte order mark", 0, nil},
		{"at a long row", 100, [][]string{{long}, {"more"}}},
		{"at the end", 10, [][]string{{"short"}}},
		{"at the end of no rows", 3, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sh := newSheet(&broken{n: tt.at})
			for _, row := range tt.rows {
				sh.row(row...)
			}
			if err := sh.close(); !errors.Is(err, errBroken) {
				t.Errorf("close = %v", err)
			}
		})
	}
}
