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

package mail

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/billcycle/billcycle/models"
)

// Every email the outbox writes is a kind the registry declares, once; and
// every kind but the test is one the editor offers, by its name.
func TestEveryEmailIsAKind(t *testing.T) {
	var offered []string
	for _, k := range Kinds {
		if slices.Contains(offered, k.Name) {
			t.Errorf("%s is declared twice", k.Name)
		}
		offered = append(offered, k.Name)
	}
	want := slices.DeleteFunc(slices.Clone(templates), func(name string) bool { return name == TemplateTest })
	if slices.Sort(offered); !slices.Equal(offered, slices.Sorted(slices.Values(want))) {
		t.Errorf("the kinds are %v, want every template's but the test's: %v", offered, want)
	}
	for _, name := range templates {
		if _, ok := kindOf(name); !ok {
			t.Errorf("the %s email has no kind", name)
		}
	}
	if _, ok := KindNamed(TemplateTest); ok {
		t.Error("the test is offered to be edited")
	}
	if _, ok := KindNamed("no_such_email"); ok {
		t.Error("a kind of no email")
	}
}

// The kinds are in the order Settings › Email templates lists them: the
// emails to customers before those to staff, the drawn ones as drawn. Each
// kind's variables start with whom the email is to, then its own, as the
// editor offers them.
func TestTheKindsAreInTheListsOrder(t *testing.T) {
	drawn := []string{
		TemplateInvoice, TemplateReminder, TemplateOverdue, TemplateLateFee, TemplateReceipt, TemplateBankStarted,
		TemplateAutopayFailed, TemplateCardExpiring, TemplateAutopayOn, TemplateSupportCode,
		TemplateSubscriptionCancelled, TemplateQuote, TemplateQuoteApproved, TemplateCreditNote, TemplateStatement,
		TemplatePortalInvite, TemplateSignInLink, TemplateQuoteDecided, TemplateAutopayStopped, TemplateSubscriptionCancelledStaff,
		TemplatePasswordReset,
	}
	var listed []string
	toStaff := false
	for _, k := range Kinds {
		if k.Customer && toStaff {
			t.Errorf("%s, to a customer, is listed after an email to staff", k.Name)
		}
		toStaff = toStaff || !k.Customer
		if slices.Contains(drawn, k.Name) {
			listed = append(listed, k.Name)
		}
	}
	if !slices.Equal(listed, drawn) {
		t.Errorf("the drawn kinds are listed %v, want %v", listed, drawn)
	}
	overdue, _ := KindNamed(TemplateOverdue)
	var first []string
	for _, v := range overdue.All()[:5] {
		first = append(first, v.Name)
	}
	if want := []string{"contact.name", "contact.first_name", "customer.name", "customer.language", "invoice.number"}; !slices.Equal(first, want) {
		t.Errorf("the overdue reminder's variables start %v, want %v", first, want)
	}
}

// Every email to a customer says what it is about, so that the portal knows
// who may read it: one of the topics a role reads, or a way in or a code,
// which is each email that opens the portal or stands for the customer's
// word, and which no role reads. One to staff has no topic, as nobody reads
// it there.
func TestEveryKindSaysWhoReadsIt(t *testing.T) {
	waysIn := []string{TemplateSupportCode, TemplateAutopayLink, TemplatePortalInvite, TemplateSignInLink}
	for _, k := range Kinds {
		want := !k.Customer && k.Topic == "" || k.Customer && slices.Contains(Topics, k.Topic)
		if slices.Contains(waysIn, k.Name) {
			want = k.Topic == TopicWayIn
		}
		if !want {
			t.Errorf("%s, to a customer %v, is about %q", k.Name, k.Customer, k.Topic)
		}
	}
	if slices.Contains(Topics, TopicWayIn) {
		t.Error("a way in is a topic a role reads")
	}
}

// Every variable is named as a template writes it, record and field in
// lower case, once in its kind, and says what it holds for the editor.
func TestEveryVariableIsDescribed(t *testing.T) {
	named := regexp.MustCompile(`^[a-z]+(_[a-z]+)*\.[a-z]+(_[a-z]+)*$`)
	for _, k := range append(slices.Clone(Kinds), testKind) {
		seen := map[string]bool{}
		for _, v := range k.All() {
			if !named.MatchString(v.Name) || seen[v.Name] || !strings.HasSuffix(string(v.About), ".") && !strings.HasSuffix(string(v.About), "”") {
				t.Errorf("%s: %q, %q", k.Name, v.Name, v.About)
			}
			seen[v.Name] = true
			for field := range v.Shape.Fields {
				if !named.MatchString("item." + field) {
					t.Errorf("%s: %s has a field %q", k.Name, v.Name, field)
				}
			}
		}
	}
}

// Each kind's fill writes every variable the kind declares, and none it
// does not, so that what the editor offers is what the email is given.
func TestEachFillWritesItsVariables(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, name := range templates {
		t.Run(name, func(t *testing.T) {
			f := r.fill(Shared{Business: r.business(), Language: "en"}, name, samples[name])
			// The subject is written from the rest, and joins them after.
			got := slices.Sorted(slices.Values(append(slices.Collect(maps.Keys(f.v)), "email.subject")))
			if want := slices.Sorted(maps.Keys(r.vocabs[name])); !slices.Equal(got, want) {
				t.Errorf("wrote %v\nwant %v", got, want)
			}
		})
	}
}

// What opens anything is held by the variables that say so (Shape.Opens) and
// by no other: each param that is not kept (secretParams) is written into
// them alone. The kind requires them, but for the one that asks for a new
// card, which carries a link only when there is an invoice to pay instead.
func TestWhatOpensAnythingSaysSo(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	for _, k := range Kinds {
		t.Run(k.Name, func(t *testing.T) {
			params := maps.Clone(samples[k.Name])
			for _, p := range secretParams[k.Name] {
				params[p] = "https://billing.fjord.example/opens#it"
			}
			f := r.fill(Shared{Business: r.business(), Language: "en"}, k.Name, params)
			var holds, says []string
			for _, v := range k.All() {
				if strings.Contains(fmt.Sprint(f.v[v.Name]), "opens#it") {
					holds = append(holds, v.Name)
				}
				if v.Shape.Opens {
					says = append(says, v.Name)
				}
			}
			if !slices.Equal(holds, says) {
				t.Errorf("%v hold what opens it, and %v say so", holds, says)
			}
			if !slices.Equal(k.Required, says) && (k.Name != TemplateAutopayNewCard || len(k.Required) != 0) {
				t.Errorf("requires %v, with %v that open something", k.Required, says)
			}
		})
	}
}

// The password reset's is the one email that lets whoever has it in to a
// staff account, which takes more to change the template of.
func TestOneEmailLetsStaffIn(t *testing.T) {
	var let []string
	for _, k := range Kinds {
		if k.LetsStaffIn() {
			let = append(let, k.Name)
		}
	}
	if !slices.Equal(let, []string{TemplatePasswordReset}) {
		t.Errorf("%v let staff in, want the password reset's alone", let)
	}
}

// BillCycle's own templates pass every check a template staff save is held
// to, with the variables each kind requires: they are where the editor
// starts.
func TestBillCyclesTemplatesPassTheChecks(t *testing.T) {
	b, err := fs.ReadFile(templateFiles, "templates/en/subjects.json")
	if err != nil {
		t.Fatal(err)
	}
	var subjects map[string]string
	if err := json.Unmarshal(b, &subjects); err != nil {
		t.Fatal(err)
	}
	for _, k := range Kinds {
		t.Run(k.Name, func(t *testing.T) {
			src, err := fs.ReadFile(templateFiles, "templates/en/"+k.Name+".html")
			if err != nil {
				t.Fatal(err)
			}
			if err := Check(subjects[k.Name], string(src), k.Vocabulary(), k.RequiredAll()); err != nil {
				t.Error(err)
			}
			if n := utf8.RuneCountInString(subjects[k.Name]); n > models.MaxTemplateSubject {
				t.Errorf("its subject is %d characters, and a save takes %d", n, models.MaxTemplateSubject)
			}
		})
	}
	if len(subjects) != len(templates) {
		t.Errorf("%d subjects for %d templates", len(subjects), len(templates))
	}
}
