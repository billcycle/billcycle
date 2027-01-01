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

// Package files keeps the files staff upload: the business's logo, its light
// version for dark grounds and its icon, the proof of an approval given for
// a customer, and the copy of a customer's tax exemption certificate. They
// are kept in the database (models.StoredFile), so that a backup of it is a
// backup of them.
//
// Nothing about a file is trusted by its name or by what the browser said it
// was. Its bytes are sniffed, a picture's size is read from its head before
// anything decodes it, and a brand picture is decoded and drawn again as a
// PNG, which leaves behind whatever else the file carried. An SVG never
// arrives: the page draws one onto a canvas and uploads that.
//
// A file is unkept until the setting or the record naming it is saved, which
// keeps it (Keep) in the same transaction; the staff clean-up deletes what
// was never kept a day on (Sweep). A kept file stays for good.
package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg" // the decoder image.DecodeConfig reads a JPEG's head with
	"image/png"
	"log/slog"
	"net/http"
	"net/mail"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
)

// The most a file of each purpose may be, as it arrives: a logo or its dark
// version 2 MiB, an icon 1 MiB, a proof or a certificate 10 MiB, which stays
// well under the 16 MiB MariaDB takes in one packet.
const (
	MaxLogo = 2 << 20
	MaxIcon = 1 << 20
	MaxCopy = 10 << 20
)

// MaxSide is the most pixels a brand picture may be across or down, read from
// its head before it is decoded, so that a small file claiming a vast picture
// is refused before it is drawn into memory.
const MaxSide = 4096

// MinLogoWidth is the narrowest a logo may be, so that it is sharp at the
// size documents print it ("PNG at least 400 pixels wide").
const MinLogoWidth = 400

// maxKept is the most a brand picture may come to once drawn again as a PNG:
// what the column holds. A picture within the limits above never comes near
// it, but one is refused rather than cut short if it ever did.
const maxKept = 16<<20 - 1

// unkeptFor is how long a file nothing names is kept before the clean-up
// deletes it: long enough to finish the form it was chosen on.
const unkeptFor = 24 * time.Hour

// The kinds of file kept, as what their bytes are.
const (
	typePNG   = "image/png"
	typeJPEG  = "image/jpeg"
	typePDF   = "application/pdf"
	typeEmail = "message/rfc822"
)

// Limit is the most a file uploaded for purpose may be, or 0 for a purpose
// that is none.
func Limit(purpose string) int64 {
	switch purpose {
	case models.FileLogo, models.FileLogoDark:
		return MaxLogo
	case models.FileIcon:
		return MaxIcon
	case models.FileQuoteProof, models.FileTaxCertificate:
		return MaxCopy
	}
	return 0
}

// Options configure the service.
type Options struct {
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service keeps the files.
type Service struct {
	db  *gorm.DB
	now func() time.Time
	log *slog.Logger
}

// New returns the service.
func New(gdb *gorm.DB, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, now: now, log: log.With("component", "files")}
}

// Upload is a file as it arrived: what it is for, its name on the computer
// it came from, its bytes, and who sent it.
type Upload struct {
	Purpose string
	Name    string
	Data    []byte
	By      audit.Actor
}

// Put checks an upload for its purpose and keeps it, unkept: a brand
// picture as a PNG drawn again from it, anything else as it came. It answers
// the file as it was stored.
func (s *Service) Put(ctx context.Context, u Upload) (*models.StoredFile, error) {
	limit := Limit(u.Purpose)
	if limit == 0 {
		return nil, apierr.Validation("There is nothing to upload a file for called %q.", u.Purpose).
			WithDetails(map[string]any{"field": "purpose"})
	}
	if len(u.Data) == 0 {
		return nil, apierr.Validation("The file is empty.").WithDetails(map[string]any{"field": "file"})
	}
	if int64(len(u.Data)) > limit {
		return nil, tooLarge(limit)
	}
	f := &models.StoredFile{Purpose: u.Purpose, Name: cleanName(u.Name), CreatedBy: u.By.Name, CreatedAt: s.now()}
	if u.By.ID != nil {
		f.CreatedByID = *u.By.ID
	}
	var err error
	if models.IsBrandPicture(u.Purpose) {
		err = picture(f, u.Data, maxKept)
	} else {
		err = copyOf(f, u.Data)
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(f.Content)
	f.SHA256, f.ByteCount = hex.EncodeToString(sum[:]), int64(len(f.Content))
	if err := s.db.WithContext(ctx).Create(f).Error; err != nil {
		return nil, fmt.Errorf("keep the %s: %w", u.Purpose, err)
	}
	s.log.Info("file uploaded", "id", f.ID, "purpose", f.Purpose, "bytes", f.ByteCount, "by", u.By.Name)
	return f, nil
}

// tooLarge is a file over the limit for its purpose, in words.
func tooLarge(limit int64) *apierr.Error {
	return apierr.TooLarge("The file is larger than %d MB, the most this takes.", limit>>20).
		WithDetails(map[string]any{"field": "file"})
}

// refused is a file that is not what its purpose takes, in words.
func refused(format string, args ...any) *apierr.Error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": "file"})
}

// pictureWords are the brand's pictures as a sentence starts with them.
var pictureWords = map[string]apierr.Phrase{
	models.FileLogo:     "The logo",
	models.FileLogoDark: "The logo for dark grounds",
	models.FileIcon:     "The icon",
}

// picture fills f with a brand picture made from data: a PNG of at most
// MaxSide pixels each way, a logo at least MinLogoWidth wide and an icon
// square, drawn again as a PNG of its pixels alone and of at most most bytes.
func picture(f *models.StoredFile, data []byte, most int) error {
	what := pictureWords[f.Purpose]
	if http.DetectContentType(data) != typePNG {
		return refused("%s must be a PNG, or an SVG, which the page turns into one.", what)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return refused("%s could not be read as a PNG.", what)
	}
	switch {
	case cfg.Width > MaxSide || cfg.Height > MaxSide:
		return refused("%s is %d by %d pixels: it can be at most %d by %d.", what, cfg.Width, cfg.Height,
			MaxSide, MaxSide)
	case f.Purpose != models.FileIcon && cfg.Width < MinLogoWidth:
		return refused("%s is %d pixels wide: it needs to be at least %d, to print sharply.", what, cfg.Width,
			MinLogoWidth)
	case f.Purpose == models.FileIcon && cfg.Width != cfg.Height:
		return refused("The icon is %d by %d pixels: it needs to be square.", cfg.Width, cfg.Height)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return refused("%s could not be read as a PNG.", what)
	}
	out, err := redraw(img, most)
	if err != nil {
		return err
	}
	f.Content, f.ContentType, f.Width, f.Height = out, typePNG, cfg.Width, cfg.Height
	return nil
}

// redraw is img's pixels alone, drawn as an 8-bit PNG with its colours
// straight rather than premultiplied, and nothing else the file held: no
// text, no profile, no chunk of anybody's own. It is never interlaced and
// never 16 bits deep, which the PDFs' writer takes; it is refused when it
// would come to more than most bytes.
func redraw(img image.Image, most int) ([]byte, error) {
	b := img.Bounds()
	rgba := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	var out bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&out, rgba); err != nil {
		return nil, fmt.Errorf("draw the picture again: %w", err)
	}
	if out.Len() > most {
		return nil, apierr.TooLarge("The picture holds too much detail to keep. Try a simpler or a smaller one.").
			WithDetails(map[string]any{"field": "file"})
	}
	return out.Bytes(), nil
}

// copyOf fills f with a copy of a document kept as it came: a PDF, a PNG or
// a JPEG, and for a proof a saved email as well.
func copyOf(f *models.StoredFile, data []byte) error {
	sniffed := http.DetectContentType(data)
	switch {
	case sniffed == typePDF:
		f.ContentType = typePDF
	case sniffed == typePNG || sniffed == typeJPEG:
		cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return refused("The picture could not be read.")
		}
		f.ContentType, f.Width, f.Height = sniffed, cfg.Width, cfg.Height
	case f.Purpose == models.FileQuoteProof && isEmail(sniffed, data):
		f.ContentType = typeEmail
	case f.Purpose == models.FileQuoteProof:
		return refused("A proof must be a PDF, a PNG or JPEG picture, or a saved email (.eml).")
	default:
		return refused("A copy of the certificate must be a PDF, or a PNG or JPEG picture.")
	}
	f.Content = data
	return nil
}

// isEmail reports whether data, sniffed as sniffed, is a saved email: text
// that reads as a message with a head naming who it is from.
func isEmail(sniffed string, data []byte) bool {
	if !strings.HasPrefix(sniffed, "text/plain") {
		return false
	}
	m, err := mail.ReadMessage(bytes.NewReader(data))
	return err == nil && m.Header.Get("From") != ""
}

// cleanName is a file's name as a download may be given it: its last part
// alone, whichever way its computer divides paths, without what a name
// cannot hold, and at most 255 characters, the extension kept. An empty one
// is "file".
func cleanName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`/\:*?"<>|`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	if utf8.RuneCountInString(name) > 255 {
		ext := path.Ext(name)
		if utf8.RuneCountInString(ext) > 16 {
			ext = ""
		}
		runes := []rune(strings.TrimSuffix(name, ext))
		name = string(runes[:255-utf8.RuneCountInString(ext)]) + ext
	}
	return name
}

// Keep keeps the file id, which must have been uploaded for purpose, through
// tx: called in the transaction that saves what names it, so that the one is
// never saved without the other. A file kept already stays kept.
func (s *Service) Keep(ctx context.Context, tx *gorm.DB, purpose string, id uint64) error {
	var f models.StoredFile
	err := tx.WithContext(ctx).Select("id", "purpose", "kept").Take(&f, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apierr.Validation("The file chosen is no longer here: choose it again.")
	}
	if err != nil {
		return fmt.Errorf("find file %d: %w", id, err)
	}
	if f.Purpose != purpose {
		return apierr.Validation("The file chosen was uploaded for something else: choose it again here.")
	}
	if f.Kept {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.StoredFile{}).Where("id = ?", id).Update("kept", true).Error; err != nil {
		return fmt.Errorf("keep file %d: %w", id, err)
	}
	return nil
}

// Info is the file id without its bytes: what is needed to name it or to
// list it.
func (s *Service) Info(ctx context.Context, id uint64) (*models.StoredFile, error) {
	var f models.StoredFile
	err := s.db.WithContext(ctx).Omit("content").Take(&f, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no file %d.", id)
	}
	if err != nil {
		return nil, fmt.Errorf("find file %d: %w", id, err)
	}
	return &f, nil
}

// Get is the file id, bytes and all.
func (s *Service) Get(ctx context.Context, id uint64) (*models.StoredFile, error) {
	var f models.StoredFile
	err := s.db.WithContext(ctx).Take(&f, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no file %d.", id)
	}
	if err != nil {
		return nil, fmt.Errorf("find file %d: %w", id, err)
	}
	return &f, nil
}

// Attachment is the kept proof or certificate id, bytes and all, as staff
// download it. A brand picture is not one, nor is a file nothing names yet.
func (s *Service) Attachment(ctx context.Context, id uint64) (*models.StoredFile, error) {
	f, err := s.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if models.IsBrandPicture(f.Purpose) || !f.Kept {
		return nil, apierr.NotFound("There is no file %d.", id)
	}
	return f, nil
}

// Name is the name a kept brand picture is served under at /brand/: what it
// is for and the hash of its bytes, so that the name changes with the
// picture ("logo-9f86d08….png").
func Name(f *models.StoredFile) string { return f.Purpose + "-" + f.SHA256 + ".png" }

// served is a name Name makes: a brand picture's purpose and a hash.
var served = regexp.MustCompile(`^(logo|logo_dark|icon)-([0-9a-f]{64})\.png$`)

// ByName is the kept brand picture served under name, bytes and all. A name
// Name would never make, a picture nothing named, a proof and a certificate
// are not found.
func (s *Service) ByName(ctx context.Context, name string) (*models.StoredFile, error) {
	m := served.FindStringSubmatch(name)
	if m == nil {
		return nil, apierr.NotFound("There is no picture %s.", name)
	}
	var f models.StoredFile
	err := s.db.WithContext(ctx).Where("purpose = ? AND sha256 = ? AND kept = ?", m[1], m[2], true).
		Order("id").Take(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no picture %s.", name)
	}
	if err != nil {
		return nil, fmt.Errorf("find the picture %s: %w", name, err)
	}
	return &f, nil
}

// Sweep deletes the files nothing came to name, a day after they were
// uploaded. Staff's clean-up runs it.
func (s *Service) Sweep(ctx context.Context) error {
	res := s.db.WithContext(ctx).Where("kept = ? AND created_at <= ?", false, s.now().Add(-unkeptFor)).
		Delete(&models.StoredFile{})
	if res.Error != nil {
		return fmt.Errorf("delete the files never kept: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		s.log.Debug("deleted files never kept", "count", res.RowsAffected)
	}
	return nil
}
