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

package middlewares

import (
	"strings"

	"github.com/gin-gonic/gin"
)

// Sources are origins beyond this one that a page may load scripts from, draw
// frames and pictures from, and send requests to.
type Sources struct {
	Script  []string
	Frame   []string
	Image   []string
	Connect []string
}

// Pages say what the server's pages may use beyond this origin, by where they
// are. The site's pages draw Stripe's card field while Stripe takes the
// payments: the portal's Pay page and the page an invoice's link opens, and
// every page of the site with them, as the site is one application that moves
// from page to page without loading another. Admin's pages take no card, and
// are allowed none of that, so a script injected into one cannot send what
// staff see to Stripe's API either.
type Pages struct {
	// Admin is where admin's pages are: that address and every one under it,
	// which is every address there is where admin has one of its own ("/").
	// Empty, every page is the site's.
	Admin string
	// Site is what the site's pages, at every other address, may use.
	Site Sources
	// SiteOpensWindows says that a payment on the site's pages may open a
	// window of somebody else's, which has to answer the page: the sign-in of
	// the bank a customer pays from, or Google Pay's, opened by Stripe.
	SiteOpensWindows bool
	// AdminMay is what admin's pages may use: nothing beside the site, and
	// at an address of their own the site's pictures, as the emails admin
	// shows have the business's logo from there.
	AdminMay Sources
}

// admins reports whether the page at path is admin's.
func (p Pages) admins(path string) bool {
	return p.Admin == "/" || (p.Admin != "" && (path == p.Admin || strings.HasPrefix(path, p.Admin+"/")))
}

// SecurityHeaders sets the response headers that constrain what a browser will
// do with this origin.
//
// The server hosts its own single-page application, so the policy can be strict
// in a way a general-purpose API's cannot: everything is same-origin, but for
// what pages says the site's pages may use, which is Stripe's and nobody
// else's.
//
// scriptHashes are the CSP hashes of the pages' inline scripts (api/ui works
// them out from the built pages at startup). Each page has one, which sets the
// colour mode before the first paint, so that somebody who chose dark does not
// see a white flash on every load. Allowing exactly that script, by its hash,
// is what lets script-src leave out 'unsafe-inline', so a script somebody
// manages to inject into a page does not run.
func SecurityHeaders(hstsEnabled bool, pages Pages, scriptHashes ...string) gin.HandlerFunc {
	admin := policy(pages.AdminMay, scriptHashes)
	site := policy(pages.Site, scriptHashes)

	return func(c *gin.Context) {
		// A page tells no other site its address, which may hold what opens an
		// invoice, and is cut off from any window of another site's: from the
		// one it was opened by, and from those it opens.
		csp, referrer, opener := site, "no-referrer", "same-origin"
		switch {
		case pages.admins(c.Request.URL.Path):
			csp = admin
		case pages.SiteOpensWindows:
			// Both would stop a customer who pays from a bank account from
			// signing in to it. The bank's window could not answer the page,
			// so the page may keep hold of the windows it opens; it is still
			// cut off from the one it was opened by. And Stripe's frames could
			// not tell which site they are on, so they are told the site's
			// address, and never the rest of the page's. Google Pay's window is
			// cut off by the first of them as a bank's is.
			referrer, opener = "strict-origin", "same-origin-allow-popups"
		}
		h := c.Writer.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", referrer)
		// Only features browsers know are named: Chrome warns in the console
		// of every page about one it does not, as it did about interest-cohort
		// once it dropped the trial that feature belonged to. And payment is
		// not among them: turned off here, it would be off in Stripe's frames
		// too, and neither Apple Pay nor Google Pay would open.
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", opener)

		// HSTS is opt-in because it is sticky and unrecoverable from the server
		// side: a browser that has seen it refuses plain HTTP to this host for
		// max-age seconds regardless of what the server later says. Sending it
		// from a deployment that is not fully on HTTPS locks people out.
		if hstsEnabled {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		c.Next()
	}
}

// policy is the Content-Security-Policy of a page that may use from beyond
// this origin what from says, and run the inline scripts whose hashes are
// scriptHashes.
func policy(from Sources, scriptHashes []string) string {
	// style-src keeps 'unsafe-inline': Bootstrap and Vue set styles on
	// elements as the page runs, and a style cannot run code. Stripe's card
	// field needs nothing more: it draws itself in frames of Stripe's.
	//
	// connect-src is the control that matters most after script-src: it stops
	// a script that does run from sending anything it can read on the page (an
	// invoice, a customer's address, a sign-in link) to another origin.
	//
	// frame-src is written only when frames are drawn from elsewhere: until
	// then default-src 'self' says the same.
	directives := []string{
		"default-src 'self'",
		"base-uri 'self'",
		directive("script-src", scriptHashes, from.Script),
		"style-src 'self' 'unsafe-inline'",
		directive("img-src", []string{"data:"}, from.Image),
		"font-src 'self' data:",
		directive("connect-src", nil, from.Connect),
	}
	if len(from.Frame) > 0 {
		directives = append(directives, directive("frame-src", nil, from.Frame))
	}
	return strings.Join(append(directives,
		"form-action 'self'",
		"frame-ancestors 'none'",
		"object-src 'none'",
	), "; ")
}

// directive is name allowing this origin, then what else of the page's own
// (its scripts, by their hashes, or pictures written into it), then the
// origins.
func directive(name string, own, origins []string) string {
	words := append([]string{name, "'self'"}, own...)
	return strings.Join(append(words, origins...), " ")
}
