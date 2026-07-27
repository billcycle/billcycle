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

// useLengthWords puts a length of time as the settings write one ("15m", "1h", "720h", "8760h") in words, in the
// largest unit it is whole in: "15 minutes", "1 hour", "30 days", "1 year". It is how Settings › Customer portal offers
// its lengths, and how the portal's pages say how long a sign-in link, a device's sign-in or a link in an email lasts,
// as the settings now have it. Text that is not a length is said as it is.
export function useLengthWords(): (length: string) => string {
  const { t } = useI18n();
  return (length) => {
    const total = seconds(length);
    if (!(total > 0)) {
      return length;
    }
    const [unit, size] = UNITS.find(([, size]) => total % size === 0) ?? ["minutes", 60];
    const n = Math.round(total / size);
    return t(`lengths.${unit}`, { n }, n);
  };
}
