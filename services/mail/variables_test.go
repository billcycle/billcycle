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
	"regexp"
	"slices"
	"strings"
	"testing"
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

// Every variable is named as a template writes it, record and field in
// lower case, once in its kind, and says what it holds for the editor.
func TestEveryVariableIsDescribed(t *testing.T) {
	named := regexp.MustCompile(`^[a-z]+(_[a-z]+)*\.[a-z]+(_[a-z]+)*$`)
	for _, k := range append(slices.Clone(Kinds), testKind) {
		seen := map[string]bool{}
		for _, v := range k.All() {
			if !named.MatchString(v.Name) || seen[v.Name] || !strings.HasSuffix(v.About, ".") && !strings.HasSuffix(v.About, "”") {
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
