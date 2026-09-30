// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h, nextTick } from "vue";

import { useStaffLengths, type StaffLengths } from "@/composables/useStaffLengths";
import { i18n } from "@/i18n";
import { FIRST_RULES, useAdminSessionStore } from "@/stores/adminSession";

// lengths are the staff lengths as a component that uses them has them, in words.
function lengths(): { said: () => Record<keyof StaffLengths, string>; unmount: () => void } {
  let got: StaffLengths | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useStaffLengths();
        return () => h("p");
      },
    }),
  );
  app.use(i18n).mount(document.createElement("div"));
  const said = () => {
    const { idleFor, sessionFor, recentFor, temporaryFor } = got!;
    return {
      idleFor: idleFor.value,
      sessionFor: sessionFor.value,
      recentFor: recentFor.value,
      temporaryFor: temporaryFor.value,
    };
  };
  return { said, unmount: () => app.unmount() };
}

describe("staff sign-in's lengths in words", () => {
  it("says them as BillCycle starts until the server has said otherwise", () => {
    const { said, unmount } = lengths();
    expect(said()).toEqual({
      idleFor: "an hour",
      sessionFor: "12 hours",
      recentFor: "15 minutes",
      temporaryFor: "24 hours",
    });
    unmount();
  });

  it("follows the session's rules, in hours at the most", async () => {
    const { said, unmount } = lengths();
    useAdminSessionStore().rules = {
      ...FIRST_RULES,
      idle_minutes: 30,
      session_minutes: 24 * 60,
      recent_minutes: 10,
      temporary_minutes: 48 * 60,
    };
    await nextTick();
    expect(said()).toEqual({
      idleFor: "30 minutes",
      sessionFor: "24 hours",
      recentFor: "10 minutes",
      temporaryFor: "48 hours",
    });
    unmount();
  });
});
