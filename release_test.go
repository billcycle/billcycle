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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Whether a merge into master is a release is decided by a script, before
// anything that cannot be taken back. It is tried here in repositories of its
// own, whose GitHub knows the releases it is given.
func TestWhatIsReleased(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, version string
		// The tags on an earlier commit, those on the one merged, and the
		// releases that are out.
		earlier, here, released string
		undescribed             bool
		answer, says            string
		mistake                 bool
	}{
		{name: "the first version", version: "1.0.0", answer: "tag=v1.0.0\nnew=true\n"},
		{name: "a higher one", version: "1.10.1", earlier: "v1.9.0 v1.10.0", released: "v1.9.0 v1.10.0",
			answer: "tag=v1.10.1\nnew=true\n"},
		{name: "a pre-release", version: "2.0.0-rc.1", earlier: "v1.10.0", released: "v1.10.0",
			answer: "tag=v2.0.0-rc.1\nnew=true\n"},
		{name: "the version after its pre-releases", version: "2.0.0", earlier: "v1.10.0 v2.0.0-rc.1", released: "v1.10.0 v2.0.0-rc.1",
			answer: "tag=v2.0.0\nnew=true\n"},
		{name: "one that is out", version: "1.10.0", earlier: "v1.10.0", released: "v1.10.0", says: "notice::v1.10.0 is out already"},
		{name: "one that this commit brought out", version: "1.10.0", here: "v1.10.0", released: "v1.10.0",
			says: "notice::v1.10.0 is out already"},
		{name: "one whose run broke off", version: "1.10.0", here: "v1.10.0", answer: "tag=v1.10.0\n",
			says: "notice::v1.10.0 has no release yet, so this goes on"},
		{name: "one whose run broke off before this merge", version: "1.10.0", earlier: "v1.10.0",
			says: "warning::v1.10.0 has no release"},
		{name: "one that GitHub does not know of for now", version: "1.10.0", here: "v1.10.0", released: "HTTP 503",
			says: "error::GitHub does not say whether v1.10.0 has a release: HTTP 503", mistake: true},
		{name: "a lower one", version: "1.9.1", earlier: "v1.9.0 v1.10.0", released: "v1.9.0 v1.10.0",
			says: "error::VERSION is 1.9.1, and 1.10.0 is out", mistake: true},
		{name: "a pre-release of one that is out", version: "1.10.0-rc.2", earlier: "v1.10.0", released: "v1.10.0",
			says: "error::VERSION is 1.10.0-rc.2, and 1.10.0 is out", mistake: true},
		{name: "one that is not semver", version: "1.10", says: "error::VERSION '1.10' is not semver", mistake: true},
		{name: "one that the changelog does not describe", version: "1.0.0", undescribed: true,
			says: "CHANGELOG.md has no '## 1.0.0 / YYYY-MM-DD' heading", mistake: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			repo, bin := t.TempDir(), t.TempDir()
			run := func(name string, args ...string) (answer, says string, err error) {
				cmd := exec.CommandContext(t.Context(), name, args...)
				var out, trouble strings.Builder
				cmd.Dir, cmd.Stdout, cmd.Stderr = repo, &out, &trouble
				cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RELEASED="+tt.released,
					"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
					"GIT_AUTHOR_NAME=Dana", "GIT_AUTHOR_EMAIL=dana@example.com",
					"GIT_COMMITTER_NAME=Dana", "GIT_COMMITTER_EMAIL=dana@example.com")
				err = cmd.Run()
				return out.String(), trouble.String(), err
			}
			merge := func(tags string) {
				t.Helper()
				if _, says, err := run("git", "commit", "--quiet", "--allow-empty", "--message", "Merge"); err != nil {
					t.Fatal(err, says)
				}
				for _, tag := range strings.Fields(tags) {
					if _, says, err := run("git", "tag", tag); err != nil {
						t.Fatal(err, says)
					}
				}
			}

			changelog := "## " + tt.version + " / 2027-01-04\n"
			if tt.undescribed {
				changelog = "## main / unreleased\n"
			}
			for file, text := range map[string]string{
				filepath.Join(repo, "scripts", "new-version.sh"): document(t, "scripts/new-version.sh"),
				filepath.Join(repo, "Makefile"):                  document(t, "Makefile"),
				filepath.Join(repo, "VERSION"):                   tt.version + "\n",
				filepath.Join(repo, "CHANGELOG.md"):              changelog,
				filepath.Join(bin, "gh"): `#!/bin/sh
case " $RELEASED " in
*" $3 "*) ;;
*HTTP*) echo "$RELEASED" >&2; exit 1 ;;
*) echo "release not found" >&2; exit 1 ;;
esac
`,
			} {
				if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
					t.Fatal(err)
				}
				// Two of these are programs, and Linux runs none that is still
				// open for writing. What another test starts meanwhile would
				// hold it open, so nothing is started until it is written.
				syscall.ForkLock.RLock()
				err := os.WriteFile(file, []byte(text), 0o700) //nolint:gosec // See above.
				syscall.ForkLock.RUnlock()
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, says, err := run("git", "init", "--quiet"); err != nil {
				t.Fatal(err, says)
			}
			merge(tt.earlier)
			merge(tt.here)

			answer, says, err := run("scripts/new-version.sh")
			if answer != tt.answer || !strings.Contains(says, tt.says) || (err != nil) != tt.mistake {
				t.Errorf("it answers %q and says %q (%v), want %q and %q", answer, says, err, tt.answer, tt.says)
			}
		})
	}
}
