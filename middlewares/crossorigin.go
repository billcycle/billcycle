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

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
)

// CrossOrigin refuses a state-changing request that a browser sent from
// another site, which is what cross-site request forgery is.
//
// It reads Sec-Fetch-Site, which every current browser sends, and falls back
// to comparing Origin with Host. A request with neither is not from a browser
// (a payment provider's webhook, or curl) and is let through: those carry
// their own proof, and no browser can be made to send a request without the
// headers. Together with SameSite=Strict cookies this does what a CSRF token
// would, for an API whose only browser client is its own pages.
func CrossOrigin() gin.HandlerFunc {
	protection := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		if err := protection.Check(c.Request); err != nil {
			response.Fail(c, apierr.Forbidden("Requests from other sites are not accepted.").Wrap(err))
			return
		}
		c.Next()
	}
}

// NoStore marks every response as one never to keep. The API's answers are
// about customers, invoices and the person signed in: a shared proxy or the
// browser's back-forward cache holding one is a leak.
func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
