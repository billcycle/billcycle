// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef } from "vue";

import { useLengthWords } from "@/composables/useLengthWords";
import { useAdminSessionStore } from "@/stores/adminSession";

// StaffLengths are, in words, how long staff sign-in's times are: a session left unused, a session at the most, a
// password typed lately, and a temporary password ("an hour", "12 hours", "15 minutes", "24 hours").
export interface StaffLengths {
  idleFor: ComputedRef<string>;
  sessionFor: ComputedRef<string>;
  recentFor: ComputedRef<string>;
  temporaryFor: ComputedRef<string>;
}

// useStaffLengths are the lengths in the session's rules, as the server last said them, for the pages that say them:
// Settings › Staff sign-in sets the first two, and the server keeps the others fixed. Its lengths are hours at the
// most, so a day is said as "24 hours"; and they are said in sentences, so one hour is "an hour".
export function useStaffLengths(): StaffLengths {
  const session = useAdminSessionStore();
  const words = useLengthWords("hours", { inSentence: true });
  const said = (minutes: number): string => words(`${minutes}m`);
  return {
    idleFor: computed(() => said(session.rules.idle_minutes)),
    sessionFor: computed(() => said(session.rules.session_minutes)),
    recentFor: computed(() => said(session.rules.recent_minutes)),
    temporaryFor: computed(() => said(session.rules.temporary_minutes)),
  };
}
