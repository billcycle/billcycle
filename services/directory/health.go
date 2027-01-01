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

package directory

import (
	"context"
	"time"
)

// Health is how the directory does, for the dot beside Staff sign-in and
// Settings › Server's Directory row: asked as a sign-in asks it, the servers
// in the order of the settings until one answers, takes the bind account and
// has the base DN.
type Health struct {
	// Server is the one that answered, as the settings give it, and Took
	// how long it took to; "" and zero when none did.
	Server string
	Took   time.Duration
	// Failed are the steps that failed, one for each server that did not
	// answer, in the order they were asked: those passed over before the
	// one that answered, or, when none did, every one asked until a sign-in
	// would stop.
	Failed Trial
}

// RefusedAccount reports whether a server refused the bind account's
// password, which a directory may answer by locking the account out when
// it is tried again and again.
func (h Health) RefusedAccount() bool {
	for _, step := range h.Failed {
		if step.Name == "bind" && step.Why == Refused {
			return true
		}
	}
	return false
}

// Health asks the directory how it does. Unlike a Test, which asks every
// server so that a backup that does not answer is found out, it stops at the
// first server that answers, as a sign-in does, and asks nobody's name.
func (d *Directory) Health(ctx context.Context) Health {
	t := &trial{Directory: d}
	for _, s := range d.servers {
		t.at(ctx, s)
		if t.asked || len(t.servers.Answered()) > 0 {
			break
		}
	}
	return t.servers.Health()
}

// Health is how the servers did in t, as Health says, so that the check
// before a save, which asks every server, has the same to say of them: a
// server after one that answered is left out, as is one after a server
// whose answer a sign-in would stop at.
func (t Trial) Health() Health {
	var h Health
	var took time.Duration
	for _, step := range t {
		if !ofServer(step) {
			continue
		}
		if step.Name == "reach" {
			took = 0
		}
		took += step.Took
		switch {
		case step.State == Failed:
			h.Failed = append(h.Failed, step)
			if !step.Why.passedOver() {
				return h
			}
		case step.Name == "base" && step.State == Passed:
			h.Server, h.Took = step.Server, took
			return h
		}
	}
	return h
}
