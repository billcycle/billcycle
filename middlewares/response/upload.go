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

package response

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
)

// Uploaded is a file sent in a multipart form, as its field "file", and the
// form's other fields.
type Uploaded struct {
	// Name is the file's name on the computer it came from, as the browser
	// gave it, without the folders.
	Name string
	// Data is the file.
	Data []byte
	// Fields are the form's other fields, by name.
	Fields map[string]string
}

// The most the rest of an upload's form may be: a field a few words long,
// and room around the whole for the form's own lines.
const (
	maxField = 1 << 10
	formRoom = 64 << 10
)

// Upload reads a multipart form that sends one file, as its field "file", of
// at most limit bytes, with fields of a few words beside it. It writes the
// failure and returns false for a request that is not such a form, that
// sends no file or more than one, or a file or a field too long: a file
// larger than limit is refused with too_large as soon as it is, the rest
// left unread.
//
// The form is read a part at a time rather than by ParseMultipartForm, which
// writes a large file to a temporary file on disk: the server's image has no
// disk to write to, and the file is checked in memory all the same.
func Upload(c *gin.Context, limit int64) (Uploaded, bool) {
	// The whole body is held to the file and the room around it, so that a
	// form of endless fields ends too.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit+formRoom)
	mr, err := c.Request.MultipartReader()
	if err != nil {
		Fail(c, apierr.BadRequest("Send the file in a multipart form, as its field file.").Wrap(err))
		return Uploaded{}, false
	}
	up := Uploaded{Fields: map[string]string{}}
	found := false
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			Fail(c, unread(err, limit))
			return Uploaded{}, false
		}
		name := p.FormName()
		most := int64(maxField)
		if name == "file" {
			if found {
				Fail(c, apierr.BadRequest("Send one file at a time."))
				return Uploaded{}, false
			}
			found, most = true, limit
		}
		data, err := io.ReadAll(io.LimitReader(p, most+1))
		switch {
		case err != nil:
			Fail(c, unread(err, limit))
			return Uploaded{}, false
		case name == "file" && int64(len(data)) > most:
			Fail(c, tooLarge(limit))
			return Uploaded{}, false
		case int64(len(data)) > most:
			Fail(c, apierr.BadRequest("The form's field %s is too long.", name))
			return Uploaded{}, false
		case name == "file":
			up.Name, up.Data = p.FileName(), data
		default:
			up.Fields[name] = string(data)
		}
	}
	if !found {
		Fail(c, apierr.Validation("Choose a file to upload.").WithDetails(map[string]any{"field": "file"}))
		return Uploaded{}, false
	}
	return up, true
}

// unread is a form that could not be read: one larger than it may be is too
// large, as its file is.
func unread(err error, limit int64) *apierr.Error {
	if tooMuch := new(http.MaxBytesError); errors.As(err, &tooMuch) {
		return tooLarge(limit)
	}
	return apierr.BadRequest("The form could not be read.").Wrap(err)
}

// tooLarge is a file over limit, in the words the files' own check has.
func tooLarge(limit int64) *apierr.Error {
	return apierr.TooLarge("The file is larger than %d MB, the most this takes.", limit>>20).
		WithDetails(map[string]any{"field": "file"})
}
