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
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/settings"
)

const (
	// portalCookie holds a portal session's token. It is a cookie of its own,
	// apart from admin's, so that signing in to one never signs anybody out
	// of the other.
	portalCookie = "billcycle_portal"
	// viewCookie holds the token of staff's view of the portal (View as
	// customer). It is apart from portalCookie so that starting a view
	// never replaces a session the browser has of its own, and stopping one
	// leaves that session as it was.
	viewCookie  = "billcycle_portal_view"
	customerKey = "billcycle.customer"
)

// SetCustomerSession writes the portal session cookie, to last for lasts from
// now, as long as the session does (portal.Service.CookieFor), or, for
// nothing, until the browser closes: a session on a device nobody ticked as
// their own ends with the browser. It is written again whenever the
// session's end moves, so that a customer who comes back now and then stays
// signed in.
func (k Cookies) SetCustomerSession(c *gin.Context, token string, lasts time.Duration) {
	k.Set(c, portalCookie, token, lasts)
}

// ClearCustomerSession removes it.
func (k Cookies) ClearCustomerSession(c *gin.Context) { k.Clear(c, portalCookie) }

// CustomerSession reads its token, or "" for none.
func (k Cookies) CustomerSession(c *gin.Context) string { return k.Get(c, portalCookie) }

// SetCustomerView writes the cookie of staff's view of the portal, to last
// as long as the view does, which use never moves.
func (k Cookies) SetCustomerView(c *gin.Context, token string) {
	k.Set(c, viewCookie, token, portal.ViewFor)
}

// ClearCustomerView removes it.
func (k Cookies) ClearCustomerView(c *gin.Context) { k.Clear(c, viewCookie) }

// CustomerView reads its token, or "" for none.
func (k Cookies) CustomerView(c *gin.Context) string { return k.Get(c, viewCookie) }

// customer finds whose portal session the request carries. Staff's view of
// the portal comes first, when its cookie holds a live one, so that staff
// who open the portal as a customer see that customer whatever else the
// browser is signed in to; a view that has ended has its cookie cleared,
// and the request goes on with the browser's own session, if it has one.
func customer(c *gin.Context, s *portal.Service, k Cookies) (*portal.Principal, error) {
	if token, _ := c.Cookie(k.Name(viewCookie)); token != "" {
		p, err := s.Authenticate(c.Request.Context(), token)
		if err == nil {
			return p, nil
		}
		if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeUnauthorized {
			return nil, err
		}
		k.ClearCustomerView(c)
	}
	token, _ := c.Cookie(k.Name(portalCookie))
	p, err := s.Authenticate(c.Request.Context(), token)
	if err != nil {
		return nil, err
	}
	if p.Renewed {
		k.SetCustomerSession(c, token, s.CookieFor(&p.Session))
	}
	return p, nil
}

// RequireCustomer answers 401 unless the request carries a live portal
// session, and puts whose it is on the context for Customer to read.
func RequireCustomer(s *portal.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := customer(c, s, k)
		if err != nil {
			response.Fail(c, err)
			return
		}
		c.Set(customerKey, p)
		c.Next()
	}
}

// OptionalCustomer reads a portal session when there is one, and lets the
// request through either way: for signing in, and signing out.
func OptionalCustomer(s *portal.Service, k Cookies) gin.HandlerFunc {
	return func(c *gin.Context) {
		if p, err := customer(c, s, k); err == nil {
			c.Set(customerKey, p)
		}
		c.Next()
	}
}

// RequireCan answers 403 unless the person signed in may do what c allows
// at the customer whose portal is open, by their role there
// (services/portal/roles.go), in their role's words: Pays invoices opening
// Payment methods is told that their sign-in lets them see and pay invoices,
// but not change payment methods. Staff viewing the portal as somebody are
// held to that person's role, as they see what that person sees. It goes
// beneath RequireCustomer.
func RequireCan(c portal.Capability) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		p, ok := Customer(ctx)
		if !ok {
			response.Fail(ctx, apierr.Unauthorized("Sign in to go on."))
			return
		}
		if err := p.Refusal(c); err != nil {
			response.Fail(ctx, err)
			return
		}
		ctx.Next()
	}
}

// Rules is where RequireOn reads what Settings › Customer portal lets
// customers do: the settings as they stand now.
type Rules interface {
	Current() settings.Values
}

// RequireOn answers 403 turned_off while Settings › Customer portal does not
// let customers do what sw names for themselves (settings.Switch), naming
// the business that turned it off. It is read on every request, so that
// turning a switch off refuses at once a page opened before, whose control
// is still showing. It goes on the group of the routes sw governs: beneath
// RequireCan in the portal, and on the site's own group for what the link
// in a document's email may do. The routes that read what is there, and
// those that undo or finish what was begun, stay with groups of their own.
func RequireOn(rules Rules, sw settings.Switch) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := rules.Current().TurnedOff(sw); err != nil {
			response.Fail(c, err)
			return
		}
		c.Next()
	}
}

// RefuseViewing answers 403 to staff viewing the portal as a customer sees
// it, on the routes that change something: they see what is the customer's,
// and none of it is theirs to change. It goes beneath RequireCustomer.
func RefuseViewing() gin.HandlerFunc {
	return func(c *gin.Context) {
		if p, ok := Customer(c); ok && p.Viewing() {
			response.Fail(c, apierr.ViewingOnly("You are viewing the portal as the customer sees it, so nothing here can be changed."))
			return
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
