// SPDX-License-Identifier: Apache-2.0
// How an invoice says it can be paid, word for word as the PDF says it: the sheet prints it, and Settings › Invoices &
// quotes shows it as an invoice sent now would say it.

import type { SentPaying } from "@/features/invoices/api";
import { t } from "@/i18n";
import { feeTerms } from "@/utils/fees";
import { either } from "@/utils/ways";
import { sentences } from "@/utils/lists";

// Checks are where a check goes: to the business's address, made out to the name given (its legal name, else its own),
// "" before it has one, when it goes to the address alone; no address, and no check is asked for.
export interface Checks {
  address: string;
  to: string;
}

// payingNote is how to pay: online at the portal's address, by the ways p says it can be, a card and PayPal each naming
// the fee it costs while it costs one, and a bank account then saying it costs nothing; then by check, while the
// business has an address. It is said in locale, its fees in currency. Empty, there is nothing to say. An
// invoice sent before PayPal was named has neither PayPal nor its fee, and says what it did. One with checks turned off
// for it (online_only) says nothing of one beside a way online.
export function payingNote(p: SentPaying | null, checks: Checks, currency: string, locale: string): string {
  const said: string[] = [];
  if (p && p.methods.length > 0) {
    const terms = (percent = 0, fixed = 0) =>
      percent > 0 || fixed > 0 ? feeTerms(percent, fixed, currency, locale) : "";
    const fee = terms(p.fee_percent, p.fee_fixed);
    const palFee = terms(p.paypal_fee_percent, p.paypal_fee_fixed);
    const ways = p.methods.map((m) => {
      if (m === "card" && fee) {
        return t("invoices.sheet.byCardFee", { fee }, { locale });
      }
      if (m === "paypal" && palFee) {
        return t("invoices.sheet.byPayPalFee", { fee: palFee }, { locale });
      }
      if (m === "bank_account" && (fee || palFee)) {
        return t("invoices.sheet.byBankNoFee", {}, { locale });
      }
      return t(`invoices.sheet.way.${m}`, {}, { locale });
    });
    said.push(t("invoices.sheet.payOnline", { site: p.site, ways: either(ways, locale) }, { locale }));
  }
  if (checks.address && !(said.length > 0 && p?.online_only)) {
    said.push(
      checks.to
        ? t("invoices.sheet.byCheck", { name: checks.to }, { locale })
        : t("invoices.sheet.byCheckNoName", {}, { locale }),
    );
  }
  return sentences(said);
}
