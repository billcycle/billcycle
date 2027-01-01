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

package earlierpath_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/earlier/earlierpath"
)

func TestReduce(t *testing.T) {
	for _, tc := range []struct{ name, target, want string }{
		{"as it is", "/shared/view/invoice/7f3a9c", "/shared/view/invoice/7f3a9c"},
		{"with its query", "/index.cgi?doc=invoice&key=7f3a9c", "/index.cgi?doc=invoice&key=7f3a9c"},
		{"a letter escaped", "/shared/view/%69nvoice/7f3a9c", "/shared/view/invoice/7f3a9c"},
		{"escapes in small letters", "/a%2fb?k=%3d%26", "/a%2Fb?k=%3D%26"},
		{"a space and what is not plain English", "/view/n° 12 ?q=a b", "/view/n%C2%B0%2012%20?q=a%20b"},
		{"what a browser escapes", `/a"b<c>{d}|e^f` + "`", "/a%22b%3Cc%3E%7Bd%7D%7Ce%5Ef%60"},
		{"what a path holds as it is", "/a!$&'()*+,;=:@b", "/a!$&'()*+,;=:@b"},
		{"a question mark in the query", "/a?b=c?d", "/a?b=c?d"},
		{"an escaped question mark in the path", "/a%3Fb", "/a%3Fb"},
		{"an empty query", "/a?", "/a?"},
		{"after a #", "/a/b?c=d#top", "/a/b?c=d"},
		{"tabs and line breaks", "/a/\tb\r\n/c", "/a/b/c"},
		{"spaces at either end", "  /a/b \x00", "/a/b"},
		{"a backslash in the path", `/a\b?c=\`, "/a/b?c=%5C"},
		{"dot segments", "/a/./b/../c", "/a/c"},
		{"a dot segment escaped", "/a/%2e/b/%2E%2E/c", "/a/c"},
		{"dots at the end", "/a/b/..", "/a/"},
		{"a dot at the end", "/a/b/.", "/a/b/"},
		{"above the root", "/../../a", "/a"},
		{"dots in a segment", "/a/b.c/..d/", "/a/b.c/..d/"},
		{"dots in the query", "/a?b=../c", "/a?b=../c"},
		{"a percent sign that starts no escape", "/a%zz%4", "/a%25zz%254"},
		{"two slashes", "//a//b", "//a//b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := earlierpath.Reduce(tc.target); got != tc.want {
				t.Errorf("Reduce(%q) = %q, want %q", tc.target, got, tc.want)
			}
		})
	}
}

// What an email wrote and what a browser sends for it hash alike.
func TestHashIsOfThePathAsABrowserSendsIt(t *testing.T) {
	for _, tc := range []struct{ name, written, sent string }{
		{"escapes", "/shared/view/invoice/ab cd?x=é", "/shared/view/invoice/ab%20cd?x=%C3%A9"},
		{"case of the escapes", "/a%2fb", "/a%2Fb"},
		{"a letter escaped", "/%73hared/x", "/shared/x"},
		{"a fragment", "/a?b=1#c", "/a?b=1"},
		{"dots", "/shared/../shared/./x", "/shared/x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if earlierpath.Hash(tc.written) != earlierpath.Hash(tc.sent) {
				t.Errorf("%q and %q hash differently", tc.written, tc.sent)
			}
		})
	}
	for _, tc := range []struct{ name, a, b string }{
		{"an escaped slash", "/a%2Fb", "/a/b"},
		{"an escaped ampersand", "/a?b=1%262", "/a?b=1&2"},
		{"the case of the path", "/Shared/x", "/shared/x"},
		{"a query or none", "/a?", "/a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if earlierpath.Hash(tc.a) == earlierpath.Hash(tc.b) {
				t.Errorf("%q and %q hash alike", tc.a, tc.b)
			}
		})
	}
	if h := earlierpath.Hash("/a"); len(h) != 64 || strings.Trim(h, "0123456789abcdef") != "" {
		t.Errorf("Hash = %q, want 64 hexadecimal digits", h)
	}
}

// A hash is one as Hash writes it, so that a hash an import file gives is
// one BillCycle would have kept.
func TestIsHash(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		want bool
	}{
		{"Hash's", earlierpath.Hash("/billing/invoices/view/7f3a"), true},
		{"in capitals", strings.ToUpper(earlierpath.Hash("/billing/invoices/view/7f3a")), false},
		{"too short", strings.Repeat("a", 63), false},
		{"too long", strings.Repeat("a", 65), false},
		{"not hexadecimal", strings.Repeat("g", 64), false},
		{"empty", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := earlierpath.IsHash(tc.s); got != tc.want {
				t.Errorf("IsHash(%q) = %v, want %v", tc.s, got, tc.want)
			}
		})
	}
}

func TestEscaped(t *testing.T) {
	for _, tc := range []struct {
		target string
		want   bool
	}{
		{"/a/b?c=d", true},
		{"/a%20b?c=%C3%A9", true},
		{"/a%2", false},
		{"/a%", false},
		{"/a%zz", false},
		{"/a?b=%g1", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			if got := earlierpath.Escaped(tc.target); got != tc.want {
				t.Errorf("Escaped(%q) = %v, want %v", tc.target, got, tc.want)
			}
		})
	}
}

func TestAnswered(t *testing.T) {
	for _, tc := range []struct {
		target string
		want   bool
	}{
		{"/", true},
		{"/?invoice=7", true},
		{"/api/v1/portal/session", true},
		{"/api", true},
		{"/admin", true},
		{"/admin/customers", true},
		{"/health", true},
		{"/brand/logo.png", true},
		{"/i/abc-def", true},
		{"/q/abc-def", true},
		{"/r/abc-def", true},
		{"/assets/js/a1b2.js", true},
		{"/index.html", true},
		{"/admin.html?x=1", true},
		{"/favicon.ico", true},
		{"/robots.txt", true},
		{"/invoices", true},
		{"/invoices/INV-2026-0001", true},
		{"/Invoices/view/7f3a9c", true},
		{"/sign-in/link", true},
		{"/%69nvoices", true},
		{"/x/../invoices", true},
		{"/shared/view/invoice/7f3a9c", false},
		{"/index.cgi?doc=invoice&key=7f3a9c", false},
		{"/invoice/7f3a9c", false},
		{"/healthy/7f3a9c", false},
		{"/apis/7f3a9c", false},
		{"//invoices", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			if got := earlierpath.Answered(tc.target); got != tc.want {
				t.Errorf("Answered(%q) = %v, want %v", tc.target, got, tc.want)
			}
		})
	}
}

// routePath is a path the site's router gives a page.
var routePath = regexp.MustCompile(`\bpath:\s*"([^"]*)"`)

// Every page of the site's router is a path BillCycle answers itself. The
// router's children are all the root's, the portal's frame, and are read
// as paths under it; its last routes, which find the page for any other
// path, start with a parameter, and stand for no path of their own.
func TestTheSitesPagesAreAnswered(t *testing.T) {
	data, err := os.ReadFile("../../../frontend/src/router/routes.ts")
	if err != nil {
		t.Fatal(err)
	}
	found := routePath.FindAllStringSubmatch(string(data), -1)
	if len(found) < 10 {
		t.Fatalf("the router has %d paths, which is not the router this test reads", len(found))
	}
	for _, m := range found {
		p := m[1]
		if strings.HasPrefix(strings.TrimPrefix(p, "/"), ":") {
			continue
		}
		target := "/" + strings.TrimPrefix(p, "/")
		if !earlierpath.Answered(target) {
			t.Errorf("the site's router has a page at %s, which Answered does not know: add its first segment to own",
				target)
		}
	}
}

// Every file the interface is built with that is served from the root is a
// path BillCycle answers itself.
func TestTheInterfacesFilesAreAnswered(t *testing.T) {
	files, err := os.ReadDir("../../../frontend/public")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("frontend/public holds nothing, which is not the folder this test reads")
	}
	for _, f := range files {
		if !earlierpath.Answered("/" + f.Name()) {
			t.Errorf("frontend/public/%s is served at /%s, which Answered does not know: add it to own", f.Name(),
				f.Name())
		}
	}
}
