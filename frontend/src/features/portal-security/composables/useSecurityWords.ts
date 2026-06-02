// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { PortalDevice } from "@/features/portal-security/api";
import { dayAndTime, timeOfDay } from "@/utils/dates";

// The words Signing in writes of when and of devices.
export function useSecurityWords() {
  const { t, te } = useI18n();

  // moment is a moment as a sentence puts it after "signed in" or "set": "today at 9:02 AM", "yesterday at 4:05 PM", and
  // before that the day and time, "Dec 4, 7:12 PM".
  function moment(iso: string, now = new Date()): string {
    const d = new Date(iso);
    const days = Math.round((dayOf(now) - dayOf(d)) / 86_400_000);
    if (days === 0) {
      return t("portalSecurity.todayAt", { time: timeOfDay(iso) });
    }
    if (days === 1) {
      return t("portalSecurity.yesterdayAt", { time: timeOfDay(iso) });
    }
    return dayAndTime(iso, now);
  }

  // deviceName is a device as its browser says it is: "Safari on an iPhone"; the browser alone when the system is not
  // said; "A browser on Windows" when the browser is not; and with neither, what kind of device it is.
  function deviceName(d: Pick<PortalDevice, "browser" | "system" | "device">): string {
    const key = `portalSecurity.systems.${d.system}`;
    const system = d.system && te(key) ? t(key) : "";
    if (system) {
      return t("portalSecurity.agent", { browser: d.browser || t("portalSecurity.aBrowser"), system });
    }
    return d.browser || t(`devices.${d.device}`);
  }

  // deviceIcon draws a phone, a tablet, or a computer: a laptop, as a Mac or a Chromebook is, or a desktop.
  function deviceIcon(d: PortalDevice): string {
    if (d.device !== "computer") {
      return `bi-${d.device}`;
    }
    return d.system === "windows" || d.system === "linux" ? "bi-pc-display" : "bi-laptop";
  }

  return { moment, deviceName, deviceIcon };
}

// dayOf is the start of a moment's day, where the browser is.
function dayOf(d: Date): number {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
}
