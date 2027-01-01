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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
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
	return ldapserver.Start(t, companyConfig())
}

func companyConfig() ldapserver.Config {
	return ldapserver.Config{StartTLS: true, Entries: []ldapserver.Entry{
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
	}}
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

	// While it is on, the directory has a dot beside Staff sign-in and a
	// row of Health on Settings › Server, which the save's own check gave.
	type health struct {
		Directory *struct {
			State  string `json:"state"`
			Server string `json:"server"`
			Failed []any  `json:"failed"`
		} `json:"directory"`
		Health map[string]string `json:"health"`
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[health](t, rec); got.Directory == nil || got.Directory.State != "ok" ||
		got.Directory.Server != server.Address() || len(got.Directory.Failed) != 0 || got.Health["signin"] != "ok" {
		t.Fatalf("server %s", rec.Body)
	}

	farah := a.signIn("farah", farahPW, phoneUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: farah})
	expect(t, rec, http.StatusOK, "")
	if me := decode[struct {
		Staff struct {
			Username       string  `json:"username"`
			Role           string  `json:"role"`
			Source         string  `json:"source"`
			DirectoryGroup *string `json:"directory_group"`
		} `json:"staff"`
	}](t, rec); me.Staff.Username != "farah" || me.Staff.Role != models.RoleAdmin ||
		me.Staff.Source != models.SourceDirectory || me.Staff.DirectoryGroup == nil ||
		*me.Staff.DirectoryGroup != dirAdmins {
		t.Fatalf("signed in as %s", rec.Body)
	}

	// Team says how each person signs in, and the group that gave a
	// directory account its role; Roles, the groups that give each role.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/team", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	type member struct {
		Username       string  `json:"username"`
		Source         string  `json:"source"`
		DirectoryGroup *string `json:"directory_group"`
	}
	team := decode[struct {
		Items []member `json:"items"`
	}](t, rec).Items
	for _, m := range team {
		if m.Username == "farah" && (m.Source != models.SourceDirectory || m.DirectoryGroup == nil) ||
			m.Username == "sortiz" && (m.Source != models.SourceLocal || m.DirectoryGroup != nil) {
			t.Fatalf("team %s", rec.Body)
		}
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/roles", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	type group struct {
		DN   string `json:"dn"`
		Role string `json:"role"`
	}
	if got := decode[struct {
		Directory struct {
			On     bool    `json:"on"`
			Groups []group `json:"groups"`
		} `json:"directory"`
	}](t, rec); !got.Directory.On || !slices.Equal(got.Directory.Groups, []group{{dirAdmins, models.RoleAdmin}}) {
		t.Fatalf("roles %s", rec.Body)
	}

	// Whatever a directory account does says that it signed in with the
	// directory, as its sign-in did; what a local account does says
	// nothing of the kind.
	a.signIn("farah", farahPW, computerUA)
	a.signIn("sortiz", samPassword, phoneUA)
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/profile/sessions", cookie: farah}),
		http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodDelete, path: "/api/v1/admin/profile/sessions", cookie: sam}),
		http.StatusOK, "")
	said := map[string]any{}
	for _, e := range a.activity(sam, "?limit=10").Items {
		if e.Action == "staff.signed_out_elsewhere" {
			said[e.ActorName] = e.Details["via"]
		}
	}
	if len(said) != 2 || said["Farah Nasser"] != models.SourceDirectory || said["Sam Ortiz"] != nil {
		t.Fatalf("signing out elsewhere said %v", said)
	}

	// Forgot your password says that a directory password is changed in
	// the directory, whoever asked.
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]any{"username": "farah"}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		Directory bool `json:"directory"`
	}](t, rec); !got.Directory {
		t.Fatalf("reset asked: %s", rec.Body)
	}

	// Turned off, the directory's sessions end, and it has neither a dot
	// nor a row.
	rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"directory": false}})
	expect(t, rec, http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/session", cookie: farah}), http.StatusUnauthorized,
		"unauthorized")
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[health](t, rec); got.Directory != nil || got.Health["signin"] != "" {
		t.Fatalf("server %s", rec.Body)
	}
}

// Test with my account signs in to the directory as typed, before it is
// saved, and says how far it came; nothing is saved, and Billing may not
// test. Saved, the page names the certificate and who signed in with each
// group's role.
func TestTestingTheDirectoryWithMyAccount(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	server := companyDirectory(t)
	path := "/api/v1/admin/settings/signin/directory-tests"
	typed := map[string]any{
		"directory": true, "directory_servers": server.Address(), "directory_ca": server.Authority(),
		"bind_dn": dirAccount, "bind_password": dirBindPW, "base_dn": dirPeople, "directory_groups": "admin: " + dirAdmins,
	}
	type step struct {
		Name, Server, State, Why, Detail string
	}
	type tested struct {
		Steps    []step   `json:"steps"`
		Stopped  *step    `json:"stopped"`
		Answered []string `json:"answered"`
		Person   *struct {
			Username, Name, Email, Role, Group string
		} `json:"person"`
		LocalHasUsername bool `json:"local_has_username"`
		YouAreLocal      bool `json:"you_are_local"`
	}

	rec := a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"username": "Farah", "password": farahPW, "settings": typed,
	}})
	expect(t, rec, http.StatusOK, "")
	got := decode[tested](t, rec)
	var names []string
	for _, s := range got.Steps {
		names = append(names, s.Name)
	}
	if got.Stopped != nil || !slices.Equal(got.Answered, []string{server.Address()}) || !got.YouAreLocal ||
		got.LocalHasUsername || got.Person == nil || got.Person.Username != "farah" || got.Person.Role != models.RoleAdmin ||
		got.Person.Group != dirAdmins || got.Person.Email != "farah@example.net" ||
		!slices.Equal(names, []string{"reach", "bind", "base", "person", "password", "groups"}) {
		t.Fatalf("tested: %s", rec.Body)
	}
	if a.settings.Current().SignIn.Directory {
		t.Fatal("a test saved the directory")
	}

	typed["bind_password"] = "wrong"
	rec = a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"username": "farah", "password": farahPW, "settings": typed,
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[tested](t, rec); got.Stopped == nil || got.Stopped.Name != "bind" || got.Stopped.Why != "refused" ||
		got.Person != nil || len(got.Answered) != 0 {
		t.Fatalf("tested: %s", rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"username": "farah", "password": "", "settings": typed,
	}}), http.StatusUnprocessableEntity, "validation_failed")
	// What is not an object of a username, a password and settings is
	// refused as a whole, and settings that a save would refuse are refused
	// at the setting, before the directory is asked anything.
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: sam, body: "farah"}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"username": "farah", "password": farahPW, "settings": map[string]any{"directory": "yes"},
	}}), http.StatusUnprocessableEntity, "validation_failed")
	rec = a.do(request{method: http.MethodPost, path: path, cookie: sam, body: map[string]any{
		"username": "farah", "password": farahPW, "settings": map[string]any{"directory_servers": "ldap//dc2"},
	}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if got := decode[struct {
		Details struct {
			Setting string `json:"setting"`
		} `json:"details"`
	}](t, rec); got.Details.Setting != "directory_servers" {
		t.Fatalf("refused: %s", rec.Body)
	}
	lee := a.signIn("lchen", leePassword, phoneUA)
	expect(t, a.do(request{method: http.MethodPost, path: path, cookie: lee, body: map[string]any{
		"username": "farah", "password": farahPW, "settings": typed,
	}}), http.StatusForbidden, "forbidden")

	typed["bind_password"] = dirBindPW
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam, body: typed}),
		http.StatusOK, "")
	a.signIn("farah", farahPW, phoneUA)
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings/signin/facts", cookie: lee})
	expect(t, rec, http.StatusOK, "")
	facts := decode[struct {
		Certificates []struct {
			Subject string `json:"subject"`
		} `json:"certificates"`
		SignedIn map[string][]string `json:"signed_in"`
	}](t, rec)
	if len(facts.Certificates) != 1 || facts.Certificates[0].Subject == "" ||
		!slices.Equal(facts.SignedIn[dirAdmins], []string{"Farah Nasser"}) {
		t.Fatalf("facts: %s", rec.Body)
	}

	// The facts are read from the team, and a team that cannot be read is
	// said as the server's own failure. The first read of the team is whose
	// session it is.
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1})
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings/signin/facts", cookie: lee}),
		http.StatusInternalServerError, "internal_error")
}

// A directory that stops taking the bind account once it was saved is
// failing on Settings › Server as soon as the page asks again, which names
// the server and what it said, and so are the dots beside Staff sign-in and
// Server.
func TestTheDirectoryFailingOnTheServerPage(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	var refusing atomic.Bool
	config := companyConfig()
	config.Instead = func(request string) (ldapserver.Result, bool) {
		return ldapserver.Result{Code: 49}, refusing.Load() && strings.HasPrefix(request, "bind "+dirAccount)
	}
	server := ldapserver.Start(t, config)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/signin", cookie: sam, body: map[string]any{
		"directory": true, "directory_servers": server.Address(), "directory_ca": server.Authority(),
		"bind_dn": dirAccount, "bind_password": dirBindPW, "base_dn": dirPeople, "directory_groups": "admin: " + dirAdmins,
	}}), http.StatusOK, "")

	refusing.Store(true)
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/server", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	type step struct {
		Name   string `json:"name"`
		Server string `json:"server"`
		Why    string `json:"why"`
		Detail string `json:"detail"`
	}
	got := decode[struct {
		Directory struct {
			State   string    `json:"state"`
			Server  string    `json:"server"`
			Failed  []step    `json:"failed"`
			AskedAt time.Time `json:"asked_at"`
			NextAt  time.Time `json:"next_at"`
		} `json:"directory"`
		Health map[string]string `json:"health"`
	}](t, rec)
	d := got.Directory
	if d.State != "danger" || d.Server != "" ||
		!slices.Equal(d.Failed, []step{{"bind", server.Address(), "refused", "invalid credentials (LDAP 49)"}}) ||
		d.NextAt.Sub(d.AskedAt) != 15*time.Minute || got.Health["signin"] != "danger" || got.Health["server"] != "danger" {
		t.Fatalf("server %s", rec.Body)
	}
}
