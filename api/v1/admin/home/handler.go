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

// Package home is admin's home page: the business it is for and, until
// anything has been billed, how far setting BillCycle up has come.
package home

import (
	"github.com/billcycle/billcycle/services/home"
)

// Handler serves the home page.
type Handler struct {
	home *home.Service
}

// NewHandler returns the handler.
func NewHandler(s *home.Service) *Handler {
	return &Handler{home: s}
}

// homeResponse is what the home page shows. Every role opens it, and nothing
// in it is more than every member of staff sees elsewhere: the business's
// name, currency and time zone are on every invoice and date, and the
// address mail is from on every email.
type homeResponse struct {
	BusinessName string        `json:"business_name"`
	Currency     string        `json:"currency"`
	TimeZone     string        `json:"time_zone"`
	Setup        setupResponse `json:"setup"`
}

// setupResponse is how far setting BillCycle up has come, a step at a time.
type setupResponse struct {
	// Business is done once the business has a name.
	Business bool `json:"business"`
	// Mail is done once the outbox is not held; From is the address it
	// sends from, and Tested whether the last test went through.
	Mail   bool   `json:"mail"`
	From   string `json:"from"`
	Tested bool   `json:"tested"`
	// Team are the people who can sign in.
	Team int `json:"team"`
}

func toResponse(h home.Home) homeResponse {
	s := h.Setup
	return homeResponse{
		BusinessName: h.BusinessName, Currency: h.Currency, TimeZone: h.TimeZone,
		Setup: setupResponse{Business: s.Business, Mail: s.Mail, From: s.From, Tested: s.Tested, Team: s.Team},
	}
}
