// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Project, Status } from "@/features/projects/api";
import { money } from "@/utils/money";
import { numberTyped, readNumber } from "@/utils/numbers";

// useProjectWords says a project as the pages do: how it is billed, its hours, and where it stands, in the badge's
// tone: under way in green, done in the kit's muted colour, as drawn.
export function useProjectWords() {
  const { t, locale } = useI18n();

  const amount = (minor: number, currency: string): string => money(minor, currency, locale.value);

  // billing is how it is billed: "By the hour, $125.00", "Fixed price, $12,000.00", "Internal, not billed".
  function billing(p: Project): string {
    switch (p.billing) {
      case "hourly":
        return t("projects.billings.hourly", { rate: amount(p.rate, p.currency) });
      case "fixed":
        return t("projects.billings.fixed", { price: amount(p.price, p.currency) });
      default:
        return t("projects.billings.internal");
    }
  }

  // qty is a time kept to the minute as a number of hours, as a table's Hours column writes it and a figure the
  // hours used of a budget, "9.25 of 24 h": "9.25", "3".
  function qty(minutes: number): string {
    return new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 }).format(minutes / 60);
  }

  // hours is a time kept to the minute, written in hours, to the quarter as the drawings write them: "24 h",
  // "7.5 h", "0.25 h".
  function hours(minutes: number): string {
    return t("projects.hours", { n: qty(minutes) });
  }

  const status = (s: Status): string => t(`projects.statuses.${s}`);
  const tone = (s: Status): "ok" | undefined => (s === "active" ? "ok" : undefined);

  return { amount, billing, hours, qty, status, tone };
}

// typedHours is an hours field's minutes: "24" is 1440, "7.5" or "7,5" is 450, and empty is null; undefined is what is
// not a number of hours, which the field refuses. How many hours a budget may be is the server's to say.
export function typedHours(typed: string, locale: string): number | null | undefined {
  if (typed.trim() === "") {
    return null;
  }
  const hours = readNumber(typed, locale);
  return hours === null ? undefined : Math.round(hours * 60);
}

// hoursOf is minutes as a number of hours, to the hundredth: 80 is 1.33.
export const hoursOf = (minutes: number): number => Math.round((minutes / 60) * 100) / 100;

// hoursTyped is minutes as an hours field shows them to be changed, with the reader's decimal mark: "24", "7.5".
export const hoursTyped = (minutes: number | null, locale: string): string =>
  minutes === null ? "" : numberTyped(hoursOf(minutes), 2, locale);
