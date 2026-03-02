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

package utils

import "strings"

// Agent is what a browser says it is, as a list of the places somebody is
// signed in names it: "Chrome on a Mac". It is read from the user agent,
// which a browser writes as it likes, so it is a good guess and no more,
// and it decides nothing.
type Agent struct {
	// Browser is the browser by its own name, such as Chrome, or "" when the
	// user agent names none BillCycle knows.
	Browser string
	// System is what it runs on, as a code the interface has words for (mac,
	// iphone, ipad, windows, android, chromeos, linux), or "".
	System string
	// Device is computer, phone or tablet: enough for somebody to tell their
	// phone from their computer, and computer when nothing says otherwise.
	Device string
}

// browsers are the browsers by a word only their user agents carry, in the
// order to look for them: each of the later ones names an earlier one too,
// as Edge's carries Chrome's and Chrome's carries Safari's.
var browsers = []struct{ mark, name string }{
	{"edg/", "Edge"},
	{"edga/", "Edge"},
	{"edgios", "Edge"},
	{"opr/", "Opera"},
	{"opera", "Opera"},
	{"samsungbrowser", "Samsung Internet"},
	{"firefox/", "Firefox"},
	{"fxios", "Firefox"},
	{"crios", "Chrome"},
	{"chrome/", "Chrome"},
	{"safari/", "Safari"},
}

// systems are the systems by a word in their user agents, in the order to
// look for them: an iPhone's says "like Mac OS X", and Android's says Linux.
// ChromeOS's is "CrOS" and a space, as "microsoft" holds the letters too.
var systems = []struct{ mark, code string }{
	{"iphone", "iphone"},
	{"ipad", "ipad"},
	{"android", "android"},
	{"windows", "windows"},
	{"cros ", "chromeos"},
	{"macintosh", "mac"},
	{"mac os x", "mac"},
	{"linux", "linux"},
}

// ReadAgent reads a user agent.
func ReadAgent(userAgent string) Agent {
	ua := strings.ToLower(userAgent)
	var a Agent
	for _, b := range browsers {
		if strings.Contains(ua, b.mark) {
			a.Browser = b.name
			break
		}
	}
	for _, s := range systems {
		if strings.Contains(ua, s.mark) {
			a.System = s.code
			break
		}
	}
	switch {
	case strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") ||
		(strings.Contains(ua, "android") && !strings.Contains(ua, "mobile")):
		a.Device = "tablet"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "mobile"):
		a.Device = "phone"
	default:
		a.Device = "computer"
	}
	return a
}
