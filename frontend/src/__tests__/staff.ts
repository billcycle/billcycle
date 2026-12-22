// SPDX-License-Identifier: Apache-2.0
// People for the tests of admin, as the API sends them.

import type { Staff, TwoStep } from "@/stores/adminSession";

// off is two-step sign-in while it is off, as BillCycle starts.
export const off: TwoStep = { on: false, since: null, by: "", set_up: false, backup_codes_left: 0, needs: "" };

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
  time_zone: "",
  language: "",
  must_choose_password: false,
  two_step: off,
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
  time_zone: "",
  language: "",
  must_choose_password: true,
  temporary_set_by: "Sam Ortiz",
  two_step: off,
};

export const json = (body: unknown, status = 200): Response => new Response(JSON.stringify(body), { status });
