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
// The file is written to w as it is made, a record at a time, so that a
// large one, as an export of everything writes into its parts, is never
// held whole in memory.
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
	z := zip.NewWriter(w)
	// The manifest's fields are text, numbers and maps of them, which
	// always encode.
	manifest, _ := json.MarshalIndent(m, "", "  ")
	if err := writeMember(z, ManifestName, at, func(mw io.Writer) error {
		_, err := mw.Write(append(manifest, '\n'))
		return err
	}); err != nil {
		return err
	}
	for _, kind := range Kinds() {
		records := f.records(kind)
		if records.Len() == 0 {
			continue
		}
		if err := writeMember(z, Member(kind), at, func(mw io.Writer) error {
			enc := json.NewEncoder(mw)
			enc.SetEscapeHTML(false)
			for i := range records.Len() {
				if err := enc.Encode(records.Index(i).Interface()); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	if err := z.Close(); err != nil {
		return fmt.Errorf("write the import file: %w", err)
	}
	return nil
}

// writeMember writes a member named name to z, dated at, its content
// written by write.
func writeMember(z *zip.Writer, name string, at time.Time, write func(io.Writer) error) error {
	mw, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at})
	if err == nil {
		err = write(mw)
	}
	if err != nil {
		return fmt.Errorf("write %s into the import file: %w", name, err)
	}
	return nil
}
