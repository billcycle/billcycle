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

// Package imports brings a business's records into BillCycle from an import
// file (importfile), checked whole before anything is written, or from a
// CSV file of one kind of record, beside those BillCycle holds.
package imports

import (
	"archive/zip"
	"bytes"
	"embed"
	"io/fs"
	"slices"
	"time"

	"github.com/billcycle/billcycle/services/imports/importfile"
)

// sampleFiles are the sample import file's members, as the repository keeps
// them, for anyone to read beside the file's documentation. Its records
// are invented: the firms and people of BillCycle's drawings, at addresses
// under .example, which reach nobody.
//
//go:embed sample/*.json sample/*.jsonl
var sampleFiles embed.FS

// SampleName is the sample import file's name, as it is downloaded.
const SampleName = "billcycle-import.zip"

// csvSamples are the sample CSV files, one for each kind of record a CSV
// file may hold, as the repository keeps them. Their records are invented
// as the import file's are. The customers come in the drawing's columns,
// under other names than BillCycle's, as another system writes them;
// imported in the order the page offers them, customers first, each goes
// in clean, into an empty BillCycle or beside the import file's sample.
//
//go:embed csvsample/*.csv
var csvSamples embed.FS

// CSVSample is the sample CSV file called name, and whether there is one:
// a kind of CSVKinds, as customers.csv.
func CSVSample(name string) ([]byte, bool) {
	for _, kind := range CSVKinds {
		if name == kind+".csv" {
			// Each kind has its sample, as its test says.
			data, _ := csvSamples.ReadFile("csvsample/" + name)
			return data, true
		}
	}
	return nil, false
}

// sampleWritten is when the sample's members are dated, its manifest's
// written_at, so that the sample is the same file each time it is zipped.
var sampleWritten = time.Date(2026, 12, 4, 15, 15, 0, 0, time.UTC)

// Sample is the sample import file, zipped: its manifest, then each kind
// it holds, in the order a file is read in, each member as the repository
// keeps it.
func Sample() []byte {
	order := []string{importfile.ManifestName}
	for _, kind := range importfile.Kinds() {
		order = append(order, importfile.Member(kind))
	}
	// Every file the sample holds is one of these, as its test says.
	entries, _ := sampleFiles.ReadDir("sample")
	slices.SortFunc(entries, func(a, b fs.DirEntry) int {
		return slices.Index(order, a.Name()) - slices.Index(order, b.Name())
	})
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range entries {
		data, _ := sampleFiles.ReadFile("sample/" + e.Name())
		// The zip is written to a buffer, which never fails a write, so
		// neither does the zip.
		w, _ := z.CreateHeader(&zip.FileHeader{Name: e.Name(), Method: zip.Deflate, Modified: sampleWritten})
		_, _ = w.Write(data)
	}
	_ = z.Close()
	return buf.Bytes()
}
