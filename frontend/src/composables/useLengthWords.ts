// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import { seconds } from "@/utils/durations";

// The units a length is said in, the largest first: a year is 365 days, as the settings count one ("8760h").
const UNITS = [
  ["years", 365 * 24 * 3600],
  ["days", 24 * 3600],
  ["hours", 3600],
  ["minutes", 60],
] as const;

// Unit is a unit a length may be said in.
export type Unit = (typeof UNITS)[number][0];

// LengthOptions are how a length is said. In a sentence, one hour is "an hour": "It works once, within an hour."
// Elsewhere it is "1 hour", as a setting offers it beside "30 minutes" and "4 hours".
export interface LengthOptions {
  inSentence?: boolean;
}

// useLengthWords puts a length of time as the settings write one ("15m", "1h", "720h", "8760h") in words, in the
// largest unit it is whole in: "15 minutes", "1 hour", "30 days", "1 year". It is how Settings › Customer portal offers
// its lengths, and how the portal's pages say how long a sign-in link, a device's sign-in or a link in an email lasts,
// as the settings now have it. A length said in no unit larger than largest keeps to it: Staff sign-in, whose lengths
// are hours at the most, says a day as "24 hours", and its sentences say one hour as "an hour". Text that is not a
// length is said as it is.
export function useLengthWords(
  largest: Unit = "years",
  { inSentence = false }: LengthOptions = {},
): (length: string) => string {
  const { t } = useI18n();
  const units = UNITS.slice(UNITS.findIndex(([unit]) => unit === largest));
  return (length) => {
    const total = seconds(length);
    if (!(total > 0)) {
      return length;
    }
    const [unit, size] = units.find(([, size]) => total % size === 0) ?? ["minutes", 60];
    const n = Math.round(total / size);
    if (inSentence && unit === "hours" && n === 1) {
      return t("lengths.anHour");
    }
    return t(`lengths.${unit}`, { n }, n);
  };
}
