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

package directory

import (
	"cmp"
	"crypto/x509"
	"encoding/pem"
	"time"
)

// Certificate is one of an authority's certificates, as Settings › Staff
// sign-in names it: by whom it is for, and when it stops working.
type Certificate struct {
	// Subject is its subject's common name, or the whole subject where it
	// has none.
	Subject   string
	ExpiresAt time.Time
}

// Certificates are the certificates in PEM text, in order. What is not a
// certificate is passed over.
func Certificates(text string) []Certificate {
	var out []Certificate
	rest := []byte(text)
	for {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			return out
		}
		c, err := x509.ParseCertificate(block.Bytes)
		if block.Type != "CERTIFICATE" || err != nil {
			continue
		}
		out = append(out, Certificate{Subject: cmp.Or(c.Subject.CommonName, c.Subject.String()), ExpiresAt: c.NotAfter.UTC()})
	}
}
