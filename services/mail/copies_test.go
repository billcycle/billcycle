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

package mail

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/services/secrets"
)

// noise is n bytes that do not deflate: each a hex digit of a hash of the
// one before, as an email of nothing but a long code would be.
func noise(n int) string {
	var b strings.Builder
	sum := sha256.Sum256([]byte("noise"))
	for b.Len() < n {
		b.WriteString(hex.EncodeToString(sum[:]))
		sum = sha256.Sum256(sum[:])
	}
	return b.String()[:n]
}

// An email is kept as it was written: sealed as it goes, and as it is
// shown, each copy deflated, and each read back as it was.
func TestAnEmailIsKeptAsWritten(t *testing.T) {
	keys, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	r := Rendered{Subject: "A test", HTML: "<p>Sign in: https://billing.fjord.example/sign-in#abc</p>" + strings.Repeat("<p>More</p>", 500),
		Text: "Sign in: https://billing.fjord.example/sign-in#abc"}
	sealed, err := sealWritten(keys, r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "sign-in") || len(sealed) > len(r.HTML)/4 {
		t.Fatalf("sealed as %d bytes: %q", len(sealed), sealed[:40])
	}
	got, err := openWritten(keys, sealed)
	if err != nil || got.HTML != r.HTML || got.Text != r.Text {
		t.Fatalf("opened %+v, %v", got, err)
	}
	packed, err := packShown(r.HTML)
	if err != nil || len(packed) > len(r.HTML)/4 {
		t.Fatalf("packed as %d bytes, %v", len(packed), err)
	}
	if shown, err := unpackShown(packed); err != nil || shown != r.HTML {
		t.Fatalf("unpacked %d bytes, %v", len(shown), err)
	}
}

// An email too long to keep in either copy, once deflated, is refused as
// it is queued rather than cut; and a copy that is not one is refused as it
// is read, as is one that would inflate past any email.
func TestACopyThatCannotBeKept(t *testing.T) {
	keys, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	long := noise(2 * maxCopy)
	if _, err := sealWritten(keys, Rendered{HTML: long}); err == nil ||
		!strings.Contains(err.Error(), "as written, sealed, and at most 65535 can be kept") {
		t.Errorf("sealWritten = %v, want it refused", err)
	}
	if _, err := packShown(long); err == nil || !strings.Contains(err.Error(), "as shown, deflated, and at most 65535 can be kept") {
		t.Errorf("packShown = %v, want it refused", err)
	}
	huge := base64.StdEncoding.EncodeToString(deflate(bytes.Repeat([]byte{' '}, maxWritten+1)))
	tests := []struct {
		name, packed, says string
	}{
		{"not base64", "not base64!", "read it as shown: illegal base64"},
		{"not deflated", base64.StdEncoding.EncodeToString([]byte("<p>Hi</p>")), "read it as shown: flate"},
		{"longer than any email", huge, "read it as shown: it is longer than any email is"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := unpackShown(tt.packed); err == nil || !strings.HasPrefix(err.Error(), tt.says) {
				t.Errorf("unpackShown = %v, want %q", err, tt.says)
			}
		})
	}
}

// The mark an email is kept with to be shown becomes the line naming the
// file it carried, in the accent it was written in, or goes when it carried
// none. A mark that is not one BillCycle writes names nothing.
func TestTheFileItCarriedIsNamedWhereItWasMarked(t *testing.T) {
	c := newRenderer(t, fjordWorks()).catalog("en")
	line := string(attachedLine(c, "#197f64", "INV-2026-0042.pdf", 2))
	tests := []struct {
		name, doc, file, want string
	}{
		{"marked, carrying a file", "<p>Hi</p>" + string(attachedMarkOf("#197f64")) + "</td>", "INV-2026-0042.pdf",
			"<p>Hi</p>" + line + "</td>"},
		{"marked, carrying none", "<p>Hi</p>" + string(attachedMarkOf("#197f64")) + "</td>", "", "<p>Hi</p></td>"},
		{"not marked", "<p>Hi</p></td>", "INV-2026-0042.pdf", "<p>Hi</p></td>"},
		{"marked in a colour BillCycle does not keep", "<p>Hi</p><!--attached:red;}--></td>", "INV-2026-0042.pdf",
			"<p>Hi</p></td>"},
		{"a mark never closed", "<p>Hi</p><!--attached:#197f64</td>", "INV-2026-0042.pdf",
			"<p>Hi</p><!--attached:#197f64</td>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withAttached(tt.doc, c, tt.file, 2); got != tt.want {
				t.Errorf("withAttached = %q\nwant %q", got, tt.want)
			}
		})
	}
	if !strings.Contains(line, `style="color:#197f64;text-decoration:none;">INV-2026-0042.pdf</a> · PDF, 2 pages</p>`) {
		t.Errorf("the line: %s", line)
	}
}
