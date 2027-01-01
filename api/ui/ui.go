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

// Package ui serves the embedded interface: two single-page applications,
// the site's (index.html: the customer's portal, sign-in and the pages a
// document's link opens) and admin's (admin.html), built together and sharing
// their assets.
//
// It is registered last and claims Gin's NoRoute handler, so it can never
// shadow a real endpoint: anything the router matched has already been handled
// by the time this runs.
package ui

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/build"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
	"github.com/billcycle/billcycle/utils"
)

// The two pages, as Vite writes them.
const (
	sitePage  = "index.html"
	adminPage = "admin.html"
)

// AdminPath is where admin's pages are when admin is served beside the site.
const AdminPath = config.AdminPath

// Looks is how the business looks now (services/brand), which the site's
// page is sent with.
type Looks interface {
	Current(ctx context.Context) (brand.Brand, error)
}

// Earlier says where the earlier links an import kept lead
// (services/earlier): the address of the document link that target, a
// path with its query that the system a business moved from emailed a
// document at, leads to, and whether it leads to one.
type Earlier interface {
	Lead(ctx context.Context, target string) (string, bool, error)
}

// Pages are what one listener serves of the interface.
type Pages struct {
	// Site serves the site's page, at the root.
	Site bool
	// AdminBase is where admin's page is served, ending in a slash: AdminPath
	// and a slash beside the site, "/" at the root of an address of admin's
	// own, and empty where admin is not served at all.
	AdminBase string
	// SiteURL is the site's address, for admin's page to link to it by, where
	// admin has an address of its own; empty where the two share one.
	SiteURL string
	// Looks is how the business looks, written into the site's page; nil
	// sends the page as it was built, in BillCycle's colours.
	Looks Looks
	// Languages are those the site's pages can be read in, as Settings ›
	// General offers them to customers, and first the one for a browser that
	// asks for none of them; nil sends the site's page in English. Admin can
	// be read in every language there is, whatever customers are offered.
	Languages func() (offered []string, first string)
	// Earlier answers the earlier links an import kept, at the site's
	// addresses; nil answers none.
	Earlier Earlier
}

// The tags in admin.html that say where admin's pages are, which the router
// reads, and where the site is, which the links to it are written with. The
// page is the same build wherever it is served from, and the server writes the
// two in as it starts: where admin is, is decided here and nowhere else.
var (
	adminBaseTag = regexp.MustCompile(`<meta\s+name="billcycle-admin-base"\s+content="[^"]*"\s*/?>`)
	siteTag      = regexp.MustCompile(`<meta\s+name="billcycle-site"\s+content="[^"]*"\s*/?>`)
)

// The paths that must 404 as JSON rather than fall through to the application
// shell: the API's, and the brand's pictures (/brand/), which are never a page.
//
// Without this, a typo in an API path returns 200 and a page of HTML, and the
// client reports "unexpected token < in JSON" — which sends whoever is
// debugging it looking at their parser instead of at their URL.
//
// The two lists differ in how they match, and the distinction is load-bearing.
// apiPrefixes end in "/" and own their whole subtree. apiRoots are bare names,
// and matching those by prefix would swallow any interface route that merely
// starts with the same letters — "/healthy-systems" is not "/health", and
// answering it with a JSON 404 would break a page rather than protect an
// endpoint.
var (
	apiPrefixes = []string{"/api/", "/brand/"}
	apiRoots    = []string{"/health", "/metrics", "/swagger"}
)

// RegisterRoutes mounts the interface's pages, as p says. Call it last.
func RegisterRoutes(r *gin.Engine, log *slog.Logger, p Pages) {
	sub, built := compiled()
	register(r, sub, built, p, log)
}

// compiled is the interface compiled into this binary, and whether there is
// one: a binary built before the SPA embeds its directory with nothing in it
// but the .gitkeep.
func compiled() (fs.FS, bool) {
	sub, err := build.SPA()
	return sub, err == nil && build.HasSPA()
}

// register is RegisterRoutes with the build given rather than read from the
// binary. A binary is compiled either with an interface or without one, so
// the tests reach both through this, whichever this binary is.
func register(r *gin.Engine, sub fs.FS, built bool, p Pages, log *slog.Logger) {
	if !built {
		log.Warn("web interface not compiled in; serving the API only",
			"hint", "run `make build`, which builds the SPA before the binary")
		r.NoRoute(jsonNotFound)
		return
	}
	mount(r, sub, p, log)
}

// mount serves the pages p names from sub, a build of the interface, on r.
//
// Split from RegisterRoutes so the tests mount a build of their own through the
// same routes the server has, rather than through a copy of them that would go on
// passing whatever happened to these.
func mount(r *gin.Engine, sub fs.FS, p Pages, log *slog.Logger) {
	// Both are conventionally fetched from the root by browsers and crawlers
	// regardless of what the application does, so they get real routes rather
	// than relying on the fallback.
	r.GET("/favicon.ico", func(c *gin.Context) { serveFile(c, sub, "favicon.ico") })
	r.GET("/robots.txt", func(c *gin.Context) { serveFile(c, sub, "robots.txt") })

	r.NoRoute(newSPA(sub, p, log).serve)
}

// spa answers every path the router did not match, from one build.
type spa struct {
	files fs.FS
	pages Pages
	log   *slog.Logger
	// admin is admin.html with its base and the site's address written in,
	// made once; nil when admin is not served here, or its page could not be
	// read.
	admin []byte
	// site is index.html, read once; nil when it could not be.
	site []byte
}

func newSPA(files fs.FS, p Pages, log *slog.Logger) *spa {
	s := &spa{files: files, pages: p, log: log}
	if p.Site {
		// A build without the site's page answers its addresses 404, as a
		// file that is not there does.
		s.site, _ = fs.ReadFile(files, sitePage)
	}
	if p.AdminBase != "" {
		page, err := withAddresses(files, p.AdminBase, p.SiteURL)
		if err != nil {
			// The portal, the document links and the API go on without it: a
			// broken build of admin's page is no reason for customers to be
			// unable to pay.
			log.Error("admin's page cannot be served; its addresses answer 404", "error", err)
		}
		s.admin = page
	}
	return s
}

// withAddresses is admin's page with base, where admin's pages are, and site,
// the site's address, written into their tags. Both are the server's own words,
// escaped all the same.
func withAddresses(files fs.FS, base, site string) ([]byte, error) {
	page, err := fs.ReadFile(files, adminPage)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", adminPage, err)
	}
	for _, tag := range []struct {
		name, content string
		found         *regexp.Regexp
	}{
		{"billcycle-admin-base", base, adminBaseTag},
		{"billcycle-site", site, siteTag},
	} {
		loc := tag.found.FindIndex(page)
		if loc == nil {
			return nil, fmt.Errorf(`%s has no <meta name=%q> tag to say where admin and the site are`, adminPage, tag.name)
		}
		written := `<meta name="` + tag.name + `" content="` + html.EscapeString(tag.content) + `" />`
		page = bytes.Join([][]byte{page[:loc[0]], []byte(written), page[loc[1]:]}, nil)
	}
	return page, nil
}

// serve answers a path with a file of the build when there is one, and
// otherwise with the page whose addresses it is in: admin's under its base,
// and the site's everywhere else.
//
// The fallback is what makes client-side routing work: a browser asked to
// open /invoices/42 directly requests that path from the server, which has
// no such file, and must answer with the page so its router can take over.
func (s *spa) serve(c *gin.Context) {
	p := c.Request.URL.Path
	if isAPIPath(p) {
		jsonNotFound(c)
		return
	}

	// Cleaned as a rooted path, the name has no ".." left in it to climb out
	// of the build with: Clean drops a ".." at the root rather than keep it.
	// fs.FS refuses such a name besides (fs.ValidPath), so there is nothing
	// left to check for here. TestTraversalIsRefused holds this to it.
	name := strings.TrimPrefix(path.Clean("/"+p), "/")

	// The pages themselves are never files: each is sent only for its own
	// addresses, and admin's only with its base written in.
	if name != "" && path.Ext(name) != ".html" {
		if info, err := fs.Stat(s.files, name); err == nil && !info.IsDir() {
			serveFile(c, s.files, name)
			return
		}
	}

	inAdmin := p == AdminPath || strings.HasPrefix(p, AdminPath+"/")
	switch {
	case s.pages.AdminBase == "/" || (s.pages.AdminBase != "" && inAdmin):
		if s.admin == nil {
			jsonNotFound(c)
			return
		}
		l := utils.AcceptedLocale(c.GetHeader("Accept-Language"))
		servePage(c, http.StatusOK, withLanguage(s.admin, l))
	case !s.pages.Site:
		jsonNotFound(c)
	case inAdmin:
		// Admin is served at an address of its own, and is nothing here: the
		// site's page says so, as it does for any address it has no page
		// for, and the status says so to anything that is not a browser.
		s.serveSite(c, http.StatusNotFound)
	default:
		if s.earlier(c) {
			return
		}
		s.serveSite(c, http.StatusOK)
	}
}

// earlier answers a GET or a HEAD of a site's address that an import kept
// as an earlier link with a redirect to the document link it leads to,
// which opens the document, or says the link has expired and offers a
// fresh one, and reports whether it answered. Any other method is the
// site's page, as at any address. Admin's addresses are never earlier
// links, nor any BillCycle answers itself.
//
// An earlier link opens a document to whoever has it, as a password would,
// so an address that is not one of BillCycle's own is withheld from the
// request's log lines, whether or not it leads anywhere: it may be one the
// import did not keep.
func (s *spa) earlier(c *gin.Context) bool {
	target := c.Request.RequestURI
	if !strings.HasPrefix(target, "/") {
		// The request named the server too, as one sent to a proxy does.
		target = c.Request.URL.RequestURI()
	}
	if earlierpath.Answered(target) {
		return false
	}
	middlewares.WithholdPath(c)
	if s.pages.Earlier == nil || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
		return false
	}
	to, ok, err := s.pages.Earlier.Lead(c.Request.Context(), target)
	if err != nil {
		s.log.Warn("an earlier link could not be looked up; the site's page was sent", "error", err)
		return false
	}
	if !ok {
		return false
	}
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusFound, to)
	return true
}

// serveSite sends the site's page with how the business looks written into
// its head, so that its first paint is the business's: the accent, and its
// icon in place of BillCycle's. The page is never cached, so a change in
// Settings › Branding is in the next one sent. When the brand cannot be
// read the page goes as it was built, in BillCycle's colours: customers can
// still pay.
func (s *spa) serveSite(c *gin.Context, status int) {
	if s.site == nil {
		jsonNotFound(c)
		return
	}
	page := s.site
	if s.pages.Looks != nil {
		b, err := s.pages.Looks.Current(c.Request.Context())
		if err != nil {
			s.log.Warn("the site's page is sent without the business's look, which could not be read", "error", err)
		} else {
			page = withBrand(page, b)
		}
	}
	servePage(c, status, withLanguage(page, s.language(c.GetHeader("Accept-Language"))))
}

// language is what the site's page starts in for a browser that asks for
// header: its first choice among the languages customers are offered, and the
// one new customers start with when it asks for none of them.
func (s *spa) language(header string) utils.Locale {
	if s.pages.Languages == nil {
		return utils.English
	}
	offered, first := s.pages.Languages()
	if l, ok := utils.AcceptedAmong(header, offered); ok {
		return l
	}
	return utils.LocaleOf(first, "")
}

// inEnglish is how a page of the build opens: every page is built in English.
var inEnglish = []byte(`<html lang="en">`)

// withLanguage is page saying in its first tag that it is in l, for the
// interface to start in: which language a visitor reads is known to the
// server as it sends the page, and to the interface only once it had asked,
// which would show the page in one language and then in another. Once it
// knows who is reading, the interface goes by the language that is theirs.
func withLanguage(page []byte, l utils.Locale) []byte {
	if l == utils.English {
		return page
	}
	return bytes.Replace(page, inEnglish, []byte(`<html lang="`+html.EscapeString(string(l))+`">`), 1)
}

// The kit's icons in the site's page (index.html), which the business's own
// icon replaces.
var kitIcons = regexp.MustCompile(`(?i)<link\s+rel="(?:icon|apple-touch-icon)"[^>]*>\s*`)

// withBrand is the site's page with b written in before the end of its head:
// the accent's colours as custom properties (brand.Style), and the
// business's icon, when it has one, as the page's only icon. A page with no
// head to write into goes as it is.
func withBrand(page []byte, b brand.Brand) []byte {
	end := bytes.Index(page, []byte("</head>"))
	if end < 0 {
		return page
	}
	head := `<style id="bc-brand">` + brand.Style(b.Accent) + "</style>"
	if b.Icon.Path != "" {
		icon := html.EscapeString(b.Icon.Path)
		head += `<link rel="icon" type="image/png" href="` + icon + `" />` +
			`<link rel="apple-touch-icon" href="` + icon + `" />`
		before := kitIcons.ReplaceAll(page[:end], nil)
		page = append(before, page[end:]...)
		end = len(before)
	}
	return bytes.Join([][]byte{page[:end], []byte(head), page[end:]}, nil)
}

func isAPIPath(p string) bool {
	for _, prefix := range apiPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	for _, root := range apiRoots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	return false
}

func jsonNotFound(c *gin.Context) {
	response.Fail(c, apierr.NotFound("no such endpoint"))
}

func serveFile(c *gin.Context, sub fs.FS, name string) {
	serveFileWithStatus(c, sub, name, http.StatusOK)
}

func serveFileWithStatus(c *gin.Context, sub fs.FS, name string, status int) {
	data, err := fs.ReadFile(sub, name)
	if err != nil {
		jsonNotFound(c)
		return
	}

	// Vite content-hashes everything under assets/, so those names change
	// whenever their contents do and can be cached forever. The pages must not
	// be cached at all: each is the file that names the current asset bundle,
	// and a stale copy points a browser at a bundle that no longer exists.
	if strings.HasPrefix(name, "assets/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
		// A typeface may be read by a page of any origin. Stripe's card and
		// bank fields draw in frames of Stripe's, which cannot use the fonts
		// the page has loaded and fetch the interface's own Inter from here
		// instead, and a browser fetches a font across origins only when the
		// answer allows it. The fonts are the open ones the interface ships,
		// so reading them from elsewhere tells nothing.
		if strings.EqualFold(path.Ext(name), ".woff2") {
			c.Header("Access-Control-Allow-Origin", "*")
		}
	} else {
		c.Header("Cache-Control", "no-store")
	}

	c.Data(status, contentType(name), data)
}

// servePage sends a page made at startup, as serveFile sends one from the
// build.
func servePage(c *gin.Context, status int, page []byte) {
	c.Header("Cache-Control", "no-store")
	c.Data(status, contentType(adminPage), page)
}

// contentType maps an extension to a MIME type explicitly.
//
// http.DetectContentType is not usable here: it sniffs content, and for
// JavaScript and CSS it returns text/plain. With X-Content-Type-Options set to
// nosniff — which the security headers do set — a browser refuses to execute or
// apply either, and the page loads blank with no error anyone can act on.
func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".webmanifest":
		return "application/manifest+json"
	case ".map":
		return "application/json; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
