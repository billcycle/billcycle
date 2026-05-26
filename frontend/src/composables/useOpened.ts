// SPDX-License-Identifier: Apache-2.0
import { app } from "@/content/app";
import { useAdminSessionStore } from "@/stores/adminSession";

// KEPT is how many records opened lately are kept: twice the four the search box shows, so that when some have gone
// since (a customer renamed, a draft deleted) there are still four to show.
const KEPT = 8;

// useOpened is what the person signed in opened lately in admin, which the search box lists with nothing typed: the
// customers, invoices and quotes whose pages they last opened, the latest first. They are kept in this browser, as the
// drawing's notes say, for each member of staff apart, and only as references (customer:<slug>, invoice:<id>,
// quote:<number>), so that what the box shows is what the server says each one is now. An invoice is kept by its ID rather than its number, so
// that a draft opened, and sent since, is shown as sent. A browser that keeps nothing (private browsing can refuse)
// lists nothing opened lately, and nothing else changes.
export function useOpened() {
  const session = useAdminSessionStore();
  const key = (): string => `${app.openedKey}-${session.me?.id ?? 0}`;

  // read is what was opened lately, the latest first: nothing when nothing was kept, or what was kept is not a list.
  function read(): string[] {
    try {
      const kept: unknown = JSON.parse(localStorage.getItem(key()) ?? "[]");
      return Array.isArray(kept) ? kept.filter((r): r is string => typeof r === "string").slice(0, KEPT) : [];
    } catch {
      return [];
    }
  }

  // note puts ref first among what was opened lately, and takes it out of wherever it was further down.
  function note(ref: string): void {
    if (!session.me) {
      return;
    }
    try {
      localStorage.setItem(key(), JSON.stringify([ref, ...read().filter((r) => r !== ref)].slice(0, KEPT)));
    } catch {
      // Not kept: the box lists what it had.
    }
  }

  return { read, note };
}
