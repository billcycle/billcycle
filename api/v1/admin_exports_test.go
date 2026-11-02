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
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/testsupport"
)

// exportBody is an export as the page lists it and follows it.
type exportBody struct {
	ID       uint64 `json:"id"`
	Kind     string `json:"kind"`
	FromOn   string `json:"from_on"`
	UntilOn  string `json:"until_on"`
	Status   string `json:"status"`
	Progress struct {
		Done  int64 `json:"done"`
		Total int64 `json:"total"`
	} `json:"progress"`
	FileName  string     `json:"file_name"`
	ByteCount int64      `json:"byte_count"`
	StartedBy string     `json:"started_by"`
	CreatedAt time.Time  `json:"created_at"`
	MadeAt    *time.Time `json:"made_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	Downloads int        `json:"downloads"`
	Problem   string     `json:"problem"`
}

const exportsPath = "/api/v1/admin/exports"

// runExports makes the exports asked for, in the background, as main does,
// until the test ends.
func (a *api) runExports() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.exports.Run(ctx)
	}()
	a.t.Cleanup(func() {
		cancel()
		<-done
	})
}

// exportUntil asks for the export with id as the page does, until it is no
// longer being made. One of everything draws every PDF there is, which takes
// a busy machine minutes with the race detector on.
func (a *api) exportUntil(cookie *http.Cookie, id uint64) exportBody {
	a.t.Helper()
	for deadline := time.Now().Add(5 * time.Minute); ; {
		rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d", exportsPath, id), cookie: cookie})
		expect(a.t, rec, http.StatusOK, "")
		got := decode[exportBody](a.t, rec)
		if got.Status != models.ExportMaking {
			return got
		}
		if time.Now().After(deadline) {
			a.t.Fatalf("the export is still being made: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// An export of everything is asked for with the password typed lately,
// one at a time, made in the background, which the page follows, and
// downloaded as a ZIP, each download counted; one for the accountant is
// asked for with its period, which is refused when it ends before it
// starts. Whoever may not run the server may do none of it.
func TestExporting(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)

	// The list says what day it is where the business is, UTC here, which
	// the day may turn over during.
	before := time.Now().UTC().Format(time.DateOnly)
	rec := a.do(request{method: http.MethodGet, path: exportsPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	listed := decode[struct {
		Items []exportBody
		Today string
	}](t, rec)
	if listed.Items == nil || len(listed.Items) != 0 {
		t.Fatalf("before any export: %+v", listed.Items)
	}
	if after := time.Now().UTC().Format(time.DateOnly); listed.Today != before && listed.Today != after {
		t.Fatalf("today = %q, want %q", listed.Today, after)
	}

	// Asked for before the maker runs, it waits as being made, and another
	// is refused meanwhile.
	rec = a.do(request{method: http.MethodPost, path: exportsPath + "/everything", cookie: sam})
	expect(t, rec, http.StatusCreated, "")
	asked := decode[exportBody](t, rec)
	if asked.ID == 0 || asked.Kind != models.ExportEverything || asked.Status != models.ExportMaking ||
		asked.StartedBy != "Sam Ortiz" || !strings.HasPrefix(asked.FileName, "billcycle-export-") {
		t.Fatalf("asked for: %+v", asked)
	}
	expect(t, a.do(request{method: http.MethodPost, path: exportsPath + "/everything", cookie: sam}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d/file", exportsPath, asked.ID),
		cookie: sam}), http.StatusConflict, "conflict")

	a.runExports()
	made := a.exportUntil(sam, asked.ID)
	if made.Status != models.ExportMade || made.ByteCount == 0 || made.MadeAt == nil || made.ExpiresAt == nil {
		t.Fatalf("made: %+v", made)
	}
	rec = a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d/file", exportsPath, asked.ID), cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/zip" ||
		rec.Header().Get("Content-Length") != fmt.Sprint(made.ByteCount) ||
		rec.Header().Get("Content-Disposition") != fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
			made.FileName, made.FileName) {
		t.Errorf("the file came as %v", rec.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range z.File {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "customers.csv") || !slices.Contains(names, "billcycle-import.zip") {
		t.Errorf("the file holds %q", names)
	}
	rec = a.do(request{method: http.MethodGet, path: exportsPath, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct{ Items []exportBody }](t, rec).Items; len(got) != 1 || got[0].ID != asked.ID ||
		got[0].Downloads != 1 {
		t.Errorf("listed: %+v", got)
	}
	if n := a.rows(&models.Activity{}, "action = ?", exports.ActionDownloaded); n != 1 {
		t.Errorf("%d downloads in the trail", n)
	}

	t.Run("for the accountant", func(t *testing.T) {
		rec := a.do(request{method: http.MethodPost, path: exportsPath + "/accountant", cookie: sam,
			body: map[string]any{"from": "2026-12-01", "until": "2026-11-30"}})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if got := decode[errorBody](t, rec); got.Details["field"] != "until" {
			t.Errorf("refused: %+v", got)
		}
		rec = a.do(request{method: http.MethodPost, path: exportsPath + "/accountant", cookie: sam,
			body: map[string]any{"from": "2026-11-01", "until": "2026-11-30"}})
		expect(t, rec, http.StatusCreated, "")
		asked := decode[exportBody](t, rec)
		if asked.Kind != models.ExportAccountant || asked.FromOn != "2026-11-01" || asked.UntilOn != "2026-11-30" {
			t.Errorf("asked for: %+v", asked)
		}
		if made := a.exportUntil(sam, asked.ID); made.Status != models.ExportMade {
			t.Errorf("made: %+v", made)
		}
		expect(t, a.do(request{method: http.MethodPost, path: exportsPath + "/accountant", cookie: sam,
			body: "a period"}), http.StatusUnprocessableEntity, "validation_failed")
	})

	t.Run("an export there is not", func(t *testing.T) {
		expect(t, a.do(request{method: http.MethodGet, path: exportsPath + "/0", cookie: sam}), http.StatusBadRequest, "")
		expect(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d", exportsPath, asked.ID+1000),
			cookie: sam}), http.StatusNotFound, "not_found")
		expect(t, a.do(request{method: http.MethodGet, path: exportsPath + "/x/file", cookie: sam}),
			http.StatusBadRequest, "")
	})

	// Fifteen minutes on, the password is asked for again before
	// everything is exported, and not to export a period or download.
	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: exportsPath + "/everything", cookie: sam}),
		http.StatusForbidden, "recent_sign_in_required")
	expect(t, a.do(request{method: http.MethodGet, path: fmt.Sprintf("%s/%d/file", exportsPath, asked.ID),
		cookie: sam}), http.StatusOK, "")

	t.Run("billing", func(t *testing.T) {
		a.member("pat", "Pat Kim", models.RoleBilling, patPassword)
		pat := a.signIn("pat", patPassword, computerUA)
		for _, req := range []request{
			{method: http.MethodGet, path: exportsPath},
			{method: http.MethodGet, path: fmt.Sprintf("%s/%d", exportsPath, asked.ID)},
			{method: http.MethodGet, path: fmt.Sprintf("%s/%d/file", exportsPath, asked.ID)},
			{method: http.MethodPost, path: exportsPath + "/everything"},
			{method: http.MethodPost, path: exportsPath + "/accountant",
				body: map[string]any{"from": "2026-11-01", "until": "2026-11-30"}},
		} {
			req.cookie = pat
			expect(t, a.do(req), http.StatusForbidden, "forbidden")
		}
	})
}

// The server gives an answer a few seconds from its request, which a large
// export on a slow line outlasts, so a download moves its deadline on: read
// slowly, the file comes whole, part after part.
func TestADownloadHasTimeToBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	cookie := a.signIn("sam", samPassword, computerUA)

	// An export made as the maker keeps one, in two parts, of bytes that
	// do not compress, as an export's PDFs barely do: more than the
	// connection holds on its way, so the server waits on the reader.
	data := make([]byte, models.FilePartSize+12345)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	expires := now.Add(time.Hour)
	made := models.Export{
		Kind: models.ExportEverything, Status: models.ExportMade, FileName: "billcycle-export-2026-12-23.zip",
		ByteCount: int64(len(data)), StartedByID: sam.ID, StartedBy: sam.Name, MadeAt: &now, ExpiresAt: &expires,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := a.db.Create(&made).Error; err != nil {
		t.Fatal(err)
	}
	for no, part := range [][]byte{data[:models.FilePartSize], data[models.FilePartSize:]} {
		row := models.FilePart{OwnerKind: models.FilePartExport, OwnerID: made.ID, PartNo: no, Data: part}
		if err := a.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}

	srv := httptest.NewUnstartedServer(a.r)
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		fmt.Sprintf("%s%s/%d/file", srv.URL, exportsPath, made.ID), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	var got bytes.Buffer
	buf := make([]byte, 16<<10)
	for start := time.Now(); ; {
		n, err := res.Body.Read(buf)
		got.Write(buf[:n])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("after %d bytes, in %v: %v", got.Len(), time.Since(start), err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if res.StatusCode != http.StatusOK || !bytes.Equal(got.Bytes(), data) {
		t.Errorf("read %d bytes of %d, the same: %v: %d", got.Len(), len(data), bytes.Equal(got.Bytes(), data),
			res.StatusCode)
	}
}

// What the database fails is a 500, whichever endpoint meets it.
func TestExportsFail(t *testing.T) {
	for _, tt := range []struct {
		name  string
		req   request
		fault testsupport.Fault
	}{
		{"listing", request{method: http.MethodGet, path: exportsPath},
			testsupport.Fault{Op: testsupport.Query, Table: "exports"}},
		{"reading one", request{method: http.MethodGet, path: exportsPath + "/1"},
			testsupport.Fault{Op: testsupport.Query, Table: "exports"}},
		{"asking for everything", request{method: http.MethodPost, path: exportsPath + "/everything"},
			testsupport.Fault{Op: testsupport.Create, Table: "exports"}},
		{"asking for a period", request{method: http.MethodPost, path: exportsPath + "/accountant",
			body: map[string]any{"from": "2026-11-01", "until": "2026-11-30"}},
			testsupport.Fault{Op: testsupport.Create, Table: "exports"}},
		{"downloading", request{method: http.MethodGet, path: exportsPath + "/1/file"},
			testsupport.Fault{Op: testsupport.Query, Table: "exports"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := newAPI(t, "http://localhost:8080")
			a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
			sam := a.signIn("sam", samPassword, computerUA)
			testsupport.Fail(t, a.db, tt.fault)
			req := tt.req
			req.cookie = sam
			failed(t, a.do(req))
		})
	}
}
