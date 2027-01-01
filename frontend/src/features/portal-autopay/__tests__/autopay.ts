// SPDX-License-Identifier: Apache-2.0
// Autopay as the portal reads it, for the tests of the pages that show it: Dana's, off with nothing saved, and on with
// her Visa, on the day each invoice is issued, Fjord Works charging a 3% card fee, emailing three days before each
// charge, and trying a declined one again 3, 7 and 14 days later, emailing each time.

import type { Autopay } from "@/features/portal-autopay/api";
import type { SavedMethod } from "@/features/portal-pay/api";

export const visa: SavedMethod = {
  id: 3,
  method: "card",
  brand: "visa",
  bank: "",
  last4: "4242",
  exp_month: 12,
  exp_year: 2030,
  email: "",
  saved_at: "2026-12-01T15:00:00Z",
};

// said is what Dana agrees to for autopay to charge what, when, with the card fee unless it is a bank account.
export const said = (what: string, when: string, fee = true): string =>
  `You let Fjord Works charge ${what} for each of your subscription invoices ${when}. You can turn this off at any time in the portal.` +
  (fee ? "\n\nA 3% card fee is added to each card payment. A bank account has none." : "");

const issued = "on the day it is issued";
const due = "on its due date";

export const autopayOff: Autopay = {
  status: "off",
  method: null,
  charge_on: "issued",
  fixed: false,
  agreement: null,
  methods: [],
  ready: true,
  provider: "dev",
  publishable_key: "",
  currency: "USD",
  kinds: ["card", "bank_account"],
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 0, fixed: 0 },
  fees_off: false,
  words: {
    card: { issued: said("this card", issued), due: said("this card", due) },
    bank_account: { issued: said("this bank account", issued, false), due: said("this bank account", due, false) },
    either: { issued: said("this card or bank account", issued), due: said("this card or bank account", due) },
  },
  email_before: 3,
  retries: [3, 7, 14],
  email_failed: true,
  gave_up: "",
  left_out: "",
};

export const autopayOn: Autopay = {
  ...autopayOff,
  status: "on",
  method: visa,
  methods: [visa],
  agreement: {
    words: said("Visa ••4242", issued),
    method: "Visa ••4242",
    charge_on: "issued",
    agreed_by: "Dana Whitlock",
    how: "portal",
    agreed_at: "2026-12-02T15:00:00Z",
  },
  words: { ...autopayOff.words, "3": { issued: said("Visa ••4242", issued), due: said("Visa ••4242", due) } },
};
