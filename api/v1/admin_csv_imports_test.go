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
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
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
		got.Matched == nil || got.Existing != "" {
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
