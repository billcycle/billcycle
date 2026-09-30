// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import { FIRST_RULES, useAdminSessionStore } from "@/stores/adminSession";

// The window is drawn where it stands rather than over the page, so that the test can read it: Bootstrap's opening and
// closing is not what is under test.
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

function opened(): VueWrapper {
  wrapper = mount(RecentPasswordModal, { global: { stubs: { teleport: true } } });
  return wrapper;
}

describe("the window that asks for the password again", () => {
  it("says how long a typed password counts, as the session's rules do", async () => {
    expect(opened().get("p").text()).toBe(
      "This change asks for your password, as it was not typed in the last 15 minutes.",
    );
    useAdminSessionStore().rules = { ...FIRST_RULES, recent_minutes: 10 };
    await wrapper!.vm.$nextTick();
    expect(wrapper!.get("p").text()).toBe(
      "This change asks for your password, as it was not typed in the last 10 minutes.",
    );
  });
});
