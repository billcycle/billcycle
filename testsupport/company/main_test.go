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

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The company's directory is what its settings say: Staff sign-in, given
// them, finds its people with the role their groups give, and none for
// somebody in none of those groups, whom BillCycle turns away.
func TestTheCompanysDirectory(t *testing.T) {
	var out, errs bytes.Buffer
	if code := run(strings.NewReader(""), &out, &errs); code != 0 || errs.Len() > 0 {
		t.Fatalf("run = %d: %s", code, errs.String())
	}
	var said map[string]string
	if err := json.Unmarshal(out.Bytes(), &said); err != nil {
		t.Fatal(err)
	}
	in := settings.SignIn{
		Directory: true, DirectoryServers: said["directory_servers"], DirectoryCA: said["directory_ca"],
		BindDN: said["bind_dn"], BindPassword: said["bind_password"], BaseDN: said["base_dn"],
		DirectoryGroups: said["directory_groups"],
	}
	d, err := directory.New(in.DirectorySettings(), testsupport.Logger())
	if err != nil {
		t.Fatal(err)
	}
	anybody := func(context.Context, *directory.Person) error { return nil }
	for _, tt := range []struct {
		username, role string
	}{
		{"farah", models.RoleAdmin},
		{"kwame", models.RoleBilling},
		{"gustav", ""},
	} {
		t.Run(tt.username, func(t *testing.T) {
			p, err := d.SignIn(t.Context(), tt.username, said["password"], anybody)
			if err != nil || p.Role != tt.role || p.Email != tt.username+"@example.net" {
				t.Fatalf("SignIn = %+v, %v", p, err)
			}
		})
	}
}

// broken is a reader or a writer that fails.
type broken struct{}

func (broken) Read([]byte) (int, error)  { return 0, errors.New("the pipe broke") }
func (broken) Write([]byte) (int, error) { return 0, errors.New("the pipe broke") }

// What goes wrong is said, and ends the program with 1.
func TestWhatGoesWrongIsSaid(t *testing.T) {
	for _, tt := range []struct {
		name string
		in   io.Reader
		out  io.Writer
		said string
	}{
		{"saying how to ask it", strings.NewReader(""), broken{}, "say how to ask the directory: the pipe broke"},
		{"reading until the end", broken{}, io.Discard, "read until the end: the pipe broke"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var errs bytes.Buffer
			if code := run(tt.in, tt.out, &errs); code != 1 || strings.TrimSpace(errs.String()) != tt.said {
				t.Fatalf("run = %d: %q", code, errs.String())
			}
		})
	}
}

// The directory stands in for a test that fails by stopping, and one that
// fails here stops the program.
func TestADirectoryThatCannotStartStopsTheProgram(t *testing.T) {
	defer func() {
		if said := recover(); said != "listen for LDAP: no port" {
			t.Fatalf("recovered %v", said)
		}
	}()
	lasting{}.Fatalf("listen for LDAP: %s", "no port")
}
