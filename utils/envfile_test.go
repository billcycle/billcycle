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

package utils_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/utils"
)

func TestParseEnvFile(t *testing.T) {
	tests := []struct {
		name string
		file string
		want map[string]string
	}{
		{name: "nothing", file: "", want: map[string]string{}},
		{name: "one setting", file: "DB_DRIVER=sqlite\n", want: map[string]string{"DB_DRIVER": "sqlite"}},
		{name: "no new line at the end", file: "A=1\nB=2", want: map[string]string{"A": "1", "B": "2"}},
		// A file saved on Windows ends each line with a carriage return too.
		{name: "Windows line ends", file: "A=1\r\nB=2\r\n", want: map[string]string{"A": "1", "B": "2"}},
		{
			name: "blank lines and comments",
			file: "\n# The database\n   # indented\n\t\nA=1\n#B=2\n",
			want: map[string]string{"A": "1"},
		},
		{
			name: "written for a shell",
			file: "export A=1\nexport\tB=2\n",
			want: map[string]string{"A": "1", "B": "2"},
		},
		// Only "export" and a space is the shell's word; a name may start with it.
		{name: "a name starting with export", file: "exported=1\nexport=2\n", want: map[string]string{"exported": "1", "export": "2"}},
		{name: "space around the name and value", file: "  A  =  one two  \n", want: map[string]string{"A": "one two"}},
		{name: "an empty value", file: "A=\nB=   \n", want: map[string]string{"A": "", "B": ""}},
		// SECRET_KEY is base64, which ends in = signs: only the first = is the
		// one between name and value.
		{name: "= in the value", file: "SECRET_KEY=c2VjcmV0+/x==\n", want: map[string]string{"SECRET_KEY": "c2VjcmV0+/x=="}},
		{
			name: "a comment after a value",
			file: "A=1 # one\nB=2\t# two\nC=3 #\n",
			want: map[string]string{"A": "1", "B": "2", "C": "3"},
		},
		// A password may hold a #; only one after a space starts a comment.
		{name: "a # inside a value", file: "DB_PASSWORD=pa#ss\n", want: map[string]string{"DB_PASSWORD": "pa#ss"}},
		// With nothing but space before it, the # is where the value starts.
		{name: "a value that starts with #", file: "A= #1\n", want: map[string]string{"A": "#1"}},
		// systemd and Docker read a $ as a $, so a password reads the same in
		// each.
		{
			name: "a $ is a $",
			file: "A=pa$word\nB=\"${HOME}\"\nC='$HOME'\n",
			want: map[string]string{"A": "pa$word", "B": "${HOME}", "C": "$HOME"},
		},
		{
			name: "single quotes keep what is written",
			file: `A='one # two \n'` + "\nB=''\nC='x' # note\n",
			want: map[string]string{"A": `one # two \n`, "B": "", "C": "x"},
		},
		{
			name: "double quotes",
			file: `A="line\nnext"` + "\n" + `B="a\ttab\rand\\back \"quoted\""` + "\n" + `C="\$\x" # note` + "\nD=\"\"\nE=\" pad \"\n",
			want: map[string]string{
				"A": "line\nnext", "B": "a\ttab\rand\\back \"quoted\"", "C": "$x", "D": "", "E": " pad ",
			},
		},
		{name: "the later line wins", file: "A=1\nA=2\n", want: map[string]string{"A": "2"}},
		{name: "names", file: "_A1=1\nlower.case=2\n9LIVES=3\n", want: map[string]string{"_A1": "1", "lower.case": "2", "9LIVES": "3"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := utils.ParseEnvFile([]byte(tc.file))
			if err != nil {
				t.Fatalf("ParseEnvFile = %v", err)
			}
			if !maps.Equal(got, tc.want) {
				t.Fatalf("ParseEnvFile = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseEnvFileRefuses(t *testing.T) {
	tests := []struct {
		name string
		file string
		want string
	}{
		{name: "an open double quote", file: "PUBLIC_URL=\"https://billing.example.com\n", want: "line 1: the quote is not closed on its line"},
		// A quote that closes on a later line is a value spread over lines,
		// which this reader does not take.
		{name: "a quote closed on the next line", file: "A=1\nB=\"two\nlines\"\n", want: "line 2: the quote is not closed on its line"},
		{name: "an open single quote", file: "A='open\n", want: "line 1: the quote is not closed on its line"},
		{name: "a backslash before the line's end", file: `A="open\`, want: "line 1: the quote is not closed on its line"},
		{name: "text after a double quote", file: `A="x" y`, want: "line 1: something other than a comment follows the closing quote"},
		{name: "text after a single quote", file: "A='x'y", want: "line 1: something other than a comment follows the closing quote"},
		{name: "no =", file: "A=1\n\nDB_DRIVER sqlite\n", want: "line 3: no = after the name"},
		{name: "no name", file: "=sqlite", want: "line 1: no name before the ="},
		{name: "export and no name", file: "export =1", want: "line 1: no name before the ="},
		{name: "a space in the name", file: "DB DRIVER=sqlite", want: "line 1: the name has ' ' in it"},
		{name: "a dash in the name", file: "DB-DRIVER=sqlite", want: "line 1: the name has '-' in it"},
		{name: "a letter outside ASCII", file: "NAMÉ=1", want: "line 1: the name has 'É' in it"},
		// The environment holds no NUL; setting one would fail later, and
		// less clearly.
		{name: "a NUL byte", file: "A=1\nB=x\x00y\n", want: "line 2: a NUL byte"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := utils.ParseEnvFile([]byte(tc.file))
			if err == nil {
				t.Fatalf("ParseEnvFile = %q, want an error", got)
			}
			if !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("ParseEnvFile = %q, want it to start %q", err, tc.want)
			}
		})
	}
}

// A .env holds passwords and errors are logged, so an error names the line
// and never repeats what is on it.
func TestParseEnvFileKeepsSecretsOutOfErrors(t *testing.T) {
	for _, file := range []string{
		"hunter2secret",                // a password pasted without its name
		"hunter2+secret=",              // a base64 key pasted without its name
		"DB_PASSWORD=\"hunter2secret",  // a quote left open
		"DB_PASSWORD='hunter2' secret", // a quote closed too early
	} {
		_, err := utils.ParseEnvFile([]byte(file))
		if err == nil {
			t.Fatalf("ParseEnvFile(%q) took it", file)
		}
		if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "hunter2") {
			t.Fatalf("ParseEnvFile(%q) = %q, which repeats the line", file, err)
		}
	}
}
