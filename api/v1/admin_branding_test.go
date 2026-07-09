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

package v1_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/billcycle/billcycle/models"
)

type fileBody struct {
	ID          uint64 `json:"id"`
	Purpose     string `json:"purpose"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

// pngOf is a PNG w by h pixels.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0x2f, G: 0x5b, B: 0xff, A: 0xff})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// upload sends data as a form's file, named name, with fields beside it, to
// path as cookie's, as the page sends a file it uploads.
func (a *api) upload(path string, cookie *http.Cookie, name string, data []byte,
	fields map[string]string) *httptest.ResponseRecorder {
	a.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			a.t.Fatal(err)
		}
	}
	fw, err := w.CreateFormFile("file", name)
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		a.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		a.t.Fatal(err)
	}
	return a.do(request{method: http.MethodPost, path: path, raw: b.Bytes(), cookie: cookie,
		header: map[string]string{"Content-Type": w.FormDataContentType()}})
}

// A picture chosen on Settings › Branding is kept for its setting, unkept
// until the page is saved with it, by whoever may change the business's
// settings; anyone else is refused, and so is what is not a picture for one
// of the brand's settings.
func TestUploadingTheBrandsPictures(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	const path = "/api/v1/admin/settings/branding/files"

	rec := a.upload(path, sam, "fjord-works.png", pngOf(t, 600, 120), map[string]string{"purpose": "logo"})
	expect(t, rec, http.StatusCreated, "")
	got := decode[fileBody](t, rec)
	if got.ID == 0 || got.Purpose != "logo" || got.Name != "fjord-works.png" || got.ContentType != "image/png" ||
		got.Width != 600 || got.Height != 120 || got.Bytes == 0 {
		t.Errorf("kept %+v", got)
	}
	var f models.StoredFile
	if err := a.db.Omit("content").Take(&f, got.ID).Error; err != nil || f.Kept || f.CreatedBy != "Sam Ortiz" {
		t.Errorf("stored %+v (%v)", f, err)
	}

	tests := []struct {
		name   string
		cookie *http.Cookie
		file   []byte
		fields map[string]string
		status int
		code   string
	}{
		{"by a viewer", a.signIn("kim", kimPassword, computerUA), pngOf(t, 600, 120),
			map[string]string{"purpose": "logo"}, http.StatusForbidden, "forbidden"},
		{"for no setting", sam, pngOf(t, 600, 120), map[string]string{"purpose": "quote_proof"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"without a purpose", sam, pngOf(t, 600, 120), nil, http.StatusUnprocessableEntity, "validation_failed"},
		{"an SVG", sam, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), map[string]string{"purpose": "logo"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"an icon not square", sam, pngOf(t, 64, 32), map[string]string{"purpose": "icon"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a logo too large", sam, append(pngOf(t, 600, 120), make([]byte, 2<<20)...),
			map[string]string{"purpose": "logo"}, http.StatusRequestEntityTooLarge, "too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.upload(path, tt.cookie, "picture.png", tt.file, tt.fields), tt.status, tt.code)
		})
	}
	if n := a.rows(&models.StoredFile{}); n != 1 {
		t.Errorf("%d files kept, want the logo alone", n)
	}
}
