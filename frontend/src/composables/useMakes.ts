// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef } from "vue";
import type { RouteLocationRaw } from "vue-router";

import { useAdminSessionStore } from "@/stores/adminSession";

// Make is one thing admin makes from anywhere: what it is, its icon, the page that makes it, and the key that makes it
// while the bar's New menu is open, which the search box shows beside it too; the drawing gives a credit note and a time
// entry none. Apart is set on the first of the things the drawing's New menu lists under a rule, after what is made
// from nothing: a credit note is given against what was billed, a payment is recorded, not written, and time is
// logged. menuOnly is set on what the New menu has and the search box's Create list does not, as drawn: a credit note
// and a time entry.
export interface Make {
  id: "invoice" | "quote" | "subscription" | "customer" | "creditNote" | "payment" | "timeEntry";
  icon: string;
  to: RouteLocationRaw;
  key?: string;
  apart?: boolean;
  menuOnly?: boolean;
}

// useMakes is what the person's role may make, in the order the bar's New menu and the search box's Create list it,
// each in its own words: the menu, under its Create heading, says Invoice and Payment, and the box says New invoice and
// Record a payment. The rest of the drawing's join it as each is built.
export function useMakes(): ComputedRef<Make[]> {
  const session = useAdminSessionStore();
  return computed(() => {
    const makes: Make[] = [];
    if (session.can("documents.write")) {
      makes.push({ id: "invoice", icon: "receipt", to: { name: "admin-invoice-new" }, key: "I" });
      makes.push({ id: "quote", icon: "file-earmark-text", to: { name: "admin-quote-new" }, key: "Q" });
    }
    if (session.can("invoices.send")) {
      makes.push({ id: "subscription", icon: "arrow-repeat", to: { name: "admin-subscription-new" }, key: "S" });
    }
    if (session.can("customers.edit")) {
      makes.push({ id: "customer", icon: "person-plus", to: { name: "admin-customer-new" }, key: "C" });
    }
    // What is made from what was billed or paid comes under the rule.
    const written = makes.length;
    if (session.can("invoices.void")) {
      makes.push({
        id: "creditNote",
        icon: "file-earmark-minus",
        to: { name: "admin-credit-note-new" },
        menuOnly: true,
      });
    }
    if (session.can("payments.record")) {
      makes.push({ id: "payment", icon: "cash-coin", to: { name: "admin-payment-new" }, key: "P" });
    }
    // A time entry is added in Time's window, over the week.
    if (session.can("time.log")) {
      makes.push({
        id: "timeEntry",
        icon: "stopwatch",
        to: { name: "admin-time", query: { add: "1" } },
        menuOnly: true,
      });
    }
    if (makes.length > written) {
      makes[written]!.apart = true;
    }
    return makes;
  });
}
