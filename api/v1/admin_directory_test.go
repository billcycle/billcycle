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

package v1_test

import (
	"net/http"
	"slices"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport/ldapserver"
)

// The company's directory, as the API's tests have it: Farah, whom its
// Admins group makes an Admin here.
const (
	dirPeople  = "ou=people,dc=example,dc=net"
	dirAccount = "cn=billcycle,ou=service,dc=example,dc=net"
	dirBindPW  = "looks people up"
	dirAdmins  = "cn=billcycle-admins,ou=groups,dc=example,dc=net"
	farahDN    = "uid=farah," + dirPeople
	farahPW    = "farah's directory password"
)

func companyDirectory(t *testing.T) *ldapserver.Server {
	t.Helper()
	return ldapserver.Start(t, ldapserver.Config{StartTLS: true, Entries: []ldapserver.Entry{
		{DN: "dc=example,dc=net"},
		{DN: dirPeople},
		{DN: dirAccount, Password: dirBindPW},
		{
			DN: farahDN, Password: farahPW,
			Attributes: map[string][]string{
				"objectClass": {"person", "inetOrgPerson"}, "uid": {"farah"}, "cn": {"Farah Nasser"},
				"mail": {"farah@example.net"},
			},
			Hidden: map[string][]string{"entryUUID": {"5f0c2b1a-6e6b-103f-9d3c-c5b2d4a1e0f7"}},
		},
		{DN: dirAdmins, Attributes: map[string][]string{"objectClass": {"groupOfNames"}, "member": {farahDN}}},
	}})
}

// An Admin turns the directory on, and its people sign in on the same form.
// The save tries the directory first: one that refuses the bind account is
// said beside its row, and nothing is saved; once it answers, the answer
// names the servers that did.
func TestSigningInWithTheDirectory(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	server := companyDirectory(t)
	path := "/api/v1/admin/settings/signin"
	body := map[string]any{
		"directory": true, "directory_servers": server.Address(), "directory_ca": server.Authority(),
		"bind_dn": dirAccount, "bind_password": "wrong", "base_dn": dirPeople, "directory_groups": "admin: " + dirAdmins,
	}

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: body})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[errorBody](t, rec); got.Details["setting"] != "bind_password" ||
		got.Error != "The directory refused the bind account: invalid credentials (LDAP 49). Check the bind DN and its "+
			"password. Nothing was saved." {
		t.Fatalf("refused with %+v", got)
	}
	if a.settings.Current().SignIn.Directory {
		t.Fatal("a directory that refused the bind account was turned on")
	}

	body["bind_password"] = dirBindPW
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: body})
	expect(t, rec, http.StatusOK, "")
	saved := decode[struct {
		Changed  []string `json:"changed"`
		Answered []string `json:"answered"`
	}](t, rec)
	if !slices.Equal(saved.Answered, []string{server.Address()}) || !slices.Contains(saved.Changed, "directory") {
		t.Fatalf("saved %s", rec.Body)
	}

	farah := a.signIn("farah", farahPW, phoneUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: farah})
	expect(t, rec, http.StatusOK, "")
	if me := decode[struct {
		Staff struct {
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"staff"`
	}](t, rec); me.Staff.Username != "farah" || me.Staff.Role != models.RoleAdmin {
		t.Fatalf("signed in as %s", rec.Body)
	}

	// Turned off, the directory's sessions end.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"directory": false}})
	expect(t, rec, http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: farah}), http.StatusUnauthorized,
		"unauthorized")
}
