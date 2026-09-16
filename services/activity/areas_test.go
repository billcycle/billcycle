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

package activity_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/testsupport"
)

// Every action a service records is in an area, so that the page files each
// entry under the chip and the filter it belongs to rather than Other.
func TestEveryActionHasAnArea(t *testing.T) {
	for action, where := range recorded(t) {
		if activity.AreaOf(action) == activity.AreaOther {
			t.Errorf("%s (%s) is in no area: give it one in services/activity", action, where)
		}
	}
}

// Entries about sign-ins and the settings leave the records alone; every
// other is about them, an action no area knows included.
func TestAboutRecords(t *testing.T) {
	for _, tc := range []struct {
		action string
		want   bool
	}{
		{"staff.signed_in", false},
		{"settings.changed", false},
		{"data.imported", false},
		{"data.exported", false},
		{"data.export_downloaded", false},
		{"invoices.sent", true},
		{"payments.recorded", true},
		{"nobody.knows", true},
	} {
		if got := activity.AboutRecords(tc.action); got != tc.want {
			t.Errorf("AboutRecords(%s) = %v, want %v", tc.action, got, tc.want)
		}
	}
}

// Every action a service records has words on the Activity page, under its
// name (activity.entries.staff.signed_in), rather than being said as "did"
// and its name.
func TestEveryActionHasWords(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "content", "locales", "en.ts"))
	if err != nil {
		t.Fatal(err)
	}
	words := testsupport.WordKeys(src)
	for action, where := range recorded(t) {
		if !words["activity.entries."+action] {
			t.Errorf("%s (%s) has no words: give it activity.entries.%s in the interface's words", action, where, action)
		}
	}
}

// recorded is every action the services record, with the file and constant
// that name it. The actions are read from the services' source, every
// constant whose name starts with Action and whose value is a dotted name,
// so an action added without an area or words fails the day it is written.
func recorded(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				vs := spec.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if !strings.HasPrefix(name.Name, "Action") || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					if value, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(value, ".") {
						found[value] = path + ": " + name.Name
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Every action written so far, by its service: fewer would mean the
	// source was not read.
	if len(found) < 20 {
		t.Fatalf("found %d actions in the services, which is fewer than there are: %v", len(found), found)
	}
	return found
}
