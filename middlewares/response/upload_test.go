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

package response_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// part is one part of a form: a field, or a file when it has a file name.
type part struct {
	name, file, value string
}

// form is parts as a browser sends them in a multipart form.
func form(t *testing.T, parts ...part) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range parts {
		var err error
		if p.file != "" {
			fw, ferr := w.CreateFormFile(p.name, p.file)
			if ferr == nil {
				_, err = fw.Write([]byte(p.value))
			} else {
				err = ferr
			}
		} else {
			err = w.WriteField(p.name, p.value)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), b.Bytes()
}

// A form's file and fields are read as they came, and what is not a form of
// one file within its limit is refused, saying why.
func TestUpload(t *testing.T) {
	const limit = 2 << 20
	many := make([]part, 0, 80)
	for range 80 {
		many = append(many, part{name: "note", value: strings.Repeat("x", 1000)})
	}
	tests := []struct {
		name   string
		kind   string
		body   []byte
		status int
		code   string
	}{
		{"a JSON body", "application/json", []byte(`{"purpose":"logo"}`), http.StatusBadRequest, "bad_request"},
		{"no file", "", nil, http.StatusUnprocessableEntity, "validation_failed"},
		{"two files", "", nil, http.StatusBadRequest, "bad_request"},
		{"a file too large", "", nil, http.StatusRequestEntityTooLarge, "too_large"},
		{"a field too long", "", nil, http.StatusBadRequest, "bad_request"},
		{"a form too long", "", nil, http.StatusRequestEntityTooLarge, "too_large"},
		{"a form cut short", "", nil, http.StatusBadRequest, "bad_request"},
		{"a part with a broken head", "multipart/form-data; boundary=B",
			[]byte("--B\r\nno colon here\r\n\r\nabc\r\n--B--\r\n"), http.StatusBadRequest, "bad_request"},
	}
	bodies := map[string][]part{
		"no file":          {{name: "purpose", value: "logo"}},
		"two files":        {{name: "file", file: "a.png", value: "a"}, {name: "file", file: "b.png", value: "b"}},
		"a file too large": {{name: "file", file: "a.png", value: strings.Repeat("x", limit+1)}},
		"a field too long": {{name: "purpose", value: strings.Repeat("x", 1025)}, {name: "file", file: "a.png", value: "a"}},
		"a form too long":  append([]part{{name: "file", file: "a.png", value: strings.Repeat("x", limit)}}, many...),
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, body := tt.kind, tt.body
			if parts, ok := bodies[tt.name]; ok {
				kind, body = form(t, parts...)
			}
			if tt.name == "a form cut short" {
				kind, body = form(t, part{name: "file", file: "a.png", value: "abc"})
				body = body[:len(body)-10]
			}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/t", bytes.NewReader(body))
			req.Header.Set("Content-Type", kind)
			w := run(t, func(c *gin.Context) {
				if _, ok := response.Upload(c, limit); ok {
					t.Error("Upload took it")
				}
			}, req)
			if w.Code != tt.status || decode(t, w).Code != tt.code {
				t.Errorf("= %d %s, want %d %s", w.Code, w.Body, tt.status, tt.code)
			}
		})
	}

	t.Run("a file and its purpose", func(t *testing.T) {
		kind, body := form(t, part{name: "purpose", value: "logo"},
			part{name: "file", file: `C:\Brand\logo.png`, value: "\x89PNG"})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/t", bytes.NewReader(body))
		req.Header.Set("Content-Type", kind)
		var got response.Uploaded
		run(t, func(c *gin.Context) {
			up, ok := response.Upload(c, limit)
			if !ok {
				t.Fatal("Upload refused it")
			}
			got = up
		}, req)
		if got.Name != `C:\Brand\logo.png` && got.Name != "logo.png" {
			t.Errorf("named %q", got.Name)
		}
		if string(got.Data) != "\x89PNG" || got.Fields["purpose"] != "logo" || len(got.Fields) != 1 {
			t.Errorf("read %q and %v", got.Data, got.Fields)
		}
	})
}
