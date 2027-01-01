// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { WithTemporary } from "@/features/team/api";
import TemporaryPasswordModal from "@/features/team/components/TemporaryPasswordModal.vue";
import { FIRST_RULES, useAdminSessionStore } from "@/stores/adminSession";

// The window is drawn where it stands rather than over the page, so that the test can read it: Bootstrap's opening and
// closing is not what is under test. Copied stays on the button on a clock the tests keep.
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  Reflect.deleteProperty(navigator, "clipboard");
});

const given: WithTemporary = {
  member: {
    id: 7,
    username: "jokafor",
    name: "Jordan Okafor",
    email: "jordan@example.com",
    role: "billing",
    source: "local",
    directory_group: null,
    disabled: false,
    locked_until: null,
    two_step: false,
    last_sign_in_at: null,
    created_at: "2026-12-07T15:04:00Z",
  },
  temporary_password: "copper-meadow-41-reed",
  signed_out: 0,
};

function open(added = true): VueWrapper {
  wrapper = mount(TemporaryPasswordModal, {
    props: { open: true, given, added },
    global: { stubs: { teleport: true } },
  });
  return wrapper;
}

// clipboard gives the page a clipboard whose writing does what the test says.
function clipboard(writeText: () => Promise<void>): void {
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
}

describe("the temporary password's window", () => {
  it("copies the password, and says so for a moment", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    clipboard(writeText);
    const w = open();
    expect(w.get(".bc-code span").text()).toBe("copper-meadow-41-reed");
    await w.get('.bc-code button[aria-label="Copy password"]').trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("copper-meadow-41-reed");
    expect(w.get(".bc-code button").text()).toBe("Copied");
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(w.get(".bc-code button").text()).toBe("");
  });

  it("leaves the password to select where the browser has no clipboard", () => {
    const w = open();
    expect(w.get(".bc-code span").classes()).toContain("user-select-all");
    expect(w.find(".bc-code button").exists()).toBe(false);
  });

  it("says how long the password works as the server does", () => {
    useAdminSessionStore().rules = { ...FIRST_RULES, temporary_minutes: 48 * 60 };
    expect(
      open()
        .findAll("li")
        .map((li) => li.text())[0],
    ).toBe("It works once, within 48 hours, and is not shown again.");
  });

  it("says nothing was copied when the browser refuses", async () => {
    clipboard(() => Promise.reject(new DOMException("Not allowed", "NotAllowedError")));
    const w = open();
    await w.get(".bc-code button").trigger("click");
    await flushPromises();
    expect(w.get(".bc-code button").text()).toBe("");
  });

  it("says somebody on the team already is signed out everywhere, and how they sign in", async () => {
    const said = (w: VueWrapper) => w.findAll("li").map((li) => li.text().replace(/\s+/g, " "));
    let w = open(false);
    expect(said(w).slice(1)).toEqual([
      "Jordan signs in as jokafor and chooses a new password.",
      "Jordan is signed out everywhere else now.",
    ]);
    await w.get("form").trigger("submit");
    expect(w.emitted("update:open")).toEqual([[false]]);
    w.unmount();
    w = open(true);
    expect(said(w)).toHaveLength(2);
  });
});
