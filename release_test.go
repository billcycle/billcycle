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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// Whether there is anything to release is looked at before anything that
// cannot be taken back: by a script, and by the workflow on the tag. Both are
// tried here in repositories of their own, whose GitHub knows the releases it
// is given.
type releasing struct {
	t         *testing.T
	repo, bin string
	released  string
}

func newReleasing(t *testing.T, version, changelog, released string) *releasing {
	t.Helper()
	r := &releasing{t: t, repo: t.TempDir(), bin: t.TempDir(), released: released}
	for file, text := range map[string]string{
		filepath.Join(r.repo, "scripts", "new-version.sh"): document(t, "scripts/new-version.sh"),
		filepath.Join(r.repo, "Makefile"):                  document(t, "Makefile"),
		filepath.Join(r.repo, "VERSION"):                   version + "\n",
		filepath.Join(r.repo, "CHANGELOG.md"):              changelog,
		filepath.Join(r.bin, "gh"): `#!/bin/sh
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
		// Two of these are programs, and Linux runs none that is still open
		// for writing. What another test starts meanwhile would hold it open,
		// so nothing is started until it is written.
		syscall.ForkLock.RLock()
		err := os.WriteFile(file, []byte(text), 0o700) //nolint:gosec // See above.
		syscall.ForkLock.RUnlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	r.git("init", "--quiet")
	return r
}

// run runs a program in the repository, and says what it answers and what it
// says beside that.
func (r *releasing) run(env []string, name string, args ...string) (answer, says string, err error) {
	cmd := exec.CommandContext(r.t.Context(), name, args...)
	var out, trouble strings.Builder
	cmd.Dir, cmd.Stdout, cmd.Stderr = r.repo, &out, &trouble
	cmd.Env = append(os.Environ(), "PATH="+r.bin+string(os.PathListSeparator)+os.Getenv("PATH"), "RELEASED="+r.released,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=Dana", "GIT_AUTHOR_EMAIL=dana@example.com",
		"GIT_COMMITTER_NAME=Dana", "GIT_COMMITTER_EMAIL=dana@example.com")
	cmd.Env = append(cmd.Env, env...)
	err = cmd.Run()
	return out.String(), trouble.String(), err
}

func (r *releasing) git(args ...string) {
	r.t.Helper()
	if _, says, err := r.run(nil, "git", args...); err != nil {
		r.t.Fatal(err, says)
	}
}

// merge makes a commit, and its tags.
func (r *releasing) merge(tags string) {
	r.t.Helper()
	r.git("commit", "--quiet", "--allow-empty", "--message", "Merge")
	for _, tag := range strings.Fields(tags) {
		r.git("tag", tag)
	}
}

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
		{name: "the first version", version: "1.0.0", answer: "tag=v1.0.0\n"},
		{name: "a higher one", version: "1.10.1", earlier: "v1.9.0 v1.10.0", released: "v1.9.0 v1.10.0", answer: "tag=v1.10.1\n"},
		{name: "a pre-release", version: "2.0.0-rc.1", earlier: "v1.10.0", released: "v1.10.0", answer: "tag=v2.0.0-rc.1\n"},
		{name: "the version after its pre-releases", version: "2.0.0", earlier: "v1.10.0 v2.0.0-rc.1", released: "v1.10.0 v2.0.0-rc.1",
			answer: "tag=v2.0.0\n"},
		{name: "one that is out", version: "1.10.0", earlier: "v1.10.0", released: "v1.10.0", says: "notice::v1.10.0 is out already"},
		{name: "one that is out from this commit", version: "1.10.0", here: "v1.10.0", released: "v1.10.0",
			says: "notice::v1.10.0 is out already"},
		{name: "one that has its tag alone", version: "1.10.0", here: "v1.10.0", answer: "tag=v1.10.0\n"},
		{name: "one that has its tag alone, before this merge", version: "1.10.0", earlier: "v1.10.0",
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
			changelog := "## " + tt.version + " / 2027-01-04\n"
			if tt.undescribed {
				changelog = "## main / unreleased\n"
			}
			r := newReleasing(t, tt.version, changelog, tt.released)
			r.merge(tt.earlier)
			r.merge(tt.here)

			answer, says, err := r.run(nil, "scripts/new-version.sh")
			if answer != tt.answer || !strings.Contains(says, tt.says) || (err != nil) != tt.mistake {
				t.Errorf("it answers %q and says %q (%v), want %q and %q", answer, says, err, tt.answer, tt.says)
			}
		})
	}
}

// A release runs on the tag of its version, and that tag is on master. Anybody
// who may push can make another one, and start the workflow on it.
func TestAReleaseRunsOnItsTag(t *testing.T) {
	t.Parallel()
	look := regexp.MustCompile(`(?m)^ +- id: look\n(?:.+\n)*? +run: \|\n((?: {10}.+\n)+)`).
		FindStringSubmatch(document(t, ".github/workflows/release.yml"))
	if look == nil {
		t.Fatal("release.yml no longer looks where it runs")
	}
	for _, tt := range []struct {
		name, on string
		// How many commits master is behind the last of three. The tag is on
		// the second.
		behind       int
		released     string
		answer, says string
		mistake      bool
	}{
		{name: "on the last merge", on: "v1.10.0", behind: 1, answer: "tag=v1.10.0\n"},
		{name: "on one before it", on: "v1.10.0", answer: "tag=v1.10.0\n"},
		{name: "on one that is out", on: "v1.10.0", released: "v1.10.0", says: "notice::v1.10.0 is out already"},
		{name: "on the tag of another version", on: "v1.11.0", says: "error::This is v1.10.0, and it runs on refs/tags/v1.11.0", mistake: true},
		{name: "on a commit that is not merged", on: "v1.10.0", behind: 2, says: "error::v1.10.0 is not on master", mistake: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := newReleasing(t, "1.10.0", "## 1.10.0 / 2027-01-04\n", tt.released)
			r.merge("")
			r.merge("v1.10.0 v1.11.0")
			r.merge("")
			r.git("update-ref", "refs/remotes/origin/master", "HEAD~"+strconv.Itoa(tt.behind))
			r.git("checkout", "--quiet", tt.on)

			output := filepath.Join(r.bin, "output")
			said, says, err := r.run([]string{"GITHUB_REF=refs/tags/" + tt.on, "GITHUB_OUTPUT=" + output}, "bash", "-e", "-c", look[1])
			// Nothing is there when it stopped before the script.
			answer, _ := os.ReadFile(output) //nolint:gosec // The test's own.
			if string(answer) != tt.answer || !strings.Contains(said+says, tt.says) || (err != nil) != tt.mistake {
				t.Errorf("it answers %q and says %q (%v), want %q and %q", answer, said+says, err, tt.answer, tt.says)
			}
		})
	}
}

// TestAnImageHasTwoTags holds the image to its version and latest, which
// docker/metadata-action adds to a version by itself unless it is told not to.
func TestAnImageHasTwoTags(t *testing.T) {
	t.Parallel()
	step := regexp.MustCompile(`(?m)^ +- id: meta\n((?: {8}.+\n)+)`).
		FindStringSubmatch(document(t, ".github/workflows/release.yml"))
	if step == nil {
		t.Fatal("release.yml no longer says how the image is tagged")
	}
	tags := regexp.MustCompile(`type=.+`).FindAllString(step[1], -1)
	if want := []string{"type=semver,pattern={{version}},value=${{ env.TAG }}"}; !slices.Equal(tags, want) || strings.Contains(step[1], "flavor:") {
		t.Errorf("the image is tagged by %q, want %q and nothing else", tags, want)
	}
}
