// SPDX-License-Identifier: Apache-2.0
// The ways English can write a date, by the names Settings › General keeps them under (services/settings' DateFormats).
// Documents and emails in English write their dates the way chosen; every other language writes them its own way.

export const DATE_FORMATS = ["month_day_year", "day_month_year", "numeric", "iso"] as const;
export type DateFormat = (typeof DATE_FORMATS)[number];

// writeDate is a day the server sends as a date alone ("2026-12-07") written the way given: "Dec 7, 2026", "7 Dec 2026",
// "12/07/2026" or "2026-12-07". The month's short name is America's in both the first two ways ("Sep", where Britain now
// writes "Sept"), so the two differ only in their order.
export function writeDate(format: string, day: string): string {
  const [year = "", month = "", date = ""] = day.split("-");
  const name = new Intl.DateTimeFormat("en-US", { month: "short", timeZone: "UTC" }).format(new Date(`${day}T00:00Z`));
  switch (format) {
    case "day_month_year":
      return `${Number(date)} ${name} ${year}`;
    case "numeric":
      return `${month}/${date}/${year}`;
    case "iso":
      return day;
    default:
      return `${name} ${Number(date)}, ${year}`;
  }
}
