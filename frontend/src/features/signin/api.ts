// SPDX-License-Identifier: Apache-2.0
// The calls the sign-in pages make that are not the session's own (stores/adminSession.ts makes those).

import { call } from "@/api/http";

// FirstPasswordCheck is what the server says of a password being chosen in place of a temporary one, on the rules only
// it can check (api/v1/admin/session, firstPasswordCheckResponse).
export interface FirstPasswordCheck {
  is_temporary: boolean;
  is_common: boolean;
}

export function checkFirstPassword(password: string, signal?: AbortSignal): Promise<FirstPasswordCheck> {
  return call<FirstPasswordCheck>("POST", "/admin/first-password/checks", { password }, signal);
}
