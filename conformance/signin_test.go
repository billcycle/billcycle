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

//go:build conformance

package conformance

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
)

// thePassword is that of everybody at the company, see company/company.sh.
const thePassword = "Correct horse 1"

// doNotMatch is the answer to a wrong password, and to a name nobody has.
const doNotMatch = "That username and password do not match. Check both and try again."

// TestSignIn has staff sign in whose password is in a directory, by the
// servers that companies have for that: OpenLDAP, and Active Directory, which
// is Samba's here. The one that the rest of the tests have is BillCycle's own
// idea of a directory.
func TestSignIn(t *testing.T) {
	t.Run("OpenLDAP", func(t *testing.T) {
		t.Parallel()
		c := company(t, "openldap", "389")
		groups := ",ou=groups,dc=example,dc=net"
		settings := directory.Settings{
			Servers: []string{"ldap://" + c.at("389")},
			BindDN:  "cn=billcycle,ou=service,dc=example,dc=net", BindPassword: thePassword, Base: "dc=example,dc=net",
			Groups: []directory.Group{
				{Role: models.RoleAdmin, DN: "cn=billcycle-admins" + groups},
				{Role: models.RoleBilling, DN: "cn=billcycle-billing" + groups},
				{Role: models.RoleViewer, DN: "cn=billcycle-viewers" + groups},
			},
		}
		c.isTried(t, settings)
		settings.Authority = c.certificate(t)
		c.signsEverybodyIn(t, ready(t, settings))
	})

	t.Run("Active Directory", func(t *testing.T) {
		t.Parallel()
		c := company(t, "samba", "636", "389")
		settings := directory.Settings{
			Servers: []string{"ldaps://" + c.at("636"), "ldap://" + c.at("389")},
			BindDN:  "billcycle@corp.example.net", BindPassword: thePassword, Base: "DC=corp,DC=example,DC=net",
			// One of them is written as the directory has it, and the others as
			// somebody might.
			Groups: []directory.Group{
				{Role: models.RoleAdmin, DN: "CN=billcycle-admins,CN=Users,DC=corp,DC=example,DC=net"},
				{Role: models.RoleBilling, DN: "cn=BillCycle-Billing, cn=users, dc=corp, dc=example, dc=net"},
				{Role: models.RoleViewer, DN: "cn=billcycle-viewers,cn=users,dc=corp,dc=example,dc=net"},
			},
		}
		c.isTried(t, settings)
		settings.Authority = c.certificate(t)
		d := ready(t, settings)
		c.signsEverybodyIn(t, d)

		// Somebody is who they are by whatever name they type.
		farah := signsIn(t, d, "farah", thePassword, "")
		for _, name := range []string{"FARAH", "farah@corp.example.net"} {
			if again := signsIn(t, d, name, thePassword, ""); again.Key() != farah.Key() || again.Username != "farah" {
				t.Errorf("%s is not who farah is, but %+v", name, again)
			}
		}
		// Whoever knows their password is told why they may still not come in,
		// and nobody else is.
		for name, why := range map[string]string{
			"left": "Your directory account is turned off. Ask whoever looks after the directory.",
			"new":  "Your directory password must be changed first. Change it where you change your work password, then sign in again.",
			"gone": "Your directory account has expired. Ask whoever looks after the directory.",
		} {
			signsIn(t, d, name, thePassword, why)
			signsIn(t, d, name, "not that one", doNotMatch)
		}
		// Somebody who marries stays who they are.
		docker(t, "exec", c.name, "samba-tool", "user", "rename", "farah", "--samaccountname=farah.sato", "--surname=Sato", "--reset-cn", "--display-name=Farah Sato")
		if married := signsIn(t, d, "farah.sato", thePassword, ""); married.Key() != farah.Key() || married.Username != "farah.sato" || married.Name != "Farah Sato" {
			t.Errorf("farah was %+v and is %+v", farah, married)
		}
		// And whoever leaves accounting no longer bills.
		docker(t, "exec", c.name, "samba-tool", "group", "removemembers", "accounting", "kwame")
		if kwame := signsIn(t, d, "kwame", thePassword, ""); kwame.Role != "" {
			t.Errorf("kwame has left, and is still %q", kwame.Role)
		}
	})
}

// staff is a company's directory, in a container.
type staff struct{ name, kind string }

func company(t *testing.T, kind string, ports ...string) staff {
	t.Helper()
	docker(t, "build", "--quiet", "--tag", "billcycle-conformance-company", "company")
	args := []string{"--hostname", "dc1"}
	for _, port := range ports {
		args = append(args, "--publish", "127.0.0.1::"+port)
	}
	// Samba keeps what Windows knows of a file beside it, which takes more
	// than a container may otherwise do.
	c := staff{kind: kind, name: container(t, kind, append(args, "--cap-add", "SYS_ADMIN", "billcycle-conformance-company", kind)...)}
	until(t, "the directory", func() error {
		if said, err := command("docker", "logs", c.name).CombinedOutput(); err != nil || !strings.Contains(string(said), "The directory is there.") {
			return errors.New("it has not said that it is there")
		}
		return nil
	})
	return c
}

// at is where one of its ports is on this computer.
func (c staff) at(port string) string {
	said, _ := command("docker", "port", c.name, port+"/tcp").Output()
	return strings.TrimSpace(string(said))
}

func (c staff) certificate(t *testing.T) string {
	t.Helper()
	return docker(t, "exec", c.name, "cat", "/company/cert.pem")
}

// ready is a directory that answers everything a sign-in asks of it.
func ready(t *testing.T, s directory.Settings) *directory.Directory {
	t.Helper()
	d, err := directory.New(s, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	until(t, "every server", func() error {
		if trial, _ := d.Try(t.Context(), "farah", thePassword); len(trial.Answered()) != len(s.Servers) {
			return errors.New("not all of them answer")
		}
		return nil
	})
	if trial, who := d.Try(t.Context(), "farah", thePassword); who.Role != models.RoleAdmin {
		t.Errorf("farah would be %q: %+v", who.Role, trial)
	}
	trial, _ := d.Try(t.Context(), "farah", "not that one")
	if step, stopped := trial.Stopped(); !stopped || step.Name != "password" || step.Why != directory.Refused {
		t.Errorf("with a wrong password it stops at %+v", step)
	}
	return d
}

// isTried has an Admin try settings that lack the company's own authority,
// which says what is wrong with them, and with a wrong password for the
// account that looks people up.
func (c staff) isTried(t *testing.T, s directory.Settings) {
	t.Helper()
	stops := func(s directory.Settings, at string, why directory.Why) {
		t.Helper()
		d, err := directory.New(s, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		var step directory.Step
		until(t, "the directory", func() error {
			trial, _ := d.Try(t.Context(), "", "")
			if step, _ = trial.Stopped(); step.Why == directory.NotAnswering {
				return errors.New(step.Detail)
			}
			return nil
		})
		if step.Name != at || step.Why != why {
			t.Errorf("it stops at %q, as it is %q: %s", step.Name, step.Why, step.Detail)
		}
	}
	stops(s, "reach", directory.NotTrusted)
	s.Authority, s.BindPassword = c.certificate(t), "not that one"
	stops(s, "bind", directory.Refused)
}

// signsEverybodyIn has the company's people sign in, each with the role that
// their groups give, and nobody else.
func (c staff) signsEverybodyIn(t *testing.T, d *directory.Directory) {
	t.Helper()
	for _, who := range []directory.Person{
		{Username: "farah", Name: "Farah Nasser", Email: "farah@example.net", Role: models.RoleAdmin},
		{Username: "kwame", Name: "Kwame Mensah", Email: "kwame@example.net", Role: models.RoleBilling},
		{Username: "lena", Name: "Lena Brandt", Role: models.RoleViewer},
		{Username: "gustav", Name: "Gustav Lind"},
	} {
		got := signsIn(t, d, who.Username, thePassword, "")
		if got.Username != who.Username || got.Name != who.Name || got.Email != who.Email || got.Role != who.Role || got.Subject == "" {
			t.Errorf("%s is %+v", who.Username, got)
		}
		signsIn(t, d, who.Username, "not that one", doNotMatch)
	}
	for _, name := range []string{"nobody", "gustav)(memberOf=*", "*", "far*"} {
		signsIn(t, d, name, thePassword, doNotMatch)
	}
}

// signsIn has somebody sign in, and be told something if they may not.
func signsIn(t *testing.T, d *directory.Directory, name, password, told string) directory.Person {
	t.Helper()
	who, err := d.SignIn(t.Context(), name, password, func(context.Context, *directory.Person) error { return nil })
	refusal, _ := apierr.As(err)
	switch {
	case err == nil && told != "":
		t.Errorf("%s signs in, and was to be told %q", name, told)
	case err != nil && (refusal == nil || refusal.Message != told):
		t.Errorf("%s with %q: %v", name, password, err)
	}
	return who
}
