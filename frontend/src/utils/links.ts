// SPDX-License-Identifier: Apache-2.0
// Where a link may send somebody.

// safeNext is where to go after signing in: the page asked for in the link (?next=), when it is a path on this page's
// own site, and the front page otherwise. Only a path is followed, never another origin somebody put in the link.
export function safeNext(next: unknown): string {
  return typeof next === "string" && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/\\")
    ? next
    : "/";
}
