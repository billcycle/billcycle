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

// Package customfields is admin's Settings › Custom fields: the business's
// own fields on customers, invoices, quotes and payments. Every form that
// has them reads the list, to know what to ask; Settings adds, changes and
// removes them. What a record holds in them travels in the record's own
// body, not here.
package customfields

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	cfsvc "github.com/billcycle/billcycle/services/customfields"
)

// Handler serves the custom fields.
type Handler struct {
	fields *cfsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *cfsvc.Service) *Handler { return &Handler{fields: s} }

// answer is every field as a change left it, which every change answers
// with: removing one, or making one depend on another, changes what the list
// says of the others.
func (h *Handler) answer(c *gin.Context, status int) {
	listed, err := h.fields.List(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := make([]fieldResponse, 0, len(listed))
	for i := range listed {
		out = append(out, newFieldResponse(&listed[i]))
	}
	if status == http.StatusCreated {
		response.Created(c, response.List[fieldResponse]{Items: out})
		return
	}
	response.Items(c, out)
}

// fieldRequest is the Add a field window, and its Edit. On, kind and the
// variable a field is added with stay as they are when it is changed,
// whatever the window sends. Choices are one of a list's and several of a
// list's, in their order. RequiredWhen is the variable of the yes-or-no
// field on customers whose yes makes the field required, "" for always.
// The field names are those a refusal names in its details.
type fieldRequest struct {
	On            string   `json:"on"`
	Kind          string   `json:"kind"`
	Name          string   `json:"name"`
	Choices       []string `json:"choices"`
	OnPDF         bool     `json:"on_pdf"`
	InPortal      bool     `json:"in_portal"`
	InEmails      bool     `json:"in_emails"`
	CustomerEdits bool     `json:"customer_edits"`
	Required      bool     `json:"required"`
	RequiredWhen  string   `json:"required_when"`
}

func (r fieldRequest) input() cfsvc.Input {
	return cfsvc.Input{
		On: r.On, Kind: r.Kind, Name: r.Name, Choices: r.Choices, OnPDF: r.OnPDF, InPortal: r.InPortal,
		InEmails: r.InEmails, CustomerEdits: r.CustomerEdits, Required: r.Required, RequiredWhen: r.RequiredWhen,
	}
}

// fieldResponse is a field as the list and every form read it: where it
// is, of what type, its variable ({{on.var}} in a template), where it shows
// beyond admin, and whether it is required and on what. Values is how many
// records hold something in it, which removing it takes away.
type fieldResponse struct {
	ID            uint64    `json:"id"`
	On            string    `json:"on"`
	Kind          string    `json:"kind"`
	Name          string    `json:"name"`
	Var           string    `json:"var"`
	Choices       []string  `json:"choices"`
	OnPDF         bool      `json:"on_pdf"`
	InPortal      bool      `json:"in_portal"`
	InEmails      bool      `json:"in_emails"`
	CustomerEdits bool      `json:"customer_edits"`
	Required      bool      `json:"required"`
	RequiredWhen  string    `json:"required_when"`
	AddedBy       string    `json:"added_by"`
	AddedAt       time.Time `json:"added_at"`
	Values        int64     `json:"values"`
}

// newFieldResponse is l as the list answers it. Its choices are [] for a
// field of no list, never null: the service keeps them so.
func newFieldResponse(l *cfsvc.Listed) fieldResponse {
	return fieldResponse{
		ID: l.ID, On: l.RecordKind, Kind: l.Kind, Name: l.Name, Var: l.VarName, Choices: l.Choices, OnPDF: l.OnPDF,
		InPortal: l.InPortal, InEmails: l.InEmails, CustomerEdits: l.CustomerEdits, Required: l.Required,
		RequiredWhen: l.When, AddedBy: l.AddedBy, AddedAt: l.CreatedAt, Values: l.Values,
	}
}
