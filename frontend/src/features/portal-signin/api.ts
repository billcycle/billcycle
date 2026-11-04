// SPDX-License-Identifier: Apache-2.0
// The calls the customer's sign-in pages make that are not the session's own (stores/portalSession.ts makes those).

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

// LinkCheck is whom a sign-in link is for (api/v1/portal/session, linkCheckResponse): the person, by name, "" for one
// known only by their address; the address it was sent to; and the customer it opens, unless they are to choose one
// first (choose). asked is whether it was asked for on the sign-in page, rather than sent by staff or as an invitation,
// and signed_in whether this browser is signed in as that person already.
export interface LinkCheck {
  name: string;
  email: string;
  customer: string;
  choose: boolean;
  asked: boolean;
  signed_in: boolean;
}

// checkLink says whom the link with the token after its "#" is for. It uses nothing up: the link still signs in after.
export function checkLink(token: string): Promise<LinkCheck> {
  return call<LinkCheck>("POST", "/portal/sign-in-links/checks", { token });
}
