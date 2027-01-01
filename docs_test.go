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
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	docCode    = regexp.MustCompile("(?ms)^ *```.*?^ *```$")
	docLink    = regexp.MustCompile(`\]\(([^)\s]+)\)|(?:src|srcset|href)="([^"]+)"`)
	docHeading = regexp.MustCompile(`(?m)^#+ (.+)$`)
	docNotInID = regexp.MustCompile(`[^\p{L}\p{N}_\- ]`)
)

// The README is the image's page on Docker Hub too, which takes 25,000 bytes
// of it at most and shows it away from the files that it links to. The
// workflow that sends it there gives those links their whole address, and this
// does what the workflow does.
func TestREADMEFitsDockerHub(t *testing.T) {
	flow, readme := document(t, ".github/workflows/container-description.yml"), document(t, "README.md")
	sed := regexp.MustCompile(`sed -i -E 's#([^#]+)#([^#]+)#g' README\.md`).FindStringSubmatch(flow)
	if sed == nil {
		t.Fatal("the workflow no longer gives the links of README.md their whole address with sed")
	}
	sent := regexp.MustCompile(sed[1]).ReplaceAllString(readme, strings.ReplaceAll(sed[2], `\1`, "${1}"))
	if len(sent) > 25_000 {
		t.Errorf("README.md has %d bytes when it arrives, and Docker Hub takes 25,000", len(sent))
	}
	for _, to := range linksOf(sent) {
		if !strings.HasPrefix(to, "https://") && !strings.HasPrefix(to, "#") {
			t.Errorf("on Docker Hub, the README's link to %s leads nowhere", to)
		}
	}
}

// What the documents link to in this repository is there, down to the heading.
func TestDocumentsLinkToWhatIsThere(t *testing.T) {
	var names []string
	for _, folder := range []string{".", "docs", ".deploy/examples", ".github"} {
		found, err := filepath.Glob(path.Join(folder, "*.md"))
		if err != nil || len(found) == 0 {
			t.Fatalf("no documents in %s: %v", folder, err)
		}
		names = append(names, found...)
	}
	for _, name := range names {
		for _, to := range linksOf(document(t, name)) {
			file, id, _ := strings.Cut(to, "#")
			if strings.Contains(file, ":") {
				continue
			}
			if file = path.Join(path.Dir(name), file); strings.HasPrefix(to, "#") {
				file = name
			}
			if _, err := os.Stat(file); err != nil {
				t.Errorf("%s links to %s, which is not there", name, to)
			} else if id != "" && !headingsOf(document(t, file))[id] {
				t.Errorf("%s links to %s, a heading that is not there", name, to)
			}
		}
	}
}

// document is what a file of the repository says.
func document(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")))
}

// linksOf is where a text leads, but for what is in its examples.
func linksOf(text string) []string {
	var all []string
	for _, m := range docLink.FindAllStringSubmatch(docCode.ReplaceAllString(text, ""), -1) {
		all = append(all, m[1]+m[2])
	}
	return all
}

// headingsOf is what GitHub and Docker Hub call each heading of a text in an
// address. One that is there before has a number after it.
func headingsOf(text string) map[string]bool {
	ids, times := map[string]bool{}, map[string]int{}
	for _, m := range docHeading.FindAllStringSubmatch(docCode.ReplaceAllString(text, ""), -1) {
		id := strings.ReplaceAll(docNotInID.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")
		if n := times[id]; n > 0 {
			ids[id+"-"+strconv.Itoa(n)] = true
		}
		ids[id], times[id] = true, times[id]+1
	}
	return ids
}
