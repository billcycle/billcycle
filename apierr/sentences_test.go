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

package apierr

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

// Whatever the server tells people is told in their own language, from the
// catalogs in words/. A catalog holds each sentence by what the code writes,
// so a sentence nobody could write down beforehand, being put together as
// the server runs, could never be told in another.
func TestEverySentenceIsWrittenDown(t *testing.T) {
	code := readCode(t, "..")
	if len(code.sentences) < 1000 {
		t.Fatalf("only %d sentences found: the test reads no code", len(code.sentences))
	}
	for _, at := range code.unread {
		t.Errorf("%s says something put together there: write it as a format, or as a Phrase", at)
	}
}

// Every language BillCycle writes in has a catalog, whose sentences are ones
// the code says, with the same values in them. One the code says that a
// catalog has not got yet is told in English meanwhile, and is no failure:
// go test ./apierr -run TestTheCatalogs -v lists them.
func TestTheCatalogs(t *testing.T) {
	said := map[string]string{}
	for _, s := range readCode(t, "..").sentences {
		if hasWords(s.format) && !inEnglish(s.at) {
			said[s.format] = s.at.String()
		}
	}
	for _, lang := range utils.Languages()[1:] {
		t.Run(lang, func(t *testing.T) {
			words := catalogs[lang]
			if words == nil {
				t.Fatalf("there is no words/%s.json", lang)
			}
			for format, told := range words {
				if _, ok := said[format]; !ok {
					t.Errorf("%q is a sentence the code no longer says", format)
				}
				if got, want := values(told), values(format); !slices.Equal(got, want) {
					t.Errorf("%q is filled in with %v, want %v: number them where they move, as in %%[2]s", told, got, want)
				}
				if strings.TrimSpace(told) == "" {
					t.Errorf("%q is told as nothing", format)
				}
			}
			for format, at := range said {
				if _, ok := words[format]; !ok {
					t.Logf("not in %s yet: %q (%s)", lang, format, at)
				}
			}
		})
	}
}

// values are which of its values format is filled in with and as what, in
// their order: "1s" and "2d".
func values(format string) []string {
	out, next := []string{}, 1
	for _, m := range verb.FindAllStringSubmatch(format, -1) {
		if m[2] == "%" {
			continue
		}
		if m[1] != "" {
			next = int(m[1][0] - '0')
		}
		out = append(out, fmt.Sprint(next, m[2]))
		next++
	}
	slices.Sort(out)
	return out
}

// module is this module's path, which its packages' begin with.
const module = "github.com/billcycle/billcycle"

// sentence is one a person may be told in their own language: the format, or
// the Phrase, as the code writes it, and where.
type sentence struct {
	format string
	at     token.Position
}

// spoken is every sentence the code can say.
type spoken struct {
	sentences []sentence
	// unread are the places that say something made as the server runs, which
	// no catalog could hold.
	unread []string
}

// quiet are the directories, by name, that word nothing for a reader of
// another language: the interface has catalogs of its own, and what the rest
// say is for developers and for programs.
var quiet = []string{"frontend", "testsupport", "build", "docs", "dev", "devpaypal", "metrics", "ui"}

// inEnglish reports whether what the file at says is told in English to
// everybody. What an import file's records are refused for names its fields,
// and is written as the format's documentation is; a CSV file's rows are
// not among them, as anybody may export one from a spreadsheet.
func inEnglish(at token.Position) bool {
	dir, file := filepath.Split(filepath.ToSlash(at.Filename))
	switch {
	case strings.HasSuffix(dir, "/services/imports/importfile/"):
		return true
	case !strings.HasSuffix(dir, "/services/imports/"):
		return false
	}
	return !strings.HasPrefix(file, "csv") &&
		!slices.Contains([]string{"direct.go", "invite.go", "run.go", "service.go", "stage.go", "undo.go", "view.go"}, file)
}

// reader reads the code for what it says, package by package, each as
// another imports it. Packages that are not this module's are taken as empty
// ones: what they are is no part of what is said, and the errors that makes
// are passed over.
type reader struct {
	t      *testing.T
	fset   *token.FileSet
	root   string
	loaded map[string]*types.Package
	out    spoken
}

// readCode is what the code under root says.
func readCode(t *testing.T, root string) spoken {
	t.Helper()
	r := &reader{t: t, fset: token.NewFileSet(), root: root, loaded: map[string]*types.Package{}}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || p == root {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") || slices.Contains(quiet, d.Name()) {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		_, err = r.Import(module + "/" + filepath.ToSlash(rel))
		return err
	})
	if err != nil {
		t.Fatalf("read the code: %v", err)
	}
	return r.out
}

// Import is the package at p, read for what it says as it is loaded.
func (r *reader) Import(p string) (*types.Package, error) {
	if pkg := r.loaded[p]; pkg != nil {
		return pkg, nil
	}
	rel, ours := strings.CutPrefix(p, module+"/")
	if !ours {
		pkg := types.NewPackage(p, path.Base(p))
		pkg.MarkComplete()
		r.loaded[p] = pkg
		return pkg, nil
	}
	names, err := filepath.Glob(filepath.Join(r.root, filepath.FromSlash(rel), "*.go"))
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(r.fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	cfg := types.Config{Importer: r, Error: func(error) {}}
	pkg, _ := cfg.Check(p, r.fset, files, info)
	r.loaded[p] = pkg
	if slices.ContainsFunc(strings.Split(rel, "/"), func(dir string) bool { return slices.Contains(quiet, dir) }) {
		return pkg, nil
	}
	for _, f := range files {
		r.read(f, info)
	}
	return pkg, nil
}

// read notes what f says: each constant that is a Phrase, whatever makes it
// one, and each format given to something that fills one in, as fmt.Sprintf
// does (func(format string, args ...any)), which every way of refusing does,
// whatever its name. A request no program of BillCycle's makes (BadRequest)
// is refused in English, for whoever wrote the program that made it.
func (r *reader) read(f *ast.File, info *types.Info) {
	ast.Inspect(f, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if tv := info.Types[e]; tv.Value != nil && isPhrase(tv.Type) {
			r.say(e, constant.StringVal(tv.Value))
			return false
		}
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return true
		}
		at, ok := formatAt(info.Types[call.Fun].Type)
		if !ok || at >= len(call.Args) || toPrograms(call.Fun) {
			return true
		}
		arg := ast.Unparen(call.Args[at])
		switch given := info.Types[arg].Value; {
		case given != nil:
			r.say(arg, constant.StringVal(given))
		case passedOn(arg, info) || inEnglish(r.fset.Position(arg.Pos())):
		default:
			r.out.unread = append(r.out.unread, r.fset.Position(arg.Pos()).String())
		}
		return true
	})
}

// say notes format, said at e.
func (r *reader) say(e ast.Expr, format string) {
	if format != "" {
		r.out.sentences = append(r.out.sentences, sentence{format: format, at: r.fset.Position(e.Pos())})
	}
}

// toPrograms reports whether fun is BadRequest.
func toPrograms(fun ast.Expr) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "BadRequest"
}

// isPhrase reports whether typ is Phrase.
func isPhrase(typ types.Type) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	return ok && named.Obj().Name() == "Phrase" && named.Obj().Pkg() != nil &&
		named.Obj().Pkg().Path() == module+"/apierr"
}

// formatAt is which argument of what typ calls is a format, and whether one
// is: the string named format just before what fills it in.
func formatAt(typ types.Type) (int, bool) {
	if typ == nil {
		return 0, false
	}
	fn, ok := typ.Underlying().(*types.Signature)
	if !ok || !fn.Variadic() || fn.Params().Len() < 2 {
		return 0, false
	}
	at := fn.Params().Len() - 2
	return at, fn.Params().At(at).Name() == "format"
}

// passedOn reports whether arg is a format read where it was first given: a
// parameter named so, or a Phrase.
func passedOn(arg ast.Expr, info *types.Info) bool {
	switch arg := arg.(type) {
	case *ast.Ident:
		return arg.Name == "format"
	case *ast.SelectorExpr:
		return arg.Sel.Name == "format"
	case *ast.CallExpr:
		return len(arg.Args) == 1 && info.Types[arg.Fun].IsType() && isPhrase(info.Types[arg.Args[0]].Type)
	}
	return false
}
