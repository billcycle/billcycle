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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/build"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
)

func init() { gin.SetMode(gin.TestMode) }

// The two pages of the stand-in build, as they are written: admin's says
// admin is where it is in the source, beside the site, at its address.
const (
	fakeSite  = "<!doctype html><div id=app></div>"
	fakeAdmin = "<!doctype html><head>\n<meta name=\"billcycle-admin-base\" content=\"/admin/\" />\n" +
		"<meta name=\"billcycle-site\" content=\"\" />\n</head><div id=app></div>"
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

// adminAt is admin's page as it is served with base, beside the site.
func adminAt(base string) string {
	return strings.Replace(fakeAdmin, `content="/admin/" />`, `content="`+base+`" />`, 1)
}

// adminApart is admin's page as it is served at an address of its own, linking
// to the site at its own.
func adminApart(site string) string {
	return strings.Replace(adminAt("/"), `content="" />`, `content="`+site+`" />`, 1)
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

// The base and the site's address are written into admin's page wherever admin
// is served, so its router and its links follow the server, and the page needs
// no build of its own for each.
func TestTheAddressesAreWrittenIn(t *testing.T) {
	for _, tt := range []struct{ base, site string }{
		{"/admin/", ""}, {"/", "https://billing.example.com"}, {`/a"b/`, `https://a"b`},
	} {
		page, err := withAddresses(fakeSPA(), tt.base, tt.site)
		if err != nil {
			t.Fatalf("withAddresses(%q, %q): %v", tt.base, tt.site, err)
		}
		for name, content := range map[string]string{"billcycle-admin-base": tt.base, "billcycle-site": tt.site} {
			want := `<meta name="` + name + `" content="` + strings.ReplaceAll(content, `"`, "&#34;") + `" />`
			if !strings.Contains(string(page), want) || strings.Count(string(page), name) != 1 {
				t.Errorf("withAddresses(%q, %q) = %q, want one tag %q", tt.base, tt.site, page, want)
			}
		}
	}
}

// With admin at an address of its own, the site's listener says admin's
// addresses are nothing, and admin's serves admin's page at every address,
// with its base at the root; each still serves the assets both pages share.
func TestPagesOnEachListener(t *testing.T) {
	site, admin := Pages{Site: true}, Pages{AdminBase: "/", SiteURL: "https://billing.example.com"}
	apart := adminApart("https://billing.example.com")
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
		{"admin's home", admin, "/", http.StatusOK, apart},
		{"admin's pages", admin, "/customers/42", http.StatusOK, apart},
		{"admin's own pages, not the site's", admin, "/invoices", http.StatusOK, apart},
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
	untagged, siteless := fakeSPA(), fakeSPA()
	untagged["admin.html"] = &fstest.MapFile{Data: []byte(fakeSite)}
	siteless["admin.html"] = &fstest.MapFile{Data: []byte(strings.Replace(fakeAdmin, "billcycle-site", "another", 1))}
	for name, files := range map[string]fstest.MapFS{
		"missing": without, "without its tags": untagged, "without the site's": siteless,
	} {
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
		"assets/js/abc123.mjs":  "text/javascript; charset=utf-8",
		"assets/js/abc123.map":  "application/json; charset=utf-8",
		"assets/fonts/x.woff":   "font/woff",
		"a.jpeg":                "image/jpeg",
		"a.webp":                "image/webp",
		"a.gif":                 "image/gif",
		// The extension is matched whatever its case: a file named by hand
		// on a system that does not mind is the same file.
		"LOGO.PNG": "image/png",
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

// The fonts may be read from another origin, as Stripe's frames read Inter to
// draw its fields in, and nothing else may.
func TestOnlyFontsMayBeReadFromElsewhere(t *testing.T) {
	for path, want := range map[string]string{
		"/assets/fonts/x.woff2":  "*",
		"/assets/js/abc123.js":   "",
		"/assets/css/abc123.css": "",
		"/robots.txt":            "",
		"/":                      "",
	} {
		t.Run(path, func(t *testing.T) {
			if got := serve(t, path).Header().Get("Access-Control-Allow-Origin"); got != want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, want)
			}
		})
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
	// path.Clean resolves these before the lookup, so each names a file inside
	// the build, which has none by that name, and lands on the shell. What
	// must never happen is a file from outside the embedded tree being served,
	// nor a page served for a name that climbed out of it.
	for _, path := range []string{
		"/../main.go", "/../../etc/passwd", "/assets/../../../etc/passwd", "/..", "/assets/js/../../../index.html",
	} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			if w.Code != http.StatusOK || w.Body.String() != fakeSite {
				t.Fatalf("GET %s served %d: %q, want the shell", path, w.Code, w.Body)
			}
		})
	}
	// Climbing out and back in reaches only what is inside.
	if w := serve(t, "/assets/../assets/js/abc123.js"); w.Code != http.StatusOK || w.Body.String() != "console.log(1)" {
		t.Fatalf("an asset by a winding path = %d %q", w.Code, w.Body)
	}
}

func TestIsAPIPath(t *testing.T) {
	yes := []string{"/api/", "/api/v1/x", "/health", "/metrics", "/swagger/index.html", "/brand/", "/brand/a/b.png"}
	no := []string{"/", "/systems", "/apiary", "/healthy-systems", "/metricsish", "/brand", "/branding"}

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
// as JSON rather than 500 on a missing filesystem. The log says why there is
// no interface, and how to build one.
//
// It goes through register, with the build said to have no interface, so it
// runs whether or not this binary has one.
func TestRegisterRoutesWithoutAnEmbeddedSPA(t *testing.T) {
	var logged bytes.Buffer
	r := gin.New()
	// The files are at hand and still not served: whether there is an
	// interface is the build's to say, not whatever happens to be in it.
	register(r, fakeSPA(), false, beside, slog.New(slog.NewTextHandler(&logged, nil)))

	for _, path := range []string{"/", "/systems/42", "/admin/customers", "/favicon.ico", "/api/v1/systems"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"code":"not_found"`) {
			t.Errorf("GET %s = %d %s, want a 404 that says not_found", path, w.Code, w.Body)
		}
		if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q, want JSON", path, got)
		}
	}
	if got := logged.String(); !strings.Contains(got, "level=WARN") || !strings.Contains(got, "web interface not compiled in") ||
		!strings.Contains(got, "make build") {
		t.Fatalf("logged %q, want a warning that says why, and how to build it", got)
	}
}

// With an interface, register mounts it as the server has it: the pages, and
// the files browsers ask the root for.
func TestRegisterRoutesWithAnEmbeddedSPA(t *testing.T) {
	r := gin.New()
	register(r, fakeSPA(), true, beside, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for path, want := range map[string]string{
		"/": fakeSite, "/invoices/42": fakeSite, "/admin/customers": adminAt("/admin/"), "/robots.txt": "User-agent: *",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("GET %s = %d %q, want %q", path, w.Code, w.Body, want)
		}
	}
}

// RegisterRoutes serves what this binary was compiled with: the site's page
// when the SPA was built first, as make build does, and the API alone when
// it was not, as in CI's unit tests.
func TestRegisterRoutesServesWhatWasCompiledIn(t *testing.T) {
	r := gin.New()
	RegisterRoutes(r, slog.New(slog.NewTextHandler(io.Discard, nil)), beside)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	code, contentType := http.StatusNotFound, "application/json; charset=utf-8"
	if hasEmbeddedSPA() {
		code, contentType = http.StatusOK, "text/html; charset=utf-8"
	}
	if w.Code != code || w.Header().Get("Content-Type") != contentType {
		t.Fatalf("GET / = %d %s, want %d %s (interface compiled in: %v)",
			w.Code, w.Header().Get("Content-Type"), code, contentType, hasEmbeddedSPA())
	}
}

// The two files browsers and crawlers ask the root for come from the build,
// never kept by a cache past the build they came with. A build without one
// says so as an endpoint that is not there, not as the site's page, which a
// crawler would read as its rules.
func TestRootFiles(t *testing.T) {
	tests := []struct {
		path, body, contentType string
	}{
		{"/favicon.ico", "icon", "image/x-icon"},
		{"/robots.txt", "User-agent: *", "text/plain; charset=utf-8"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := serve(t, tt.path)
			if w.Code != http.StatusOK || w.Body.String() != tt.body || w.Header().Get("Content-Type") != tt.contentType {
				t.Fatalf("GET %s = %d %s %q, want %s %q", tt.path, w.Code, w.Header().Get("Content-Type"), w.Body,
					tt.contentType, tt.body)
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}

			without := fakeSPA()
			delete(without, strings.TrimPrefix(tt.path, "/"))
			w = serveAs(t, beside, without, tt.path)
			if w.Code != http.StatusNotFound || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Fatalf("without the file: GET %s = %d %s, want a JSON 404", tt.path, w.Code, w.Header().Get("Content-Type"))
			}
		})
	}
}

// A build without the site's page leaves its addresses a JSON 404, on a
// listener with admin beside the site and on one without, and admin's page
// as it was: a broken build of the site's page is no reason admin cannot
// open.
func TestSitePageThatCannotBeServed(t *testing.T) {
	without := fakeSPA()
	delete(without, "index.html")
	for _, tt := range []struct {
		name  string
		pages Pages
		path  string
	}{
		{"beside admin", beside, "/invoices/42"},
		{"on its own", Pages{Site: true}, "/invoices/42"},
		{"admin's address, on its own", Pages{Site: true}, "/admin/customers"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if w := serveAs(t, tt.pages, without, tt.path); w.Code != http.StatusNotFound ||
				w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
				t.Fatalf("GET %s = %d %s, want a JSON 404", tt.path, w.Code, w.Header().Get("Content-Type"))
			}
		})
	}
	if w := serveAs(t, beside, without, "/admin/customers"); w.Code != http.StatusOK || w.Body.String() != adminAt("/admin/") {
		t.Fatalf("admin = %d %q", w.Code, w.Body)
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

// Only a binary with an interface allows a script, whatever files are at
// hand: whether there is one is the build's to say. This runs whether or not
// this binary has one, as TestScriptHashesOfTheEmbeddedBuild cannot.
func TestScriptHashesOnlyWithAnInterface(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<script>a()</script>")}}
	if got := scriptHashes(files, true); len(got) != 1 || got[0] != "'sha256-"+hashOf("a()")+"'" {
		t.Fatalf("with an interface, scriptHashes = %v, want the page's one", got)
	}
	if got := scriptHashes(files, false); got != nil {
		t.Fatalf("without one, scriptHashes = %v, want none", got)
	}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// looks stands in for services/brand: how the business looks, or a failure
// to read it.
type looks struct {
	b   brand.Brand
	err error
}

func (l looks) Current(context.Context) (brand.Brand, error) { return l.b, l.err }

// The site's page is sent with how the business looks written into its head:
// the accent's colours as the stylesheet reads them, and its own icon in
// place of the kit's. Admin's page keeps BillCycle's look, and a look that
// cannot be read sends the page as it was built.
func TestTheSitesPageCarriesTheBrand(t *testing.T) {
	const page = "<!doctype html><html><head>\n<meta charset=\"UTF-8\" />\n" +
		"<link rel=\"icon\" href=\"/favicon.ico\" sizes=\"16x16 32x32 48x48\" />\n" +
		"<link rel=\"icon\" href=\"/favicon.svg\" type=\"image/svg+xml\" />\n" +
		"<link rel=\"apple-touch-icon\" href=\"/apple-touch-icon.png\" />\n" +
		"<link rel=\"manifest\" href=\"/site.webmanifest\" />\n</head><body><div id=app></div></body></html>"
	files := fakeSPA()
	files["index.html"] = &fstest.MapFile{Data: []byte(page)}
	ours := brand.Brand{Accent: brand.Partners("#197F64"), Icon: brand.Picture{Path: "/brand/icon-ab.png"}}
	style := `<style id="bc-brand">` + brand.Style(ours.Accent) + "</style>"
	tests := []struct {
		name  string
		looks Looks
		path  string
		// want are what the page holds, and lacks what it does not.
		want, lacks []string
		status      int
	}{
		{"with its own icon", looks{b: ours}, "/invoices/42", []string{
			style + `<link rel="icon" type="image/png" href="/brand/icon-ab.png" />` +
				`<link rel="apple-touch-icon" href="/brand/icon-ab.png" /></head>`,
			`<link rel="manifest" href="/site.webmanifest" />`,
		}, []string{"/favicon.ico", "/favicon.svg", "/apple-touch-icon.png"}, http.StatusOK},
		{"with BillCycle's icon", looks{b: brand.Brand{Accent: brand.Partners(brand.SignalBlue)}}, "/", []string{
			`<style id="bc-brand">` + brand.Style(brand.Partners(brand.SignalBlue)) + "</style></head>",
			"/favicon.ico", "/favicon.svg", "/apple-touch-icon.png",
		}, nil, http.StatusOK},
		{"on admin's address, where admin is elsewhere", looks{b: ours}, "/admin/customers", []string{style},
			nil, http.StatusNotFound},
		{"when it cannot be read", looks{err: errors.New("the database is down")}, "/", []string{page},
			[]string{"bc-brand"}, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := serveAs(t, Pages{Site: true, Looks: tt.looks}, files, tt.path)
			if w.Code != tt.status || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s = %d, %v", tt.path, w.Code, w.Header())
			}
			for _, want := range tt.want {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("the page lacks %q:\n%s", want, w.Body)
				}
			}
			for _, lack := range tt.lacks {
				if strings.Contains(w.Body.String(), lack) {
					t.Errorf("the page holds %q:\n%s", lack, w.Body)
				}
			}
		})
	}
	if w := serveAs(t, Pages{Site: true, AdminBase: AdminPath + "/", Looks: looks{b: ours}}, files,
		"/admin/"); strings.Contains(w.Body.String(), "bc-brand") {
		t.Errorf("admin's page carries the brand: %s", w.Body)
	}
	// The page as built is never changed by what is written into one sent.
	if again := serveAs(t, Pages{Site: true}, files, "/"); again.Body.String() != page {
		t.Errorf("the page sent without a look = %q", again.Body)
	}
	if got := withBrand([]byte(fakeSite), ours); string(got) != fakeSite {
		t.Errorf("a page with no head = %q", got)
	}
}

// Each page says the language it starts in: the site's the first the browser
// asks for of those customers are offered, or the one new customers start
// with, and admin's the first BillCycle writes in at all.
func TestAPageSaysTheLanguageItStartsIn(t *testing.T) {
	files := fakeSPA()
	for _, name := range []string{"index.html", "admin.html"} {
		page, err := os.ReadFile(filepath.Join("..", "..", "frontend", name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: page}
	}
	some := func() ([]string, string) { return []string{"en", "de", "fr"}, "de" }
	for _, tt := range []struct {
		name, path, asks string
		languages        func() ([]string, string)
		want             string
	}{
		{"one offered", "/", "fr-CA,fr;q=0.9", some, "fr-CA"},
		{"English", "/invoices", "en-GB", some, "en"},
		{"none offered", "/", "es-MX,es;q=0.9", some, "de"},
		{"asking for none", "/", "", some, "de"},
		{"before there are settings", "/", "fr", nil, "en"},
		{"admin's, in one customers are not offered", "/admin/", "es-MX,es;q=0.9", some, "es-MX"},
		{"admin's, in none BillCycle writes in", "/admin/", "sv", some, "en"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := gin.New()
			mount(r, files, Pages{Site: true, AdminBase: AdminPath + "/", Languages: tt.languages},
				slog.New(slog.NewTextHandler(io.Discard, nil)))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			req.Header.Set("Accept-Language", tt.asks)
			r.ServeHTTP(w, req)
			if got := w.Body.String(); strings.Count(got, `<html lang="`) != 1 || !strings.Contains(got, `<html lang="`+tt.want+`">`) {
				t.Errorf("the page starts %.60q, want it in %s", got, tt.want)
			}
		})
	}
}

// leads stands in for services/earlier: the earlier links kept, by the
// address each was asked for at, and what was asked.
type leads struct {
	to    map[string]string
	err   error
	asked []string
}

func (l *leads) Lead(_ context.Context, target string) (string, bool, error) {
	l.asked = append(l.asked, target)
	to, ok := l.to[target]
	return to, ok, l.err
}

// answer is what a listener serving p of the stand-in build answers method
// at target with, with the request's log lines written into a buffer, as the
// server writes them.
func answer(t *testing.T, p Pages, method, target string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	r := gin.New()
	r.Use(middlewares.RequestID(log), middlewares.RequestLogger())
	mount(r, fakeSPA(), p, log)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, target, nil))
	return w, buf.String()
}

// An earlier link a GET or a HEAD asks for at one of the site's addresses
// is sent on to the link it leads to, as it was asked for, query and all;
// any other method, an address that leads nowhere, and one BillCycle
// answers itself have the page they always had, and admin's addresses,
// beside the site or on an address of their own, are never earlier links.
// Whatever address may be one is withheld from the request's log lines.
func TestEarlierLinksAreSentOn(t *testing.T) {
	const (
		invoice = "/billing/invoices/view/2f9c4e7a1b6d8053"
		query   = "/index.cgi?page=invoice&key=2f9c4e7a1b6d8053"
		link    = "https://billing.northwind.example/i/1-abc"
	)
	kept := map[string]string{invoice: link, query: link}
	tests := []struct {
		name, method, target string
		pages                Pages
		// to is where it is sent, "" for nowhere; page is the page it is
		// answered with otherwise, and status how.
		to, page string
		status   int
		// asked is whether the earlier links are asked, withheld whether
		// the address is kept out of the log.
		asked, withheld bool
	}{
		{"an earlier link", http.MethodGet, invoice, beside, link, "", http.StatusFound, true, true},
		{"by its query", http.MethodGet, query, beside, link, "", http.StatusFound, true, true},
		{"asked about", http.MethodHead, invoice, beside, link, "", http.StatusFound, true, true},
		{"sent to", http.MethodPost, invoice, beside, "", fakeSite, http.StatusOK, false, true},
		{"an address that leads nowhere", http.MethodGet, "/billing/invoices/view/0", beside, "", fakeSite,
			http.StatusOK, true, true},
		{"a page of the site's", http.MethodGet, "/invoices/42", beside, "", fakeSite, http.StatusOK, false, false},
		{"a page of the site's, in capitals", http.MethodGet, "/INVOICES/42", beside, "", fakeSite, http.StatusOK,
			false, false},
		{"the portal's home", http.MethodGet, "/", beside, "", fakeSite, http.StatusOK, false, false},
		{"admin's, beside the site", http.MethodGet, "/admin/customers", beside, "", adminAt("/admin/"),
			http.StatusOK, false, false},
		{"admin's, where admin is elsewhere", http.MethodGet, "/admin/customers", Pages{Site: true}, "", fakeSite,
			http.StatusNotFound, false, false},
		{"admin's own address", http.MethodGet, invoice, Pages{AdminBase: "/"}, "", adminAt("/"), http.StatusOK,
			false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := &leads{to: kept}
			p := tt.pages
			p.Earlier = l
			w, logged := answer(t, p, tt.method, tt.target)
			if w.Code != tt.status || w.Header().Get("Location") != tt.to {
				t.Fatalf("%s %s = %d to %q, want %d to %q", tt.method, tt.target, w.Code,
					w.Header().Get("Location"), tt.status, tt.to)
			}
			if tt.to != "" && w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("Cache-Control = %q", w.Header().Get("Cache-Control"))
			}
			if tt.page != "" && tt.method != http.MethodHead && w.Body.String() != tt.page {
				t.Errorf("the page = %q, want %q", w.Body, tt.page)
			}
			if asked := len(l.asked) > 0; asked != tt.asked || (asked && l.asked[0] != tt.target) {
				t.Errorf("asked %q", l.asked)
			}
			first, _, _ := strings.Cut(strings.TrimPrefix(tt.target, "/"), "/")
			if tt.withheld == strings.Contains(logged, first) || tt.withheld != strings.Contains(logged,
				"path="+middlewares.Withheld) {
				t.Errorf("logged:\n%s", logged)
			}
		})
	}
}

// An earlier link asked for in a request that names the server too, as one
// sent to a proxy does, is looked for by its path and query alone.
func TestAnEarlierLinkAskedOfAProxy(t *testing.T) {
	l := &leads{to: map[string]string{"/view?key=2f9c": "https://billing.northwind.example/q/1-abc"}}
	r := gin.New()
	mount(r, fakeSPA(), Pages{Site: true, Earlier: l}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	req.RequestURI = "http://billing.example.com/view?key=2f9c"
	req.URL.Path, req.URL.RawQuery = "/view", "key=2f9c"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://billing.northwind.example/q/1-abc" {
		t.Errorf("sent to %d %q (asked %q)", w.Code, w.Header().Get("Location"), l.asked)
	}
}

// When the earlier links cannot be read, the site's page is sent, as for an
// address that leads nowhere, and the log says why without the address.
func TestEarlierLinksThatCannotBeRead(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	r := gin.New()
	mount(r, fakeSPA(), Pages{Site: true, Earlier: &leads{err: errors.New("the database is down")}}, log)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/billing/view/2f9c", nil))
	if w.Code != http.StatusOK || w.Body.String() != fakeSite {
		t.Fatalf("GET = %d %q", w.Code, w.Body)
	}
	if logged := buf.String(); !strings.Contains(logged, "the database is down") || strings.Contains(logged, "2f9c") {
		t.Errorf("logged:\n%s", logged)
	}
}

// The addresses the server answers before the interface does are among
// those no earlier link can be: the API's, the brand's pictures, admin's,
// and the two files with routes of their own.
func TestTheServersAddressesAreNoEarlierLinks(t *testing.T) {
	addresses := []string{AdminPath, "/favicon.ico", "/robots.txt"}
	for _, p := range apiPrefixes {
		addresses = append(addresses, strings.TrimSuffix(p, "/"))
	}
	addresses = append(addresses, apiRoots...)
	for _, a := range addresses {
		for _, target := range []string{a, a + "/", a + "/x?y=z"} {
			if !earlierpath.Answered(target) {
				t.Errorf("%s could be an earlier link", target)
			}
		}
	}
}
