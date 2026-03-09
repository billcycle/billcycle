// SPDX-License-Identifier: Apache-2.0
import { call } from "@/api/http";
import type { Standing } from "@/features/invoices/api";
import type { Owed } from "@/stores/overdue";

// CustomerHit is a customer as the search box shows one (customerHit): their name, their contact and email to tell two
// alike apart, whether they are archived (only one opened lately can be), and what they owe in each currency, empty
// when nothing.
export interface CustomerHit {
  slug: string;
  name: string;
  contact: string;
  email: string;
  archived: boolean;
  owed: Owed[];
}

// CustomerRef names the customer an invoice is to, or whose invoices a search found every one of (customerRef).
export interface CustomerRef {
  slug: string;
  name: string;
}

// InvoiceHit is an invoice as the box shows one (invoiceHit): its number, empty on a draft, which has none yet; where it
// stands on the business's day; whether a draft is waiting to be sent at a time chosen; what it is for and who it is
// to; its total in its currency's minor units; and the day it is due.
export interface InvoiceHit {
  id: number;
  number: string;
  status: Standing;
  scheduled: boolean;
  title: string;
  customer: CustomerRef;
  currency: string;
  total: number;
  due_on: string;
}

// Found is what a search found (searchResponse): the best few customers and invoices, how many there are of each in
// all, the customer whose invoices the invoices found are every one of, and, when nothing was found, the customer whose
// name is nearest what was typed.
export interface Found {
  customers: { total: number; items: CustomerHit[] };
  invoices: { total: number; items: InvoiceHit[]; of: CustomerRef | null };
  suggestion: CustomerHit | null;
}

// Opened is a record opened lately as it is now (openedItem): kind says which of the two is set.
export interface Opened {
  kind: "customer" | "invoice";
  customer: CustomerHit | null;
  invoice: InvoiceHit | null;
}

// search finds what q names. signal lets a search typed past be called off.
export function search(q: string, signal?: AbortSignal): Promise<Found> {
  return call<Found>("GET", `/admin/search?${new URLSearchParams({ q })}`, undefined, signal);
}

// opened says what each record opened lately is now, in the order asked, leaving out any that has gone.
export async function opened(refs: string[]): Promise<Opened[]> {
  const query = new URLSearchParams(refs.map((r) => ["r", r]));
  return (await call<{ items: Opened[] }>("GET", `/admin/search/opened?${query}`)).items;
}
