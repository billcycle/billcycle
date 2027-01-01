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

package directory

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

// Person is who the directory says somebody is.
type Person struct {
	// Subject is what the directory knows them by for good, whatever else
	// about them changes. An account belongs to this, and not to a username,
	// which somebody else can be given after them.
	Subject string
	// DN is where their entry is now. It changes when they are renamed or
	// moved to another department.
	DN string

	// Username is the directory's name for them, sAMAccountName or uid, in
	// lower case: whatever they typed to be found by, their
	// userPrincipalName for one, they are the same person.
	Username string
	// StandIn is that the directory has no such name for them, and Username
	// is what they typed instead.
	StandIn bool
	// Name is their displayName, or their cn, or their givenName and sn.
	Name string
	// Email is their mail. A directory need not make sure that it is theirs,
	// so it is no proof of anything.
	Email string

	// Role is the role that their groups give them, the one that can do the
	// most, or nothing where they are in none of the groups that give one.
	Role string
	// Group is the DN of the group that gave them their role, as the
	// settings write it: of two that give it, the first.
	Group string
	// Groups are the DNs of all the groups that give a role that they are
	// in, in the order of the settings.
	Groups []string
}

// Key is the Subject that an account is kept under: its SHA-256, in hex,
// which is as long whatever the directory knows somebody by.
func (p Person) Key() string {
	sum := sha256.Sum256([]byte(p.Subject))
	return hex.EncodeToString(sum[:])
}

// What directories know somebody by for good. 389 Directory Server has come
// to have both of the first two, and only the first was there from the
// beginning; OpenLDAP has the second. Active Directory has objectGUID, which
// is bytes and not text. Two of them are operational attributes, which an
// entry only shows when they are asked for by name.
var lasting = []string{"nsUniqueId", "entryUUID"}

const objectGUID = "objectGUID"

// usernames are where a directory keeps the name that somebody signs in
// with: Active Directory, and the others.
var usernames = []string{"sAMAccountName", "uid"}

// reads are the attributes that say who somebody is, and which groups they
// are in.
var reads = []string{
	"cn", "displayName", "entryUUID", "givenName", "mail", memberOf, "nsUniqueId", objectGUID, "sAMAccountName", "sn", "uid",
}

// personOf is who an entry says somebody is, who typed a name to be found.
func personOf(entry *ldap.Entry, typed string) Person {
	username := first(entry, usernames...)
	return Person{
		Subject:  subject(entry),
		DN:       entry.DN,
		Username: strings.ToLower(cmp.Or(username, typed)),
		StandIn:  username == "",
		Name: cmp.Or(first(entry, "displayName", "cn"),
			strings.TrimSpace(first(entry, "givenName")+" "+first(entry, "sn"))),
		Email: first(entry, "mail"),
	}
}

// first is the first of some attributes that an entry has. A directory
// writes their names as it likes, and not as they were asked for.
func first(entry *ldap.Entry, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(entry.GetEqualFoldAttributeValue(name)); value != "" {
			return value
		}
	}
	return ""
}

// subject is what stays the same when somebody marries or moves to another
// department. Their DN does not, and is taken only from a directory that has
// nothing better.
func subject(entry *ldap.Entry) string {
	if id := first(entry, lasting...); id != "" {
		return strings.ToLower(id)
	}
	if id := entry.GetEqualFoldRawAttributeValue(objectGUID); len(id) == 16 {
		return fmt.Sprintf("%08x-%04x-%04x-%x-%x", binary.LittleEndian.Uint32(id),
			binary.LittleEndian.Uint16(id[4:]), binary.LittleEndian.Uint16(id[6:]), id[8:10], id[10:])
	}
	if name, err := ldap.ParseDN(entry.DN); err == nil {
		return strings.ToLower(name.String())
	}
	return strings.ToLower(entry.DN)
}
