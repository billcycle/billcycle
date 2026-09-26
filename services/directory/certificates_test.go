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

package directory_test

import (
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// The certificates of an authority are named by whom they are for, and
// when they stop working, in the order given; anything else in the text is
// passed over.
func TestCertificatesAreNamedByWhomTheyAreFor(t *testing.T) {
	authority := ldapserver.Start(t, ldapserver.Config{}).Authority()
	block, _ := pem.Decode([]byte(authority))
	c, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not one")}))
	broken := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("not one")}))
	got := directory.Certificates("a note\n" + authority + key + broken + authority)
	want := directory.Certificate{Subject: c.Subject.String(), ExpiresAt: c.NotAfter.UTC()}
	if c.Subject.CommonName != "" || len(got) != 2 || got[0] != want || got[1] != want {
		t.Fatalf("Certificates = %+v, want %+v twice", got, want)
	}
	if got := directory.Certificates(""); got != nil {
		t.Fatalf("no certificate: %+v", got)
	}
}
