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

// Package response writes every HTTP response this API produces.
//
// One envelope for success, one for errors, one place that decides which status
// an error becomes. Handlers call OK, Created, Items, Paginated, File or Fail
// and do not build a body themselves, which is what keeps the shape of the API a
// property of the codebase rather than of whoever wrote the newest endpoint.
package response

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/utils"
)

// ErrorBody is the body of every non-2xx response.
type ErrorBody struct {
	Error     string         `json:"error"`
	Code      string         `json:"code"`
	Details   map[string]any `json:"details,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

// List is the body of an unpaginated collection.
//
// A bare JSON array would be shorter and is a mistake: there is nowhere to add
// a field later without breaking every client, and an array at the top level of
// a response has its own history of problems.
type List[T any] struct {
	Items []T `json:"items"`
}

// Page is the body of a paginated collection. It echoes the limit and offset
// actually used, which will differ from what was asked for whenever the request
// exceeded a bound.
type Page[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// OK writes 200 with body.
func OK(c *gin.Context, body any) { c.JSON(http.StatusOK, body) }

// Created writes 201 with body.
func Created(c *gin.Context, body any) { c.JSON(http.StatusCreated, body) }

// NoContent writes 204.
func NoContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// Items writes 200 with a collection.
//
// A nil slice is normalised to an empty one so the field is always [] and never
// null. Clients that iterate the result without a nil check are the majority,
// and there is no reason to make them wrong.
func Items[T any](c *gin.Context, items []T) {
	if items == nil {
		items = []T{}
	}
	c.JSON(http.StatusOK, List[T]{Items: items})
}

// Paginated writes 200 with a page of a collection.
func Paginated[T any](c *gin.Context, items []T, total int64, limit, offset int) {
	if items == nil {
		items = []T{}
	}
	c.JSON(http.StatusOK, Page[T]{Items: items, Total: total, Limit: limit, Offset: offset})
}

// Locale is the language, and the country's ways of writing it, that whoever
// asked reads: what the request's Accept-Language says, which the interface
// sends as the language it is shown in, and a browser on its own as those its
// owner reads. It is English when that names none BillCycle has.
func Locale(c *gin.Context) utils.Locale {
	if c == nil || c.Request == nil {
		return utils.AcceptedLocale("")
	}
	return utils.AcceptedLocale(c.GetHeader("Accept-Language"))
}

// File writes 200 with data as a file of contentType named name: one the
// browser shows (inline), or saves under that name when download is set
// (attachment). The name is given both ways RFC 6266 offers: in UTF-8, which
// every browser now reads, and in plain ASCII, with whatever it cannot hold
// replaced, for anything older.
func File(c *gin.Context, contentType, name string, data []byte, download bool) {
	kind := "inline"
	if download {
		kind = "attachment"
	}
	c.Header("Content-Disposition", disposition(kind, name))
	c.Data(http.StatusOK, contentType, data)
}

// disposition is a Content-Disposition of kind, inline or attachment, for a
// file named name, as File says it.
func disposition(kind, name string) string {
	return kind + `; filename="` + asciiName(name) + `"; filename*=UTF-8''` + encodeName(name)
}

// Stream writes 200 with the size bytes body reads, as a file of
// contentType named name that the browser saves (attachment), as File
// does, written as it is read: a file too large to hold in memory, such as
// an export's, read part by part.
//
// What body cannot give before its first byte fails as Fail says. Once the
// answer has begun, a body that cannot go on ends it short of its
// Content-Length, which the browser takes for a download that failed, as
// it is: there is no longer a body to say why in, so it is logged.
func Stream(c *gin.Context, contentType, name string, size int64, body io.Reader) {
	r := bufio.NewReaderSize(body, streamBuffer)
	if _, err := r.Peek(1); err != nil && !errors.Is(err, io.EOF) {
		Fail(c, err)
		return
	}
	c.Header("Content-Disposition", disposition("attachment", name))
	c.Header("Content-Length", strconv.FormatInt(size, 10))
	c.Header("Content-Type", contentType)
	c.Status(http.StatusOK)
	if _, err := io.Copy(c.Writer, r); err != nil {
		loggerFrom(c).Error("a file was cut short", "file", name, "size", size, "error", err)
		c.Abort()
	}
}

// streamBuffer is how much of a streamed file is read ahead of what is
// written.
const streamBuffer = 64 << 10

// asciiName is name with every character a quoted header value cannot hold
// as itself replaced: a control character, a quote, a backslash, or anything
// outside ASCII.
func asciiName(name string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
}

// encodeName is name's UTF-8 percent-encoded as RFC 8187 has an extended
// value: every byte but a letter, a digit, or one of !#$&+-.^_`|~.
func encodeName(name string) string {
	var b strings.Builder
	for i := range len(name) {
		c := name[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("!#$&+-.^_`|~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// Fail writes the response for err and aborts the handler chain.
//
// This is the only function that decides what an error becomes on the wire.
func Fail(c *gin.Context, err error) {
	status, body := translate(c, err)

	log := loggerFrom(c)
	switch {
	case status >= http.StatusInternalServerError:
		// The wrapped cause is logged and not sent. This line and the response
		// share a request_id, which is what connects a user's report to the
		// actual failure.
		log.Error("request failed", "error", err, "code", body.Code, "status", status)
	default:
		log.Debug("request rejected", "error", err, "code", body.Code, "status", status)
	}

	c.AbortWithStatusJSON(status, body)
}

func translate(c *gin.Context, err error) (int, ErrorBody) {
	body, l := ErrorBody{RequestID: RequestID(c)}, Locale(c)

	if apiErr, ok := apierr.As(err); ok {
		body.Error = apiErr.In(l)
		body.Code = string(apiErr.Code)
		body.Details = told(l, apiErr.Details)
		return apiErr.Status, body
	}

	switch {
	// Errors that arrive from GORM without a service having classified them.
	// Mapping them here rather than at each call site means a repository method
	// that forgets to wrap still produces a sensible status.
	case db.IsNotFound(err):
		body.Error = apierr.Phrase("not found").In(l)
		body.Code = string(apierr.CodeNotFound)
		return http.StatusNotFound, body

	case db.IsDuplicateKey(err):
		body.Error = apierr.Phrase("already exists").In(l)
		body.Code = string(apierr.CodeConflict)
		return http.StatusConflict, body

	case db.IsForeignKeyViolation(err):
		body.Error = apierr.Phrase("still referenced by another record").In(l)
		body.Code = string(apierr.CodeInUse)
		return http.StatusConflict, body

	// The client hung up. 499 is nginx's, not an IANA code, and it is used here
	// for the same reason nginx invented it: this is not a server error and
	// counting it as one makes every error-rate alert lie during a deploy.
	case errors.Is(err, context.Canceled):
		body.Error = "client closed request"
		body.Code = "client_closed_request"
		return 499, body

	case errors.Is(err, context.DeadlineExceeded):
		body.Error = apierr.Phrase("request timed out").In(l)
		body.Code = string(apierr.CodeUnavailable)
		return http.StatusGatewayTimeout, body
	}

	body.Error = apierr.Phrase("internal error").In(l)
	body.Code = string(apierr.CodeInternal)
	return http.StatusInternalServerError, body
}

// told is details with every value each language writes in its own way
// written as a reader of l has it.
func told(l utils.Locale, details map[string]any) map[string]any {
	out := maps.Clone(details)
	for name, v := range out {
		if worded, ok := v.(interface{ In(l utils.Locale) string }); ok {
			out[name] = worded.In(l)
		}
	}
	return out
}

// loggerFrom returns the per-request logger, or the default if none was
// installed — which happens in tests that exercise a handler without the
// middleware chain, and should not panic.
func loggerFrom(c *gin.Context) *slog.Logger {
	if c == nil {
		return slog.Default()
	}
	if v, ok := c.Get(LoggerKey); ok {
		if log, ok := v.(*slog.Logger); ok {
			return log
		}
	}
	return slog.Default()
}
