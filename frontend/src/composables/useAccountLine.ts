// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Account } from "@/stores/portalSession";
import { money } from "@/utils/money";

// useAccountLine says where one of the customers a person signs in for stands, as Choose an account and the switcher
// say it under each name: nothing to pay; what is due, with how many invoices are late; what is due while a bank
// payment clears towards it; or what is due. Lateness comes first, as it is what needs a look. What is owed in several
// currencies is said in each, the customer's own first, as nothing is converted.
export function useAccountLine(): (account: Account) => string {
  const { t, locale } = useI18n();
  return (a) => {
    if (a.owed.length === 0) {
      return t("portal.standing.nothing");
    }
    const amount = new Intl.ListFormat(locale.value, { type: "conjunction" }).format(
      a.owed.map((o) => money(o.total, o.currency, locale.value)),
    );
    if (a.overdue > 0) {
      return t("portal.standing.overdue", { amount, n: a.overdue });
    }
    return t(a.clearing ? "portal.standing.clearing" : "portal.standing.due", { amount });
  };
}
