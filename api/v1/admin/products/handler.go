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

// Package products is admin's Products: the price list, and the window a
// product is added and changed in over it. Lines on invoices are filled in
// from a product, and keep what they were given when it changes. So do the
// lines of subscriptions, unless whoever changes its price asks for the
// subscriptions that bill it at that price to change with it.
//
// A product is addressed by its slug (/admin/products/web-care), made from
// its SKU, or its name when it has none, and never changed once given.
package products

import (
	"time"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
	prodsvc "github.com/billcycle/billcycle/services/products"
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// Handler serves the products.
type Handler struct {
	products      *prodsvc.Service
	subscriptions *subsvc.Service
}

// NewHandler returns the handler.
func NewHandler(s *prodsvc.Service, subs *subsvc.Service) *Handler {
	return &Handler{products: s, subscriptions: subs}
}

// productRequest is the product form, every field each time it is sent: a
// field left out is emptied. The field names are those a refusal names in
// its details, for the form to say what is wrong under the field.
type productRequest struct {
	Name string `json:"name"`
	SKU  string `json:"sku"`
	// Kind is recurring, time, product or service.
	Kind string `json:"kind"`
	Unit string `json:"unit"`
	// Price is what one unit costs, in minor units of the product's
	// currency: cents for the dollar. The page turns what is typed into
	// them, so no amount crosses as a fraction that could round.
	Price       int64  `json:"price"`
	Taxable     bool   `json:"taxable"`
	Description string `json:"description"`
	// Subscriptions is the window's question, asked of a new price: whether
	// the subscriptions that bill the product at the price it had change
	// with it, each from its next run, its customer emailed first. A new
	// product has none.
	Subscriptions bool `json:"subscriptions"`
}

func (r productRequest) input() prodsvc.Input {
	return prodsvc.Input{
		Name: r.Name, SKU: r.SKU, Kind: r.Kind, Unit: r.Unit, Price: r.Price, Taxable: r.Taxable,
		Description: r.Description,
	}
}

// productResponse is a product as admin shows it, on the list and in its
// window.
type productResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	SKU  string `json:"sku"`
	Kind string `json:"kind"`
	Unit string `json:"unit"`
	// Price is in minor units of Currency, which is the business's when the
	// product was added, and stays the product's.
	Price       int64  `json:"price"`
	Currency    string `json:"currency"`
	Taxable     bool   `json:"taxable"`
	Description string `json:"description"`
	// ArchivedAt is when it was taken off the price list; null while it is
	// on it.
	ArchivedAt *time.Time `json:"archived_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func newProductResponse(p *models.Product) productResponse {
	return productResponse{
		Slug: p.Slug, Name: p.Name, SKU: p.SKU, Kind: p.Kind, Unit: p.Unit, Price: p.Price, Currency: p.Currency,
		Taxable: p.Taxable, Description: p.Description, ArchivedAt: p.ArchivedAt, CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// openedResponse is a product as its window opens on it, with how many
// subscriptions bill it at its price: those the window asks whether to
// change with a new one.
type openedResponse struct {
	productResponse
	Subscriptions int64 `json:"subscriptions"`
}

// productsResponse is a page of products, with what the page needs beside
// them: how many are on the price list and archived, whatever the filters;
// the currency a new product is priced in, the business's (Settings ›
// General); and how tax is charged (Settings › Taxes), location or
// one_rate, which says where a taxable product's rate comes from.
type productsResponse struct {
	response.Page[productResponse]
	Counts   countsResponse `json:"counts"`
	Currency string         `json:"currency"`
	TaxBy    string         `json:"tax_by"`
}

// countsResponse is how many products are on the price list, and how many
// are archived.
type countsResponse struct {
	All      int64 `json:"all"`
	Archived int64 `json:"archived"`
}
