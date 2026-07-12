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

package files_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/testsupport"
)

// now is the tests' clock.
var now = time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)

// alex is the member of staff the tests upload as.
var alex = audit.Staff(3, "Alex Rivera")

// world is the service over a database of its own, with a clock a test moves.
type world struct {
	db    *gorm.DB
	svc   *files.Service
	clock time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, clock: now}
	w.svc = files.New(gdb, files.Options{Now: func() time.Time { return w.clock }}, testsupport.Logger())
	return w
}

// picture is a w by h PNG, its colour shading across it so that it is not one
// flat colour.
func picture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		for y := range h {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 256), G: uint8(y % 256), B: 0x2f, A: 0xff})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withText is the PNG p with a tEXt chunk after its head, as a file can carry
// words, a profile or anything else of its own beside its pixels.
func withText(t *testing.T, p []byte, words string) []byte {
	t.Helper()
	const head = 8 + 25 // the signature, and IHDR with its length, type and CRC
	data := append([]byte("Comment\x00"), words...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	body := append([]byte("tEXt"), data...)
	chunk = append(chunk, body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(body))
	out := append([]byte{}, p[:head]...)
	out = append(out, chunk...)
	return append(out, p[head:]...)
}

// encoded is img as a PNG.
func encoded(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// photo is a w by h JPEG.
func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// pdf is the start of a PDF, padded to size bytes.
func pdf(size int) []byte {
	b := []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n1 0 obj << /Type /Catalog >> endobj\n")
	for len(b) < size {
		b = append(b, byte(len(b)%251))
	}
	return b[:size]
}

// email is a saved email, as a mail app writes one to a .eml file.
const email = "From: Jamie Chen <jamie@harborpine.example>\r\nTo: billing@fjord.example\r\n" +
	"Subject: Re: Quote QUO-2026-0031\r\nDate: Fri, 4 Dec 2026 10:12:00 -0500\r\n\r\n" +
	"Yes, please go ahead with the quote as sent.\r\n"

// refusedOn says whether err is a refusal of the file, and of what kind.
func refusedOn(err error, code apierr.Code) bool {
	ae, ok := apierr.As(err)
	return ok && ae.Code == code && ae.Details["field"] != nil
}

// Each brand picture is kept as a PNG of its pixels alone, unkept, with its
// size, its hash, and who uploaded it; nothing else the file carried stays.
func TestPutKeepsABrandPictureAsAPNG(t *testing.T) {
	w := newWorld(t)
	tests := []struct {
		purpose string
		width   int
		height  int
	}{
		{models.FileLogo, 600, 120},
		{models.FileLogoDark, 400, 400},
		{models.FileIcon, 64, 64},
	}
	for _, tt := range tests {
		t.Run(tt.purpose, func(t *testing.T) {
			in := withText(t, picture(t, tt.width, tt.height), "<script>alert(1)</script>")
			f, err := w.svc.Put(t.Context(), files.Upload{Purpose: tt.purpose, Name: "brand.png", Data: in, By: alex})
			if err != nil {
				t.Fatal(err)
			}
			if f.ID == 0 || f.Kept || f.ContentType != "image/png" || f.Width != tt.width || f.Height != tt.height {
				t.Errorf("stored %+v", *f)
			}
			if f.CreatedByID != 3 || f.CreatedBy != "Alex Rivera" || !f.CreatedAt.Equal(now) || f.Name != "brand.png" {
				t.Errorf("stored as from %d %q at %v named %q", f.CreatedByID, f.CreatedBy, f.CreatedAt, f.Name)
			}
			if bytes.Contains(f.Content, []byte("tEXt")) || bytes.Contains(f.Content, []byte("alert")) {
				t.Error("the file's own chunk was kept")
			}
			sum := sha256.Sum256(f.Content)
			if f.SHA256 != hex.EncodeToString(sum[:]) || f.ByteCount != int64(len(f.Content)) {
				t.Errorf("hash %s, %d bytes, for %d bytes kept", f.SHA256, f.ByteCount, len(f.Content))
			}
			img, err := png.Decode(bytes.NewReader(f.Content))
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(5, 7); got != (color.NRGBA{R: 5, G: 7, B: 0x2f, A: 0xff}) && got != (color.RGBA{R: 5, G: 7, B: 0x2f, A: 0xff}) {
				t.Errorf("pixel (5, 7) is %v", got)
			}
			got, err := w.svc.Get(t.Context(), f.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Content, f.Content) {
				t.Error("the bytes read back differ from those kept")
			}
		})
	}
}

// Whatever a PNG was, it is kept as 8-bit colour and alpha, never 16 bits
// deep, which the PDFs' writer cannot draw: a picture of 16 bits, one of a
// palette and a grey one alike.
func TestPutDrawsEveryPNGAgainAt8Bits(t *testing.T) {
	w := newWorld(t)
	wide := image.Rect(0, 0, 420, 40)
	deep := image.NewNRGBA64(wide)
	deep.SetNRGBA64(3, 3, color.NRGBA64{R: 0xffff, A: 0xffff})
	paletted := image.NewPaletted(wide, color.Palette{color.Transparent, color.NRGBA{R: 0x2f, G: 0x5b, B: 0xff, A: 0xff}})
	paletted.SetColorIndex(3, 3, 1)
	grey := image.NewGray16(wide)
	tests := []struct {
		name string
		img  image.Image
	}{
		{"16 bits", deep},
		{"a palette", paletted},
		{"grey", grey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := w.svc.Put(t.Context(), files.Upload{Purpose: models.FileLogo, Name: "logo.png",
				Data: encoded(t, tt.img), By: alex})
			if err != nil {
				t.Fatal(err)
			}
			// The head: 8 bytes of signature, IHDR's length and type, its width
			// and height, then the bit depth and the colour type.
			if depth, kind := f.Content[24], f.Content[25]; depth != 8 || (kind != 2 && kind != 6) {
				t.Errorf("kept at depth %d, colour type %d", depth, kind)
			}
			if f.Width != 420 || f.Height != 40 {
				t.Errorf("kept as %d by %d", f.Width, f.Height)
			}
		})
	}
}

// What is not a brand picture of the right shape, or is too big, or nothing
// at all, is refused, saying why; and nothing is kept of it.
func TestPutRefusesWhatIsNotABrandPicture(t *testing.T) {
	w := newWorld(t)
	notPNG := picture(t, 600, 100)
	broken := append([]byte{}, notPNG[:60]...)
	tests := []struct {
		name    string
		purpose string
		data    []byte
		code    apierr.Code
		says    string
	}{
		{"an SVG", models.FileLogo, []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			apierr.CodeValidation, "must be a PNG"},
		{"a page", models.FileLogo, []byte("<!DOCTYPE html><html><body><script>alert(1)</script></body></html>"),
			apierr.CodeValidation, "must be a PNG"},
		{"a JPEG", models.FileIcon, photo(t, 64, 64), apierr.CodeValidation, "The icon must be a PNG"},
		{"a PNG with no head", models.FileLogo, []byte("\x89PNG\r\n\x1a\nnothing after it"), apierr.CodeValidation,
			"could not be read"},
		{"a PNG cut short", models.FileLogo, broken, apierr.CodeValidation, "could not be read"},
		{"too wide", models.FileLogo, picture(t, 4097, 2), apierr.CodeValidation, "at most 4096 by 4096"},
		{"too tall", models.FileIcon, picture(t, 1, 4097), apierr.CodeValidation, "at most 4096 by 4096"},
		{"a narrow logo", models.FileLogo, picture(t, 399, 80), apierr.CodeValidation, "at least 400"},
		{"a narrow dark logo", models.FileLogoDark, picture(t, 300, 80), apierr.CodeValidation,
			"logo for dark grounds is 300 pixels wide"},
		{"an icon not square", models.FileIcon, picture(t, 64, 63), apierr.CodeValidation, "needs to be square"},
		{"a logo too large", models.FileLogo, append(picture(t, 400, 40), make([]byte, files.MaxLogo)...),
			apierr.CodeTooLarge, "larger than 2 MB"},
		{"an icon too large", models.FileIcon, append(picture(t, 40, 40), make([]byte, files.MaxIcon)...),
			apierr.CodeTooLarge, "larger than 1 MB"},
		{"nothing", models.FileLogo, nil, apierr.CodeValidation, "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := w.svc.Put(t.Context(), files.Upload{Purpose: tt.purpose, Name: "x", Data: tt.data, By: alex})
			if !refusedOn(err, tt.code) || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("Put = %v, want %s saying %q", err, tt.code, tt.says)
			}
		})
	}
	var n int64
	if err := w.db.Model(&models.StoredFile{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d files kept (%v)", n, err)
	}
	_, err := w.svc.Put(t.Context(), files.Upload{Purpose: "wallpaper", Data: notPNG, By: alex})
	if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeValidation || ae.Details["field"] != "purpose" {
		t.Errorf("Put for no purpose = %v", err)
	}
}

// A proof is a PDF, a picture or a saved email, kept as it came; a
// certificate's copy a PDF or a picture. Anything else is refused, and so is
// a saved email offered as a certificate.
func TestPutKeepsACopyAsItCame(t *testing.T) {
	w := newWorld(t)
	page := []byte("<html><body>Approved</body></html>")
	tests := []struct {
		name    string
		purpose string
		data    []byte
		kind    string
		width   int
		says    string
	}{
		{"a signed page as a PDF", models.FileQuoteProof, pdf(4000), "application/pdf", 0, ""},
		{"a photo of it", models.FileQuoteProof, photo(t, 30, 20), "image/jpeg", 30, ""},
		{"a screenshot of it", models.FileQuoteProof, picture(t, 40, 10), "image/png", 40, ""},
		{"the email", models.FileQuoteProof, []byte(email), "message/rfc822", 0, ""},
		{"a certificate as a PDF", models.FileTaxCertificate, pdf(900), "application/pdf", 0, ""},
		{"a scan of a certificate", models.FileTaxCertificate, photo(t, 50, 70), "image/jpeg", 50, ""},
		{"a page as a proof", models.FileQuoteProof, page, "", 0, "A proof must be a PDF"},
		{"a note as a proof", models.FileQuoteProof, []byte("Jamie said yes on the phone."), "", 0,
			"A proof must be a PDF"},
		{"an email as a certificate", models.FileTaxCertificate, []byte(email), "", 0,
			"A copy of the certificate must be a PDF"},
		{"a JPEG cut short", models.FileTaxCertificate, photo(t, 50, 70)[:3], "", 0, "could not be read"},
		{"a certificate too large", models.FileTaxCertificate, pdf(files.MaxCopy + 1), "", 0, "larger than 10 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := w.svc.Put(t.Context(), files.Upload{Purpose: tt.purpose, Name: "C:\\Scans\\it.bin",
				Data: tt.data, By: audit.System})
			if tt.says != "" {
				if err == nil || !strings.Contains(err.Error(), tt.says) {
					t.Errorf("Put = %v, want it refused saying %q", err, tt.says)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if f.ContentType != tt.kind || f.Width != tt.width || !bytes.Equal(f.Content, tt.data) {
				t.Errorf("kept as %s, %d wide, %d bytes", f.ContentType, f.Width, len(f.Content))
			}
			if f.Name != "it.bin" || f.CreatedByID != 0 || f.CreatedBy != "BillCycle" {
				t.Errorf("named %q, by %d %q", f.Name, f.CreatedByID, f.CreatedBy)
			}
		})
	}
}

// The bytes column keeps every byte as it was, the largest copy taken
// among them, on every engine: the first column of bytes BillCycle has.
func TestTheBytesComeBackAsTheyWent(t *testing.T) {
	w := newWorld(t)
	every := pdf(files.MaxCopy)
	for i := range 256 {
		every[100+i] = byte(i)
	}
	f, err := w.svc.Put(t.Context(), files.Upload{Purpose: models.FileQuoteProof, Name: "signed.pdf",
		Data: every, By: alex})
	if err != nil {
		t.Fatal(err)
	}
	got, err := w.svc.Get(t.Context(), f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Content, every) || got.ByteCount != files.MaxCopy {
		t.Errorf("read back %d bytes (kept %d), equal %v", len(got.Content), got.ByteCount, bytes.Equal(got.Content, every))
	}
	if http.DetectContentType(got.Content) != "application/pdf" {
		t.Error("what came back is not the PDF that went")
	}
}

// Keeping keeps a file of the purpose named, once or again; a file of
// another purpose, or none, is refused, and stays as it was.
func TestKeep(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	logo, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileLogo, Name: "logo.png", Data: picture(t, 400, 50), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.svc.Keep(ctx, w.db, models.FileLogo, logo.ID); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := w.svc.Info(ctx, logo.ID); !got.Kept {
		t.Error("the logo is not kept")
	}
	icon, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileIcon, Name: "icon.png", Data: picture(t, 32, 32), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		purpose string
		id      uint64
		says    string
	}{
		{"an icon as the logo", models.FileLogo, icon.ID, "uploaded for something else"},
		{"a file that is not there", models.FileIcon, icon.ID + 100, "no longer here"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := w.svc.Keep(ctx, w.db, tt.purpose, tt.id)
			if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeValidation || !strings.Contains(ae.Message, tt.says) {
				t.Errorf("Keep = %v, want it refused saying %q", err, tt.says)
			}
		})
	}
	if got, _ := w.svc.Info(ctx, icon.ID); got.Kept {
		t.Error("the icon was kept as the logo")
	}
}

// Info leaves the bytes behind; a file that is not there is not found, by
// Info, Get and Attachment alike.
func TestInfoAndGet(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	f, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileIcon, Name: "icon.png", Data: picture(t, 16, 16), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	info, err := w.svc.Info(ctx, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Content) != 0 || info.SHA256 != f.SHA256 || info.Width != 16 {
		t.Errorf("Info = %d bytes, %s, %d wide", len(info.Content), info.SHA256, info.Width)
	}
	for name, call := range map[string]func(context.Context, uint64) (*models.StoredFile, error){
		"Info": w.svc.Info, "Get": w.svc.Get, "Attachment": w.svc.Attachment,
	} {
		if _, err := call(ctx, f.ID+7); !isNotFound(err) {
			t.Errorf("%s of nothing = %v", name, err)
		}
	}
}

// isNotFound says whether err is an answer that there is no such thing.
func isNotFound(err error) bool {
	ae, ok := apierr.As(err)
	return ok && ae.Code == apierr.CodeNotFound
}

// A kept proof or certificate is downloaded by staff; a brand picture is
// not one, nor is a copy nothing names yet.
func TestAttachment(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	put := func(purpose string, data []byte, keep bool) uint64 {
		t.Helper()
		f, err := w.svc.Put(ctx, files.Upload{Purpose: purpose, Name: "f", Data: data, By: alex})
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			if err := w.svc.Keep(ctx, w.db, purpose, f.ID); err != nil {
				t.Fatal(err)
			}
		}
		return f.ID
	}
	tests := []struct {
		name  string
		id    uint64
		found bool
	}{
		{"a kept proof", put(models.FileQuoteProof, []byte(email), true), true},
		{"a kept certificate", put(models.FileTaxCertificate, pdf(100), true), true},
		{"a proof never kept", put(models.FileQuoteProof, pdf(100), false), false},
		{"a kept logo", put(models.FileLogo, picture(t, 400, 40), true), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := w.svc.Attachment(ctx, tt.id)
			switch {
			case tt.found && (err != nil || len(f.Content) == 0):
				t.Errorf("Attachment = %v", err)
			case !tt.found && !isNotFound(err):
				t.Errorf("Attachment = %v, want not found", err)
			}
		})
	}
}

// A kept brand picture is found by the name it is served under; one nothing
// kept, a name Name never makes, and a copy are not.
func TestByName(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	logo, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileLogo, Name: "logo.png", Data: picture(t, 400, 60), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Keep(ctx, w.db, models.FileLogo, logo.ID); err != nil {
		t.Fatal(err)
	}
	unkept, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileIcon, Name: "icon.png", Data: picture(t, 48, 48), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileQuoteProof, Name: "p.pdf", Data: pdf(300), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Keep(ctx, w.db, models.FileQuoteProof, proof.ID); err != nil {
		t.Fatal(err)
	}
	if got := files.Name(logo); got != "logo-"+logo.SHA256+".png" {
		t.Errorf("Name = %q", got)
	}
	tests := []struct {
		name  string
		asked string
		found bool
	}{
		{"the kept logo", files.Name(logo), true},
		{"the logo's hash as the dark logo's", "logo_dark-" + logo.SHA256 + ".png", false},
		{"its hash in capitals", "logo-" + strings.ToUpper(logo.SHA256) + ".png", false},
		{"an icon never kept", files.Name(unkept), false},
		{"a proof", "quote_proof-" + proof.SHA256 + ".png", false},
		{"a name of nothing", "../settings", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := w.svc.ByName(ctx, tt.asked)
			switch {
			case tt.found && (err != nil || f.ID != logo.ID || !bytes.Equal(f.Content, logo.Content)):
				t.Errorf("ByName = %v", err)
			case !tt.found && !isNotFound(err):
				t.Errorf("ByName = %v, want not found", err)
			}
		})
	}
}

// The clean-up deletes a file nothing named once it is a day old, and leaves
// a younger one, and every kept one, however old.
func TestSweep(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	put := func(at time.Time, keep bool) uint64 {
		t.Helper()
		w.clock = at
		f, err := w.svc.Put(ctx, files.Upload{Purpose: models.FileTaxCertificate, Name: "c.pdf", Data: pdf(64), By: alex})
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			if err := w.svc.Keep(ctx, w.db, models.FileTaxCertificate, f.ID); err != nil {
				t.Fatal(err)
			}
		}
		return f.ID
	}
	old := put(now.Add(-25*time.Hour), false)
	day := put(now.Add(-24*time.Hour), false)
	young := put(now.Add(-23*time.Hour), false)
	kept := put(now.Add(-90*24*time.Hour), true)
	w.clock = now
	if err := w.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[uint64]bool{old: false, day: false, young: true, kept: true} {
		_, err := w.svc.Info(ctx, id)
		if there := err == nil; there != want {
			t.Errorf("file %d there %v, want %v (%v)", id, there, want, err)
		}
	}
}

// Without a clock of its own, the service keeps the time a file came as the
// time it is.
func TestTheClockIsTheTimeByDefault(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	svc := files.New(gdb, files.Options{}, testsupport.Logger())
	before := time.Now().Add(-time.Second)
	f, err := svc.Put(t.Context(), files.Upload{Purpose: models.FileQuoteProof, Name: "p.pdf", Data: pdf(20), By: alex})
	if err != nil {
		t.Fatal(err)
	}
	if f.CreatedAt.Before(before) || f.CreatedAt.After(time.Now().Add(time.Second)) {
		t.Errorf("kept as come at %v", f.CreatedAt)
	}
}

// Each purpose has its limit, and what is not a purpose has none.
func TestLimit(t *testing.T) {
	tests := []struct {
		purpose string
		want    int64
	}{
		{models.FileLogo, 2 << 20},
		{models.FileLogoDark, 2 << 20},
		{models.FileIcon, 1 << 20},
		{models.FileQuoteProof, 10 << 20},
		{models.FileTaxCertificate, 10 << 20},
		{"", 0},
	}
	for _, tt := range tests {
		t.Run(tt.purpose, func(t *testing.T) {
			if got := files.Limit(tt.purpose); got != tt.want {
				t.Errorf("Limit(%q) = %d, want %d", tt.purpose, got, tt.want)
			}
		})
	}
}

// Each statement sent, failed in turn, is an error that says what was being
// done, rather than an answer that the file is not there.
func TestEveryStatementThatFailsSaysWhat(t *testing.T) {
	fault := func(op testsupport.Op) testsupport.Fault {
		return testsupport.Fault{Op: op, Table: "stored_files"}
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
		do    func(w *world, id uint64) error
		says  string
	}{
		{"put", fault(testsupport.Create), func(w *world, _ uint64) error {
			_, err := w.svc.Put(t.Context(), files.Upload{Purpose: models.FileTaxCertificate, Data: pdf(10), By: alex})
			return err
		}, "keep the tax_certificate"},
		{"keep: finding it", fault(testsupport.Query), func(w *world, id uint64) error {
			return w.svc.Keep(t.Context(), w.db, models.FileLogo, id)
		}, "find file"},
		{"keep: keeping it", fault(testsupport.Update), func(w *world, id uint64) error {
			return w.svc.Keep(t.Context(), w.db, models.FileLogo, id)
		}, "keep file"},
		{"info", fault(testsupport.Query), func(w *world, id uint64) error {
			_, err := w.svc.Info(t.Context(), id)
			return err
		}, "find file"},
		{"get", fault(testsupport.Query), func(w *world, id uint64) error {
			_, err := w.svc.Get(t.Context(), id)
			return err
		}, "find file"},
		{"attachment", fault(testsupport.Query), func(w *world, id uint64) error {
			_, err := w.svc.Attachment(t.Context(), id)
			return err
		}, "find file"},
		{"by name", fault(testsupport.Query), func(w *world, _ uint64) error {
			_, err := w.svc.ByName(t.Context(), "icon-"+strings.Repeat("0", 64)+".png")
			return err
		}, "find the picture"},
		{"sweep", fault(testsupport.Delete), func(w *world, _ uint64) error { return w.svc.Sweep(t.Context()) },
			"delete the files never kept"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			f, err := w.svc.Put(t.Context(), files.Upload{Purpose: models.FileLogo, Name: "logo.png",
				Data: picture(t, 400, 40), By: alex})
			if err != nil {
				t.Fatal(err)
			}
			testsupport.Fail(t, w.db, tt.fault)
			err = tt.do(w, f.ID)
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Errorf("= %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
