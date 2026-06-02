// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import ProfileNotices from "@/features/profile/components/ProfileNotices.vue";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const switches = (w: ReturnType<typeof mount>) =>
  w
    .findAll<HTMLInputElement>('input[role="switch"]')
    .map((i) => [i.element.labels?.[0]?.textContent, i.element.checked]);
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

describe("Emails to you", () => {
  it("shows a switch for each email to staff, as drawn, and saves each as it is turned", async () => {
    answer(fetchMock, {
      "GET /admin/profile/notices": { quotes: true, autopay: true },
      "PUT /admin/profile/notices": { quotes: false, autopay: true },
    });
    const w = mount(ProfileNotices, { attachTo: document.body });
    await flushPromises();
    expect(w.get("h2").text()).toBe("Emails to you");
    expect(switches(w)).toEqual([
      ["A quote is approved or declined", true],
      ["Autopay fails", true],
    ]);
    await w.get("#notices-quotes").setValue(false);
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/profile/notices")).toEqual({ quotes: false, autopay: true });
    expect(switches(w)).toEqual([
      ["A quote is approved or declined", false],
      ["Autopay fails", true],
    ]);
    expect(toasts()).toEqual([]);
    w.unmount();
  });

  it("puts a switch back that cannot be saved, says why, and reads them again", async () => {
    answer(fetchMock, {
      "GET /admin/profile/notices": { quotes: true, autopay: false },
      "PUT /admin/profile/notices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const w = mount(ProfileNotices, { attachTo: document.body });
    await flushPromises();
    await w.get("#notices-autopay").setValue(true);
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/profile/notices")).toEqual({ quotes: true, autopay: true });
    expect(switches(w)).toEqual([
      ["A quote is approved or declined", true],
      ["Autopay fails", false],
    ]);
    expect(toasts()).toHaveLength(1);
    expect(toasts()[0]![0]).toBe("danger");
    expect(asked(fetchMock)).toEqual([
      "GET /admin/profile/notices",
      "PUT /admin/profile/notices",
      "GET /admin/profile/notices",
    ]);
    w.unmount();
  });

  it("says why when they cannot be read", async () => {
    answer(fetchMock, {
      "GET /admin/profile/notices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const w = mount(ProfileNotices);
    await flushPromises();
    expect(w.find('input[role="switch"]').exists()).toBe(false);
    expect(w.get('[role="alert"]').text()).not.toBe("");
  });
});
