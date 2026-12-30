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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// importBody is an import as the page follows it, as far as the tests read
// it.
type importBody struct {
	ID       uint64 `json:"id"`
	Status   string `json:"status"`
	Progress struct {
		Phase string `json:"phase"`
		Done  int64  `json:"done"`
		Total int64  `json:"total"`
	} `json:"progress"`
	FileName  string     `json:"file_name"`
	WrittenBy string     `json:"written_by"`
	WrittenAt *time.Time `json:"written_at"`
	Found     []struct {
		Kind   string   `json:"kind"`
		Count  int      `json:"count"`
		Needs  []string `json:"needs"`
		First  string   `json:"first"`
		Last   string   `json:"last"`
		Linked int      `json:"linked"`
		Logins int      `json:"logins"`
	} `json:"found"`
	Leave      []string `json:"leave"`
	LeaveLinks bool     `json:"leave_links"`
	Invite     bool     `json:"invite"`
	Result     *struct {
		Problems []struct {
			File string `json:"file"`
			Line int    `json:"line"`
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"problems"`
		MoreProblems int `json:"more_problems"`
		Warnings     []struct {
			Code  string `json:"code"`
			Count int    `json:"count"`
		} `json:"warnings"`
		Open []struct {
			Currency    string `json:"currency"`
			Outstanding int64  `json:"outstanding"`
			Count       int    `json:"count"`
		} `json:"open"`
		Brought []struct {
			Kind  string `json:"kind"`
			Count int    `json:"count"`
		} `json:"brought"`
		Invited    int `json:"invited"`
		NotInvited int `json:"not_invited"`
	} `json:"result"`
	DryRunKey  string `json:"dry_run_key"`
	DryRunBy   string `json:"dry_run_by"`
	StartedBy  string `json:"started_by"`
	ImportedBy string `json:"imported_by"`
	TookMs     *int64 `json:"took_ms"`
	UndoneBy   string `json:"undone_by"`
	Problem    string `json:"problem"`
	Refusal    string `json:"refusal"`
	Bound      string `json:"bound"`
}

// importsBody is where importing stands, as the overview reads it.
type importsBody struct {
	Current *importBody `json:"current"`
	DryRun  *importBody `json:"dry_run"`
	Last    *importBody `json:"last"`
}

const importsPath = "/api/v1/admin/imports"

// runImports makes the runs the imports are asked for, in the background,
// as main does, until the test ends.
func (a *api) runImports() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.imports.Run(ctx)
	}()
	a.t.Cleanup(func() {
		cancel()
		<-done
	})
}

// importOf is the import with id, as cookie's page asks for it.
func (a *api) importOf(cookie *http.Cookie, id uint64) importBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d", importsPath, id), cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[importBody](a.t, rec)
}

// importUntil asks for the import with id as the page does, until it is in
// status, which it must come to within five minutes, as an export must.
func (a *api) importUntil(cookie *http.Cookie, id uint64, status string) importBody {
	a.t.Helper()
	for deadline := time.Now().Add(5 * time.Minute); ; {
		got := a.importOf(cookie, id)
		if got.Status == status {
			return got
		}
		if time.Now().After(deadline) {
			a.t.Fatalf("the import is %s (%s), want %s", got.Status, got.Problem, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// importsStanding is where importing stands, as cookie's overview asks.
func (a *api) importsStanding(cookie *http.Cookie) importsBody {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: importsPath, cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[importsBody](a.t, rec)
}

// An import file goes through Settings › Data's steps: uploaded and read,
// its dry run, the import, and its undo, each in the background, which the
// page follows; and the overview says where each leaves it.
func TestImportingAFile(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()

	if st := a.importsStanding(sam); st.Current != nil || st.DryRun != nil || st.Last != nil {
		t.Fatalf("before any upload: %+v", st)
	}

	// The sample is there to download, under its name.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/import-samples/billcycle-import.zip", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/zip" || !bytes.Equal(rec.Body.Bytes(), imports.Sample()) ||
		rec.Header().Get("Content-Disposition") !=
			`attachment; filename="billcycle-import.zip"; filename*=UTF-8''billcycle-import.zip` {
		t.Errorf("the sample came as %s, %q, %d bytes", rec.Header().Get("Content-Type"),
			rec.Header().Get("Content-Disposition"), rec.Body.Len())
	}

	rec = a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
	expect(t, rec, http.StatusCreated, "")
	up := decode[importBody](t, rec)
	if up.ID == 0 || up.FileName != "billcycle-import.zip" || up.StartedBy != "Sam Ortiz" || up.Result != nil ||
		len(up.Found) != 0 || up.Leave == nil {
		t.Fatalf("uploaded: %+v", up)
	}
	counted := a.importUntil(sam, up.ID, models.ImportCounted)
	if len(counted.Found) != len(importfile.Kinds()) || counted.Found[1].Kind != "invoices" ||
		counted.Found[1].Count != 20 || counted.Found[1].First != "INV-2025-0418" || counted.Found[1].Linked != 4 ||
		counted.Found[0].Linked != 0 ||
		!slices.Equal(counted.Found[2].Needs, []string{"customers", "invoices"}) ||
		counted.Found[0].Needs == nil || counted.WrittenBy == "" || counted.WrittenAt == nil {
		t.Fatalf("counted: %+v", counted)
	}
	if st := a.importsStanding(sam); st.Current == nil || st.Current.ID != up.ID || st.DryRun != nil || st.Last != nil {
		t.Fatalf("counted, the overview says %+v", st)
	}

	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/dry-runs", importsPath, up.ID), cookie: sam,
		body: map[string]any{"leave": []string{}}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[importBody](t, rec).Status; got == models.ImportCounted {
		t.Errorf("asked for, the dry run is %s", got)
	}
	ready := a.importUntil(sam, up.ID, models.ImportReady)
	if ready.DryRunKey == "" || ready.DryRunBy != "Sam Ortiz" || ready.Result == nil || ready.LeaveLinks ||
		len(ready.Result.Problems) != 0 || len(ready.Result.Brought) != len(importfile.Kinds()) ||
		len(ready.Result.Warnings) == 0 ||
		len(ready.Result.Open) != 1 || ready.Result.Open[0].Outstanding != 923665 || ready.Bound != "" {
		t.Fatalf("ready: %+v", ready)
	}
	if n := a.rows(&models.Customer{}); n != 0 {
		t.Fatalf("the dry run left %d customers", n)
	}

	runs := fmt.Sprintf("%s/%d/runs", importsPath, up.ID)
	expect(t, a.do(request{method: http.MethodPost, path: runs, cookie: sam, body: map[string]string{"key": "earlier"}}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodPost, path: runs, cookie: sam,
		body: map[string]string{"key": ready.DryRunKey}}), http.StatusOK, "")
	done := a.importUntil(sam, up.ID, models.ImportImported)
	if done.ImportedBy != "Sam Ortiz" || done.TookMs == nil || done.Refusal != "" || done.Result == nil ||
		len(done.Result.Brought) != len(importfile.Kinds()) {
		t.Fatalf("imported: %+v", done)
	}
	if n := a.rows(&models.Customer{}); n != 8 {
		t.Fatalf("imported %d customers", n)
	}
	if n := a.rows(&models.EarlierLink{}); n != 8 {
		t.Fatalf("kept %d earlier links", n)
	}
	if st := a.importsStanding(sam); st.Current != nil || st.DryRun == nil || st.Last == nil || st.Last.ID != up.ID ||
		st.Last.Status != models.ImportImported {
		t.Fatalf("imported, the overview says %+v", st)
	}

	// An import file goes only into an empty BillCycle.
	expect(t, a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"}),
		http.StatusConflict, "conflict")

	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/reversals", importsPath, up.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[importBody](t, rec).Status; got != models.ImportUndoing && got != models.ImportUndone {
		t.Errorf("asked for, the undo is %s", got)
	}
	undone := a.importUntil(sam, up.ID, models.ImportUndone)
	if undone.UndoneBy != "Sam Ortiz" {
		t.Errorf("undone: %+v", undone)
	}
	if n := a.rows(&models.Customer{}); n != 0 {
		t.Fatalf("the undo left %d customers", n)
	}
	if st := a.importsStanding(sam); st.Current != nil || st.Last == nil || st.Last.Status != models.ImportUndone {
		t.Fatalf("undone, the overview says %+v", st)
	}
}

// A dry run that leaves the earlier links out says so, and the import that
// follows it keeps none.
func TestImportingWithoutTheEarlierLinks(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	rec := a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
	expect(t, rec, http.StatusCreated, "")
	id := decode[importBody](t, rec).ID
	a.importUntil(sam, id, models.ImportCounted)
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/dry-runs", importsPath, id), cookie: sam,
		body: map[string]any{"leave": []string{}, "leave_links": true}}), http.StatusOK, "")
	ready := a.importUntil(sam, id, models.ImportReady)
	if !ready.LeaveLinks {
		t.Fatalf("ready: %+v", ready)
	}
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/runs", importsPath, id), cookie: sam,
		body: map[string]string{"key": ready.DryRunKey}}), http.StatusOK, "")
	if done := a.importUntil(sam, id, models.ImportImported); !done.LeaveLinks {
		t.Errorf("imported: %+v", done)
	}
	if n := a.rows(&models.EarlierLink{}); n != 0 {
		t.Errorf("kept %d earlier links", n)
	}
}

// The people who had a login are invited as the import ends when its dry
// run was of inviting them, which counts them and sends nothing; and then
// the import can no longer be undone.
func TestImportingAndInviting(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	rec := a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
	expect(t, rec, http.StatusCreated, "")
	id := decode[importBody](t, rec).ID
	counted := a.importUntil(sam, id, models.ImportCounted)
	if f := counted.Found[0]; f.Kind != "customers" || f.Logins != 5 || counted.Invite {
		t.Fatalf("counted: %+v", counted)
	}
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/dry-runs", importsPath, id), cookie: sam,
		body: map[string]any{"leave": []string{}, "invite": true}}), http.StatusOK, "")
	ready := a.importUntil(sam, id, models.ImportReady)
	counts := map[string]int{}
	for _, w := range ready.Result.Warnings {
		counts[w.Code] = w.Count
	}
	if !ready.Invite || counts["invitations"] != 5 || a.rows(&models.SignInLink{}) != 0 {
		t.Fatalf("ready: %+v", ready)
	}
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/runs", importsPath, id), cookie: sam,
		body: map[string]string{"key": ready.DryRunKey}}), http.StatusOK, "")
	done := a.importUntil(sam, id, models.ImportImported)
	if done.Result.Invited != 5 || done.Result.NotInvited != 0 ||
		done.Refusal != "the people who had a login have been invited to the portal" {
		t.Errorf("imported: %+v", done)
	}
	if n := a.rows(&models.SignInLink{}); n != 5 {
		t.Errorf("%d invitations", n)
	}
	rec = a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/reversals", importsPath, id), cookie: sam})
	expect(t, rec, http.StatusConflict, "conflict")
	if got := decode[errorBody](t, rec).Error; got !=
		"Undo is no longer possible: the people who had a login have been invited to the portal." {
		t.Errorf("undo: %q", got)
	}
}

// Who may not import is refused, as is what cannot be done to an import as
// it stands, each with its code.
func TestImportsRefuse(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lee", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sam", samPassword, computerUA)
	lee := a.signIn("lee", leePassword, computerUA)

	// Importing is the Admins'.
	expect(t, a.do(request{method: http.MethodGet, path: importsPath, cookie: lee}), http.StatusForbidden, "forbidden")
	expect(t, a.upload(importsPath, lee, "billcycle-import.zip", imports.Sample(), nil), http.StatusForbidden,
		"forbidden")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/import-samples/billcycle-import.zip",
		cookie: lee}), http.StatusForbidden, "forbidden")

	// The runner is not started, so the upload stays counting.
	rec := a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
	expect(t, rec, http.StatusCreated, "")
	id := decode[importBody](t, rec).ID
	path := fmt.Sprintf("%s/%d", importsPath, id)

	tests := []struct {
		name         string
		method, path string
		body         any
		status       int
		code         string
	}{
		{"an import by no number", http.MethodGet, importsPath + "/first", nil, http.StatusBadRequest, "bad_request"},
		{"an import there is not", http.MethodGet, importsPath + "/99", nil, http.StatusNotFound, "not_found"},
		{"a sample there is not", http.MethodGet, "/api/v1/admin/import-samples/quotes.csv", nil,
			http.StatusNotFound, "not_found"},
		{"a dry run as the file is read", http.MethodPost, path + "/dry-runs", map[string]any{}, http.StatusConflict,
			"conflict"},
		{"a dry run of no import", http.MethodPost, importsPath + "/first/dry-runs", map[string]any{},
			http.StatusBadRequest, "bad_request"},
		{"a dry run's choices not a list", http.MethodPost, path + "/dry-runs", map[string]any{"leave": "payments"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"an import before its dry run", http.MethodPost, path + "/runs", map[string]string{"key": ""},
			http.StatusConflict, "conflict"},
		{"an import of no import", http.MethodPost, importsPath + "/first/runs", map[string]string{},
			http.StatusBadRequest, "bad_request"},
		{"a key not text", http.MethodPost, path + "/runs", map[string]int{"key": 7}, http.StatusUnprocessableEntity,
			"validation_failed"},
		{"an undo of an import not imported", http.MethodPost, path + "/reversals", nil, http.StatusConflict,
			"conflict"},
		{"an undo of no import", http.MethodPost, importsPath + "/first/reversals", nil, http.StatusBadRequest,
			"bad_request"},
		{"cancelling no import", http.MethodDelete, importsPath + "/first", nil, http.StatusBadRequest,
			"bad_request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: tt.method, path: tt.path, body: tt.body, cookie: sam}), tt.status, tt.code)
		})
	}

	t.Run("an upload of no file, or from nowhere BillCycle reads", func(t *testing.T) {
		expect(t, a.do(request{method: http.MethodPost, path: importsPath, cookie: sam}), http.StatusBadRequest,
			"bad_request")
		expect(t, a.upload(importsPath, sam, "customers.csv", []byte("name"), map[string]string{"source": "spreadsheet"}),
			http.StatusUnprocessableEntity, "validation_failed")
	})

	t.Run("leaving out a kind the file does not hold", func(t *testing.T) {
		a.runImports()
		a.importUntil(sam, id, models.ImportCounted)
		expect(t, a.do(request{method: http.MethodPost, path: path + "/dry-runs", cookie: sam,
			body: map[string]any{"leave": []string{"expenses"}}}), http.StatusUnprocessableEntity, "validation_failed")
	})

	t.Run("cancelling", func(t *testing.T) {
		expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: sam}), http.StatusNoContent, "")
		if got := a.importOf(sam, id); got.Status != models.ImportCancelled {
			t.Errorf("cancelled, the import is %s", got.Status)
		}
		expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: sam}), http.StatusConflict, "conflict")
	})

	// Fifteen minutes on, the password is asked for again before a file is
	// uploaded or an import undone, and not to read them.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"}),
		http.StatusForbidden, "recent_sign_in_required")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/reversals", cookie: sam}), http.StatusForbidden,
		"recent_sign_in_required")
	expect(t, a.do(request{method: http.MethodGet, path: importsPath, cookie: sam}), http.StatusOK, "")
}

// What the database fails is a 500, whichever endpoint meets it.
func TestImportsFail(t *testing.T) {
	tests := []struct {
		name string
		// request is the request that meets the failure, to the import
		// uploaded.
		request func(path string) request
		fault   testsupport.Fault
	}{
		{"reading the overview", func(string) request {
			return request{method: http.MethodGet, path: importsPath}
		}, testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"reading an import", func(path string) request {
			return request{method: http.MethodGet, path: path}
		}, testsupport.Fault{Op: testsupport.Query, Table: "imports"}},
		{"cancelling", func(path string) request {
			return request{method: http.MethodDelete, path: path}
		}, testsupport.Fault{Op: testsupport.Update, Table: "imports"}},
		{"answering a dry run asked for", func(path string) request {
			return request{method: http.MethodPost, path: path + "/dry-runs", body: map[string]any{}}
		}, testsupport.Fault{Op: testsupport.Query, Table: "imports", After: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
			sam := a.signIn("sam", samPassword, computerUA)
			rec := a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
			expect(t, rec, http.StatusCreated, "")
			id := decode[importBody](t, rec).ID
			// The file is read as the runner would, for a dry run to be asked.
			if err := a.imports.Count(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			// Elsewhere than on SQLite, the overview, staging and the
			// runs asked for first look for runs stopped with their
			// server, by one read of the imports.
			fault := tt.fault
			if fault.After > 0 && !db.SingleWriter(a.db) {
				fault.After++
			}
			testsupport.Fail(t, a.db, fault)
			req := tt.request(fmt.Sprintf("%s/%d", importsPath, id))
			req.cookie = sam
			failed(t, a.do(req))
		})
	}
	t.Run("staging the file", func(t *testing.T) {
		a := newAPI(t, "http://localhost:8080")
		a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
		sam := a.signIn("sam", samPassword, computerUA)
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Create, Table: "file_parts"})
		failed(t, a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), nil))
	})
	t.Run("answering the file staged", func(t *testing.T) {
		a := newAPI(t, "http://localhost:8080")
		a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
		sam := a.signIn("sam", samPassword, computerUA)
		// Staging reads the imports twice, for one running and for those
		// it gives up, and the answer reads the import kept; elsewhere
		// than on SQLite, it first looks for runs stopped with their
		// server, by one read more.
		after := 2
		if !db.SingleWriter(a.db) {
			after++
		}
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "imports", After: after})
		failed(t, a.upload(importsPath, sam, "billcycle-import.zip", imports.Sample(), nil))
	})
}

// slowly sends a form holding data as its file, named name, with fields
// beside it, to srv's path as cookie's: half of it at once, and the rest a
// second later, as a large file on a slow line arrives. It answers the
// status the server answered with, or the error that ended the request.
func slowly(t *testing.T, srv *httptest.Server, path string, cookie *http.Cookie, name string, data []byte,
	fields map[string]string) (int, error) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := w.CreateFormFile("file", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	form := b.Bytes()
	pr, pw := io.Pipe()
	go func() {
		// A write the server no longer reads fails, as the client closes
		// the body it sends once the request has ended.
		if _, err := pw.Write(form[:len(form)/2]); err != nil {
			return
		}
		<-time.After(time.Second)
		_, _ = pw.Write(form[len(form)/2:])
		_ = pw.Close()
	}()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, pr)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(cookie)
	res, err := srv.Client().Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	return res.StatusCode, nil
}

// The server gives every request a few seconds to arrive, and its answer a
// few seconds from then, which an import file of 64 MB on a slow line
// outlasts, so its upload moves both deadlines: sent slowly, a logo is cut
// short, and an import file is taken and answered.
func TestAnUploadHasTimeToArrive(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	srv := httptest.NewUnstartedServer(a.r)
	srv.Config.ReadTimeout = 300 * time.Millisecond
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)

	if status, err := slowly(t, srv, "/api/v1/admin/settings/branding/files", sam, "logo.png", pngOf(t, 600, 120),
		map[string]string{"purpose": "logo"}); err == nil && status == http.StatusCreated {
		t.Fatal("a logo sent slowly was taken: the server's deadline did not hold")
	}
	status, err := slowly(t, srv, importsPath, sam, "billcycle-import.zip", imports.Sample(),
		map[string]string{"source": "file"})
	if err != nil || status != http.StatusCreated {
		t.Fatalf("an import file sent slowly: %d (%v)", status, err)
	}
}

// importSample imports the sample file through the API, as cookie's page
// does, with the runner started: uploaded, read, its dry run, and Import
// now.
func (a *api) importSample(cookie *http.Cookie) importBody {
	a.t.Helper()
	rec := a.upload(importsPath, cookie, "billcycle-import.zip", imports.Sample(), map[string]string{"source": "file"})
	expect(a.t, rec, http.StatusCreated, "")
	id := decode[importBody](a.t, rec).ID
	a.importUntil(cookie, id, models.ImportCounted)
	expect(a.t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/dry-runs", importsPath, id),
		cookie: cookie, body: map[string]any{}}), http.StatusOK, "")
	ready := a.importUntil(cookie, id, models.ImportReady)
	expect(a.t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("%s/%d/runs", importsPath, id), cookie: cookie,
		body: map[string]string{"key": ready.DryRunKey}}), http.StatusOK, "")
	return a.importUntil(cookie, id, models.ImportImported)
}

// An imported invoice is the business's as one sent from BillCycle is: the
// PDF of each sent one is drawn, and one still owed is paid online, once a
// provider takes payments, by whoever has a link staff made for it, and in
// the portal.
func TestImportedInvoices(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.importSample(sam)

	var sent []models.Invoice
	if err := a.db.Where("status <> ?", models.InvoiceDraft).Order("id").Find(&sent).Error; err != nil {
		t.Fatal(err)
	}
	if len(sent) != 19 {
		t.Fatalf("%d invoices sent, want 19", len(sent))
	}
	for _, inv := range sent {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + *inv.Number + "/pdf", cookie: sam})
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("%s's PDF: %d %s", *inv.Number, rec.Code, rec.Header().Get("Content-Type"))
		}
	}

	// It never had a link, which its page says rather than that its links
	// ran out: staff make one, and whoever has it pays.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/INV-2026-0010", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		StaffLink string `json:"staff_link"`
		Linked    bool   `json:"linked"`
	}](t, rec); got.StaffLink != "" || got.Linked {
		t.Errorf("an imported invoice's link %q, linked %v, want none ever", got.StaffLink, got.Linked)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/INV-2026-0010/link", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	token := tokenOf(t, decode[struct {
		StaffLink string `json:"staff_link"`
	}](t, rec).StaffLink)
	opened := a.opened(token)
	if p := opened.Pay; p == nil || p.Provider != "dev" || p.Owed != 114230 || !slices.Contains(p.Methods, models.MethodCard) {
		t.Fatalf("its link offers %+v", opened.Pay)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/links/" + token + "/payments",
		body: payingByLink(114230, cardPays)})
	expect(t, rec, http.StatusCreated, "")
	if got := a.opened(token); got.Status != models.InvoicePaid {
		t.Errorf("paid by its link, it is %s", got.Status)
	}

	// Its customer's people sign in to the portal, where the open invoices
	// are there to pay.
	var hp models.Customer
	if err := a.db.Where("name = ?", "Harbor & Pine Dental").Take(&hp).Error; err != nil {
		t.Fatal(err)
	}
	dana := a.portalSignIn(hp)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/pay", cookie: dana})
	expect(t, rec, http.StatusOK, "")
	pay := decode[payBody](t, rec)
	if !pay.Ready || len(pay.Invoices) != 1 || pay.Invoices[0].Number != "INV-2026-0013" || pay.Owed != 160410 {
		t.Fatalf("the portal offers %+v", pay)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/payments", cookie: dana,
		body: paying("INV-2026-0013", cardPays)}), http.StatusCreated, "")
	var paid models.Invoice
	if err := a.db.Where("number = ?", "INV-2026-0013").Take(&paid).Error; err != nil || paid.Status != models.InvoicePaid {
		t.Errorf("paid in the portal, it is %s (%v)", paid.Status, err)
	}
}

// An imported invoice or quote shows the fields it kept as one sent from
// BillCycle does, each where its settings say: staff's page every one, the
// portal's those in the portal, and the PDF those on the PDF, which the
// documents' own tests read from what was kept. A field made by hand before
// the import is kept with them as sending them would have: a yes-or-no one
// on invoices, on the PDF alone, says no on each.
func TestImportedFields(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.addFields(sam, map[string]any{"on": "invoice", "kind": "yes_no", "name": "Signed off", "on_pdf": true})
	a.runImports()
	a.importSample(sam)
	var hp models.Customer
	if err := a.db.Where("name = ?", "Harbor & Pine Dental").Take(&hp).Error; err != nil {
		t.Fatal(err)
	}
	dana := a.portalSignIn(hp)

	// Harbor & Pine's Services, several of a list, is on the PDF and in the
	// portal; its Account manager, one of a list, and Contract renews, a
	// date, are staff's alone, so neither is kept.
	const services = " Services=[Managed IT Website care];"
	for _, tc := range []struct {
		name   string
		path   string
		cookie *http.Cookie
		want   string
	}{
		{"an invoice, to staff", "/api/v1/admin/invoices/INV-2026-0013", sam,
			"Signed off=no; PO number=HP-2026-12; Site visits=1; |" + services},
		{"an invoice, in the portal", "/api/v1/portal/invoices/INV-2026-0013", dana,
			"PO number=HP-2026-12; Site visits=1; |" + services},
		{"a quote, to staff", "/api/v1/admin/quotes/QUO-2026-0007", sam, "Wanted by=2026-12-19; |" + services},
		{"a quote, in the portal", "/api/v1/portal/quotes/QUO-2026-0007", dana, "Wanted by=2026-12-19; |" + services},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: tc.path, cookie: tc.cookie})
			expect(t, rec, http.StatusOK, "")
			if got := decode[keptFieldsBody](t, rec).said(); got != tc.want {
				t.Errorf("its page: %s, want %s", got, tc.want)
			}
			rec = a.do(request{method: http.MethodGet, path: tc.path + "/pdf", cookie: tc.cookie})
			if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
				t.Errorf("its PDF: %d", rec.Code)
			}
		})
	}
}

// An imported credit note is the business's as one issued in BillCycle is:
// its page says where its credit went, its PDF is drawn, its customer opens
// it in the portal, and what is left of one is applied to its customer's
// open invoice, or would go back through one of their payments, by hand, as
// an imported payment has no record at a payment provider.
func TestImportedCreditNotes(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.importSample(sam)

	for _, number := range []string{"CN-2026-0001", "CN-2026-0002", "CN-2026-0003"} {
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + number + "/pdf", cookie: sam})
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("%s's PDF: %d %s", number, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	type page struct {
		Status  string `json:"status"`
		Unused  int64  `json:"unused"`
		Invoice string `json:"invoice"`
		Applied []struct {
			Invoice string `json:"invoice"`
			On      string `json:"on"`
			Amount  int64  `json:"amount"`
			How     string `json:"how"`
		} `json:"applied"`
		History []json.RawMessage `json:"history"`
		UseOn   *string           `json:"use_on"`
		Back    *struct {
			Payment struct {
				Number string `json:"number"`
				Online bool   `json:"online"`
			} `json:"payment"`
			Amount int64 `json:"amount"`
		} `json:"back"`
	}
	note := func(number string) page {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[page](t, rec)
	}

	// 100.00 of a 450.00 invoice, applied to it: nothing happened to it in
	// BillCycle, so its history is empty.
	applied := note("CN-2026-0002")
	if applied.Status != models.CreditNoteApplied || applied.Unused != 0 || applied.Invoice != "INV-2026-0016" ||
		len(applied.Applied) != 1 || applied.Applied[0].Invoice != "INV-2026-0016" ||
		applied.Applied[0].Amount != 10000 || applied.Applied[0].On != "2026-12-03" || applied.Applied[0].How != "" ||
		applied.History == nil || len(applied.History) != 0 || applied.UseOn != nil || applied.Back != nil {
		t.Errorf("CN-2026-0002: %+v", applied)
	}
	// Held as credit, it can be applied to the invoice it is for, or go back
	// by hand through the payment that came in last.
	open := note("CN-2026-0003")
	if open.Status != models.CreditNoteOpen || open.Unused != 10550 || open.UseOn == nil ||
		*open.UseOn != "INV-2026-0013" || open.Back == nil || open.Back.Payment.Online || open.Back.Amount != 95000 {
		t.Errorf("CN-2026-0003: %+v", open)
	}
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/credit", cookie: sam,
		body: map[string]any{"invoice": "INV-2026-0013", "amount": 10550}})
	expect(t, rec, http.StatusOK, "")
	if used := note("CN-2026-0003"); used.Status != models.CreditNoteApplied || used.Unused != 0 ||
		len(used.Applied) != 1 || len(used.History) != 1 {
		t.Errorf("CN-2026-0003 once applied: %+v", used)
	}

	// Its customer opens it in the portal.
	var jr models.Customer
	if err := a.db.Where("name = ?", "Juniper Ridge Veterinary").Take(&jr).Error; err != nil {
		t.Fatal(err)
	}
	elena := a.portalSignIn(jr)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/credit-notes/CN-2026-0002/pdf", cookie: elena})
	if rec.Code != http.StatusOK || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Errorf("in the portal, CN-2026-0002's PDF: %d", rec.Code)
	}
}

// The sample's refunds show where BillCycle's own do: on the payments they
// gave back from, and on the credit note whose credit went back; and a
// payment by card the import brought, which BillCycle has no record of at
// the provider, is refunded by hand.
func TestImportedRefunds(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.importSample(sam)

	type refund struct {
		Amount     int64  `json:"amount"`
		Reason     string `json:"reason"`
		Note       string `json:"note"`
		RefundedOn string `json:"refunded_on"`
		RefundedBy string `json:"refunded_by"`
		Invoices   []struct {
			Number string `json:"number"`
			Amount int64  `json:"amount"`
		} `json:"invoices"`
	}
	type payment struct {
		Status     string   `json:"status"`
		Method     string   `json:"method"`
		Refunds    []refund `json:"refunds"`
		Refundable int64    `json:"refundable"`
	}
	pay := func(number string) payment {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/payments/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[payment](t, rec)
	}

	// A credit note's credit given back through the payment that paid the
	// invoice it was for, which came off no invoice.
	kestrel := pay("PAY-2026-0002")
	if kestrel.Status != models.PaymentPartRefunded || kestrel.Refundable != 168000 || len(kestrel.Refunds) != 1 ||
		kestrel.Refunds[0].Amount != 12000 || kestrel.Refunds[0].Reason != models.RefundCreditNote ||
		kestrel.Refunds[0].RefundedOn != "2026-02-06" || len(kestrel.Refunds[0].Invoices) != 0 {
		t.Errorf("PAY-2026-0002: %+v", kestrel)
	}
	// A payment of an invoice billed twice, given back in full off it.
	if twice := pay("PAY-2026-0010"); twice.Status != models.PaymentRefunded || twice.Refundable != 0 ||
		len(twice.Refunds) != 1 || twice.Refunds[0].Reason != models.RefundBilledByMistake ||
		len(twice.Refunds[0].Invoices) != 1 || twice.Refunds[0].Invoices[0].Number != "INV-2026-0015" ||
		twice.Refunds[0].Invoices[0].Amount != 65000 {
		t.Errorf("PAY-2026-0010: %+v", twice)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/credit-notes/CN-2026-0001", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	closed := decode[struct {
		Status  string `json:"status"`
		Unused  int64  `json:"unused"`
		Refunds []struct {
			Amount  int64  `json:"amount"`
			On      string `json:"on"`
			Payment struct {
				Number string `json:"number"`
				Online bool   `json:"online"`
			} `json:"payment"`
		} `json:"refunds"`
	}](t, rec)
	if closed.Status != models.CreditNoteRefunded || closed.Unused != 0 || len(closed.Refunds) != 1 ||
		closed.Refunds[0].Amount != 12000 || closed.Refunds[0].On != "2026-02-06" ||
		closed.Refunds[0].Payment.Number != "PAY-2026-0002" || closed.Refunds[0].Payment.Online {
		t.Errorf("CN-2026-0001: %+v", closed)
	}

	// Bluebird's November payment by card is given back in part by hand:
	// nothing is asked of a payment provider, and the invoice it paid is
	// owed that much again.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments/PAY-2026-0009/refunds", cookie: sam,
		body: map[string]any{"amount": 10000, "reason": models.RefundCustomerAsked}})
	expect(t, rec, http.StatusCreated, "")
	if card := decode[payment](t, rec); card.Method != models.MethodCard ||
		card.Status != models.PaymentPartRefunded || len(card.Refunds) != 1 || card.Refunds[0].Amount != 10000 ||
		card.Refunds[0].RefundedBy != "Sam Ortiz" {
		t.Errorf("PAY-2026-0009 refunded: %+v", card)
	}
	var r models.Refund
	if err := a.db.Where("amount = ?", 10000).Take(&r).Error; err != nil || r.ProviderRefund != "" {
		t.Errorf("the refund: %+v, %v", r, err)
	}
	var inv models.Invoice
	if err := a.db.Where("number = ?", "INV-2026-0014").Take(&inv).Error; err != nil ||
		inv.Status != models.InvoiceDue || inv.AmountPaid != 55000 {
		t.Errorf("INV-2026-0014: %+v, %v", inv, err)
	}
}

// An imported subscription is the business's as one made in BillCycle is:
// its page shows what it bills and the approval of the quote that made it,
// with no history, as nothing has happened to it in BillCycle; it charges
// nothing itself, its customer's autopay being off; search finds it; the
// quote that made it names it; and its customer sees it in the portal. Each
// is checked for what does not hang on the day the test runs, which the
// import moves the runs that passed by.
func TestImportedSubscriptions(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.importSample(sam)

	var it models.Subscription
	if err := a.db.Where("name = ?", "Managed IT, per seat").Take(&it).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", it.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	page := decode[struct {
		Status       string            `json:"status"`
		ChargeItself bool              `json:"charge_itself"`
		Amount       int64             `json:"amount"`
		History      []json.RawMessage `json:"history"`
		Invoices     []json.RawMessage `json:"invoices"`
		Next         []struct {
			Amount int64 `json:"amount"`
			Once   int64 `json:"once"`
		} `json:"next"`
		Made *struct {
			Number string `json:"number"`
			By     string `json:"by"`
			On     string `json:"on"`
		} `json:"made"`
	}](t, rec)
	// Its first run bills the onboarding the quote billed with it.
	if page.Status != models.SubscriptionScheduled || page.ChargeItself || page.Amount != 117000 ||
		page.History == nil || len(page.History) != 0 || len(page.Invoices) != 0 || len(page.Next) == 0 ||
		page.Next[0].Once != 54000 || page.Next[0].Amount != 171000 || page.Made == nil ||
		page.Made.Number != "QUO-2026-0004" || page.Made.By != "Marcus Bell" || page.Made.On != "2026-12-02" {
		t.Errorf("its page: %+v", page)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/QUO-2026-0004", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Subscription *struct {
			ID uint64 `json:"id"`
		} `json:"subscription"`
	}](t, rec); got.Subscription == nil || got.Subscription.ID != it.ID {
		t.Errorf("QUO-2026-0004 names %+v", got.Subscription)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/search?q=" + url.QueryEscape("per seat"),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Subscriptions struct {
			Total int `json:"total"`
			Items []struct {
				ID uint64 `json:"id"`
			} `json:"items"`
		} `json:"subscriptions"`
	}](t, rec); got.Subscriptions.Total != 1 || len(got.Subscriptions.Items) != 1 ||
		got.Subscriptions.Items[0].ID != it.ID {
		t.Errorf("searched: %+v", got.Subscriptions)
	}

	var cl models.Customer
	if err := a.db.Where("name = ?", "Copperline Logistics").Take(&cl).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/subscriptions", cookie: a.portalSignIn(cl)})
	expect(t, rec, http.StatusOK, "")
	var names []string
	for _, s := range decode[struct {
		Subscriptions []struct {
			Name         string `json:"name"`
			ChargeItself bool   `json:"charge_itself"`
			Quote        *struct {
				Number     string `json:"number"`
				ApprovedBy string `json:"approved_by"`
			} `json:"quote"`
		} `json:"subscriptions"`
	}](t, rec).Subscriptions {
		names = append(names, s.Name)
		if s.ChargeItself || (s.Name == it.Name) != (s.Quote != nil && s.Quote.Number == "QUO-2026-0004" &&
			s.Quote.ApprovedBy == "Marcus Bell") {
			t.Errorf("in the portal, %s charges itself %v, made by %+v", s.Name, s.ChargeItself, s.Quote)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Fleet dashboard hosting", "Managed IT, per seat"}) {
		t.Errorf("the portal lists %q", names)
	}
}

// The invoices subscriptions' runs made are listed on the subscriptions'
// pages, and named by their runs in the portal; the one a quote's approval
// made is listed on the quote's page, as the invoice of what it bills once.
func TestImportedRunsAndQuoteInvoices(t *testing.T) {
	a := standIn(t)
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	a.runImports()
	a.importSample(sam)

	var harbor models.Subscription
	if err := a.db.Where("name = ?", "Managed IT & website care").Take(&harbor).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/subscriptions/%d", harbor.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	var runs []string
	for _, inv := range decode[struct {
		Invoices []struct {
			Number string `json:"number"`
			RunOn  string `json:"run_on"`
		} `json:"invoices"`
	}](t, rec).Invoices {
		runs = append(runs, inv.RunOn+" "+inv.Number)
	}
	if want := []string{"2026-12-01 INV-2026-0013", "2026-01-01 INV-2026-0001", "2025-12-01 INV-2025-0431"}; !slices.
		Equal(runs, want) {
		t.Errorf("its runs: %q, want %q", runs, want)
	}

	var c models.Customer
	if err := a.db.Where("name = ?", "Harbor & Pine Dental").Take(&c).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/invoices/INV-2026-0013",
		cookie: a.portalSignIn(c)})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Subscription *uint64 `json:"subscription"`
		RunOn        string  `json:"run_on"`
	}](t, rec); got.Subscription == nil || *got.Subscription != harbor.ID || got.RunOn != "2026-12-01" {
		t.Errorf("in the portal: %+v", got)
	}

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/QUO-2026-0005", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Started *struct {
			Invoices []struct {
				Number string `json:"number"`
				Part   string `json:"part"`
			} `json:"invoices"`
		} `json:"started"`
	}](t, rec).Started; got == nil || len(got.Invoices) != 1 || got.Invoices[0].Number != "INV-2026-0016" ||
		got.Invoices[0].Part != models.QuotePartOneTime {
		t.Errorf("QUO-2026-0005 started %+v", got)
	}
}
