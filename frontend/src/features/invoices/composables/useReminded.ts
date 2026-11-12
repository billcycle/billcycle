// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { usePageToasts } from "@/composables/usePageToasts";
import type { Reminded } from "@/features/invoices/api";

// useReminded says in a toast what reminding several invoices at once came to: how many were sent a reminder, and
// what was passed over, and why. "Sent reminders for 3 invoices. Passed over: 1 left out of reminders and 2 reminded
// today already." Nothing sent is said too, as passing every one over is an answer as well.
export function useReminded() {
  const { t, locale } = useI18n();
  const toasts = usePageToasts();

  return (r: Reminded): void => {
    const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
    const passed = [
      r.left_out ? t("invoices.remindedSeveral.leftOut", { n: count(r.left_out) }) : "",
      r.today ? t("invoices.remindedSeveral.today", { n: count(r.today) }) : "",
      r.not_open ? t("invoices.remindedSeveral.notOpen", { n: count(r.not_open) }) : "",
    ].filter(Boolean);
    const list = new Intl.ListFormat(locale.value, { type: "conjunction" }).format(passed);
    toasts.success(
      t("invoices.remindedSeveral.sent", { n: count(r.sent) }, r.sent),
      passed.length ? t("invoices.remindedSeveral.passedOver", { list }) : undefined,
    );
  };
}
