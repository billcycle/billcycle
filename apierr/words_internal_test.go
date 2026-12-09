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

package apierr

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/billcycle/billcycle/utils"
)

// A language of the tests' own, which reads its sentences backwards, so that
// what a translator of a real one words anew changes nothing here.
func init() {
	catalogs["xx"] = map[string]string{
		"Choose a customer.":              "Remotsuc a esoohc.",
		"There is no invoice %s.":         "%s eciovni on si ereht.",
		"%s is owed %s.":                  "%[2]s dewo si %[1]s.",
		"Card":                            "Drac",
		"%s: %s at most.":                 "%[1]s: tsom ta %[2]s.",
		"The file has %d lines.":          "Senil %d sah elif eht.",
		"It is called %q.":                "%q dellac si ti.",
		"A fee of %d%% is added.":         "%d%% fo eef a.",
		"The card was declined: %s":       "Denilced drac: %s",
		"The bank refused it.":            "Ti desufer knab.",
		"Autopay is off, so %s is owed.":  "Ffo yapotua, %s dewo.",
		"There is no invoice %s to send.": "Dnes ot %s on.",
	}
}

func TestTellingInALanguage(t *testing.T) {
	const xx = utils.Locale("xx")
	for _, tt := range []struct {
		name, want, english string
		err                 *Error
	}{
		{"a sentence", "Remotsuc a esoohc.", "Choose a customer.", BadRequest("Choose a customer.")},
		{"with a value", "INV-7 eciovni on si ereht.", "There is no invoice INV-7.", NotFound("There is no invoice %s.", "INV-7")},
		{"its values in another order", "$5.00 dewo si Dana.", "Dana is owed $5.00.",
			Conflict("%s is owed %s.", "Dana", utils.Amount(500, "USD"))},
		{"a phrase in it", "Drac: tsom ta 5.", "Card: 5 at most.", Validation("%s: %s at most.", Phrase("Card"), utils.Count(5))},
		{"one no catalog has", "Nobody wrote this.", "Nobody wrote this.", Conflict("Nobody wrote this.")},
		// Told in English, what fills it in is English too.
		{"one no catalog has, with a phrase", "Card is new.", "Card is new.", Conflict("%s is new.", Phrase("Card"))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.In(xx); got != tt.want {
				t.Errorf("told %q, want %q", got, tt.want)
			}
			if got := tt.err.Told().In(xx); got != tt.want {
				t.Errorf("as a value, told %q, want %q", got, tt.want)
			}
			for _, l := range []utils.Locale{utils.English, "sv"} {
				if got := tt.err.In(l); got != tt.english {
					t.Errorf("in %s, told %q, want %q", l, got, tt.english)
				}
			}
			if tt.err.Message != tt.english {
				t.Errorf("the message is %q, want %q", tt.err.Message, tt.english)
			}
		})
	}
}

// What fills a sentence in is told as it is, or in the reader's language
// where it is something each writes in its own way; a format that is all
// values has no words of its own, so its values are sentences.
func TestSay(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		got        string
	}{
		{"a name that is a phrase elsewhere", "Card eciovni on si ereht.", Say("xx", "There is no invoice %s.", "Card")},
		{"an error in a sentence", "Denilced drac: Ti desufer knab.",
			Say("xx", "The card was declined: %s", errors.New("The bank refused it."))},
		{"all values", "Drac · Remotsuc a esoohc.", Say("xx", "%s · %s", "Card", Phrase("Choose a customer."))},
		{"a sentence kept", "Ti desufer knab.", Say("xx", "%s", Kept("The bank refused it."))},
		{"a sentence as a value", "7 eciovni on si ereht.", Say("xx", "%s", Sentence("There is no invoice %s.", "7"))},
		{"in English", "There is no invoice 7.", English("There is no invoice %s.", "7")},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}

// Text kept in English is known by the sentence it was made from, and told
// in the reader's language with what filled it in, which may be a sentence
// kept as well.
func TestRetold(t *testing.T) {
	for _, tt := range []struct{ name, text, want string }{
		{"nothing", "", ""},
		{"a sentence", "Choose a customer.", "Remotsuc a esoohc."},
		{"one with a value", "There is no invoice INV-7.", "INV-7 eciovni on si ereht."},
		{"the closest of two", "There is no invoice INV-7 to send.", "Dnes ot INV-7 on."},
		{"values that moved", "Dana is owed $5.00.", "$5.00 dewo si Dana."},
		{"a number", "The file has 12 lines.", "Senil 12 sah elif eht."},
		{"no number", "The file has some lines.", "The file has some lines."},
		{"a quoted name", `It is called "Net \"30\"".`, `"Net \"30\"" dellac si ti.`},
		{"a percent sign", "A fee of 3% is added.", "3% fo eef a."},
		{"a sentence in a sentence", "The card was declined: The bank refused it.", "Denilced drac: Ti desufer knab."},
		{"one that starts small there", "The card was declined: the bank refused it.", "Denilced drac: Ti desufer knab."},
		{"a line break in a value", "There is no invoice a\nb.", "a\nb eciovni on si ereht."},
		{"what a mail server said", "550 5.1.1 no such user", "550 5.1.1 no such user"},
	} {
		if got := Retold("xx", tt.text); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
		if got := Retold(utils.English, tt.text); got != tt.text {
			t.Errorf("%s in English: %q, want it as it is", tt.name, got)
		}
	}
	// A sentence another catalog has and this one lacks stays in English.
	catalogs["yy"] = map[string]string{"Card": "Kaart"}
	defer delete(catalogs, "yy")
	if got := Retold("yy", "There is no invoice INV-7."); got != "There is no invoice INV-7." {
		t.Errorf("a sentence the catalog lacks: %q", got)
	}
}

func TestACatalogThatDoesNotRead(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"words/de.json": {"words/de.json": {Data: []byte(`{"Card": `)}},
		// A folder that looks like a catalog cannot be read as one.
		"words/fr.json": {"words/fr.json/x": {Data: []byte(`{}`)}},
	} {
		func() {
			defer func() {
				if said, _ := recover().(string); !strings.Contains(said, name) {
					t.Errorf("stopped with %q, want it to name %s", said, name)
				}
			}()
			mustLoad(files)
		}()
	}
}
