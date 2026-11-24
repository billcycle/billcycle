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

package middlewares

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// hostPrefix is the cookie name prefix a browser accepts only from a secure
// page, with no Domain and the Path "/": a cookie that a sibling subdomain,
// or a page served over plain http, cannot set or overwrite.
const hostPrefix = "__Host-"

// Cookies writes and names the server's cookies: customers', or staff's.
type Cookies struct {
	// Secure is set when the address they are for is https: the public one's
	// for customers' (config.AppConfig.SecureCookies), and admin's for
	// staff's (SecureAdminCookies).
	Secure bool
}

// Name is a cookie's name as it is sent: with the __Host- prefix when the
// cookies are secure, which a browser honours only then.
func (k Cookies) Name(base string) string {
	if k.Secure {
		return hostPrefix + base
	}
	return base
}

// Set writes a cookie that lasts maxAge, for the whole site, out of reach of
// scripts, and sent with no request another site starts.
//
// Secure follows the address rather than being always on: Safari
// refuses a Secure cookie over plain http even on localhost, which would make
// local development impossible to sign in to. Production must be https, which
// config enforces, so there it is always set.
func (k Cookies) Set(c *gin.Context, base, value string, maxAge time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure follows the address; see above
		Name:     k.Name(base),
		Value:    value,
		Path:     "/",
		MaxAge:   int(maxAge / time.Second),
		Secure:   k.Secure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// Get reads a cookie, or "" for none.
func (k Cookies) Get(c *gin.Context, base string) string {
	v, _ := c.Cookie(k.Name(base))
	return v
}

// Clear removes a cookie.
func (k Cookies) Clear(c *gin.Context, base string) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure follows the address, as in Set
		Name: k.Name(base), Value: "", Path: "/", MaxAge: -1,
		Secure: k.Secure, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}
