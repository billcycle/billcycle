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

package config

import (
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestTheReaderReadsWhatParses(t *testing.T) {
	var r reader
	t.Setenv("BILLCYCLE_TEST_INT", "-3")
	t.Setenv("BILLCYCLE_TEST_DUR", "1m30s")
	if got := r.int("BILLCYCLE_TEST_INT", 7); got != -3 {
		t.Errorf("int = %d, want -3", got)
	}
	if got := r.int("BILLCYCLE_TEST_UNSET", 7); got != 7 {
		t.Errorf("int of nothing = %d, want the default", got)
	}
	if got := r.duration("BILLCYCLE_TEST_DUR", time.Second); got != 90*time.Second {
		t.Errorf("duration = %v, want 90s", got)
	}
	for raw, want := range map[string]bool{
		"true": true, "TRUE": true, "1": true, "t": true, "yes": true, "Y": true, "on": true, " yes ": true,
		"false": false, "0": false, "f": false, "no": false, "n": false, "off": false,
	} {
		t.Setenv("BILLCYCLE_TEST_BOOL", raw)
		if got := r.bool("BILLCYCLE_TEST_BOOL", !want); got != want {
			t.Errorf("bool(%q) = %v, want %v", raw, got, want)
		}
	}
	// Addresses and ranges of both families, as Gin takes them, with the spaces a
	// list written by hand has.
	t.Setenv("BILLCYCLE_TEST_PROXIES", "10.0.0.0/8, 192.0.2.7, 2001:db8::/32, ::1")
	if got := r.proxies("BILLCYCLE_TEST_PROXIES"); strings.Join(got, " ") != "10.0.0.0/8 192.0.2.7 2001:db8::/32 ::1" {
		t.Errorf("proxies = %q, want all four", got)
	}
	if got := r.proxies("BILLCYCLE_TEST_UNSET"); got != nil {
		t.Errorf("proxies of nothing = %q, want nobody trusted", got)
	}
	if len(r.unparsed) != 0 {
		t.Errorf("refused %v", r.unparsed)
	}
}

// What does not parse is kept, by name and as it was written, for Validate to refuse,
// and the default stands in meanwhile.
func TestTheReaderKeepsWhatDoesNotParse(t *testing.T) {
	var r reader
	t.Setenv("BILLCYCLE_TEST_INT", "ten")
	t.Setenv("BILLCYCLE_TEST_BOOL", "of")
	t.Setenv("BILLCYCLE_TEST_DUR", "60") // a bare number, which could mean seconds or nanoseconds
	if r.int("BILLCYCLE_TEST_INT", 7) != 7 || !r.bool("BILLCYCLE_TEST_BOOL", true) || r.duration("BILLCYCLE_TEST_DUR", time.Second) != time.Second {
		t.Error("a value that does not parse did not leave the default")
	}
	if got := strings.Join(r.unparsed, "; "); !strings.Contains(got, `BILLCYCLE_TEST_INT="ten"`) ||
		!strings.Contains(got, `BILLCYCLE_TEST_BOOL="of"`) || !strings.Contains(got, `BILLCYCLE_TEST_DUR="60"`) {
		t.Errorf("refused %q", got)
	}
}

// Gin takes addresses and CIDR ranges and nothing else, and refuses the whole list over
// one entry, so each of these is refused by name, and nobody is trusted meanwhile.
func TestTheReaderRefusesAProxyGinCannotRead(t *testing.T) {
	gin.SetMode(gin.TestMode) // without the warning Gin prints for an engine in debug mode
	for _, bad := range []string{"proxy.internal", "10.0.0.0/33", "192.0.2.300", "fe80::1%eth0", "10.0.0.0/"} {
		t.Run(bad, func(t *testing.T) {
			var r reader
			t.Setenv("BILLCYCLE_TEST_PROXIES", "10.0.0.0/8,"+bad)
			if got := r.proxies("BILLCYCLE_TEST_PROXIES"); got != nil {
				t.Errorf("proxies = %q, want nobody trusted", got)
			}
			if got := strings.Join(r.unparsed, "; "); !strings.Contains(got, `BILLCYCLE_TEST_PROXIES="`+bad+`"`) {
				t.Errorf("refused %q, want %q named", got, bad)
			}
			// What Gin itself makes of the list, so the two cannot drift apart.
			if err := gin.New().SetTrustedProxies([]string{"10.0.0.0/8", bad}); err == nil {
				t.Errorf("Gin reads %q, so it should not be refused", bad)
			}
		})
	}
}
