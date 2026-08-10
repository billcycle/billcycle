// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import type { On } from "@/features/time/api";

// useTimeWords says time as the Time page does: in hours, "18.5 h", or as a number of them, "18.5"; a share of it,
// "70"; what it is on below its project, its task or its milestone, or its note when it has neither; and that line with
// "not billable" after it when its time is not.
export function useTimeWords() {
  const { t } = useI18n();
  const words = useProjectWords();

  const pct = (part: number, all: number): number => (all ? Math.round((part / all) * 100) : 0);

  // part is the task or milestone time is on, by name, or "".
  const part = (on: On): string => on.task?.name ?? on.milestone?.name ?? "";

  // line is a row's or an entry's second line: "Patient sign-in and forms", "Data import · not billable", "not
  // billable" for time with nothing more to say of it.
  function line(on: On, note: string, billable: boolean): string {
    const said = part(on) || note;
    if (billable) {
      return said;
    }
    return said ? t("time.notBillableLine", { line: said }) : t("time.notBillable");
  }

  return { hours: words.hours, qty: words.qty, pct, part, line };
}
