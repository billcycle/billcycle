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

package config

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every setting the server reads is documented in .env.example, with its
// default and why it exists, and in the README's configuration table, in the
// same change that adds it. The settings are found where this package reads
// them, in its own source, rather than listed here by hand: a list kept here
// would be one more place to forget, and a setting added without its
// documentation would pass.

// envNames finds the variables files read, by the calls that read them: the
// helpers in utils whose names start GetEnv, os.Getenv and os.LookupEnv, and
// the methods of reader, each of which takes the variable's name first. A
// name is a string literal, or a constant the files declare as one; a name
// passed on in a variable, as reader's methods pass theirs to utils, is the
// caller's, and is found there.
func envNames(files []*ast.File) []string {
	methods := map[string]bool{}
	constants := map[string]string{}
	for _, f := range files {
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil && receiverIs(d.Recv, "reader") {
					methods[d.Name.Name] = true
				}
			case *ast.GenDecl:
				if d.Tok == token.CONST {
					addConstants(d, constants)
				}
			}
		}
	}

	found := map[string]bool{}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 || !readsEnv(call, methods) {
				return true
			}
			switch arg := call.Args[0].(type) {
			case *ast.BasicLit:
				if arg.Kind != token.STRING {
					break
				}
				if name, err := strconv.Unquote(arg.Value); err == nil {
					found[name] = true
				}
			case *ast.Ident:
				if name, ok := constants[arg.Name]; ok {
					found[name] = true
				}
			}
			return true
		})
	}

	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// receiverIs says whether a method's receiver is the type named, or a
// pointer to it.
func receiverIs(recv *ast.FieldList, name string) bool {
	if len(recv.List) == 0 {
		return false
	}
	typ := recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}
	id, ok := typ.(*ast.Ident)
	return ok && id.Name == name
}

// addConstants keeps the string constants d declares, by name.
func addConstants(d *ast.GenDecl, into map[string]string) {
	for _, spec := range d.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok {
			continue
		}
		for i, name := range vs.Names {
			if i >= len(vs.Values) {
				break
			}
			if lit, ok := vs.Values[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if value, err := strconv.Unquote(lit.Value); err == nil {
					into[name.Name] = value
				}
			}
		}
	}
}

// readsEnv says whether call reads a variable: through utils or os, or with
// one of reader's methods.
func readsEnv(call *ast.CallExpr, methods map[string]bool) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if pkg, ok := sel.X.(*ast.Ident); ok {
		switch {
		case pkg.Name == "utils" && strings.HasPrefix(sel.Sel.Name, "GetEnv"):
			return true
		case pkg.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv"):
			return true
		}
	}
	return methods[sel.Sel.Name]
}

// packageSettings is every variable this package reads: those its source
// names, and those SettingVariables gives a setting each, which
// loadSettingPins reads by the map's values.
func packageSettings(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		files = append(files, f)
	}
	names := envNames(files)
	for _, variable := range SettingVariables {
		if !slices.Contains(names, variable) {
			names = append(names, variable)
		}
	}
	if len(names) == 0 {
		t.Fatal("found no setting read in config's source: the calls that read them have changed, and envNames with them")
	}
	slices.Sort(names)
	return names
}

func TestEnvNamesFindsEachWayOfReading(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"utils.GetEnv", `func f() { _ = utils.GetEnv("ADDR", "x") }`, []string{"ADDR"}},
		{"another of utils' GetEnv helpers", `func f() { _ = utils.GetEnvAsSlice("PROXIES", nil) }`, []string{"PROXIES"}},
		{"os.Getenv and os.LookupEnv", `func f() { _ = os.Getenv("A"); _, _ = os.LookupEnv("B") }`, []string{"A", "B"}},
		{
			"a method of reader, on a value or a pointer",
			`func (r reader) count(key string) int { return 0 }
			func (r *reader) wait(key string) int { return 0 }
			func f(r *reader) { _ = r.count("COUNT"); _ = r.wait("WAIT") }`,
			[]string{"COUNT", "WAIT"},
		},
		{"a constant's value", `const key = "FROM_CONST"; func f() { _ = utils.GetEnv(key, "") }`, []string{"FROM_CONST"}},
		{
			"neither a name passed on in a variable, nor a call that reads nothing",
			`func (r *reader) count(key string) int { return len(utils.GetEnv(key, "")) }
			func f(other string) { _ = strings.ToLower("NOT_READ"); _ = utils.GetEnv(other, "") }`,
			[]string{},
		},
		{
			"a method of another type",
			`func (r *reader) count(key string) int { return 0 }
			type other struct{}
			func (other) size(key string) int { return 0 }
			func f(o other) { _ = o.size("SIZE") }`,
			[]string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := parser.ParseFile(token.NewFileSet(), "src.go", "package config\n"+tt.src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			if got := envNames([]*ast.File{f}); !slices.Equal(got, tt.want) {
				t.Errorf("found %v, want %v", got, tt.want)
			}
		})
	}
}

// envExampleName is a variable .env.example sets, at the start of a line: a
// line commented out sets nothing.
var envExampleName = regexp.MustCompile(`(?m)^([A-Z][A-Z0-9_]*)=`)

// readmeName is a row of the README's configuration table, by the variable
// in its first cell.
var readmeName = regexp.MustCompile("(?m)^\\| `([A-Z][A-Z0-9_]*)` \\|")

// configurationTable is the README's section headed Configuration, up to
// the next heading of its level.
func configurationTable(t *testing.T, readme string) string {
	t.Helper()
	_, section, ok := strings.Cut(readme, "\n## Configuration\n")
	if !ok {
		t.Fatal("the README has no section headed ## Configuration")
	}
	if end := strings.Index(section, "\n## "); end >= 0 {
		section = section[:end]
	}
	return section
}

func TestEverySettingIsDocumented(t *testing.T) {
	read := packageSettings(t)

	docs := []struct {
		name  string
		path  string
		names func(t *testing.T, text string) []string
	}{
		{".env.example", "../.env.example", func(_ *testing.T, text string) []string {
			return submatches(envExampleName, text)
		}},
		{"the README's configuration table", "../README.md", func(t *testing.T, text string) []string {
			return submatches(readmeName, configurationTable(t, text))
		}},
	}

	for _, d := range docs {
		t.Run(d.name, func(t *testing.T) {
			data, err := os.ReadFile(d.path)
			if err != nil {
				t.Fatal(err)
			}
			documented := d.names(t, string(data))
			for _, name := range read {
				if !slices.Contains(documented, name) {
					t.Errorf("config reads %s, which %s does not document", name, d.name)
				}
			}
			for _, name := range documented {
				if !slices.Contains(read, name) {
					t.Errorf("%s documents %s, which config does not read", d.name, name)
				}
			}
			seen := map[string]bool{}
			for _, name := range documented {
				if seen[name] {
					t.Errorf("%s documents %s twice", d.name, name)
				}
				seen[name] = true
			}
		})
	}
}

// submatches is the first group of every match of re in text, in order.
func submatches(re *regexp.Regexp, text string) []string {
	var out []string
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}
