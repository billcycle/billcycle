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

// Package emailtemplates is admin's Settings › Email templates: every kind
// of email BillCycle sends, the template staff wrote for each in each
// language, and the editor's preview and test of one before it is saved.
package emailtemplates

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/utils"
)

// Handler serves the email templates.
type Handler struct {
	templates *mail.Templates
	staff     *staff.Service
}

// NewHandler returns the handler.
func NewHandler(t *mail.Templates, s *staff.Service) *Handler {
	return &Handler{templates: t, staff: s}
}

// changes is the permission that saving, resetting and testing the template
// of k takes: Billing's, or, for the email that lets whoever has it in to a
// staff account, that of resetting a password.
func changes(k mail.Kind) staff.Permission {
	if k.LetsStaffIn() {
		return staff.ResetPasswords
	}
	return staff.BillingSettings
}

// mayChange refuses a change to the template the request names unless whoever
// is signed in has the permission it takes (changes). The routes ask for
// Billing's, which is all but one take; the one that takes more is as good
// as resetting a password, and so, as that does, it needs the password typed
// lately as well.
func (h *Handler) mayChange(c *gin.Context) error {
	k, _ := mail.KindNamed(c.Param("kind"))
	takes := changes(k)
	if takes == staff.BillingSettings {
		return nil
	}
	p, _ := middlewares.Staff(c)
	if err := p.Require(takes); err != nil {
		return err
	}
	return h.staff.RequireRecent(p)
}

// listResponse is every kind of email, in the order the page lists them,
// and the languages BillCycle writes them in, which the page names.
type listResponse struct {
	Items     []listedResponse `json:"items"`
	Languages []string         `json:"languages"`
}

// listedResponse is a kind of email as the list shows it: whether it goes
// to a customer or to staff, when one last went, null for never, and the
// templates staff saved for it, by language.
type listedResponse struct {
	Kind     string           `json:"kind"`
	Customer bool             `json:"customer"`
	LastSent *time.Time       `json:"last_sent"`
	Edited   []editedResponse `json:"edited"`
}

// editedResponse is a template staff saved: its language, who saved it last
// and when, and why it no longer works, "" while it does.
type editedResponse struct {
	Language string    `json:"language"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Broken   string    `json:"broken"`
}

func newEditedResponse(e mail.Edited) editedResponse {
	return editedResponse{Language: e.Language, By: e.By, At: e.At, Broken: e.Broken}
}

// templateResponse is a kind's template in one language as the editor opens
// it: the permission it takes to change it; the one staff saved (edited), or
// BillCycle's own (edited null); what it must write, as Save refuses it
// without them; and every variable it can write, the custom fields with In
// emails ticked among them, each with what it holds and whether it is a
// list, which a section repeats.
type templateResponse struct {
	Kind       string             `json:"kind"`
	Customer   bool               `json:"customer"`
	Permission string             `json:"permission"`
	Language   string             `json:"language"`
	Subject    string             `json:"subject"`
	HTML       string             `json:"html"`
	Edited     *editedResponse    `json:"edited"`
	Required   []string           `json:"required"`
	Variables  []variableResponse `json:"variables"`
}

// variableResponse is a variable a template can write.
type variableResponse struct {
	Name  string `json:"name"`
	About string `json:"about"`
	List  bool   `json:"list"`
}

func newTemplateResponse(l utils.Locale, o mail.Opened) templateResponse {
	out := templateResponse{
		Kind: o.Kind.Name, Customer: o.Kind.Customer, Permission: string(changes(o.Kind)), Language: o.Language,
		Subject: o.Subject, HTML: o.HTML, Required: o.Kind.RequiredAll(),
		Variables: make([]variableResponse, 0, len(o.Variables)),
	}
	if o.Edited != nil {
		e := newEditedResponse(*o.Edited)
		out.Edited = &e
	}
	for _, v := range o.Variables {
		out.Variables = append(out.Variables, variableResponse{
			Name: v.Name, About: apierr.Retold(l, string(v.About)), List: v.Shape.List(),
		})
	}
	return out
}

// saveRequest is the editor's template as it is saved.
type saveRequest struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

// draftRequest is the editor's template as it stands, unsaved, for a
// preview or a test: in language, "" for English, written from the email
// sample, 0 for each variable by its name.
type draftRequest struct {
	Language string `json:"language"`
	Subject  string `json:"subject"`
	HTML     string `json:"html"`
	Sample   uint64 `json:"sample"`
}

// language is the language r is for.
func (r draftRequest) language() string {
	if r.Language == "" {
		return "en"
	}
	return r.Language
}

func (r draftRequest) draft() mail.Draft { return mail.Draft{Subject: r.Subject, HTML: r.HTML} }

// sampleResponse is a sending Preview with offers: its first email, when it
// went, every address it went to, and the customer and the number it was
// about, "" for none.
type sampleResponse struct {
	ID       uint64    `json:"id"`
	At       time.Time `json:"at"`
	To       []string  `json:"to"`
	Customer string    `json:"customer"`
	Number   string    `json:"number"`
}

// previewResponse is the template as the preview shows it.
type previewResponse struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
}

// testResponse is what came of a test: the address it went to, whether the
// mail server took it, and why not when it did not.
type testResponse struct {
	To      string `json:"to"`
	Sent    bool   `json:"sent"`
	Problem string `json:"problem"`
}
