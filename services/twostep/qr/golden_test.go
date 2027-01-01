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

package qr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Codes that macOS's own QR reader, Core Image, read back as written: the
// text, the version, level M, the mask, and every data codeword. Each is
// kept in testdata as rows of 1s (dark) and 0s (light), its quiet zone left
// out, and must come out module for module the same. The two links are as
// services/twostep makes them for RFC 6238's secret.
func TestGolden(t *testing.T) {
	const secret = "?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer="
	const rest = "&algorithm=SHA1&digits=6&period=30"
	const long = "Fjord%20Works%20%26%20Sons%20Plumbing%2C%20Heating%20and%20Billing"
	tests := []struct {
		file          string
		text          string
		version, mask int
	}{
		{"v01-billcycle.txt", "BillCycle", 1, 2},
		{"v05-portal-link.txt", "https://billing.example.com/portal/invoices/INV-2026-0042?view=pdf&lang=en-US", 5, 2},
		{"v07-otpauth.txt", "otpauth://totp/BillCycle:alex" + secret + "BillCycle" + rest, 7, 4},
		{"v11-otpauth-long.txt", "otpauth://totp/" + long + ":first.last" + secret + long + rest, 11, 2},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", tt.file))
			if err != nil {
				t.Fatal(err)
			}
			c := mustEncode(t, tt.text)
			if c.version != tt.version || c.mask != tt.mask {
				t.Fatalf("version %d, mask %d; want %d, %d", c.version, c.mask, tt.version, tt.mask)
			}
			rows := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n")
			if len(rows) != c.Size() {
				t.Fatalf("%d rows for a code %d across", len(rows), c.Size())
			}
			for y, row := range rows {
				if len(row) != c.Size() {
					t.Fatalf("row %d is %d long", y, len(row))
				}
				for x := range row {
					if c.Dark(x, y) != (row[x] == '1') {
						t.Fatalf("module %d,%d differs", x, y)
					}
				}
			}
		})
	}
}
