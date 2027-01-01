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

package staff

import (
	"context"
	"fmt"
	"slices"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/directory"
	"github.com/billcycle/billcycle/services/settings"
)

// CheckSignIn is asked before Settings › Staff sign-in is saved by p, with
// the settings before and after the change, and refuses a change that
// would lock staff out:
//
//   - the directory is turned on only while a local account is an Admin,
//     the way in when the directory is down;
//   - a change to the directory while it is on is tried first: each server
//     is asked whether it answers, takes the bind account and has the base
//     DN, and the change is saved only when one does all three;
//   - a directory Admin saving it stays one: they are looked up under the
//     new settings, as their next sign-in would find them.
//
// Turning the directory off, and a change to anything else, is saved at
// once. It returns the servers that answered, for the answer to name.
func (s *Service) CheckSignIn(ctx context.Context, p *Principal, before, after settings.SignIn) ([]string, error) {
	if !after.Directory || before.Directory && directoryOf(before) == directoryOf(after) {
		return nil, nil
	}
	if !before.Directory {
		var admins int64
		if err := s.db.WithContext(ctx).Model(&models.Staff{}).
			Where("role = ? AND disabled = ? AND source = ?", models.RoleAdmin, false, models.SourceLocal).
			Count(&admins).Error; err != nil {
			return nil, fmt.Errorf("count the local Admins: %w", err)
		}
		if admins == 0 {
			return nil, apierr.Conflict("Keep an Admin with a local account before turning the directory on: it is the " +
				"way in when the directory is down.").WithDetails(map[string]any{"setting": "directory"})
		}
	}
	d, err := directory.New(after.DirectorySettings(), s.log)
	if err != nil {
		return nil, err
	}
	trial, _ := d.Try(ctx, "", "")
	if step, stopped := trial.Stopped(); stopped {
		return nil, notSaved(step, after.DirectorySettings().Servers)
	}
	s.toldHealth(after, trial)
	if p.Staff.Source == models.SourceDirectory {
		person, err := d.Find(ctx, p.Staff.Username)
		if err != nil || p.Staff.Subject == nil || person.Key() != *p.Staff.Subject || person.Role != models.RoleAdmin {
			return nil, apierr.Conflict("You would not be an Admin with these settings: your directory account has to be " +
				"in a group that gives Admin. Nothing was saved.").WithDetails(map[string]any{"setting": "directory_groups"})
		}
	}
	return trial.Answered(), nil
}

// directoryOf is the directory's part of Staff sign-in, for telling whether
// a change changes it.
func directoryOf(s settings.SignIn) [7]string {
	return [7]string{s.DirectoryServers, s.DirectoryCA, s.BindDN, s.BindPassword, s.BaseDN, s.UserFilter, s.DirectoryGroups}
}

// notSaved is the answer to settings the directory did not answer for: the
// step that stopped it, named by the setting to look at, and by the line of
// the server that said so.
func notSaved(step directory.Step, servers []string) error {
	line := slices.Index(servers, step.Server) + 1
	at := map[string]any{"setting": "directory_servers", "line": line}
	switch {
	case step.Why == directory.NotAnswering:
		return apierr.Unavailable("%s is not answering: %s. Nothing was saved.", step.Server, step.Detail).WithDetails(at)
	case step.Why == directory.NotTrusted:
		return apierr.Validation("%s showed a certificate that is not trusted here: %s. Give the authority that "+
			"signed it as the certificate. Nothing was saved.", step.Server, step.Detail).
			WithDetails(map[string]any{"setting": "directory_ca"})
	case step.Why == directory.NotEncrypted:
		return apierr.Validation("%s would not encrypt: %s. Nothing was saved.", step.Server, step.Detail).WithDetails(at)
	case step.Name == "bind" && step.Why == directory.Refused:
		return apierr.Validation("The directory refused the bind account: %s. Check the bind DN and its password. "+
			"Nothing was saved.", step.Detail).WithDetails(map[string]any{"setting": "bind_password"})
	case step.Name == "bind":
		return apierr.Validation("The directory did not take the bind account: %s. Nothing was saved.", step.Detail).
			WithDetails(map[string]any{"setting": "bind_dn"})
	default:
		return apierr.Validation("The directory has nothing at the base DN: %s. Check it. Nothing was saved.", step.Detail).
			WithDetails(map[string]any{"setting": "base_dn"})
	}
}

// DirectoryTest is what Test with my account came to.
type DirectoryTest struct {
	Trial directory.Trial
	// Person is who the directory found, and the role their groups give;
	// nobody where it found nobody.
	Person directory.Person
	// LocalHasUsername is that a local account has the username the
	// directory found, so that the person could not sign in with it.
	LocalHasUsername bool
}

// TestDirectory signs in to the directory as somebody, with Staff sign-in
// as the page holds it, unsaved, for Test with my account: each server is
// asked what a save asks, and the person is looked for, checked and sorted
// into their groups where a sign-in would ask. Nothing is kept, and the
// password goes to the directory alone. A wrong one counts towards the
// address's limit, as at sign-in, so the Test is no way around it.
func (s *Service) TestDirectory(ctx context.Context, v settings.SignIn, username, plain string, client Client,
) (*DirectoryTest, error) {
	username = NormalizeUsername(username)
	switch {
	case username == "":
		return nil, apierr.Validation("Type your directory username.").WithDetails(map[string]any{"field": "username"})
	case plain == "":
		return nil, apierr.Validation("Type your directory password.").WithDetails(map[string]any{"field": "password"})
	}
	try, err := s.try(ctx, client)
	if err != nil {
		return nil, err
	}
	defer try.Done()
	d, err := directory.New(v.DirectorySettings(), s.log)
	if err != nil {
		return nil, err
	}
	trial, person := d.Try(ctx, username, plain)
	if slices.ContainsFunc(trial, func(step directory.Step) bool {
		return step.Name == "password" && step.Why == directory.Refused
	}) {
		try.Wrong()
	}
	out := &DirectoryTest{Trial: trial, Person: person}
	if person.Username != "" {
		var locals int64
		if err := s.db.WithContext(ctx).Model(&models.Staff{}).
			Where("username = ? AND source = ?", person.Username, models.SourceLocal).Count(&locals).Error; err != nil {
			return nil, fmt.Errorf("look for a local account with the username: %w", err)
		}
		out.LocalHasUsername = locals > 0
	}
	return out, nil
}

// DirectoryMembers are the names of the directory accounts that may sign
// in, by the group that gave each its role, for the Signed in column of
// Settings › Staff sign-in.
func (s *Service) DirectoryMembers(ctx context.Context) (map[string][]string, error) {
	var rows []models.Staff
	if err := s.db.WithContext(ctx).Where("source = ? AND role <> ? AND directory_group IS NOT NULL",
		models.SourceDirectory, "").Order("name").Order("id").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the directory accounts: %w", err)
	}
	members := map[string][]string{}
	for _, a := range rows {
		members[*a.DirectoryGroup] = append(members[*a.DirectoryGroup], a.Name)
	}
	return members, nil
}

// Joining is how people join the team from the directory, for Settings ›
// Team and Roles: whether the directory is on, and the groups that give a
// role, in the order the settings give them.
type Joining struct {
	On     bool
	Groups []directory.Group
}

// Joining is how people join from the directory now.
func (s *Service) Joining() Joining {
	p := s.policy()
	return Joining{On: p.Directory, Groups: p.DirectorySettings().Groups}
}
