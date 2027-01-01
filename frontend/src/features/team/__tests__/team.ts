// SPDX-License-Identifier: Apache-2.0
// The team for the tests of Team and Roles, as the API lists it.

import { lee, sam } from "@/__tests__/staff";
import type { Member, Roles } from "@/features/team/api";

// member is Lee on the team: turned on, with an address, signed in with a password of their own.
export const member = (more: Partial<Member> = {}): Member => ({
  id: lee.id,
  username: lee.username,
  name: lee.name,
  email: lee.email,
  role: "staff",
  source: "local",
  directory_group: null,
  disabled: false,
  locked_until: null,
  temporary: null,
  two_step: false,
  last_sign_in_at: "2026-12-06T15:00:00Z",
  created_at: "2026-11-02T14:00:00Z",
  ...more,
});

// admin is Sam on the team, the Admin whom the tests sign in as.
export const admin = member({ id: sam.id, username: sam.username, name: sam.name, email: sam.email, role: "admin" });

// jordan was just added, with a temporary password to sign in with.
export const jordan = member({
  id: 7,
  username: "jokafor",
  name: "Jordan Okafor",
  email: "jordan@harborpine.example",
  role: "billing",
  temporary: {
    set_by: "Sam Ortiz",
    set_at: "2026-12-07T15:00:00Z",
    expires_at: "2026-12-08T15:00:00Z",
    used_at: null,
  },
  last_sign_in_at: null,
});

// granted is what each role may do, cut down to three areas, with the directory as directory says it is.
export const granted = (directory: Roles["directory"] = { on: false, groups: [] }): Roles => ({
  roles: [
    {
      role: "admin",
      permissions: ["customers.read", "customers.edit", "payments.record", "settings.read", "settings.team"],
    },
    { role: "billing", permissions: ["customers.read", "customers.edit", "payments.record", "settings.read"] },
    { role: "staff", permissions: ["customers.read", "customers.edit"] },
    { role: "viewer", permissions: ["customers.read", "settings.read"] },
  ],
  areas: [
    { area: "customers", permissions: ["customers.read", "customers.edit"] },
    { area: "money", permissions: ["payments.record"] },
    { area: "settings", permissions: ["settings.read", "settings.team"] },
  ],
  directory,
});

export const accounting = "CN=Accounting,OU=Groups,DC=example,DC=com";
