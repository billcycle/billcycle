// SPDX-License-Identifier: Apache-2.0
// The call the customer's sign-in page makes that is not the session's own (stores/portalSession.ts makes those).

import { call } from "@/api/http";

// LinkAsked is the answer to a sign-in link asked for, which is the same whether one was sent or not: how long a link
// works, for the page to say (api/v1/portal/session, linkAskedResponse).
export interface LinkAsked {
  minutes: number;
}

// askLink emails a link to sign in to the contact with the address, if there is one who may sign in, which keeps the
// device it opens on signed in when remember is ticked.
export function askLink(email: string, remember = false): Promise<LinkAsked> {
  return call<LinkAsked>("POST", "/portal/sign-in-links", { email, remember });
}
