// SPDX-License-Identifier: Apache-2.0
// The calls Activity makes, with what they answer (api/v1/admin/activity).

import { call } from "@/api/http";

// Area is the part of the business an entry is in, which the What filter chooses and the chip beside it names; other
// is an action no area names, which is never offered.
export type Area =
  | "sign_ins"
  | "settings"
  | "quotes"
  | "invoices"
  | "late_fees"
  | "payments"
  | "subscriptions"
  | "autopay"
  | "credit_notes"
  | "customers"
  | "portal"
  | "projects"
  | "products"
  | "other";

// Entry is one thing that happened (entryResponse): who did it, what, and what the words for it need.
export interface Entry {
  id: number;
  occurred_at: string;
  actor_kind: "staff" | "customer" | "system";
  // The name they had when they acted.
  actor_name: string;
  // A member of staff's username and role as they are now; "" for anybody else, or somebody no longer on the team.
  actor_username: string;
  actor_role: string;
  action: string;
  area: Area;
  // What the action's words need, by the names the action gave them, such as a setting's value before and after.
  details: Record<string, unknown>;
  // The customer it concerns, as they are now, or null.
  customer: { slug: string; name: string } | null;
  // The product it is about, as it is now, or null.
  product: { slug: string; name: string } | null;
  // The invoice it is about, as it is now: its number, "" on a draft, and where it stands. Null for none, and for a
  // draft deleted since.
  invoice: { id: number; number: string; status: string } | null;
  // The subscription it is about, as it is now, or null.
  subscription: { id: number; name: string } | null;
  // The project it is about, as it is now, or null.
  project: { id: number; name: string } | null;
  // The credit note it is about, by its number, or null.
  credit_note: { number: string } | null;
  // The quote it is about, by its number, and where it stands now, or null. Null for a draft deleted since.
  quote: { number: string; status: string } | null;
  // Where the request came from; "" for what BillCycle did by itself.
  ip_address: string;
}

export interface EntryPage {
  items: Entry[];
  total: number;
  limit: number;
  offset: number;
}

// The Who filter's values for those who are not people: a username cannot hold an @.
export const WHO_BILLCYCLE = "@billcycle";
export const WHO_CUSTOMERS = "@customers";

// Filter is the page's filters, each left out for none. since is the earliest an entry happened, in ISO.
export interface Filter {
  who?: string;
  area?: string;
  customer?: string;
  q?: string;
  since?: string;
  limit?: number;
  offset?: number;
}

// Choices are what the filters offer: only those who have acted, and only the areas with entries.
export interface Choices {
  people: { username: string; name: string }[];
  billcycle: boolean;
  customers: boolean;
  areas: Area[];
}

export function getActivity(filter: Filter = {}, signal?: AbortSignal): Promise<EntryPage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<EntryPage>("GET", `/admin/activity${qs ? `?${qs}` : ""}`, undefined, signal);
}

// getEntry is one entry, as the page opens it beside the list, whichever page of the list it is on.
export function getEntry(id: number, signal?: AbortSignal): Promise<Entry> {
  return call<Entry>("GET", `/admin/activity/${id}`, undefined, signal);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/activity/choices", undefined, signal);
}
