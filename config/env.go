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

package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// reader reads variables as numbers, durations, yes or no and lists of addresses, and
// keeps each one that is set to something it cannot be read as.
//
// One that does not parse stands in its default for this run of Load, and Validate,
// which every start goes through, refuses it. Starting with the default instead would
// be a server doing something other than what it was told, with nothing to say so:
// HSTS_ENABLED=of would leave HSTS off, and DB_MAX_OPEN_CONNS=ten at 25.
type reader struct {
	unparsed []string
}

func (r *reader) refuse(key, raw, want string) {
	r.unparsed = append(r.unparsed, fmt.Sprintf("%s=%q is not %s", key, raw, want))
}

// int reads a whole number, or def when the variable is unset or empty.
func (r *reader) int(key string, def int) int {
	raw := strings.TrimSpace(utils.GetEnv(key, ""))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		r.refuse(key, raw, "a whole number")
		return def
	}
	return v
}

// bool reads yes or no, or def when the variable is unset or empty.
//
// strconv.ParseBool takes 1/t/T/TRUE/true/True and their false counterparts, but not
// "yes" or "on", which people write often enough that refusing them would be a support
// question rather than a principle.
func (r *reader) bool(key string, def bool) bool {
	raw := strings.ToLower(strings.TrimSpace(utils.GetEnv(key, "")))
	switch raw {
	case "":
		return def
	case "yes", "y", "on":
		return true
	case "no", "n", "off":
		return false
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		r.refuse(key, raw, "yes or no")
		return def
	}
	return v
}

// duration reads a Go duration, such as 30s or 5m, or def when the variable is unset or
// empty. A bare number is refused rather than taken as seconds or as nanoseconds, which
// are both what somebody could have meant by it.
func (r *reader) duration(key string, def time.Duration) time.Duration {
	raw := strings.TrimSpace(utils.GetEnv(key, ""))
	if raw == "" {
		return def
	}
	v, err := time.ParseDuration(raw)
	if err != nil {
		r.refuse(key, raw, "a length of time such as 30s or 5m")
		return def
	}
	return v
}

// secretKey reads base64 of at least secrets.MinKeySize bytes, or nil when the
// variable is unset or empty. Refused, it is named without its value, which is
// a secret even when it is a wrong one: it may be one character away from the
// right one.
func (r *reader) secretKey(key string) []byte {
	raw := strings.TrimSpace(utils.GetEnv(key, ""))
	if raw == "" {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(b) < minSecretKey {
		r.unparsed = append(r.unparsed, fmt.Sprintf(
			"%s is not base64 of at least %d bytes: openssl rand -base64 32 makes one", key, minSecretKey))
		return nil
	}
	return b
}

// minSecretKey is services/secrets' MinKeySize, which config cannot import:
// the services are built from the configuration, not the other way round.
const minSecretKey = 32

// proxies reads a comma-separated list of addresses and CIDR ranges, accepting what
// Gin's SetTrustedProxies accepts and nothing else, or nil when the variable is unset
// or empty.
//
// Gin refuses a whole list over one entry it cannot read, and the server would then
// trust no proxy at all. That fails safe, but every customer behind the proxy would
// arrive from the proxy's one address, and a sign-in rate limit counting by network
// would lock them all out together.
func (r *reader) proxies(key string) []string {
	list := utils.GetEnvAsSlice(key, nil)
	for _, p := range list {
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err == nil {
				continue
			}
		} else if net.ParseIP(p) != nil {
			continue
		}
		r.refuse(key, p, "an address or a CIDR range such as 10.0.0.0/8")
		return nil
	}
	return list
}
