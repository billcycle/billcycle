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

package products

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/utils"
)

// Input is the product form, every field each time it is sent: a field left
// out is emptied.
type Input struct {
	Name string
	SKU  string
	// Kind is one of Kinds.
	Kind string
	Unit string
	// Price is what one unit costs, in minor units of the product's
	// currency: cents for the dollar.
	Price       int64
	Taxable     bool
	Description string
}

// The longest each field may be, in bytes, which is never more characters
// than its column holds on any engine.
const (
	maxName        = 255
	maxSKU         = 64
	maxUnit        = 64
	maxDescription = 2000
)

// MaxPrice is the most one unit may cost, in minor units: 999,999,999.99 in
// a currency with cents. It is far beyond any price list, and keeps a line
// of any quantity an invoice holds within what its total can add up to.
const MaxPrice int64 = 99_999_999_999

// invalid is a refusal of the field named, which the form shows under it.
func invalid(field, format string, args ...any) error {
	return apierr.Validation(format, args...).WithDetails(map[string]any{"field": field})
}

// fill sets p's fields from in, as they will be kept, or says which field is
// wrong. The currency is not the form's: a product keeps the one it was
// added in.
func fill(p *models.Product, in Input) error {
	name, err := text("name", in.Name, maxName, "A product needs a name.")
	if err != nil {
		return err
	}
	sku, err := text("sku", in.SKU, maxSKU, "")
	if err != nil {
		return err
	}
	kind := strings.TrimSpace(in.Kind)
	if !slices.Contains(Kinds(), kind) {
		return invalid("kind", "There is no kind of product %q.", in.Kind)
	}
	unit, err := text("unit", in.Unit, maxUnit, "")
	if err != nil {
		return err
	}
	switch {
	case in.Price < 0:
		return invalid("price", "A price cannot be less than nothing.")
	case in.Price > MaxPrice:
		return invalid("price", "That is more than a price can be.")
	}
	description := strings.TrimSpace(in.Description)
	switch {
	case !utf8.ValidString(description):
		return invalid("description", "That is not text.")
	case len(description) > maxDescription:
		return invalid("description", "That is too long: %d characters at most.", maxDescription)
	}

	p.Name, p.NameKey = name, utils.FoldName(name)
	p.SKU, p.SKUKey = sku, SKUKey(sku)
	p.Kind, p.Unit, p.Price, p.Taxable, p.Description = kind, unit, in.Price, in.Taxable, description
	return nil
}

// text is a line of text as it is kept: trimmed, with its runs of spaces made
// one. Empty is refused with needed when needed is not empty.
func text(field, typed string, limit int, needed apierr.Phrase) (string, error) {
	t := strings.Join(strings.Fields(typed), " ")
	switch {
	case t == "" && needed != "":
		return "", invalid(field, "%s", needed)
	case !utf8.ValidString(t):
		return "", invalid(field, "That is not text.")
	case len(t) > limit:
		return "", invalid(field, "That is too long: %d characters at most.", limit)
	}
	return t, nil
}

// SKUKey is a SKU folded for comparing, as a name is, or nil for a product
// without one, which the unique index lets any number of products be.
func SKUKey(sku string) *string {
	if sku == "" {
		return nil
	}
	key := utils.FoldName(sku)
	return &key
}

// sameKey reports whether two SKU keys are one, nil being none.
func sameKey(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
