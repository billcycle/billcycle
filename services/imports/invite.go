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

package imports

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	portalsvc "github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/utils"
)

// invitedReason is why undo is refused once the import has invited the
// people who had a login: they have an email in their inbox that opens
// the portal of a customer undo would take away.
const invitedReason apierr.Phrase = "the people who had a login have been invited to the portal"

// login is where in a file one of the people the import invites is: the
// customer's place in its customers, and theirs among its people, the
// contact first.
type login struct{ customer, person int }

// toInvite are the people of f's customers that the import invites to the
// portal as it ends, when asked to: each who had a login to the system the
// file comes from, and can sign in to the portal (portal.CanSignIn), at a
// customer that is not archived, as an archived customer's people may not
// sign in. A person is invited once, for the first customer that has them
// so, however many name them: the invitation opens that customer's portal,
// and the others' are a click away.
func toInvite(f *importfile.File) []login {
	var out []login
	seen := map[string]bool{}
	for i := range f.Customers {
		c := &f.Customers[i]
		if c.ArchivedAt != "" {
			continue
		}
		all := append([]importfile.Person{{Contact: c.Contact, Role: models.MemberOwner}}, c.People...)
		for j, p := range all {
			key := utils.FoldEmail(strings.TrimSpace(p.Email))
			if !p.HadLogin || !portalsvc.CanSignIn(p.Role) || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, login{i, j})
		}
	}
	return out
}

// checkInvitations counts the people the import invites as it ends, when
// it was asked to, for the dry run to say: it sends nothing.
func (w *work) checkInvitations() {
	if n := len(toInvite(w.file)); w.invite && n > 0 {
		w.warn(WarnInvitations).Count = n
	}
}

// invitePeople invites the people who had a login to the portal through
// tx, the import's transaction, as its last work before the import is
// kept, when it was asked to: each as staff invite one from a customer's
// People tab, which emails them a link to sign in and puts the invitation
// on the customer's Activity. They go together or not at all. One that
// fails takes back those before it, to the savepoint taken first, and
// nothing else: the import is kept without them, its result saying how
// many could not be invited (Result.NotInvited), for Done to say so. An
// error is returned only when the import's transaction can no longer be
// kept: the server stopping, or the savepoint failing.
func (s *Service) invitePeople(ctx context.Context, tx *gorm.DB, w *work) error {
	all := toInvite(w.file)
	if !w.invite || len(all) == 0 {
		return nil
	}
	const before = "invitations"
	if err := db.SavePoint(tx, before); err != nil {
		return fmt.Errorf("invite the people who had a login: %w", err)
	}
	err := func() error {
		if s.uses.Inviter == nil {
			return errors.New("invite the people who had a login: the import was given nothing to invite them with")
		}
		for _, at := range all {
			c := w.customers[at.customer]
			m := c.people[at.person].written
			if err := s.uses.Inviter.InvitePerson(ctx, tx, w.by, &c.row, &m, w.now); err != nil {
				return err
			}
		}
		return nil
	}()
	switch {
	case err == nil:
		w.invited = len(all)
		return nil
	case ctx.Err() != nil:
		return err
	}
	if back := db.RollbackTo(tx, before); back != nil {
		return fmt.Errorf("take back the invitations that failed: %w", errors.Join(err, back))
	}
	w.notInvited = len(all)
	s.log.Error("the people who had a login could not be invited; the import stands without their invitations",
		"import", w.importID, "people", len(all), "error", err)
	return nil
}
