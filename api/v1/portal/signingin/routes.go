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

package signingin

import "github.com/gin-gonic/gin"

// RegisterRoutes adds Signing in, which needs the customer's contact signed
// in: customer may read it and check a password against the rules, which
// changes nothing, and acting, which staff viewing the portal are not, may
// change how the contact signs in and where.
func RegisterRoutes(customer, acting *gin.RouterGroup, h *Handler) {
	customer.GET("/signing-in", h.getSigningIn)
	acting.PUT("/signing-in/password", h.putPassword)
	acting.DELETE("/signing-in/password", h.deletePassword)
	customer.POST("/signing-in/password/checks", h.postPasswordCheck)
	acting.DELETE("/signing-in/sessions", h.deleteSessions)
	acting.DELETE("/signing-in/sessions/:id", h.deleteSession)
}
