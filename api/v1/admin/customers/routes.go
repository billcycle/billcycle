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
// statements, where they stand and their people; edit may add and change
// them, with a copy of the certificate of one who is exempt, archive them and
// bring them back, write and pin notes, add, change and remove their people,
// send any of them who can sign in a way into the portal, and invite to it
// every customer on the list who never signed in, at once; send may email
// them their statement, one customer's or several at once, as what each
// window opens with; records may read what happened with them; and viewAs may
// open the portal as their contact, or any other of their people who can sign
// in, sees it. Giving somebody a sign-in, or one that does more, takes
// staff.GiveSignIns besides, and archiving a customer with a subscription
// staff.SendInvoices: each depends on what is sent or on the customer, so the
// service is told of both (who).
func RegisterRoutes(see, edit, send, records, viewAs *gin.RouterGroup, h *Handler) {
	see.GET("/customers", h.getCustomers)
	see.GET("/customers/:slug", h.getCustomer)
	see.GET("/customers/:slug/notes", h.getNotes)
	see.GET("/customers/:slug/statement", h.getCustomerStatement)
	see.GET("/customers/:slug/statements/:id", h.getSentStatement)
	see.GET("/customers/:slug/account", h.getAccount)
	see.GET("/customers/:slug/people", h.getPeople)
	records.GET("/customers/:slug/activity", h.getActivity)
	edit.GET("/customers/choices", h.getChoices)
	edit.POST("/customers", h.postCustomer)
	edit.POST("/customers/checks", h.postChecks)
	edit.POST("/customers/exemption-copies", h.postExemptionCopy)
	edit.POST("/customers/invitations", h.postInvitations)
	edit.PUT("/customers/:slug", h.putCustomer)
	edit.PUT("/customers/:slug/archive", h.putArchive)
	edit.DELETE("/customers/:slug/archive", h.deleteArchive)
	edit.POST("/customers/:slug/notes", h.postNote)
	edit.PATCH("/customers/:slug/notes/:id", h.patchNote)
	edit.POST("/customers/:slug/sign-in-links", h.postSignInLink)
	edit.POST("/customers/:slug/people", h.postPerson)
	edit.PUT("/customers/:slug/people/:id", h.putPerson)
	edit.DELETE("/customers/:slug/people/:id", h.deletePerson)
	edit.POST("/customers/:slug/people/:id/sign-in-links", h.postPersonSignInLink)
	send.GET("/customers/statements/outgoing", h.getStatementsOutgoing)
	send.POST("/customers/statements", h.postStatements)
	send.GET("/customers/:slug/statement/outgoing", h.getStatementOutgoing)
	send.POST("/customers/:slug/statements", h.postStatement)
	viewAs.POST("/customers/:slug/views", h.postView)
}
