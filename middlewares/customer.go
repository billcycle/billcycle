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
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/portal"
)

const (
	// portalCookie holds a portal session's token. It is a cookie of its own,
	// apart from admin's, so that signing in to one never signs anybody out
	// of the other.
	portalCookie = "billcycle_portal"
	customerKey  = "billcycle.customer"
)

// SetCustomerSession writes the portal session cookie, to last as long as the
// session does from now. It is written again whenever the session's end
// moves, so that a customer who comes back now and then stays signed in.
func (k Cookies) SetCustomerSession(c *gin.Context, token string) {
	k.Set(c, portalCookie, token, portal.SessionFor)
}

// ClearCustomerSession removes it.
func (k Cookies) ClearCustomerSession(c *gin.Context) { k.Clear(c, portalCookie) }

// RequireCustomer answers 401 unless the request carries a live portal
// session, and puts whose it is on the context for Customer to read.
func RequireCustomer(s *portal.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, _ := c.Cookie(k.Name(portalCookie))
		p, err := s.Authenticate(c.Request.Context(), token)
		if err != nil {
			response.Fail(c, err)
			return
		}
		if p.Renewed {
			k.SetCustomerSession(c, token)
		}
		c.Set(customerKey, p)
		c.Next()
	}
}

// OptionalCustomer reads a portal session when there is one, and lets the
// request through either way: for signing in, and signing out.
func OptionalCustomer(s *portal.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, _ := c.Cookie(k.Name(portalCookie)); token != "" {
			if p, err := s.Authenticate(c.Request.Context(), token); err == nil {
				c.Set(customerKey, p)
			}
		}
		c.Next()
	}
}

// Customer returns whose portal session the request carries.
func Customer(c *gin.Context) (*portal.Principal, bool) {
	v, ok := c.Get(customerKey)
	if !ok {
		return nil, false
	}
	p, ok := v.(*portal.Principal)
	return p, ok
}
