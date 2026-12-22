// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { inRow } from "@/utils/lists";

// useDayList returns dayList, which writes days in a list as the drawing does, such as the days after the due date that
// reminders go: "3, 7 and 14", with no comma before the last, where the language's own list (Intl.ListFormat) writes
// "3, 7, and 14". Two are "3 and 7", one is itself, and none is nothing.
export function useDayList(): (days: string[]) => string {
  const { t } = useI18n();
  return (days: string[]): string => {
    if (days.length < 2) {
      return days[0] ?? "";
    }
    return t("dayList.many", { list: inRow(days.slice(0, -1)), last: days.at(-1) });
  };
}
