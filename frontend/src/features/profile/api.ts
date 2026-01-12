// SPDX-License-Identifier: Apache-2.0
// The calls your profile makes, with what they answer (api/v1/admin/profile).

import { call } from "@/api/http";
import type { Role } from "@/stores/adminSession";

// Profile is the person signed in, as a change to their details answers (profileResponse).
export interface Profile {
  id: number;
  username: string;
  name: string;
  email: string;
  role: Role;
}

// Device is the kind of browser a session is in, as the API tells them apart.
export type Device = "computer" | "phone" | "tablet";

// Session is a browser somebody is signed in on (SessionResponse).
export interface Session {
  id: number;
  created_at: string;
  last_seen_at: string;
  ip_address: string;
  device: Device;
  // current is the browser the page is open in.
  current: boolean;
}

export function updateProfile(name: string, email: string): Promise<Profile> {
  return call<Profile>("PATCH", "/admin/profile", { name, email });
}

// changePassword answers the sessions it signed out of, everywhere but here.
export async function changePassword(current: string, next: string): Promise<Session[]> {
  const body = await call<{ signed_out: Session[] }>("PUT", "/admin/profile/password", {
    current_password: current,
    new_password: next,
  });
  return body.signed_out;
}

export async function getSessions(signal?: AbortSignal): Promise<Session[]> {
  return (await call<{ items: Session[] }>("GET", "/admin/profile/sessions", undefined, signal)).items;
}

export function endSession(id: number): Promise<void> {
  return call<void>("DELETE", `/admin/profile/sessions/${id}`);
}

// endOtherSessions answers how many it signed out of.
export async function endOtherSessions(): Promise<number> {
  return (await call<{ signed_out: number }>("DELETE", "/admin/profile/sessions")).signed_out;
}
