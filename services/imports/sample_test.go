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

package imports_test

import (
	"archive/zip"
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

func TestTheSampleReadsClean(t *testing.T) {
	sample := imports.Sample()
	f, ps := importfile.Read(sample)
	if ps.Count() > 0 {
		for _, p := range ps.List {
			t.Error(p.String())
		}
		t.FailNow()
	}
	for _, kind := range importfile.Kinds() {
		if f.Len(kind) == 0 {
			t.Errorf("the sample holds no %s", kind)
		}
	}
	// Every file the sample keeps is in the file, first the manifest and
	// then the kinds in order, each as the repository keeps it.
	z, err := zip.NewReader(bytes.NewReader(sample), int64(len(sample)))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir("sample")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{importfile.ManifestName}
	for _, kind := range importfile.Kinds() {
		want = append(want, importfile.Member(kind))
	}
	var names []string
	for _, zf := range z.File {
		names = append(names, zf.Name)
		kept, err := os.ReadFile("sample/" + zf.Name)
		if err != nil {
			t.Fatal(err)
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if _, err := got.ReadFrom(rc); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Bytes(), kept) {
			t.Errorf("%s is not as the repository keeps it", zf.Name)
		}
	}
	if !slices.Equal(names, want) || len(entries) != len(want) {
		t.Errorf("the sample holds %v of %d files, want %v", names, len(entries), want)
	}
	if !bytes.Equal(imports.Sample(), sample) {
		t.Error("the sample is another file each time")
	}
}
