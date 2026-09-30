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
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/go-ldap/ldap/v3"

	"github.com/billcycle/billcycle/models"
)

// able are the roles, from the one that can do the most to the one that can
// do the least. Somebody in groups that give two roles has the one that can
// do more.
var able = []string{models.RoleAdmin, models.RoleBilling, models.RoleStaff, models.RoleViewer}

// inChain is Active Directory's rule that matches the members of a group's
// groups as well, however deep they go (LDAP_MATCHING_RULE_IN_CHAIN), so
// that somebody in a group that is in a group that gives a role has it.
const inChain = "1.2.840.113556.1.4.1941"

// memberOf has the groups that somebody is in themself, where a directory
// keeps it. OpenLDAP has it as an operational attribute, which an entry only
// shows when it is asked for by name. Active Directory leaves out the group
// that it puts everybody in, mostly Domain Users, and so does every way of
// asking here: being in it gives no role.
const memberOf = "memberOf"

// anybody finds what in a user filter stands for whoever is typed, and for
// any part of them, so that what is left finds anybody who could sign in.
var anybody = regexp.MustCompile(`(\{username\}|\*)+`)

// introduceAgain has the bind account be let in once more after somebody
// was, where there are groups to ask about: it may read them, and they may
// not.
func (c *conversation) introduceAgain() error {
	if len(c.groups) == 0 {
		return nil
	}
	return c.introduce()
}

// sortInto finds which of the groups that give a role somebody is in, and
// gives them the role of the one that can do the most; of two groups that
// give it, the first. It says which groups the directory does not have.
func (c *conversation) sortInto(p *Person, entry *ldap.Entry) ([]string, error) {
	uid := first(entry, "uid")
	alone := sync.OnceValues(func() (bool, error) { return c.isAlone(entry.DN, uid) })
	var in []Group
	var missing []string
	for _, g := range c.groups {
		isIn, there, err := c.isIn(g.DN, entry, uid, alone)
		if err != nil {
			return nil, err
		}
		if !there {
			c.log.Warn("a group that gives a role is not in the directory", "server", c.server.address, "group", g.DN)
			missing = append(missing, g.DN)
		}
		if isIn {
			in = append(in, g)
			p.Groups = append(p.Groups, g.DN)
		}
	}
	for _, role := range able {
		if i := slices.IndexFunc(in, func(g Group) bool { return g.Role == role }); i >= 0 {
			p.Role, p.Group = role, in[i].DN
			break
		}
	}
	return missing, nil
}

// isIn reports whether somebody is in a group, and whether the directory
// has the group. Active Directory is asked whether the group has them,
// however deep down. Anywhere else, the group counts where their memberOf
// lists it, or where it lists them in member or uniqueMember, or their uid
// in memberUid, as a posixGroup does, if nobody else has that uid.
func (c *conversation) isIn(group string, entry *ldap.Entry, uid string, alone func() (bool, error)) (in, there bool, err error) {
	if len(entry.GetEqualFoldRawAttributeValue(objectGUID)) == 16 {
		return c.lists(group, "(member:"+inChain+":="+ldap.EscapeFilter(entry.DN)+")")
	}
	if slices.ContainsFunc(entry.GetEqualFoldAttributeValues(memberOf), func(dn string) bool { return sameDN(dn, group) }) {
		return true, true, nil
	}
	in, there, err = c.lists(group, fmt.Sprintf("(|(member=%[1]s)(uniqueMember=%[1]s))", ldap.EscapeFilter(entry.DN)))
	if in || !there || err != nil || uid == "" {
		return in, there, err
	}
	if in, _, err = c.lists(group, "(memberUid="+ldap.EscapeFilter(uid)+")"); !in || err != nil {
		return false, true, err
	}
	isAlone, err := alone()
	if err == nil && !isAlone {
		c.log.Warn("a group lists its people by uid, and more than one person has this one",
			"server", c.server.address, "group", group, "uid", uid)
	}
	return isAlone, true, err
}

// lists reports whether a group is one that a filter finds, which is how it
// is asked whether somebody is in it, and whether the directory has it.
func (c *conversation) lists(group, filter string) (in, there bool, err error) {
	found, err := c.ldap.Search(ldap.NewSearchRequest(group, ldap.ScopeBaseObject, ldap.NeverDerefAliases,
		1, int(c.wait.Seconds()), false, filter, []string{noAttributes}, nil))
	switch {
	case ldap.IsErrorWithCode(err, ldap.LDAPResultNoSuchObject):
		return false, false, nil
	case err != nil:
		return false, true, c.why(err)
	}
	return len(found.Entries) > 0, true, nil
}

// isAlone reports whether nobody else who could sign in has somebody's uid.
// A group that lists its people by uid means whoever has it, and two people
// can, each in a part of the directory of their own: such a group then gives
// neither of them a role.
func (c *conversation) isAlone(dn, uid string) (bool, error) {
	filter := "(&" + anybody.ReplaceAllString(c.filter, "*") + "(uid=" + ldap.EscapeFilter(uid) + "))"
	found, err := c.ldap.Search(ldap.NewSearchRequest(c.baseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases,
		2, int(c.wait.Seconds()), false, filter, []string{noAttributes}, nil))
	switch {
	case ldap.IsErrorWithCode(err, ldap.LDAPResultSizeLimitExceeded):
		return false, nil
	case err != nil:
		return false, c.why(err)
	}
	return len(found.Entries) == 1 && sameDN(found.Entries[0].DN, dn), nil
}

// sameDN reports whether two DNs name one entry, however each is written.
func sameDN(a, b string) bool {
	x, errA := ldap.ParseDN(a)
	y, errB := ldap.ParseDN(b)
	if errA != nil || errB != nil {
		return strings.EqualFold(a, b)
	}
	return x.EqualFold(y)
}

// called is the short name of a group that the settings give: the value
// that its DN begins with.
func called(dn string) string {
	name, _ := ldap.ParseDN(dn) // which New has seen that it can
	return name.RDNs[0].Attributes[0].Value
}
