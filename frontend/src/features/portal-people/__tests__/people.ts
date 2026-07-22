// SPDX-License-Identifier: Apache-2.0
// Harbor & Pine Dental's people as the portal's People lists them to Dana Whitlock, its contact and account owner, as
// the drawing has them, on the drawing's day, December 6, 2026: Dr. Nora Fields, who approves quotes; Jamie Cole of Cole
// Bookkeeping, who pays its invoices and those of other customers with the same sign-in; and the front desk, which gets
// copies by email alone.

import type { PortalPerson } from "@/features/portal-people/api";

const at = (month: number, day: number, hour: number, minute: number) =>
  new Date(2026, month, day, hour, minute).toISOString();

export const dana: PortalPerson = {
  id: 1,
  name: "Dana Whitlock",
  email: "office@harborpine.example",
  firm: "",
  role: "owner",
  contact: true,
  you: true,
  signs_in: true,
  invoices: true,
  receipts: true,
  quotes: true,
  reminders: true,
  visited_at: at(11, 6, 9, 2),
  elsewhere: "",
  name_fixed: true,
};

export const nora: PortalPerson = {
  ...dana,
  id: 2,
  name: "Dr. Nora Fields",
  email: "nora@harborpine.example",
  role: "quotes",
  contact: false,
  you: false,
  invoices: false,
  receipts: false,
  reminders: false,
  visited_at: at(11, 1, 19, 40),
  name_fixed: false,
};

export const jamie: PortalPerson = {
  ...nora,
  id: 3,
  name: "Jamie Cole",
  email: "jamie.cole@bookkeeping.example",
  firm: "Cole Bookkeeping",
  role: "pays",
  invoices: true,
  receipts: true,
  quotes: false,
  reminders: true,
  visited_at: at(10, 2, 14, 15),
  elsewhere: "pays",
  name_fixed: true,
};

export const frontDesk: PortalPerson = {
  ...nora,
  id: 4,
  name: "Front desk",
  email: "frontdesk@harborpine.example",
  role: "email",
  signs_in: false,
  invoices: true,
  quotes: false,
  visited_at: null,
};

export const harborPeople = (): PortalPerson[] => [dana, nora, jamie, frontDesk].map((p) => ({ ...p }));
