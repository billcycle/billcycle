// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, held, sent } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import { FIRST_RULES, useAdminSessionStore } from "@/stores/adminSession";

// Bootstrap opens and closes the window on a clock the tests keep.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  wrapper = mount(RecentPasswordModal);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// settle lets what was asked for be answered, and the window finish opening or closing.
async function settle(): Promise<void> {
  await flushPromises();
  await vi.advanceTimersByTimeAsync(1000);
  await flushPromises();
}

const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const field = () => win().get<HTMLInputElement>("input");
const submit = () => win().get<HTMLButtonElement>('button[type="submit"]');

describe("the window that asks for the password again", () => {
  it("says how long a typed password counts, as the session's rules do", async () => {
    expect(win().get("p").text()).toBe(
      "This change asks for your password, as it was not typed in the last 15 minutes.",
    );
    useAdminSessionStore().rules = { ...FIRST_RULES, recent_minutes: 10 };
    await flushPromises();
    expect(win().get("p").text()).toBe(
      "This change asks for your password, as it was not typed in the last 10 minutes.",
    );
  });

  it("opens over the page that asked, with the cursor in the password, and lets the change go on once typed", async () => {
    answer(fetchMock, { "POST /admin/sessions/current/confirmations": () => json({ staff: sam }, 201) });
    const session = useAdminSessionStore();
    expect(win().classes("show")).toBe(false);
    const asked = session.askForPassword();
    await settle();
    expect(win().classes("show")).toBe(true);
    expect(document.activeElement).toBe(field().element);
    expect(submit().element.disabled).toBe(true);

    await field().setValue("harbor-lantern-26-fig");
    expect(submit().element.disabled).toBe(false);
    await win().get("form").trigger("submit");
    expect(await asked).toBe(true);
    expect(sent(fetchMock, "POST /admin/sessions/current/confirmations")).toEqual({
      password: "harbor-lantern-26-fig",
    });
    await settle();
    expect(win().classes("show")).toBe(false);
    // Nothing typed stays in the page.
    expect(field().element.value).toBe("");
  });

  it("says a password is wrong under it, and put aside, tells the change it was not typed", async () => {
    answer(fetchMock, {
      "POST /admin/sessions/current/confirmations": () =>
        json({ error: "That is not your password.", code: "wrong_password" }, 422),
    });
    const session = useAdminSessionStore();
    const asked = session.askForPassword();
    await settle();
    await field().setValue("not-it");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().get(".invalid-feedback").text()).toBe("That is not your password.");
    expect(field().classes()).toContain("is-invalid");
    expect(session.confirming).toBe(true);

    await win().get(".modal-footer [data-bs-dismiss]").trigger("click");
    await settle();
    expect(await asked).toBe(false);
    void session.askForPassword();
    await settle();
    expect(win().classes("show")).toBe(true);
    expect(win().find(".invalid-feedback").exists()).toBe(false);
    expect(field().element.value).toBe("");
  });

  it("starts afresh when a wrong password put aside is refused after the window has gone", async () => {
    const late = held();
    answer(fetchMock, { "POST /admin/sessions/current/confirmations": () => late.answer() });
    const session = useAdminSessionStore();
    void session.askForPassword();
    await settle();
    await field().setValue("not-it");
    await win().get("form").trigger("submit");
    await win().get(".modal-footer [data-bs-dismiss]").trigger("click");
    await settle();
    await late.give(json({ error: "That is not your password.", code: "wrong_password" }, 422));
    void session.askForPassword();
    await settle();
    expect(win().classes("show")).toBe(true);
    expect(win().find(".invalid-feedback").exists()).toBe(false);
  });
});
