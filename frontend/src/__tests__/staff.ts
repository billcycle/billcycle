// SPDX-License-Identifier: Apache-2.0
// People for the tests of admin, as the API sends them.

import type { Staff } from "@/stores/adminSession";

// sam is an Admin with a password of their own.
export const sam: Staff = {
  id: 1,
  username: "sortiz",
  name: "Sam Ortiz",
  email: "sam@harborpine.example",
  role: "admin",
  permissions: ["settings.read", "settings.team", "staff.reset_passwords", "staff.make_admins"],
  password_changed_at: "2026-11-02T14:00:00Z",
  recent_until: "2026-12-07T15:15:00Z",
  source: "local",
  directory_group: null,
  must_choose_password: false,
};

// lee is Staff, signed in with the temporary password Sam set.
export const lee: Staff = {
  id: 2,
  username: "lchen",
  name: "Lee Chen",
  email: "lee@harborpine.example",
  role: "staff",
  permissions: ["customers.read"],
  password_changed_at: null,
  recent_until: "2026-12-07T15:15:00Z",
  source: "local",
  directory_group: null,
  must_choose_password: true,
  temporary_set_by: "Sam Ortiz",
};

export const json = (body: unknown, status = 200): Response => new Response(JSON.stringify(body), { status });
