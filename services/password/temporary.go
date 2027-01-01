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
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// words are what temporary passwords are made of: short, everyday words that
// are spelled as they sound, since an Admin reads the password out by phone
// or hands it over in person. There are 256 of them.
var words = strings.Fields(`
amber anchor apple arrow autumn badge bamboo banjo barley basket beacon bell berry birch blossom bridge
brook bucket butter cabin cactus camel candle canoe canyon carpet castle cedar cello chalk cherry cider
circle clover cobalt comet copper coral cotton cradle crane crayon creek cricket crystal cup daisy dawn
delta denim desert diamond dolphin dragon dune eagle echo elbow ember falcon feather fern ferry fiddle
field fig flame flute forest fossil fox garden garnet ginger glacier globe granite grape gravel grove
guitar hammer harbor harvest hazel helmet heron hollow honey horizon iris island ivory jacket jade jasmine
jungle kayak kettle kite koala ladder lagoon lake lantern laurel lava lemon lily linen lion lotus
lunar magnet mango maple marble meadow melon mesa meteor mint mirror monsoon moss mountain mural nectar
nest noodle nutmeg oak oasis ocean olive onyx opal orbit orchid otter owl paddle palm panda
paper parrot peach pearl pebble pepper piano pillow pine planet plum pocket polar pond poppy prairie
puffin pumpkin quartz quill rabbit radar rain raven reef ribbon ridge river robin rocket rose ruby
saddle saffron sail salmon sand satin scarf season shell shore silver sky slate snow sparrow spice
spruce squash star stone storm sugar summit sun swan table tango thistle thunder tiger timber toast
topaz torch tower trail tulip tundra turtle umbrella valley velvet violet volcano wagon walnut walrus water
wave wheat whale willow window winter wolf wool yarn yeti zebra acorn alpine apricot aspen atlas harp
aurora avocado basil beetle bison blanket breeze bronze button cabbage canvas caramel cashew cinnamon cloud
`)

// Temporary is a new temporary password, in the form the drawings show it
// ("maple-orbit-73-lantern"): three words and a number between them, about
// 30 bits of chance. That is plenty for what it guards, since it works once,
// for a day, at an account that locks after a few wrong tries. Where a
// password must be longer than that, least characters at the fewest, it
// takes more words, one at a time, until it is long enough.
func Temporary(least int) (string, error) {
	pick := func(n int) (int, error) {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
		if err != nil {
			return 0, fmt.Errorf("pick a temporary password: %w", err)
		}
		return int(v.Int64()), nil
	}
	word := func() (string, error) {
		w, err := pick(len(words))
		if err != nil {
			return "", err
		}
		return words[w], nil
	}
	rules := Rules{MinLength: least, RefuseCommon: true}
	for {
		parts := make([]string, 4)
		for i := range parts {
			if i == 2 {
				n, err := pick(90)
				if err != nil {
					return "", err
				}
				parts[i] = fmt.Sprint(10 + n)
				continue
			}
			w, err := word()
			if err != nil {
				return "", err
			}
			parts[i] = w
		}
		for utf8.RuneCountInString(strings.Join(parts, "-")) < rules.least() {
			w, err := word()
			if err != nil {
				return "", err
			}
			parts = append(parts, w)
		}
		// Never met in practice, but a temporary password is a password, and
		// is held to the same rules.
		if plain := strings.Join(parts, "-"); rules.Validate(plain) == nil {
			return plain, nil
		}
	}
}
