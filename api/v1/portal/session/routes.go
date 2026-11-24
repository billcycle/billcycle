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

package session

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the portal's sign-in. visitor reads a portal session if
// there is one, and is where links are asked for, whom one is for is said,
// and sessions and staff's views are started; customer needs one, whatever the person's role,
// to say who they are and list the customers they may switch between; and
// acting, which staff viewing the portal are not, switches between them.
func RegisterRoutes(visitor, customer, acting *gin.RouterGroup, h *Handler) {
	visitor.POST("/sign-in-links", h.postSignInLinks)
	visitor.POST("/sign-in-links/checks", h.postSignInLinkChecks)
	visitor.POST("/sessions", h.postSessions)
	visitor.POST("/views", h.postViews)
	visitor.DELETE("/sessions/current", h.deleteSessionCurrent)
	customer.GET("/session", h.getSession)
	customer.GET("/accounts", h.getAccounts)
	acting.PUT("/session/customer", h.putSessionCustomer)
}
