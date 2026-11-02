// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import ProfileTwoStep from "@/features/profile/components/ProfileTwoStep.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const me: Staff = {
  ...sam,
  two_step: { on: true, since: "2026-11-20T15:05:00Z", by: "Sam Ortiz", set_up: true, backup_codes_left: 2, needs: "" },
};
const MAKE = "POST /admin/two-step/backup-codes";
const ten = Array.from({ length: 10 }, (_, i) => `ab${i}c-d${i}ef`);

const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// over is when the window next says it has opened or closed: Bootstrap takes a moment over each.
const over = (event: "shown.bs.modal" | "hidden.bs.modal") =>
  new Promise((resolve) => win().element.addEventListener(event, resolve, { once: true }));

// The card as the profile has it, with its window where it really is, at the end of the page.
async function start(more: Answers = {}): Promise<void> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { [MAKE]: () => json({ backup_codes: ten }, 201), ...more });
  const Blank = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/profile", name: "admin-profile", component: Blank },
      { path: "/profile/two-step", name: "admin-profile-two-step", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
    ],
  });
  await router.push("/profile");
  wrapper = mount(ProfileTwoStep, { props: { me }, global: { plugins: [router] }, attachTo: document.body });
  await ask();
}
async function ask(): Promise<void> {
  const shown = over("shown.bs.modal");
  await wrapper!
    .findAll("button")
    .find((b) => b.text() === "New backup codes")!
    .trigger("click");
  await shown;
  await flushPromises();
}
const made = () => asked(fetchMock).filter((a) => a === MAKE);
const codes = () =>
  win()
    .findAll(".bc-work-codes li")
    .map((li) => li.text());

describe("the window that makes new backup codes", () => {
  it("makes none when it is put aside, and can be opened again", async () => {
    await start();
    const gone = over("hidden.bs.modal");
    await win().get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await gone;
    await flushPromises();
    await ask();
    expect(win().get(".modal-body").text()).toMatch(/^Ten new codes, /);
    expect(made()).toHaveLength(0);
  });

  it("closes from Done, and opens again on what making them does rather than on the codes made", async () => {
    await start();
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(codes()).toEqual(ten);
    expect(useAdminSessionStore().me?.two_step.backup_codes_left).toBe(10);
    const gone = over("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await gone;
    await flushPromises();
    await ask();
    expect(codes()).toEqual([]);
    expect(win().get(".modal-body").text()).toMatch(/^Ten new codes, /);
    expect(made()).toHaveLength(1);
  });

  it("makes them once, however often it is asked while they are made", async () => {
    let give: (r: Response) => void = () => {};
    await start({ [MAKE]: () => new Promise<Response>((resolve) => (give = resolve)) });
    await win().get("form").trigger("submit");
    await win().get("form").trigger("submit");
    expect(win().get<HTMLButtonElement>("button[type=submit]").element.disabled).toBe(true);
    give(json({ backup_codes: ten }, 201));
    await flushPromises();
    expect(codes()).toEqual(ten);
    expect(made()).toHaveLength(1);
  });
});
