// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Listed, Owed } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { localDay } from "@/utils/dates";
import { moneyNumber } from "@/utils/money";

// The columns of the export, in their order: who the customer is and where, how they are billed, then the list's own
// columns.
const COLUMNS = [
  "name",
  "contact",
  "email",
  "phone",
  "address1",
  "address2",
  "city",
  "region",
  "postcode",
  "country",
  "currency",
  "terms",
  "since",
  "subscription",
  "autopay",
  "portal",
  "balance",
  "overdue",
  "credit",
] as const;

// useCustomerCsv is customers as the rows of the list's export, under a row naming the columns: each customer's main
// facts, then the list's columns in the list's words. What they owe, of it overdue and their credit are numbers a
// spreadsheet adds up, in their own currency, which a customer's invoices are always sent in; days are as the server
// writes them (2026-12-07), and a country is by its name.
export function useCustomerCsv() {
  const { t } = useI18n();
  const words = useCustomerWords();
  const subscriptions = useSubscriptionWords();
  const autopay = useAutopayWords();

  // own is what a customer owes in their own currency, as a spreadsheet reads it.
  const own = (c: Listed, owed: Owed[]): string =>
    moneyNumber(owed.find((o) => o.currency === c.currency)?.total ?? 0, c.currency);

  // charges is their autopay as the list says it: the card or bank account it charges, Paused or Off.
  const charges = (c: Listed): string =>
    c.autopay.method
      ? autopay.method(c.autopay.method)
      : c.autopay.status !== "off"
        ? t("customers.autopayPaused")
        : t("customers.autopayNone");

  // portal is how far their contact has come into the portal, by the day.
  function portal(c: Listed): string {
    const at = c.portal.at;
    if (at && c.portal.standing === "visited") {
      return t("customers.csv.visited", { day: localDay(at) });
    }
    if (at && c.portal.standing === "invited") {
      return t("customers.csv.invited", { day: localDay(at) });
    }
    return t("customers.portal.never");
  }

  const rows = (customers: Listed[]): string[][] => [
    COLUMNS.map((column) => t(`customers.csv.${column}`)),
    ...customers.map((c) => [
      c.name,
      c.contact,
      c.email,
      c.phone,
      c.address_line1,
      c.address_line2,
      c.city,
      c.region,
      c.postcode,
      words.country(c.country),
      c.currency,
      String(c.terms_days),
      c.since,
      c.subscription
        ? t("customers.csv.subscriptionLine", {
            amount: subscriptions.amount(c.subscription.amount, c.subscription.currency),
            per: subscriptions.per(c.subscription),
            state: words.subscription(c.subscription),
          })
        : "",
      charges(c),
      portal(c),
      own(c, c.owed),
      own(c, c.overdue),
      moneyNumber(c.credit, c.currency),
    ]),
  ];

  // file is the export's name, by the day it was made: "customers-2026-12-07.csv".
  const file = (): string => t("customers.csv.file", { day: localDay(new Date().toISOString()) });

  return { rows, file };
}
