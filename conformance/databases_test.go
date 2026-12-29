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
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"testing"
	"time"
)

// TestDatabases asks which versions of the database servers their makers
// still look after. BillCycle's suite runs on every one of them: the newest of
// each is in docker-compose.yml, and test.yml has the others. So it fails once
// there is a newer one, or one that is looked after for years is in neither,
// or one of theirs has come to its end. The cluster's node has to have one of
// them.
func TestDatabases(t *testing.T) {
	t.Parallel()
	newest := images(t, 3, "../docker-compose.yml", `(?ms)^  dev-(?:postgres|mysql|mariadb):$.*?^    image: ([a-z]+:[0-9.]+)`)
	others := images(t, 3, "../.github/workflows/test.yml", `(?m)^ +- ((?:postgres|mysql|mariadb):[0-9.]+)$`)
	tested := slices.Concat(newest, others)
	if node := images(t, 1, "../docker-compose.yml", `GALERA_VERSION:-([0-9.]+)`)[0]; !slices.Contains(tested, "mariadb:"+node) {
		t.Errorf("the suite runs on MariaDB %s in a cluster alone. docker-compose.yml should give dev-galera another", node)
	}

	for image, product := range map[string]string{"postgres": "postgresql", "mysql": "mysql", "mariadb": "mariadb"} {
		t.Run(product, func(t *testing.T) {
			t.Parallel()
			for i, release := range releases(t, product) {
				version := image + ":" + release.Name
				// Every PostgreSQL is looked after for five years, so none is
				// called a version for the long term.
				long := release.IsLTS || product == "postgresql"
				switch {
				case i == 0 && !slices.Contains(newest, version):
					t.Errorf("%s is the newest. docker-compose.yml should name it", version)
				case release.IsEOL && slices.Contains(tested, version):
					t.Errorf("%s has come to its end. test.yml and docs/deploying.md need not name it any more", version)
				case !release.IsEOL && long && !slices.Contains(tested, version):
					t.Errorf("%s is still looked after, and nothing is tested on it. test.yml should name it", version)
				}
			}
		})
	}
}

// images are those that a file names, each as the first group of the pattern
// finds it, and there are at least so many.
func images(t *testing.T, least int, file, pattern string) []string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, one := range regexp.MustCompile(pattern).FindAllSubmatch(text, -1) {
		found = append(found, string(one[1]))
	}
	if len(found) < least {
		t.Fatalf("%s names only %v: has it changed its form?", file, found)
	}
	return found
}

// release is one version of a product, as endoflife.date has it.
type release struct {
	Name  string `json:"name"`
	IsLTS bool   `json:"isLts"`
	IsEOL bool   `json:"isEol"`
}

// releases are all the versions of a product, the newest first.
func releases(t *testing.T, product string) []release {
	t.Helper()
	var says struct {
		Result struct {
			Releases []release `json:"releases"`
		} `json:"result"`
	}
	if err := read(t.Context(), "https://endoflife.date/api/v1/products/"+product+"/", &says); err != nil {
		t.Fatal(err)
	}
	if len(says.Result.Releases) == 0 {
		t.Fatalf("there are no versions of %s", product)
	}
	return says.Result.Releases
}

// read has what an address answers with put into a value, and asks again a few
// times, as an answer that gets lost on the way says nothing of what is asked.
func read(ctx context.Context, address string, into any) error {
	var err error
	for try := range 4 {
		time.Sleep(time.Duration(try*try) * time.Second)
		if err = readOnce(ctx, address, into); err == nil {
			return nil
		}
	}
	return err
}

func readOnce(ctx context.Context, address string, into any) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	answer, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answers %s", address, answer.Status)
	}
	return json.NewDecoder(answer.Body).Decode(into)
}
