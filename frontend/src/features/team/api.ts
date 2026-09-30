// SPDX-License-Identifier: Apache-2.0
// The calls Team and Roles make, with what they answer (api/v1/admin/team).

import { call } from "@/api/http";
import type { Permission, Role } from "@/stores/adminSession";

// Temporary is a temporary password an Admin set, which its holder has not yet replaced (TemporaryResponse).
export interface Temporary {
  // Who set it; empty when it was set on the server.
  set_by: string;
  set_at: string | null;
  expires_at: string | null;
  // When it was signed in with: it works once.
  used_at: string | null;
}

// Member is somebody on the team (MemberResponse).
export interface Member {
  id: number;
  username: string;
  name: string;
  email: string;
  // "" for a directory account in none of the groups that give a role.
  role: Role | "";
  // How they sign in, and the DN of the group that gave a directory account its role: null for a local account, and
  // for a directory account in none of the groups.
  source: "local" | "directory";
  directory_group: string | null;
  disabled: boolean;
  locked_until: string | null;
  temporary?: Temporary | null;
  // Whether they have set two-step sign-in up, which Team shows while it is on.
  two_step: boolean;
  last_sign_in_at: string | null;
  created_at: string;
}

// WithTemporary is a member given a temporary password, which is shown this once (withTemporaryResponse).
export interface WithTemporary {
  member: Member;
  temporary_password: string;
  // How many browsers they were signed out of.
  signed_out: number;
}

// The areas the permissions are grouped in, by the names the API gives them.
export type Area = "customers" | "documents" | "money" | "work" | "records" | "settings";

// Roles is what each role may do, and the areas that group what may be done (rolesResponse); and how people join from
// the directory (joiningResponse): whether it is on, and each group that gives a role, by its DN, in the order Settings ›
// Staff sign-in lists them.
export interface Roles {
  roles: { role: Role; permissions: Permission[] }[];
  areas: { area: Area; permissions: Permission[] }[];
  directory: { on: boolean; groups: { dn: string; role: Role }[] };
}

// NewMember is somebody being added.
export interface NewMember {
  name: string;
  username: string;
  email: string;
  role: Role;
}

export async function getTeam(signal?: AbortSignal): Promise<Member[]> {
  return (await call<{ items: Member[] }>("GET", "/admin/team", undefined, signal)).items;
}

export function getRoles(signal?: AbortSignal): Promise<Roles> {
  return call<Roles>("GET", "/admin/roles", undefined, signal);
}

export function addMember(member: NewMember): Promise<WithTemporary> {
  return call<WithTemporary>("POST", "/admin/team", member);
}

export function setRole(id: number, role: Role): Promise<Member> {
  return call<Member>("PATCH", `/admin/team/${id}`, { role });
}

export function setDisabled(id: number, disabled: boolean): Promise<Member> {
  return call<Member>("PATCH", `/admin/team/${id}`, { disabled });
}

export function unlock(id: number): Promise<Member> {
  return call<Member>("DELETE", `/admin/team/${id}/lock`);
}

export function setTemporaryPassword(id: number): Promise<WithTemporary> {
  return call<WithTemporary>("POST", `/admin/team/${id}/temporary-password`);
}

// ResetSent is a reset link emailed to somebody: who they are now, the address it went to, and how long it works
// (resetSentResponse). Their password works until they use it.
export interface ResetSent {
  member: Member;
  sent_to: string;
  minutes: number;
}

export function sendReset(id: number): Promise<ResetSent> {
  return call<ResetSent>("POST", `/admin/team/${id}/password-resets`);
}

// TwoStepReset is somebody whose two-step sign-in was reset, and how many browsers they were signed out of
// (twoStepResetResponse). They set it up again at their next sign-in.
export interface TwoStepReset {
  member: Member;
  signed_out: number;
}

export function resetTwoStep(id: number): Promise<TwoStepReset> {
  return call<TwoStepReset>("DELETE", `/admin/team/${id}/two-step`);
}
