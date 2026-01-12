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
	_ "embed"
	"sort"
	"strings"
	"sync"
)

// commonText is the common and leaked passwords a new password may not be,
// one to a line, in lower case and in byte order.
//
// They are those of twelve characters or more among the million most common
// of Mark Burnett's ten million passwords, which he put in the public domain,
// as SecLists publishes them (see NOTICE): from
// Passwords/Common-Credentials/xato-net-10-million-passwords-1000000.txt,
// the lines of printable ASCII only, made lower case, sorted and deduplicated
// with LC_ALL=C. A shorter one would be refused for its length first, so the
// rest of the list would never be looked at; a minimum below twelve would
// need them.
//
// The list stays on the server, and nothing about a password is sent
// anywhere to check it.
//
//go:embed common.txt
var commonText string

// common is the list, split once, the first time a password is checked.
var common = sync.OnceValue(func() []string {
	return strings.Split(strings.TrimRight(commonText, "\n"), "\n")
})

// IsCommon reports whether plain is one of the common or leaked passwords,
// in any case.
func IsCommon(plain string) bool {
	list := common()
	p := strings.ToLower(plain)
	i := sort.SearchStrings(list, p)
	return i < len(list) && list[i] == p
}
