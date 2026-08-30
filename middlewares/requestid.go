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

// Package middlewares holds the Gin middleware this server runs.
//
// Order matters and is set in one place — see newEngine in main.go, which
// documents why each one sits where it does.
package middlewares

import (
	"crypto/rand"
	"encoding/hex"
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/audit"
)

// HeaderRequestID is the header a request ID is read from and written back on.
const HeaderRequestID = "X-Request-ID"

// Withheld is what a request's log lines say in place of its path once it
// is withheld (WithholdPath).
const Withheld = "(withheld)"

// unnamedKey holds the request's logger before its path is added to it,
// which WithholdPath logs the request with from then on.
const unnamedKey = "billcycle.logger_unnamed"

// RequestID assigns an identifier to every request and installs a logger
// carrying it.
//
// An inbound X-Request-ID is honoured so a trace started at a load balancer or
// by a client survives into these logs. That does mean the value is
// caller-controlled: it is only ever logged and echoed, never used to look
// anything up, and it is length-capped below so a caller cannot inflate every
// log line it touches.
func RequestID(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(HeaderRequestID)
		if len(id) == 0 || len(id) > 128 || !isPrintableASCII(id) {
			id = newRequestID()
		}

		c.Set(response.RequestIDKey, id)
		c.Header(HeaderRequestID, id)
		// The trail stamps what a request changes with its ID and the
		// address it came from, read from the request's context, so that a
		// service needs neither passed to it.
		c.Request = c.Request.WithContext(audit.WithRequest(c.Request.Context(), id, c.ClientIP()))

		unnamed := log.With("request_id", id, "method", c.Request.Method)
		c.Set(unnamedKey, unnamed)
		c.Set(response.LoggerKey, unnamed.With("path", c.Request.URL.Path))

		c.Next()
	}
}

// WithholdPath keeps the request's path out of every line logged of it
// from here on, its own at the end included (RequestLogger), which say
// Withheld in its place: the site withholds a path that may be an earlier
// link, which opens a document to whoever has it, as a password would
// (services/earlier).
func WithholdPath(c *gin.Context) {
	if v, ok := c.Get(unnamedKey); ok {
		c.Set(response.LoggerKey, v.(*slog.Logger).With("path", Withheld))
	}
}

// Logger returns the per-request logger, falling back to the default when the
// middleware has not run — which is the case in a handler unit test.
func Logger(c *gin.Context) *slog.Logger {
	if v, ok := c.Get(response.LoggerKey); ok {
		if log, ok := v.(*slog.Logger); ok {
			return log
		}
	}
	return slog.Default()
}

func newRequestID() string {
	var b [16]byte
	// rand.Read from crypto/rand cannot fail in Go 1.24 and later; it panics
	// internally if the system source is broken, which is the correct outcome
	// for a server that also needs it for session tokens.
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func isPrintableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}
