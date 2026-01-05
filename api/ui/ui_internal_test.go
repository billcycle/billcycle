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

package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/build"
)

func init() { gin.SetMode(gin.TestMode) }

// The two pages of the stand-in build, as they are written: admin's says
// admin is where it is in the source, beside the site.
const (
	fakeSite  = "<!doctype html><div id=app></div>"
	fakeAdmin = "<!doctype html><head>\n<meta name=\"billcycle-admin-base\" content=\"/admin/\" />\n</head><div id=app></div>"
)

// fakeSPA stands in for the embedded build. Using fstest.MapFS rather than the
// real embed is what lets these run without the frontend having been built.
func fakeSPA() fstest.MapFS {
	return fstest.MapFS{
		"index.html":            {Data: []byte(fakeSite)},
		"admin.html":            {Data: []byte(fakeAdmin)},
		"favicon.ico":           {Data: []byte("icon")},
		"robots.txt":            {Data: []byte("User-agent: *")},
		"assets/js/abc123.js":   {Data: []byte("console.log(1)")},
		"assets/css/abc123.css": {Data: []byte("body{}")},
		"assets/fonts/x.woff2":  {Data: []byte("font")},
	}
}

// beside is what the server serves: admin's pages beside the site's
// (api/routes.go).
var beside = Pages{Site: true, AdminBase: AdminPath + "/"}

func serve(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	return serveAs(t, beside, fakeSPA(), path)
}

// serveAs answers path as a listener serving p of files would, through the
// routes the server mounts.
func serveAs(t *testing.T, p Pages, files fstest.MapFS, path string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r := gin.New()
	mount(r, files, p, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return w
}

// adminAt is admin's page as it is served with base.
func adminAt(base string) string {
	return strings.Replace(fakeAdmin, `content="/admin/" />`, `content="`+base+`" />`, 1)
}

// Beside the site, admin's addresses are admin's page and every other is the
// site's; neither page is a file anybody can ask for by its name.
func TestEachPageForItsAddresses(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"/", fakeSite},
		{"/invoices/INV-2026-0042", fakeSite},
		{"/administrators", fakeSite},
		{"/admin", adminAt("/admin/")},
		{"/admin/", adminAt("/admin/")},
		{"/admin/customers/42", adminAt("/admin/")},
		{"/admin.html", fakeSite},
		{"/index.html", fakeSite},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := serve(t, tt.path)
			if w.Code != http.StatusOK || w.Body.String() != tt.want {
				t.Fatalf("GET %s = %d %q, want %q", tt.path, w.Code, w.Body, tt.want)
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}

// The base is written into admin's page wherever admin is served, so its
// router follows the server and the page needs no build of its own for each.
func TestAdminsBaseIsWrittenIn(t *testing.T) {
	for _, base := range []string{"/admin/", "/", `/a"b/`} {
		page, err := withAdminBase(fakeSPA(), base)
		if err != nil {
			t.Fatalf("withAdminBase(%q): %v", base, err)
		}
		want := `<meta name="billcycle-admin-base" content="` + strings.ReplaceAll(base, `"`, "&#34;") + `" />`
		if !strings.Contains(string(page), want) || strings.Count(string(page), "billcycle-admin-base") != 1 {
			t.Errorf("withAdminBase(%q) = %q, want one tag %q", base, page, want)
		}
	}
}

// With admin at an address of its own, the site's listener says admin's
// addresses are nothing, and admin's serves admin's page at every address,
// with its base at the root; each still serves the assets both pages share.
func TestPagesOnEachListener(t *testing.T) {
	site, admin := Pages{Site: true}, Pages{AdminBase: "/"}
	tests := []struct {
		name  string
		pages Pages
		path  string
		code  int
		want  string
	}{
		{"the site's front page", site, "/", http.StatusOK, fakeSite},
		{"the site's pages", site, "/invoices/INV-2026-0042", http.StatusOK, fakeSite},
		{"no admin on the site", site, "/admin", http.StatusNotFound, fakeSite},
		{"no admin's pages on the site", site, "/admin/customers/42", http.StatusNotFound, fakeSite},
		{"admin's home", admin, "/", http.StatusOK, adminAt("/")},
		{"admin's pages", admin, "/customers/42", http.StatusOK, adminAt("/")},
		{"admin's own pages, not the site's", admin, "/invoices", http.StatusOK, adminAt("/")},
		{"assets on admin's", admin, "/assets/js/abc123.js", http.StatusOK, "console.log(1)"},
		{"the icon on admin's", admin, "/favicon.ico", http.StatusOK, "icon"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serveAs(t, tt.pages, fakeSPA(), tt.path)
			if w.Code != tt.code || w.Body.String() != tt.want {
				t.Fatalf("GET %s = %d %q, want %d %q", tt.path, w.Code, w.Body, tt.code, tt.want)
			}
		})
	}
	// The API is never a page, on either listener, and a listener with
	// neither page has nothing to fall back to.
	for _, p := range []Pages{site, admin, {}} {
		if w := serveAs(t, p, fakeSPA(), "/api/v1/invoices"); w.Code != http.StatusNotFound ||
			w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
			t.Fatalf("%+v: the API's path = %d %s", p, w.Code, w.Header().Get("Content-Type"))
		}
	}
	if w := serveAs(t, Pages{}, fakeSPA(), "/invoices"); w.Code != http.StatusNotFound ||
		w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("no pages: GET /invoices = %d %s, want a JSON 404", w.Code, w.Header().Get("Content-Type"))
	}
}

// A build whose admin page cannot be read, or says nowhere where admin is,
// leaves admin's addresses a 404 and the site as it was.
func TestAdminPageThatCannotBeServed(t *testing.T) {
	without := fakeSPA()
	delete(without, "admin.html")
	untagged := fakeSPA()
	untagged["admin.html"] = &fstest.MapFile{Data: []byte(fakeSite)}
	for name, files := range map[string]fstest.MapFS{"missing": without, "without its tag": untagged} {
		t.Run(name, func(t *testing.T) {
			if w := serveAs(t, beside, files, "/admin/customers"); w.Code != http.StatusNotFound {
				t.Fatalf("admin = %d %q, want 404", w.Code, w.Body)
			}
			if w := serveAs(t, beside, files, "/invoices"); w.Code != http.StatusOK || w.Body.String() != fakeSite {
				t.Fatalf("the site = %d %q", w.Code, w.Body)
			}
		})
	}
}

// A browser asked to open /invoices/42 directly requests that path from the
// server, which has no such file. Answering with the shell is what makes
// client-side routing work at all.
func TestDeepLinkFallsBackToShell(t *testing.T) {
	for _, path := range []string{"/", "/invoices", "/invoices/42", "/settings/1"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", path, w.Code)
			}
			if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q, want HTML", got)
			}
			if w.Body.String() == "" {
				t.Error("empty body")
			}
		})
	}
}

func TestRealFilesAreServed(t *testing.T) {
	w := serve(t, "/assets/js/abc123.js")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Body.String(); got != "console.log(1)" {
		t.Fatalf("body = %q, want the asset itself rather than the shell", got)
	}
}

// http.DetectContentType returns text/plain for JavaScript and CSS. With
// nosniff set — which the security headers do set — a browser refuses to
// execute or apply either, and the page loads blank with no error anyone can
// act on. So the mapping is explicit and this is what checks it.
func TestContentTypes(t *testing.T) {
	tests := map[string]string{
		"index.html":            "text/html; charset=utf-8",
		"assets/js/abc123.js":   "text/javascript; charset=utf-8",
		"assets/css/abc123.css": "text/css; charset=utf-8",
		"assets/fonts/x.woff2":  "font/woff2",
		"assets/fonts/x.ttf":    "font/ttf",
		"site.webmanifest":      "application/manifest+json",
		"favicon.ico":           "image/x-icon",
		"robots.txt":            "text/plain; charset=utf-8",
		"a.svg":                 "image/svg+xml",
		"a.png":                 "image/png",
		"a.jpg":                 "image/jpeg",
		"a.json":                "application/json; charset=utf-8",
		"a.unknown":             "application/octet-stream",
	}
	for name, want := range tests {
		if got := contentType(name); got != want {
			t.Errorf("contentType(%q) = %q, want %q", name, got, want)
		}
	}
}

// Hashed assets can be cached forever; the shell must not be cached at all,
// because it is the file that names the current bundle and a stale copy points
// a browser at one that no longer exists.
func TestCaching(t *testing.T) {
	if got := serve(t, "/assets/js/abc123.js").Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("asset Cache-Control = %q", got)
	}
	if got := serve(t, "/").Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("shell Cache-Control = %q, want no-store", got)
	}
}

func TestAPIPathsDoNotFallThrough(t *testing.T) {
	for _, path := range []string{"/api/v1/systems", "/api/v2/x", "/health", "/metrics", "/swagger"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			if w.Code != http.StatusNotFound {
				t.Fatalf("GET %s = %d, want 404", path, w.Code)
			}
			if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q, want JSON — an HTML body here makes the client report a parse error", got)
			}
		})
	}
}

func TestTraversalIsRefused(t *testing.T) {
	// path.Clean resolves these before the lookup, so they land on the shell
	// rather than escaping the FS. What must never happen is a file from
	// outside the embedded tree being served.
	for _, path := range []string{"/../main.go", "/../../etc/passwd", "/assets/../../../etc/passwd"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			body := w.Body.String()
			if body != fakeSite && w.Code != http.StatusNotFound {
				t.Fatalf("GET %s served %d: %q", path, w.Code, body)
			}
		})
	}
}

func TestIsAPIPath(t *testing.T) {
	yes := []string{"/api/", "/api/v1/x", "/health", "/metrics", "/swagger/index.html"}
	no := []string{"/", "/systems", "/apiary", "/healthy-systems", "/metricsish"}

	for _, p := range yes {
		if !isAPIPath(p) {
			t.Errorf("isAPIPath(%q) = false, want true", p)
		}
	}
	for _, p := range no {
		if isAPIPath(p) {
			t.Errorf("isAPIPath(%q) = true, want false", p)
		}
	}
}

// Registration when nothing was built. The API must still work — running
// without a UI is a supported state, not a failure — and every path must answer
// as JSON rather than 500 on a nil filesystem.
func TestRegisterRoutesWithoutAnEmbeddedSPA(t *testing.T) {
	if hasEmbeddedSPA() {
		t.Skip("this build has an embedded SPA; the no-UI path cannot be exercised")
	}

	r := gin.New()
	RegisterRoutes(r, slog.New(slog.NewTextHandler(io.Discard, nil)), beside)

	for _, path := range []string{"/", "/systems/42", "/api/v1/systems"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q, want JSON", path, got)
		}
	}
}

func hasEmbeddedSPA() bool { return build.HasSPA() }

func TestInlineScriptHashes(t *testing.T) {
	// The first hash was worked out apart from this code: base64 of the
	// SHA-256 of "alert(1)". The second script has Windows line endings,
	// which the browser reads as LF before hashing.
	const page = "<!doctype html><head>\n" + `
<script>alert(1)</script>` + "\n<SCRIPT type=\"text/javascript\">\r\n  var x = 1;\r\n</SCRIPT>\n" + `<script type="module" crossorigin src="/assets/js/app.js"></script>
</head>`
	got := inlineScriptHashes([]byte(page))
	want := []string{
		"'sha256-bhHHL3z2vDgxUt0W3dWQOrprscmda2Y5pLsLg4GF+pI='",
		"'sha256-" + hashOf("\n  var x = 1;\n") + "'",
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("inlineScriptHashes = %v, want %v", got, want)
	}
	if got := inlineScriptHashes([]byte(`<script src="/a.js"></script>`)); len(got) != 0 {
		t.Fatalf("a script with a src was hashed: %v", got)
	}
}

// Both pages' scripts are allowed, and the one they share once.
func TestPageScriptHashes(t *testing.T) {
	files := fstest.MapFS{
		"index.html": {Data: []byte("<script>a()</script>")},
		"admin.html": {Data: []byte("<script>a()</script><script>b()</script>")},
	}
	got := pageScriptHashes(files)
	want := []string{"'sha256-" + hashOf("a()") + "'", "'sha256-" + hashOf("b()") + "'"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("pageScriptHashes = %v, want %v", got, want)
	}
	// A build without admin's page still allows the site's script.
	delete(files, "admin.html")
	if got := pageScriptHashes(files); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("without admin's page, pageScriptHashes = %v, want %v", got, want[:1])
	}
}

// What this binary allows is worked out from the pages compiled into it, and
// is nothing when there are none.
func TestScriptHashesOfTheEmbeddedBuild(t *testing.T) {
	got := ScriptHashes()
	if !hasEmbeddedSPA() {
		if len(got) != 0 {
			t.Fatalf("no interface was compiled in, but ScriptHashes = %v", got)
		}
		return
	}
	sub, err := build.SPA()
	if err != nil {
		t.Fatal(err)
	}
	if want := pageScriptHashes(sub); strings.Join(got, " ") != strings.Join(want, " ") || len(got) == 0 {
		t.Fatalf("ScriptHashes = %v, want the built pages' %v", got, want)
	}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.StdEncoding.EncodeToString(sum[:])
}
