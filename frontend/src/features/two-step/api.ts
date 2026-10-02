// SPDX-License-Identifier: Apache-2.0
// The calls that set two-step sign-in up and make backup codes, with what they answer (api/v1/admin/session). Finishing
// a set-up lets a session in, so that call is the session store's own (finishTwoStep).

import { call } from "@/api/http";

// SetUp is two-step sign-in being set up (setUpResponse): the key for the authenticator app, in groups of four, and the
// QR code that holds it, as SVG; the ten backup codes that work once it is finished, shown this once; and the set-up,
// sealed, which the server keeps nothing of, for the page to send back with the code the app shows.
export interface SetUp {
  key: string;
  qr_code: string;
  backup_codes: string[];
  set_up: string;
}

// beginTwoStep makes a new key and backup codes. Nothing changes until the set-up is finished: whatever was set up
// before goes on working.
export function beginTwoStep(): Promise<SetUp> {
  return call<SetUp>("POST", "/admin/two-step/setups");
}

// newBackupCodes makes ten new backup codes, which end the ones before.
export async function newBackupCodes(): Promise<string[]> {
  return (await call<{ backup_codes: string[] }>("POST", "/admin/two-step/backup-codes")).backup_codes;
}
