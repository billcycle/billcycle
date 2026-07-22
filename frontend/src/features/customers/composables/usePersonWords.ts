// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { useDayList } from "@/composables/useDayList";

// Gets is what one of a customer's people gets by email: whether the customer's invoices go to their address, and
// their own switches.
export interface Gets {
  invoices: boolean;
  receipts: boolean;
  quotes: boolean;
  reminders: boolean;
}

// Named is a person as the lists name them: by their name, empty for one known only by their address.
interface Named {
  name: string;
  email: string;
}

// usePersonWords writes a customer's people as the People lists write them, staff's tab and the portal's page, and as
// the portal's Emails lists everyone else.
export function usePersonWords() {
  const { t } = useI18n();
  const list = useDayList();

  // named is a person by their name, or by their address when they have none of their own.
  const named = (p: Named): string => p.name || p.email;
  // first is what a sentence calls them once their whole name has been said: their first name, without a title before
  // it, so that "Dr. Nora Fields" is Nora.
  const first = (p: Named): string =>
    named(p)
      .replace(/^\S+\.\s+/, "")
      .split(/\s+/)[0]!;
  // gets is what they get by email, as one list that starts with a capital, as drawn: "Invoices, receipts, quotes and
  // reminders", or Nothing.
  function gets(p: Gets): string {
    const on = (["invoices", "receipts", "quotes", "reminders"] as const).filter((g) => p[g]);
    const said = list(on.map((g) => t(`customers.people.emails.${g}`)));
    return said ? said.charAt(0).toUpperCase() + said.slice(1) : t("customers.people.getsNothing");
  }

  return { named, first, gets };
}
