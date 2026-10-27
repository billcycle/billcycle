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

package v1_test

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports"
)

// csvBody is what a CSV file's import answers besides an import file's:
// what it holds, its columns, and where its last dry run sent them.
type csvBody struct {
	Source  string `json:"source"`
	Holds   string `json:"holds"`
	Columns []struct {
		Name  string `json:"name"`
		First string `json:"first"`
		To    string `json:"to"`
	} `json:"columns"`
	Fields []struct {
		Key  string `json:"key"`
		Name string `json:"name"`
	} `json:"fields"`
	Matched  []string `json:"matched"`
	Existing string   `json:"existing"`
	Targets  []string `json:"targets"`
	Result   *struct {
		Updated   int `json:"updated"`
		Unchanged int `json:"unchanged"`
		Skipped   int `json:"skipped"`
	} `json:"result"`
}

// csvOf is the import with id, as a CSV file's page reads it.
func (a *api) csvOf(cookie *http.Cookie, id uint64) csvBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d", importsPath, id), cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[csvBody](a.t, rec)
}

// A CSV file is uploaded saying what it holds, read, and its columns
// matched by their names; its page reads where importing CSV files stands,
// apart from import files.
func TestUploadingACSVFile(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.harborCustomer()
	data := []byte("Company,Email,Fax\nHarbor & Pine Family Dental,billing@harborpine.example,\n")

	expect(t, a.upload(importsPath, sam, "customers.csv", data, map[string]string{"source": "csv"}),
		http.StatusUnprocessableEntity, "validation_failed")
	rec := a.upload(importsPath, sam, "customers.csv", data, map[string]string{"source": "csv", "holds": "customers"})
	expect(t, rec, http.StatusCreated, "")
	up := decode[importBody](t, rec)
	a.importUntil(sam, up.ID, models.ImportCounted)
	got := a.csvOf(sam, up.ID)
	if got.Source != "csv" || got.Holds != "customers" || len(got.Columns) != 3 || got.Columns[0].To != "name" ||
		got.Columns[0].First != "Harbor & Pine Family Dental" || got.Columns[2].To != "" || got.Fields == nil ||
		got.Matched == nil || got.Existing != "" || len(got.Targets) != 17 || got.Targets[0] != "name" {
		t.Fatalf("counted: %+v", got)
	}

	rec = a.do(request{method: http.MethodGet, path: importsPath + "?source=csv", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if st := decode[importsBody](t, rec); st.Current == nil || st.Current.ID != up.ID {
		t.Fatalf("the CSV files' standing: %+v", st)
	}
	if st := a.importsStanding(sam); st.Current != nil {
		t.Fatalf("the import files' standing: %+v", st)
	}

	dryRuns := fmt.Sprintf("%s/%d/dry-runs", importsPath, up.ID)
	expect(t, a.do(request{method: http.MethodPost, path: dryRuns, cookie: sam,
		body: map[string]any{"columns": []string{"name", "", ""}}}), http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: dryRuns, cookie: sam,
		body: map[string]any{"columns": []string{"name", "email", ""}, "existing": "update"}}), http.StatusOK, "")
	a.importUntil(sam, up.ID, models.ImportReady)
	if got := a.csvOf(sam, up.ID); !slices.Equal(got.Matched, []string{"name", "email", ""}) ||
		got.Existing != "update" || got.Result.Updated != 1 || got.Result.Unchanged != 0 || got.Result.Skipped != 0 {
		t.Fatalf("ready: %+v", got)
	}
}

// A CSV file of customers may fill in the custom fields on customers: the
// page is sent each, by its key and name, and a column named as one goes to
// it.
func TestACSVFileGoesToCustomFields(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	fields := a.addFields(sam, map[string]any{"on": "customer", "kind": "yes_no", "name": "PO required"},
		map[string]any{"on": "invoice", "kind": "text", "name": "PO number"})
	var required customFieldBody
	for _, f := range fields.Items {
		if f.Name == "PO required" {
			required = f
		}
	}
	key := fmt.Sprintf("field:%d", required.ID)
	data := []byte("Company,Email,PO required\nHarbor & Pine Family Dental,billing@harborpine.example,yes\n")

	rec := a.upload(importsPath, sam, "customers.csv", data, map[string]string{"source": "csv", "holds": "customers"})
	expect(t, rec, http.StatusCreated, "")
	up := decode[importBody](t, rec)
	a.importUntil(sam, up.ID, models.ImportCounted)
	got := a.csvOf(sam, up.ID)
	if required.ID == 0 || len(got.Fields) != 1 || got.Fields[0].Key != key || got.Fields[0].Name != "PO required" ||
		len(got.Columns) != 3 || got.Columns[2].To != key || got.Columns[2].First != "yes" {
		t.Fatalf("counted with a field on customers, %s: %+v", key, got)
	}
}

// A CSV file that cannot be read is not counted: its import stops with its
// problems, each naming the file and the line it is on.
func TestACSVFileThatCannotBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	data := []byte("Company,Email\nHarbor & Pine Family Dental,billing@harborpine.example,Ledyard\n")

	rec := a.upload(importsPath, sam, "customers.csv", data, map[string]string{"source": "csv", "holds": "customers"})
	expect(t, rec, http.StatusCreated, "")
	got := a.importUntil(sam, decode[importBody](t, rec).ID, models.ImportProblems)
	if got.Result == nil || len(got.Result.Problems) != 1 || got.Result.MoreProblems != 0 {
		t.Fatalf("stopped with %+v", got.Result)
	}
	if p := got.Result.Problems[0]; p.File != "customers.csv" || p.Line != 2 || p.ID != "" ||
		p.Text != "this row has 3 values, and the first row names 2 columns." {
		t.Errorf("the problem is %+v", p)
	}
}

// Each kind a CSV file may hold has a sample to download, under its name,
// for whoever may import.
func TestDownloadingTheCSVSamples(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	for _, kind := range imports.CSVKinds {
		t.Run(kind, func(t *testing.T) {
			name := kind + ".csv"
			want, ok := imports.CSVSample(name)
			rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/import-samples/" + name, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			if !ok || len(want) == 0 || !bytes.Equal(rec.Body.Bytes(), want) ||
				rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
				rec.Header().Get("Content-Disposition") != `attachment; filename="`+name+`"; filename*=UTF-8''`+name {
				t.Errorf("%s came as %s, %q, %d bytes", name, rec.Header().Get("Content-Type"),
					rec.Header().Get("Content-Disposition"), rec.Body.Len())
			}
		})
	}
}
