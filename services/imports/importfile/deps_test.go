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

package importfile_test

import (
	"go/build"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// The package reads and writes the import file without a database, as its
// documentation says: other programs write files with it, and an import
// checks a file with it before anything of the file is stored. So nothing
// it is built from, however far down, may be GORM or the models, which
// would bring the database with them, nor anything of GORM's own, as a
// database driver is. The packages are walked as the go command finds
// them, from the package's own imports, its tests' aside; the standard
// library's are not walked into, as none of them reaches either.
func TestNothingItIsBuiltFromReachesTheDatabase(t *testing.T) {
	const module = "github.com/billcycle/billcycle"
	refused := func(path string) bool {
		return strings.HasPrefix(path, "gorm.io/") || path == module+"/models"
	}
	start := module + "/services/imports/importfile"
	// by is the package each one found was first imported by, so that a
	// refusal says how it was reached.
	by := map[string]string{start: ""}
	queue := []string{start}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		pkg, err := build.Import(path, ".", 0)
		if err != nil {
			t.Fatalf("find %s: %v", path, err)
		}
		if pkg.Goroot {
			continue
		}
		for _, imported := range pkg.Imports {
			if _, found := by[imported]; found || imported == "C" {
				continue
			}
			by[imported] = path
			if refused(imported) {
				chain := []string{imported}
				for at := path; at != ""; at = by[at] {
					chain = append(chain, at)
				}
				slices.Reverse(chain)
				t.Errorf("importfile is built from %s, by way of %s", imported, strings.Join(chain, " > "))
				continue
			}
			queue = append(queue, imported)
		}
	}
}

// The longest address a file may give is the longest the models keep,
// which the package writes down rather than reading it from them.
func TestTheLongestAddressIsTheModels(t *testing.T) {
	if importfile.MaxAddress != models.MaxToAddress {
		t.Errorf("an import file's addresses may be %d bytes long, and the models keep %d", importfile.MaxAddress,
			models.MaxToAddress)
	}
}
