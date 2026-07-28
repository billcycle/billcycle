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
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/billcycle/billcycle/services/secrets"
)

// An email is written once, when it is queued, and kept as two copies
// (models.Email's Written and Shown): what goes, sealed, and what See the
// message shows. Writing it then means that editing a template, the
// business's details, the logo or the accent never changes an email already
// queued or sent, that what staff see is what the customer got, and that a
// template that fails later cannot strand the outbox.

// maxCopy is the most either copy may take once deflated, sealed or put in
// base64: a MySQL TEXT, the smallest column of the four engines'. An email
// too long for it is refused when it is queued rather than cut.
const maxCopy = 65535

// maxWritten is the most an email may be once inflated again: more than
// any written fits, so that a damaged copy cannot fill the memory.
const maxWritten = 4 << 20

// sent is an email as it goes: its HTML and the plain text made from it.
type sent struct {
	HTML string `json:"html"`
	Text string `json:"text"`
}

// sealWritten is r as the worker sends it, deflated and sealed.
func sealWritten(s *secrets.Secrets, r Rendered) (string, error) {
	// Two strings always encode.
	b, _ := json.Marshal(sent{HTML: r.HTML, Text: r.Text})
	sealed, err := s.SealWritten(deflate(b))
	if err == nil && len(sealed) > maxCopy {
		err = fmt.Errorf("it is %d bytes as written, sealed, and at most %d can be kept", len(sealed), maxCopy)
	}
	return sealed, err
}

// openWritten is the email sealWritten sealed.
func openWritten(s *secrets.Secrets, sealed string) (sent, error) {
	b, err := s.OpenWritten(sealed)
	if err != nil {
		return sent{}, err
	}
	if b, err = inflate(b); err != nil {
		return sent{}, fmt.Errorf("read it as written: %w", err)
	}
	var out sent
	if err := json.Unmarshal(b, &out); err != nil {
		return sent{}, fmt.Errorf("read it as written: %w", err)
	}
	return out, nil
}

// packShown is an email's HTML as See the message shows it, deflated and in
// base64.
func packShown(html string) (string, error) {
	out := base64.StdEncoding.EncodeToString(deflate([]byte(html)))
	if len(out) > maxCopy {
		return "", fmt.Errorf("it is %d bytes as shown, deflated, and at most %d can be kept", len(out), maxCopy)
	}
	return out, nil
}

// unpackShown is the HTML packShown packed.
func unpackShown(packed string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(packed)
	if err != nil {
		return "", fmt.Errorf("read it as shown: %w", err)
	}
	if b, err = inflate(b); err != nil {
		return "", fmt.Errorf("read it as shown: %w", err)
	}
	return string(b), nil
}

// deflate is b deflated, as small as it goes: an email is written once and
// read seldom.
func deflate(b []byte) []byte {
	var out bytes.Buffer
	// NewWriter fails only on a level it does not have, and Write and Close
	// only when out does, which a bytes.Buffer never does.
	w, _ := flate.NewWriter(&out, flate.BestCompression)
	_, _ = w.Write(b)
	_ = w.Close()
	return out.Bytes()
}

// inflate is what deflate deflated, refused if it would be more than
// maxWritten.
func inflate(b []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(b))
	out, err := io.ReadAll(io.LimitReader(r, maxWritten+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxWritten {
		return nil, errors.New("it is longer than any email is")
	}
	return out, nil
}
