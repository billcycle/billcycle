// SPDX-License-Identifier: Apache-2.0
// The calls the sign-in pages make that are not the session's own (stores/adminSession.ts makes those).

import { call } from "@/api/http";
import type { Role } from "@/stores/adminSession";

// FirstPasswordCheck is what the server says of a password being chosen in place of a temporary one, on the rules only
// it can check (api/v1/admin/session, firstPasswordCheckResponse).
export interface FirstPasswordCheck {
  is_temporary: boolean;
  is_common: boolean;
}

export function checkFirstPassword(password: string, signal?: AbortSignal): Promise<FirstPasswordCheck> {
  return call<FirstPasswordCheck>("POST", "/admin/first-password/checks", { password }, signal);
}

// ResetRequested is the answer to a reset link asked for, which is the same whether one was sent or not: how long a link
// works, for the page to say, and, while the directory is on, that it is, for the page to say also where a directory
// password is changed (resetRequestedResponse).
export interface ResetRequested {
  minutes: number;
  directory?: boolean;
}

export function requestReset(username: string): Promise<ResetRequested> {
  return call<ResetRequested>("POST", "/admin/password-resets", { username });
}

// ResetCheck is whose password a reset link chooses, until when the link works, the rules the new one is held to (the
// fewest characters, and whether a common one is refused), and whether the password typed so far is a common one
// (resetCheckResponse).
export interface ResetCheck {
  name: string;
  username: string;
  role: Role;
  expires_at: string;
  password_length: number;
  refuse_common: boolean;
  is_common: boolean;
}

// checkReset reads a reset link, by the token after the "#" in its address, and checks the password typed so far. It
// changes nothing: the link still works after.
export function checkReset(token: string, password: string, signal?: AbortSignal): Promise<ResetCheck> {
  return call<ResetCheck>("POST", "/admin/password-resets/checks", { token, password }, signal);
}

// ResetDone is the username a password was chosen for, for the sign-in page to fill in (resetDoneResponse).
export interface ResetDone {
  username: string;
}

// confirmReset chooses the new password with a reset link, which then works no more.
export function confirmReset(token: string, password: string): Promise<ResetDone> {
  return call<ResetDone>("POST", "/admin/password-resets/confirmations", { token, password });
}
