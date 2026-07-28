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
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// update writes the goldens anew from what the templates write now: run the
// package's tests with -update, then read the difference before keeping it.
var update = flag.Bool("update", false, "write the emails' goldens in testdata anew")

// ownLook is how an email looks once the business has its own logo: Fjord
// Works's, in its green, with Powered by BillCycle at the foot.
var ownLook = Brand{
	Logo: "https://billing.fjord.example/brand/logo-5d41402abc4b2a76.png", LogoWidth: 100, LogoHeight: 28,
	PoweredBy:      "https://billing.fjord.example/brand/billcycle-powered-by-9b2c.png",
	PoweredByWidth: 162, PoweredByHeight: 20, Accent: "#197f64", OnAccent: "#ffffff",
}

// Each kind of email is written as its goldens are, from params recorded as
// the end-to-end suite queued them (testdata/emails/<kind>/NN.json): its
// HTML byte for byte, and its subject and the text made from the HTML. The
// first of each kind looks as the business's own, the others as
// BillCycle's.
func TestGoldens(t *testing.T) {
	r := newRenderer(t, fjordWorks())
	billcycle, err := r.Brand(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	cases, err := filepath.Glob(filepath.Join("testdata", "emails", "*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, path := range cases {
		kind, name := filepath.Base(filepath.Dir(path)), strings.TrimSuffix(filepath.Base(path), ".json")
		if !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
		t.Run(kind+"/"+name, func(t *testing.T) {
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var recorded struct {
				Brand  string         `json:"brand"`
				Params map[string]any `json:"params"`
			}
			if err := json.Unmarshal(b, &recorded); err != nil {
				t.Fatal(err)
			}
			look := billcycle
			if recorded.Brand == "own" {
				look = ownLook
			}
			got, err := r.write(Shared{Business: r.business(), Brand: look, Language: "en"}, kind, recorded.Params)
			if err != nil {
				t.Fatal(err)
			}
			for ext, want := range map[string]string{".html": got.HTML, ".txt": "Subject: " + got.Subject + "\n\n" + got.Text} {
				file := strings.TrimSuffix(path, ".json") + ext
				if *update {
					if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
				golden, err := os.ReadFile(file)
				if err != nil {
					t.Fatal(err)
				}
				if string(golden) != want {
					t.Errorf("%s is not as written now:\n%s", file, want)
				}
			}
		})
	}
	for _, name := range templates {
		if !slices.Contains(kinds, name) && !stillPaired(name) {
			t.Errorf("the %s email has no goldens", name)
		}
	}
}
