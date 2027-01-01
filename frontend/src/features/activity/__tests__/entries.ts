// SPDX-License-Identifier: Apache-2.0
// Entries for the tests of Activity, as the API sends them.

import type { Area, Entry } from "@/features/activity/api";

// at is a local time on a day of December 2026, as the server would send it, so that the days and times read the same
// in every time zone.
export const at = (day: number, hour: number, minute: number): string =>
  new Date(2026, 11, day, hour, minute).toISOString();

const AREAS: Record<string, Area> = {
  staff: "sign_ins",
  settings: "settings",
  mail: "settings",
  customers: "customers",
  products: "products",
  invoices: "invoices",
  payments: "payments",
  subscriptions: "subscriptions",
  credit_notes: "credit_notes",
  quotes: "quotes",
};

// entry is an entry by Sam Ortiz, an Admin, at 2:05 PM on Dec 7 from 198.51.100.17, with what more says.
export function entry(id: number, action: string, more: Partial<Entry> = {}): Entry {
  return {
    id,
    occurred_at: at(7, 14, 5),
    actor_kind: "staff",
    actor_name: "Sam Ortiz",
    actor_username: "sortiz",
    actor_role: "admin",
    action,
    area: AREAS[action.split(".")[0]!] ?? "other",
    details: {},
    customer: null,
    product: null,
    invoice: null,
    subscription: null,
    project: null,
    credit_note: null,
    quote: null,
    ip_address: "198.51.100.17",
    ...more,
  };
}

// BillCycle itself, and a customer, as the ones who acted.
export const bySystem: Partial<Entry> = {
  actor_kind: "system",
  actor_name: "BillCycle",
  actor_username: "",
  actor_role: "",
};
export const byJuniper: Partial<Entry> = {
  actor_kind: "customer",
  actor_name: "Juniper Ridge Veterinary",
  actor_username: "",
  actor_role: "",
};

export const harbor = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
export const juniper = { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" };
export const care = { slug: "web-care", name: "Website care" };
