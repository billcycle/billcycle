// SPDX-License-Identifier: Apache-2.0
// The setup page's call that is not the session's own. The session store makes those (stores/adminSession.ts): how
// setup stands, and the first Admin, who is signed in at once.

import { call } from "@/api/http";

// SetupPasswordCheck is whether a password being chosen for the first Admin is a common one, which only the server can
// say (api/v1/admin/setup, passwordCheckResponse).
export interface SetupPasswordCheck {
  is_common: boolean;
}

export function checkSetupPassword(password: string, signal?: AbortSignal): Promise<SetupPasswordCheck> {
  return call<SetupPasswordCheck>("POST", "/admin/setup/checks", { password }, signal);
}
