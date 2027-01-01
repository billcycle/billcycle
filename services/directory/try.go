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
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
)

// Trial is what a Test comes to, step by step. First come each server's
// steps, in the order of the settings: reach, whether it answers, as
// privately as it should; bind, whether it takes the bind account; and base,
// whether the base DN is there. Then come the person's, at the server that a
// sign-in would ask: person, whether one person has the username; password,
// whether theirs is right; and groups, whether a group gives them a role.
type Trial []Step

// Step is one thing that a Test goes through.
type Step struct {
	Name string
	// Server is the one that the step was asked of, as the settings give
	// it. It is empty for a person's step that no server was asked.
	Server string
	State  State
	Why    Why
	// Detail is what the directory said, or why it said nothing, such as
	// "invalid credentials (LDAP 49)". It is the person's DN where they were
	// found, and the filter that found nobody where they were not. Of their
	// groups, it names those that give a role that they are in, and those
	// that the directory does not have.
	Detail string
	Took   time.Duration
}

// State is how a step went. A step is not reached when one before it
// failed.
type State string

// The states.
const (
	NotReached State = "not_reached"
	Passed     State = "passed"
	Failed     State = "failed"
)

// Why is what came of a step that failed.
type Why string

// The reasons. A server that is not answering, not trusted or not encrypted
// is passed over for the next; any other answer is what a sign-in stops at.
const (
	NotAnswering Why = "not_answering" // nothing came back, not in time, or nothing that is LDAP
	NotTrusted   Why = "not_trusted"   // its certificate is not signed by an authority trusted here, or not for its name
	NotEncrypted Why = "not_encrypted" // it would not encrypt, or not as it should
	Refused      Why = "refused"       // it does not take the bind account's password, or the person's
	KeptOut      Why = "kept_out"      // Active Directory keeps the person out, though their password is right
	Nobody       Why = "nobody"        // nobody has the username
	Several      Why = "several"       // more than one person has it
	NoGroup      Why = "no_group"      // they are in none of the groups that give a role
	Otherwise    Why = "otherwise"     // it answered something else, such as that there is no base DN
)

// passedOver reports whether a server that failed so would have a sign-in go
// on to the next one.
func (w Why) passedOver() bool {
	return w == NotAnswering || w == NotTrusted || w == NotEncrypted
}

// Stopped is the step that a sign-in would not get past, if there is one: a
// person's step that failed, or a server's step that a sign-in would stop
// at, since no server before it answered and it was not passed over. Where
// every server was passed over, it is the first server's.
func (t Trial) Stopped() (Step, bool) {
	answered := false
	var passedOver []Step
	for _, step := range t {
		switch {
		case step.Name == "base" && step.State == Passed:
			answered = true
		case step.State != Failed:
		case !ofServer(step) || !answered && !step.Why.passedOver():
			return step, true
		case !answered:
			passedOver = append(passedOver, step)
		}
	}
	if !answered && len(passedOver) > 0 {
		return passedOver[0], true
	}
	return Step{}, false
}

// ofServer reports whether a step is one that each server is asked, and
// not one of the person's.
func ofServer(step Step) bool {
	return step.Name == "reach" || step.Name == "bind" || step.Name == "base"
}

// Answered are the servers that answered all that they were asked, as the
// settings give them.
func (t Trial) Answered() []string {
	var servers []string
	for _, step := range t {
		if step.Name == "base" && step.State == Passed {
			servers = append(servers, step.Server)
		}
	}
	return servers
}

// Try goes the way of SignIn and says how far it came, for the Test on
// Settings › Staff sign-in. Every server is asked whether it answers, takes
// the bind account and has the base DN, so that a backup that does not is
// found out before it is needed. The person is looked for at the server
// that a sign-in would ask. Without a password that step is left out, and
// without a name all three, which is how saving the settings asks whether
// the directory answers. What it says is for an Admin: whoever signs in is
// told less.
func (d *Directory) Try(ctx context.Context, name, password string) (Trial, Person) {
	t := &trial{Directory: d, typedName: name, typedPassword: password}
	if name != "" {
		t.personal = Trial{{Name: "person", State: NotReached}}
		if password != "" {
			t.personal = append(t.personal, Step{Name: "password", State: NotReached})
		}
		t.personal = append(t.personal, Step{Name: "groups", State: NotReached})
	}
	for _, s := range d.servers {
		t.at(ctx, s)
	}
	return append(t.servers, t.personal...), t.found
}

// trial is a Test under way.
type trial struct {
	*Directory

	typedName, typedPassword string

	servers, personal Trial
	// asked is that the person's steps were taken, or that a server
	// answered in a way that a sign-in would stop at, before they could be.
	asked bool
	found Person
}

// at asks one server what it can answer within the time it is given, and,
// where it is the server that a sign-in would ask, the person's steps.
func (t *trial) at(ctx context.Context, s *server) {
	ctx, cancel := context.WithTimeout(ctx, t.wait)
	defer cancel()

	steps := Trial{{Name: "reach"}, {Name: "bind"}, {Name: "base"}}
	for i := range steps {
		steps[i].Server, steps[i].State = s.address, NotReached
	}
	defer func() { t.servers = append(t.servers, steps...) }()

	var conn *conversation
	if err := steps[0].take(func() (err error) { conn, err = t.reach(ctx, s); return err }); err != nil {
		steps[0].Why, steps[0].Detail = unreached(err), t.told(err, s)
		return
	}
	defer conn.end()
	for i, ask := range []func() error{conn.introduce, conn.hasBase} {
		if err := steps[i+1].take(ask); err != nil {
			steps[i+1].Why, steps[i+1].Detail = refusal(err), t.told(err, s, t.Directory.password)
			t.asked = t.asked || !steps[i+1].Why.passedOver()
			return
		}
	}
	if !t.asked && t.personal != nil {
		t.asked = t.lookFor(conn)
	}
}

// lookFor takes the person's steps, and reports whether a sign-in would stop
// here: it goes on to the next server only where this one did not answer
// the search.
func (t *trial) lookFor(conn *conversation) bool {
	for i, step := range t.personal {
		t.personal[i] = Step{Name: step.Name, Server: conn.server.address, State: NotReached}
	}
	person := &t.personal[0]
	var entry *ldap.Entry
	err := person.take(func() (err error) {
		if err = typed(t.typedName, cmp.Or(t.typedPassword, "none")); err != nil {
			return errNobody
		}
		entry, err = conn.find(t.typedName)
		return err
	})
	switch {
	case errors.Is(err, errNobody):
		person.Why, person.Detail = Nobody, conn.finds(t.typedName)
		return true
	case errors.Is(err, errSeveral):
		person.Why, person.Detail = Several, conn.finds(t.typedName)
		return true
	case err != nil:
		person.Why, person.Detail = refusal(err), t.told(err, conn.server, t.typedName)
		return !person.Why.passedOver()
	}
	t.found, person.Detail = personOf(entry, t.typedName), entry.DN

	if t.typedPassword != "" {
		password := &t.personal[1]
		if err := password.take(func() error { return conn.bind(entry.DN, t.typedPassword) }); err != nil {
			password.Why, password.Detail = refusal(err), t.told(err, conn.server, t.typedPassword)
			if activeDirectory[subCode(err)].toThem != "" {
				password.Why = KeptOut
			}
			return true
		}
	}

	groups := &t.personal[len(t.personal)-1]
	var missing []string
	err = groups.take(func() (err error) {
		if t.typedPassword != "" {
			if err = conn.introduceAgain(); err != nil {
				return err
			}
		}
		missing, err = conn.sortInto(&t.found, entry)
		return err
	})
	switch {
	case err != nil:
		groups.Why, groups.Detail = refusal(err), t.told(err, conn.server, t.Directory.password)
	case t.found.Role == "":
		groups.State, groups.Why, groups.Detail = Failed, NoGroup, inGroups(nil, missing)
	default:
		groups.Detail = inGroups(t.found.Groups, missing)
	}
	return true
}

// inGroups names the groups that give a role that somebody is in, by their
// short names, and those that the directory does not have, by their DNs.
func inGroups(in, missing []string) string {
	var said []string
	if len(in) > 0 {
		names := make([]string, len(in))
		for i, dn := range in {
			names[i] = called(dn)
		}
		said = append(said, strings.Join(names, ", "))
	}
	for _, dn := range missing {
		said = append(said, "the directory has no "+dn)
	}
	return strings.Join(said, "; ")
}

// take takes a step, which passes where ask has nothing to say against it.
func (s *Step) take(ask func() error) error {
	begun := time.Now()
	err := ask()
	s.Took, s.State = time.Since(begun), Passed
	if err != nil {
		s.State = Failed
	}
	return err
}

// unreached is why a server could not be spoken to.
func unreached(err error) Why {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return NotTrusted
	}
	if _, ok := errors.AsType[unencrypted](err); ok {
		return NotEncrypted
	}
	return NotAnswering
}

// refusal is why a server that was spoken to did not do as it was asked.
func refusal(err error) Why {
	switch {
	case ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials):
		return Refused
	case isAnswer(err):
		return Otherwise
	}
	return NotAnswering
}
