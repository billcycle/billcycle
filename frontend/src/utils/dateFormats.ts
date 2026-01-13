// SPDX-License-Identifier: Apache-2.0
// The ways English can write a date, by the names Settings › General keeps them under (services/settings' DateFormats).
// Documents and emails in English write their dates the way chosen; every other language writes them its own way.

export const DATE_FORMATS = ["month_day_year", "day_month_year", "numeric", "iso"] as const;
export type DateFormat = (typeof DATE_FORMATS)[number];

// writeDate is a day written the way given: "Dec 7, 2026", "7 Dec 2026", "12/07/2026" or "2026-12-07". The day is the
// one d falls on in the browser's time zone. The month's short name is America's in both the first two ways ("Sep",
// where Britain now writes "Sept"), so the two differ only in their order.
export function writeDate(format: string, d: Date): string {
  const month = new Intl.DateTimeFormat("en-US", { month: "short" }).format(d);
  const two = (n: number) => String(n).padStart(2, "0");
  switch (format) {
    case "day_month_year":
      return `${d.getDate()} ${month} ${d.getFullYear()}`;
    case "numeric":
      return `${two(d.getMonth() + 1)}/${two(d.getDate())}/${d.getFullYear()}`;
    case "iso":
      return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
    default:
      return `${month} ${d.getDate()}, ${d.getFullYear()}`;
  }
}
