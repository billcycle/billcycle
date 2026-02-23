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

package password

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const good = "quiet-ledger-maple-77"

func TestHashAndVerify(t *testing.T) {
	h, err := Hash(good)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=1,p=4$") || strings.Contains(h, good) {
		t.Fatalf("hash = %q", h)
	}
	if again, _ := Hash(good); again == h {
		t.Fatal("two hashes of one password are the same: the salt is not random")
	}
	if NeedsRehash(h) {
		t.Fatal("a fresh hash needs redoing")
	}

	tests := []struct {
		name  string
		plain string
		hash  string
		want  error
	}{
		{"the password", good, h, nil},
		{"another", "quiet-ledger-maple-78", h, ErrMismatch},
		{"a different case", strings.ToUpper(good), h, ErrMismatch},
		{"too long to have been hashed", strings.Repeat("a", MaxLength+1), h, ErrMismatch},
		{"no hash", good, "", ErrInvalidHash},
		{"bcrypt", good, "$2a$10$abcdefghijklmnopqrstuu", ErrInvalidHash},
		{"another version", good, strings.Replace(h, "v=19", "v=16", 1), ErrInvalidHash},
		{"no cost", good, strings.Replace(h, "t=1", "t=0", 1), ErrInvalidHash},
		{"costs that are not numbers", good, strings.Replace(h, "m=65536,t=1,p=4", "m=lots,t=1,p=4", 1), ErrInvalidHash},
		{"a planted cost", good, strings.Replace(h, "m=65536", "m=4194304", 1), ErrInvalidHash},
		{"no salt", good, "$argon2id$v=19$m=65536,t=1,p=4$$" + strings.Split(h, "$")[5], ErrInvalidHash},
		{"a short key", good, strings.Join(append(strings.Split(h, "$")[:5], "c2hvcnQ"), "$"), ErrInvalidHash},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Verify(tt.plain, tt.hash); !errors.Is(err, tt.want) {
				t.Fatalf("Verify = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNeedsRehash(t *testing.T) {
	h, err := Hash(good)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		hash string
		want bool
	}{
		{"today's cost", h, false},
		{"less memory", strings.Replace(h, "m=65536", "m=32768", 1), true},
		{"fewer lanes", strings.Replace(h, "p=4", "p=1", 1), true},
		{"unreadable", "nonsense", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NeedsRehash(tt.hash); got != tt.want {
				t.Fatalf("NeedsRehash = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name  string
		plain string
		rule  string // "" when it may be used
	}{
		{"twelve characters", "harbor-26-ok", ""},
		{"eleven", "harbor-26-o", RuleLength},
		{"eight", "harbor26", RuleLength},
		{"twelve characters, counted as characters", "éééééééééééé", ""},
		{"only spaces", strings.Repeat(" ", 20), RuleBlank},
		{"at the limit", strings.Repeat("ab", MaxLength/2), ""},
		{"over it", strings.Repeat("ab", MaxLength/2) + "c", RuleTooLong},
		{"common", "qwertyuiop12", RuleCommon},
		{"common, in another case", "QwertyUIOP12", RuleCommon},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Validate(tt.plain)
			var p *Problem
			if tt.rule == "" {
				if err != nil {
					t.Fatalf("Validate = %v, want nil", err)
				}
			} else if !errors.As(err, &p) || p.Rule != tt.rule || p.Message == "" || err.Error() != p.Message {
				// The error's text is the message, wherever it is shown.
				t.Fatalf("Validate = %v, want the %s rule", err, tt.rule)
			}
			if _, herr := Hash(tt.plain); (herr == nil) != (tt.rule == "") {
				t.Fatalf("Hash = %v, want ok %v", herr, tt.rule == "")
			}
		})
	}
}

// The list is searched in halves, which works only on a list in order with
// nothing twice; each entry is lower case and long enough to be looked at.
func TestTheCommonList(t *testing.T) {
	list := common()
	if len(list) < 40000 {
		t.Fatalf("the list has %d passwords", len(list))
	}
	if !slices.IsSorted(list) {
		t.Fatal("the list is not in byte order")
	}
	for i, p := range list {
		if i > 0 && list[i-1] == p {
			t.Fatalf("%q is in the list twice", p)
		}
		if p != strings.ToLower(p) || len(p) < MinLength || strings.TrimSpace(p) != p {
			t.Fatalf("%q does not belong in the list", p)
		}
	}
	for _, p := range []string{list[0], list[len(list)/2], list[len(list)-1]} {
		if !IsCommon(p) {
			t.Fatalf("%q is in the list, but not found", p)
		}
	}
	if IsCommon(good) {
		t.Fatalf("%q is found, but is not in the list", good)
	}
}

func TestTemporary(t *testing.T) {
	if len(words) != 256 || len(slices.Compact(slices.Sorted(slices.Values(words)))) != 256 {
		t.Fatalf("there are %d words, some perhaps twice; want 256 different ones", len(words))
	}
	form := regexp.MustCompile(`^[a-z]{3,8}-[a-z]{3,8}-[1-9][0-9]-[a-z]{3,8}$`)
	seen := map[string]bool{}
	for range 200 {
		p, err := Temporary()
		if err != nil {
			t.Fatal(err)
		}
		if !form.MatchString(p) || Validate(p) != nil {
			t.Fatalf("temporary password %q", p)
		}
		seen[p] = true
	}
	if len(seen) < 195 {
		t.Fatalf("200 temporary passwords had %d different ones", len(seen))
	}
}

// errNoRandomness is the machine's randomness failing.
var errNoRandomness = errors.New("no randomness")

// fewRandomBytes stands in for crypto/rand's Reader: it gives left bytes, all
// zero, and then fails.
type fewRandomBytes struct{ left int }

func (r *fewRandomBytes) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, errNoRandomness
	}
	n := min(len(p), r.left)
	clear(p[:n])
	r.left -= n
	return n, nil
}

// Without randomness there is no temporary password, wherever in it the
// randomness ran out: the failure is said, rather than a password made of
// less chance than it should have.
func TestTemporaryWithoutRandomness(t *testing.T) {
	// A word takes one byte to pick, as there are 256 of them, and so does
	// the number: the first read is for the first word, the third for the
	// number between the words.
	for _, left := range []int{0, 2} {
		t.Run(fmt.Sprintf("after %d bytes", left), func(t *testing.T) {
			// Swapped as testing/cryptotest swaps it, and put back before
			// anything else can read it.
			saved := rand.Reader
			rand.Reader = &fewRandomBytes{left: left}
			p, err := Temporary()
			rand.Reader = saved
			if !errors.Is(err, errNoRandomness) || p != "" || !strings.HasPrefix(err.Error(), "pick a temporary password: ") {
				t.Fatalf("Temporary = %q, %v, want the randomness failing", p, err)
			}
		})
	}
}

func TestDummy(t *testing.T) {
	if err := Verify(good, Dummy()); !errors.Is(err, ErrMismatch) {
		t.Fatalf("the dummy hash = %v", err)
	}
	// Each hash has its own salt, so a second one made would differ.
	if first, again := Dummy(), Dummy(); first != again {
		t.Fatal("the dummy hash is made more than once")
	}
}

// A phrase the rules refuse stops the server as the dummy is made, rather
// than leave a dummy no check can read.
func TestADummyTheRulesRefuse(t *testing.T) {
	want := "password: make the dummy hash: " + Validate("too short").Error()
	defer func() {
		if got := recover(); fmt.Sprint(got) != want {
			t.Fatalf("made the dummy hash of a short phrase: %v, want the panic %q", got, want)
		}
	}()
	dummyOf("too short")
}
