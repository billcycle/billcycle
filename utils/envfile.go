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

package utils

import (
	"errors"
	"fmt"
	"strings"
)

// ParseEnvFile reads the settings in a .env file, one NAME=value to a line,
// the way such files have always been read here:
//
//   - Blank lines, and lines whose first character is #, are skipped.
//   - A line may start with "export ", as a file written for a shell does.
//   - Space around the name and around the value is part of neither.
//   - In a value without quotes, a # after a space or a tab starts a comment.
//     A # with nothing before it but the value is part of it, as in a password.
//   - Between single quotes a value is exactly what is written.
//   - Between double quotes a backslash makes the next character stand for
//     itself, so \" is a quote and \\ a backslash, except that \n is a new
//     line, \r a carriage return and \t a tab.
//   - When a name is set twice, the later line wins.
//
// Nothing else happens to a value. A $ is a $, not the start of another
// variable's name: systemd and Docker put no variable in its place when they
// read the same file, so a password with a $ in it reads the same everywhere.
// A quoted value ends on the line it starts on, and only a comment may follow
// its closing quote.
//
// A line it cannot read is an error naming the line, rather than a setting
// quietly left out, because whoever wrote it meant something by it. No error
// repeats what the line holds: a .env holds passwords, and errors are logged.
func ParseEnvFile(data []byte) (map[string]string, error) {
	values := map[string]string{}
	for i, line := range strings.Split(string(data), "\n") {
		name, value, ok, err := parseEnvLine(strings.TrimSuffix(line, "\r"))
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if ok {
			values[name] = value
		}
	}
	return values, nil
}

// errOpenQuote is a quoted value whose closing quote is not on its line.
var errOpenQuote = errors.New("the quote is not closed on its line")

// parseEnvLine reads one line, and says whether it held a setting rather than
// nothing or a comment.
func parseEnvLine(line string) (name, value string, ok bool, err error) {
	if strings.IndexByte(line, 0) >= 0 {
		return "", "", false, errors.New("a NUL byte, which no environment variable can hold")
	}
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' {
		return "", "", false, nil
	}
	if rest, found := strings.CutPrefix(line, "export"); found && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t")) {
		line = strings.TrimSpace(rest)
	}
	name, value, found := strings.Cut(line, "=")
	if !found {
		return "", "", false, errors.New("no = after the name")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", false, errors.New("no name before the =")
	}
	for _, r := range name {
		if !isEnvNameChar(r) {
			return "", "", false, fmt.Errorf("the name has %q in it: a name is made of letters, digits, _ and dots", r)
		}
	}
	value, err = parseEnvValue(strings.TrimSpace(value))
	if err != nil {
		return "", "", false, err
	}
	return name, value, true, nil
}

// isEnvNameChar says whether r may be part of a name. Settings are written in
// capitals and underscores; lower case, digits and dots are allowed because
// files written for other programs use them, and refusing those would stop
// the server over a line it never reads.
func isEnvNameChar(r rune) bool {
	switch {
	case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '.':
		return true
	}
	return false
}

// parseEnvValue reads what follows the =, with the space around it gone.
func parseEnvValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	switch raw[0] {
	case '\'':
		end := strings.IndexByte(raw[1:], '\'')
		if end < 0 {
			return "", errOpenQuote
		}
		return raw[1 : 1+end], afterQuote(raw[2+end:])
	case '"':
		var b strings.Builder
		for i := 1; i < len(raw); i++ {
			switch c := raw[i]; c {
			case '"':
				return b.String(), afterQuote(raw[i+1:])
			case '\\':
				i++
				if i == len(raw) {
					return "", errOpenQuote
				}
				switch raw[i] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				default:
					b.WriteByte(raw[i])
				}
			default:
				b.WriteByte(c)
			}
		}
		return "", errOpenQuote
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] == '#' && (raw[i-1] == ' ' || raw[i-1] == '\t') {
			return strings.TrimRight(raw[:i], " \t"), nil
		}
	}
	return raw, nil
}

// afterQuote checks what follows a closing quote, which may only be a comment.
// Anything else means the quotes were not where the writer thought.
func afterQuote(rest string) error {
	rest = strings.TrimLeft(rest, " \t")
	if rest == "" || rest[0] == '#' {
		return nil
	}
	return errors.New("something other than a comment follows the closing quote")
}
