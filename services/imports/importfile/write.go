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

package importfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
)

// Write writes f to w as an import file, in the current version: its
// manifest, then each kind's records, a line each, in the order Kinds
// gives. The manifest's format, version and counts are the writer's, so
// they always say what was written; who wrote it, when, and the totals are
// f's. Each member is dated at the manifest's written_at, so that the same
// records always make the same file.
//
// It writes what it is given: Read says whether that is a file BillCycle
// imports.
func Write(w io.Writer, f *File) error {
	m := f.Manifest
	m.Format, m.Version, m.Counts = Format, Version, map[string]int{}
	for _, kind := range Kinds() {
		if n := f.Len(kind); n > 0 {
			m.Counts[kind] = n
		}
	}
	at, _ := Instant(m.WrittenAt)
	// The file is made in memory, where nothing fails, and then written
	// whole: nothing a record holds fails to encode either.
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	manifest, _ := json.MarshalIndent(m, "", "  ")
	writeMember(z, ManifestName, at, append(manifest, '\n'))
	for _, kind := range Kinds() {
		records := f.records(kind)
		if records.Len() == 0 {
			continue
		}
		var lines bytes.Buffer
		enc := json.NewEncoder(&lines)
		enc.SetEscapeHTML(false)
		for i := range records.Len() {
			_ = enc.Encode(records.Index(i).Interface())
		}
		writeMember(z, Member(kind), at, lines.Bytes())
	}
	_ = z.Close()
	if _, err := w.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("write the import file: %w", err)
	}
	return nil
}

// writeMember writes a member named name holding data to z, which writes to
// memory and so never fails, dated at.
func writeMember(z *zip.Writer, name string, at time.Time, data []byte) {
	w, _ := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at})
	_, _ = w.Write(data)
}
