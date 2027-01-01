// SPDX-License-Identifier: Apache-2.0
// The portal's People (api/v1/portal/people): who signs in for the customer, what each can do and what each gets by
// email, which its account owners change. Each change answers with the person as the page then lists them.

import { call } from "@/api/http";
import type { MemberRole } from "@/features/customers/api";

// Elsewhere is what the page says of the other customers of the business a person signs in for with the same sign-in,
// without naming them: none (""), some at each of which they pay, as a bookkeeper does, or some at which they do
// anything else.
export type Elsewhere = "" | "pays" | "signs_in";

// PortalPerson is one of the customer's people as the page lists them (personResponse), by the ID of the person, which
// Edit names: their name, empty for one known only by their address; their address and firm; what they can do, whether
// they are the contact and whether they are the person signed in (you), who have no Edit; whether they can sign in at
// all; what they get by email; and when they last came, null for never. elsewhere is whether they sign in for other
// customers too, and name_fixed a name that is not the customer's to change: the contact's, or that of somebody who
// belongs to another customer too.
//
// Somebody an account owner added is what the owner typed until they come (visited_at): the name given them, or none,
// with no firm, no other customers and a name that can be changed, whoever they turn out to be.
export interface PortalPerson {
  id: number;
  name: string;
  email: string;
  firm: string;
  role: MemberRole;
  contact: boolean;
  you: boolean;
  signs_in: boolean;
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
  visited_at: string | null;
  elsewhere: Elsewhere;
  name_fixed: boolean;
}

// PortalPersonForm is a person as Add someone and Edit send them (personRequest): the address is read only when they
// are added.
export interface PortalPersonForm {
  name: string;
  email: string;
  role: MemberRole;
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
}

const personPath = (id: number): string => `/portal/people/${encodeURIComponent(String(id))}`;

// getPeople is the customer's people, the contact first, then by name.
export function getPeople(signal?: AbortSignal): Promise<{ items: PortalPerson[] }> {
  return call<{ items: PortalPerson[] }>("GET", "/portal/people", undefined, signal);
}

// addPerson adds a person to the customer's people, or the customer to the sign-in of somebody who has one already,
// and invites them when they can sign in.
export function addPerson(form: PortalPersonForm): Promise<PortalPerson> {
  return call<PortalPerson>("POST", "/portal/people", form);
}

// changePerson changes what the person with the ID given is at the customer.
export function changePerson(id: number, form: PortalPersonForm): Promise<PortalPerson> {
  return call<PortalPerson>("PUT", personPath(id), form);
}

// removePerson takes the person with the ID given off the customer's people, which signs them out of it.
export function removePerson(id: number): Promise<void> {
  return call<void>("DELETE", personPath(id));
}
