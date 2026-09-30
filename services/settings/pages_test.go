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

package settings

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/billcycle/billcycle/testsupport"
)

// pages are admin's settings pages, by the section each changes, as files
// under frontend/src/features: most are the settings feature's, and a page
// with records of its own as well, such as Taxes, is its own feature's.
var pages = map[string]string{
	SectionGeneral:   "settings/GeneralView.vue",
	SectionBranding:  "settings/BrandingView.vue",
	SectionInvoicing: "settings/InvoicingView.vue",
	SectionTaxes:     "taxes/TaxesView.vue",
	SectionPayments:  "settings/PaymentsView.vue",
	SectionStripe:    "settings/components/StripeConnection.vue",
	SectionPayPal:    "settings/components/PayPalConnection.vue",
	SectionAutopay:   "settings/AutopayView.vue",
	SectionLateFees:  "settings/LateFeesView.vue",
	SectionPortal:    "settings/PortalView.vue",
	SectionMail:      "settings/MailView.vue",
	SectionSignIn:    "settings/StaffSignInView.vue",
	SectionServer:    "settings/ServerView.vue",
}

// Every setting is changed on its section's page in admin. The server's
// environment holds only what it needs before it can reach its database;
// everything else is a setting, and a setting that no page shows could be
// changed by nobody. The page is read as text: a setting is on it when the
// page names it in code, quoted ("business_name") or as a property
// (values.business_name), rather than in a comment's words.
func TestEverySettingIsOnAPage(t *testing.T) {
	dir := filepath.Join("..", "..", "frontend", "src", "features")
	for _, section := range Sections {
		t.Run(section, func(t *testing.T) {
			file, ok := pages[section]
			if !ok {
				t.Fatalf("the section %s has no page: name its page's file in pages", section)
			}
			page, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range fieldsOf(section) {
				if !regexp.MustCompile(`["'.]` + regexp.QuoteMeta(f.name) + `\b`).Match(page) {
					t.Errorf("%s is on no page: %s does not name it", f.whole, file)
				}
			}
		})
	}
}

// Every setting has words on the Activity page (activity.settings), which
// names what a change changed: "changed the time zone and date format". A
// setting without them would be named there by its name in the table.
func TestEverySettingHasWordsOnActivity(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "content", "locales", "en.ts"))
	if err != nil {
		t.Fatal(err)
	}
	words := testsupport.WordKeys(src)
	for _, section := range Sections {
		for _, f := range fieldsOf(section) {
			if !words["activity.settings."+f.name] {
				t.Errorf("%s has no words on Activity: give it activity.settings.%s in the interface's words", f.whole, f.name)
			}
		}
	}
}
