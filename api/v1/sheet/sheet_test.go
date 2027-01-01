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

package sheet_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/billcycle/billcycle/api/v1/sheet"
	"github.com/billcycle/billcycle/models"
)

// logos are the business's own logos, each kept as the file whose ID it is,
// served where its ID says; 0 is BillCycle's, and so is any other.
type logos map[uint64]bool

func (l logos) LogoAt(_ context.Context, id uint64) string {
	if !l[id] {
		return ""
	}
	return fmt.Sprintf("/brand/logo-%d.png", id)
}

func (l logos) LogoNow(ctx context.Context) string { return l.LogoAt(ctx, 0) }

// What an invoice was sent as is sent as it was kept, how it could be paid
// online too, its card fee's percent to two places, with where the logo it
// was sent with is served; an invoice kept with nothing, which only a draft
// is, says nothing rather than failing, and has no fields rather than none
// at all.
func TestNewSentAs(t *testing.T) {
	kept := &models.SentAs{
		Business: models.SentBusiness{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso",
			Logo: 7},
		Customer:  models.SentCustomer{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, TaxHeading: true, FootNote: "Thank you.", Language: "en",
	}
	want := sheet.SentAs{
		Business: sheet.Business{Name: "Fjord Works", LegalName: "Fjord Works LLC", DateFormat: "iso",
			Logo: "/brand/logo-7.png"},
		Customer:  sheet.Billed{Name: "Kestrel Law", Contact: "Dr. Nora Fields", City: "Burlington", Country: "US"},
		ShowRates: true, TaxHeading: true, FootNote: "Thank you.", Language: "en", Fields: []sheet.Field{},
		CustomerFields: []sheet.Field{},
	}
	tests := []struct {
		name   string
		paying *models.SentPaying
		want   *sheet.Paying
	}{
		{"not payable online", nil, nil},
		{
			"payable online",
			&models.SentPaying{Site: "billing.example.com", Methods: []string{"card", "bank_account"}, FeeRate: 2900, FeeFixed: 30},
			&sheet.Paying{Site: "billing.example.com", Methods: []string{"card", "bank_account"}, FeePercent: 2.9, FeeFixed: 30},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			k := *kept
			k.Paying = tt.paying
			w := want
			w.Paying = tt.want
			if got := sheet.NewSentAs(t.Context(), &k, logos{7: true}); !reflect.DeepEqual(got, w) {
				t.Errorf("got  %+v\nwant %+v", got, w)
			}
		})
	}
	if got := sheet.NewSentAs(t.Context(), nil, logos{}); !reflect.DeepEqual(got, sheet.SentAs{Fields: []sheet.Field{},
		CustomerFields: []sheet.Field{}}) {
		t.Errorf("of nothing: %+v", got)
	}
}

// A document heads with the logo it was sent with, or with BillCycle's when
// it was sent with none, or that logo is no longer the business's.
func TestTheLogoADocumentWasSentWith(t *testing.T) {
	tests := []struct {
		name string
		logo uint64
		want string
	}{
		{"the business's own", 7, "/brand/logo-7.png"},
		{"BillCycle's, sent before the business had its own", 0, ""},
		{"BillCycle's, for a logo no longer kept", 8, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &models.SentAs{Business: models.SentBusiness{Name: "Fjord Works", Logo: tt.logo}}
			if got := sheet.NewSentAs(t.Context(), a, logos{7: true}).Theirs().Business.Logo; got != tt.want {
				t.Errorf("logo %q, want %q", got, tt.want)
			}
		})
	}
}

// The fields a document kept are sent in its order, each value as kept but
// several of a list, which is the list of its choices; staff are sent every
// one, and a customer only those shown in the portal, whether it is the
// document's own or their own.
func TestTheFieldsADocumentKept(t *testing.T) {
	kept := &models.SentAs{
		Fields: []models.SentField{
			{Name: "PO number", Kind: models.FieldText, Value: "PO-4471", OnPDF: true, InPortal: true},
			{Name: "Wanted by", Kind: models.FieldDate, Value: "2027-01-15", OnPDF: true},
			{Name: "Services", Kind: models.FieldSeveralOf, Value: `["Backups","Support"]`, InPortal: true},
			{Name: "Batch", Kind: models.FieldText, Value: "B-7"},
		},
		CustomerFields: []models.SentField{
			{Name: "Account manager", Kind: models.FieldOneOf, Value: "Priya Nair", OnPDF: true},
			{Name: "PO required", Kind: models.FieldYesNo, Value: "yes", OnPDF: true, InPortal: true},
		},
	}
	staff := sheet.NewSentAs(t.Context(), kept, logos{})
	want := []sheet.Field{
		{Name: "PO number", Kind: "text", Value: "PO-4471", OnPDF: true, InPortal: true},
		{Name: "Wanted by", Kind: "date", Value: "2027-01-15", OnPDF: true},
		{Name: "Services", Kind: "several_of", Value: []string{"Backups", "Support"}, InPortal: true},
		{Name: "Batch", Kind: "text", Value: "B-7"},
	}
	theirs := []sheet.Field{
		{Name: "Account manager", Kind: "one_of", Value: "Priya Nair", OnPDF: true},
		{Name: "PO required", Kind: "yes_no", Value: "yes", OnPDF: true, InPortal: true},
	}
	tests := []struct {
		name               string
		got                sheet.SentAs
		fields, theirsWant []sheet.Field
	}{
		{"staff", staff, want, theirs},
		{"the customer", staff.Theirs(), []sheet.Field{want[0], want[2]}, []sheet.Field{theirs[1]}},
		{"the customer, of nothing", sheet.NewSentAs(t.Context(), nil, logos{}).Theirs(), []sheet.Field{}, []sheet.Field{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !reflect.DeepEqual(tt.got.Fields, tt.fields) {
				t.Errorf("Fields = %+v\nwant     %+v", tt.got.Fields, tt.fields)
			}
			if !reflect.DeepEqual(tt.got.CustomerFields, tt.theirsWant) {
				t.Errorf("CustomerFields = %+v\nwant             %+v", tt.got.CustomerFields, tt.theirsWant)
			}
		})
	}
	// What a customer is sent is a copy: staff's are left whole.
	if len(staff.Fields) != 4 || len(staff.CustomerFields) != 2 {
		t.Errorf("staff's fields changed: %+v", staff)
	}
}

// The deposit an invoice for the rest of a quote takes off is sent with the
// deposit invoice's number; an invoice that takes none sends none.
func TestNewDeposit(t *testing.T) {
	if got := sheet.NewDeposit(models.Invoice{Total: 50000}, ""); got != nil {
		t.Errorf("NewDeposit = %+v, want none", got)
	}
	got := sheet.NewDeposit(models.Invoice{Total: 40000, Deposit: 10000}, "INV-2026-0042")
	if got == nil || *got != (sheet.Deposit{Amount: 10000, Number: "INV-2026-0042"}) {
		t.Errorf("NewDeposit = %+v, want $100.00 from INV-2026-0042", got)
	}
}
