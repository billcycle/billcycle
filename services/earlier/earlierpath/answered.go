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

package earlierpath

import (
	"slices"
	"strings"
)

// own are the first segments of every path BillCycle answers itself,
// whatever follows them, as they are written in lower case: the API's and
// the server's (api/ui), admin's pages (ui.AdminPath), the document links'
// (services/links), the files the interface is built with, which are
// served from the root (frontend/public, and Vite's assets and its two
// pages), and the site's pages (frontend/src/router/routes.ts). The root
// itself is the portal's home.
//
// An earlier path among them could never be answered for an earlier link,
// or would take the page from whoever opens it, so an import file that
// carries one has a problem. The site's router finds a page whatever the
// case of its address, so these are compared without it. The tests keep
// this list beside the router and the files the interface is built with.
var own = []string{
	// The server's own.
	"api", "brand", "health", "metrics", "swagger", "admin",
	// The links in documents' emails.
	"i", "q", "r",
	// The interface's files.
	"assets", "index.html", "admin.html", "favicon.ico", "favicon.svg", "apple-touch-icon.png", "icon-192.png",
	"icon-512.png", "icon-512-maskable.png", "robots.txt", "site.webmanifest",
	// The site's pages.
	"invoices", "quotes", "pay", "subscriptions", "payments", "payment-methods", "account", "accounts", "people",
	"signing-in", "emails", "paid", "sign-in", "stand-in",
}

// Answered reports whether BillCycle answers target's path itself, its
// query aside: the root, or a path whose first segment is one of its own.
func Answered(target string) bool {
	p, _, _ := strings.Cut(Reduce(target), "?")
	if p == "/" {
		return true
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	return slices.Contains(own, strings.ToLower(first))
}
