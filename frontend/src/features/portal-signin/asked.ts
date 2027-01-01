// SPDX-License-Identifier: Apache-2.0
// The mark the sign-in page leaves in the browser as it asks for a link: the address, and until when a link asked for
// then works. The page a link opens signs in at once where its own address's mark is, as the person who asked is the
// one who opened it, and anywhere else says whom the link is for first (PortalLinkView). A browser that keeps nothing,
// as private browsing can refuse to, has no mark, and is asked to press Sign in.

import { app } from "@/content/app";

interface Mark {
  email: string;
  until: number;
}

// folded is an address as the server compares it: its case tells nobody apart.
const folded = (email: string): string => email.trim().toLowerCase();

function mark(): Mark | null {
  try {
    return JSON.parse(localStorage.getItem(app.linkAskedKey) ?? "null") as Mark | null;
  } catch {
    return null;
  }
}

// noteAsked leaves the mark for a link asked for now to email, which works for minutes, in place of any before it.
export function noteAsked(email: string, minutes: number): void {
  try {
    localStorage.setItem(
      app.linkAskedKey,
      JSON.stringify({ email: folded(email), until: Date.now() + minutes * 60_000 } satisfies Mark),
    );
  } catch {
    // Not kept: the link's page asks for a press.
  }
}

// wasAsked is whether a link to email was asked for in this browser within the time one works. It uses the mark up, so
// that asking once vouches for one link; a mark for another address stays, for the link that is still to come.
export function wasAsked(email: string): boolean {
  const kept = mark();
  if (kept?.email !== folded(email)) {
    return false;
  }
  localStorage.removeItem(app.linkAskedKey);
  return Date.now() < kept.until;
}
