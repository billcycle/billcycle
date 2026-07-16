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

package customers

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the customers. see may read them, their notes, their
// statements and where they stand; edit may add and change them, with a copy
// of the certificate of one who is exempt, archive them and bring them back,
// write and pin notes, and send their contact a way into the portal; records
// may read what happened with them; and viewAs may open the portal as their
// contact, or any other of their people who can sign in, sees it.
func RegisterRoutes(see, edit, records, viewAs *gin.RouterGroup, h *Handler) {
	see.GET("/customers", h.getCustomers)
	see.GET("/customers/:slug", h.getCustomer)
	see.GET("/customers/:slug/notes", h.getNotes)
	see.GET("/customers/:slug/statement", h.getCustomerStatement)
	see.GET("/customers/:slug/account", h.getAccount)
	records.GET("/customers/:slug/activity", h.getActivity)
	edit.GET("/customers/choices", h.getChoices)
	edit.POST("/customers", h.postCustomer)
	edit.POST("/customers/checks", h.postChecks)
	edit.POST("/customers/exemption-copies", h.postExemptionCopy)
	edit.PUT("/customers/:slug", h.putCustomer)
	edit.PUT("/customers/:slug/archive", h.putArchive)
	edit.DELETE("/customers/:slug/archive", h.deleteArchive)
	edit.POST("/customers/:slug/notes", h.postNote)
	edit.PATCH("/customers/:slug/notes/:id", h.patchNote)
	edit.POST("/customers/:slug/sign-in-links", h.postSignInLink)
	viewAs.POST("/customers/:slug/views", h.postView)
}
