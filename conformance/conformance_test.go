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

// Package conformance has BillCycle meet what it works with in the world
// outside, and asks that world whether what BillCycle says of it still holds.
// The rest of the suite has a stand-in for each of these, which is only as
// particular as whoever wrote it.
//
//	databases_test.go  which versions of the databases are still looked after
//	signin_test.go     staff whose password OpenLDAP or Active Directory has
//	proxies_test.go    the proxies that .deploy/examples has a file for, in
//	                   front of the server
//
// They need the internet, and all but the first Docker, so nothing but make
// conformance runs them.
package conformance

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// scratch is the folder of this run. What the tests make is in it, and goes
// with it.
var scratch string

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	var err error
	if scratch, err = os.MkdirTemp("", "billcycle-conformance-"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	return m.Run()
}

// program is BillCycle for the system that containers run on, which on a Mac is
// another than the computer's own. It is built once for all of them.
var program = sync.OnceValues(func() (string, error) {
	arch, err := command("docker", "version", "--format", "{{.Server.Arch}}").Output()
	if err != nil {
		return "", fmt.Errorf("ask Docker which processor it is for: %w", err)
	}
	file := filepath.Join(scratch, "billcycle")
	build := command("go", "build", "-trimpath", "-o", file, ".")
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+strings.TrimSpace(string(arch)))
	if said, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build BillCycle: %w\n%s", err, said)
	}
	return file, nil
})

// command is another program's. It is not bound to the test that runs it, whose
// context is over before it cleans up.
func command(name string, args ...string) *exec.Cmd {
	return exec.CommandContext(context.Background(), name, args...)
}

// docker runs one of its commands, which has to go well, and is what it says.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	said, err := command("docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, said)
	}
	return strings.TrimSpace(string(said))
}

// container starts one that is there until the test is over, and then says the
// last of what it said if the test has failed. Its name is the test's, and what
// it is there.
func container(t *testing.T, what string, args ...string) string {
	t.Helper()
	name := named(t, what)
	_ = command("docker", "rm", "--force", "--volumes", name).Run()
	docker(t, append([]string{"run", "--detach", "--name", name}, args...)...)
	t.Cleanup(func() {
		if t.Failed() {
			said, _ := command("docker", "logs", "--tail", "20", name).CombinedOutput()
			t.Logf("the last of what %s said:\n%s", name, said)
		}
		_ = command("docker", "rm", "--force", "--volumes", name).Run()
	})
	return name
}

// named is a name for something of a test's in Docker.
func named(t *testing.T, what string) string {
	t.Helper()
	name := "billcycle-conformance"
	if _, test, ok := strings.Cut(t.Name(), "/"); ok {
		name += "-" + strings.ToLower(strings.ReplaceAll(test, "_", "-"))
	}
	if what != "" {
		name += "-" + what
	}
	return name
}

// until waits for something to go well, for a minute and a half at most.
func until(t *testing.T, what string, there func() error) {
	t.Helper()
	var err error
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		if err = there(); err == nil {
			return
		}
	}
	t.Fatalf("%s: %v", what, err)
}
