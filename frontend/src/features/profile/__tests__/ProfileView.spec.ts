// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, lee, sam } from "@/__tests__/staff";
import BaseModal from "@/components/BaseModal.vue";
import ProfileView from "@/features/profile/ProfileView.vue";
import type { SetUp } from "@/features/two-step/api";
import { FIRST_RULES, useAdminSessionStore, type Staff, type TwoStep } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };
let router: Router;

// open shows the profile of me, with nobody signed in anywhere else, at path: the profile's address, or its window's.
async function open(me: Staff, path = "/profile", more: Answers = {}) {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/profile/sessions": { items: [] },
    "GET /admin/profile/notices": { quotes: true, autopay: true },
    ...more,
  });
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/profile", name: "admin-profile", component: Blank },
      { path: "/profile/two-step", name: "admin-profile-two-step", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
    ],
  });
  await router.push(path);
  const w = mount(ProfileView, { global: { plugins: [router], stubs: { teleport: true } } });
  await flushPromises();
  return w;
}

describe("Your profile", () => {
  it("says what the directory keeps of a directory account, and changes none of it here", async () => {
    const w = await open({
      ...sam,
      role: "billing",
      source: "directory",
      directory_group: "CN=Accounting,OU=Groups,DC=example,DC=com",
    });
    expect(w.get("h1 + p, .bc-sub").text()).toBe("Signed in with the directory");
    expect(w.findAll(".bc-chips .badge").map((c) => c.text())).toEqual(["Billing", "Directory account"]);
    expect(w.text()).toContain(
      "Your role comes from the directory group Accounting, checked each time you sign in, so it cannot be changed in BillCycle.",
    );
    const field = (label: string) =>
      w.get<HTMLInputElement>(
        `#${w
          .findAll("label")
          .find((l) => l.text() === label)!
          .attributes("for")}`,
      );
    expect([field("Name").element.readOnly, field("Email").element.readOnly]).toEqual([true, true]);
    expect(w.findAll(".form-text").map((h) => h.text())).toEqual([
      "From the directory",
      "Your directory username, which you sign in with",
      "From the directory",
    ]);
    expect(w.text()).toContain(
      "Name and email are set in the directory. A change there shows here at your next sign-in.",
    );
    await field("Name").setValue("Someone Else");
    expect(w.get<HTMLButtonElement>("form.card button[type=submit]").element.disabled).toBe(true);
    expect(w.get(".alert-info[role=note]").text()).toBe(
      "Your password is managed by the directory. BillCycle checks it with the directory and never keeps it. Change it where you change your computer sign-in, or ask whoever looks after the directory.",
    );
    expect(w.find('input[type="password"]').exists()).toBe(false);
  });

  it("says what a local account's username and email are for, as drawn", async () => {
    const w = await open(sam);
    expect(w.findAll(".form-text").map((h) => h.text())).toEqual(
      expect.arrayContaining(["You sign in with it", "Where notices and password resets go"]),
    );
  });

  it("shows Emails to you to the Admins and Billing that are emailed", async () => {
    for (const me of [sam, { ...lee, role: "billing" as const, must_choose_password: false }]) {
      const w = await open(me);
      expect(w.findAll(".card-header h2").map((h) => h.text())).toContain("Emails to you");
      w.unmount();
    }
  });

  it("says how long a session lasts, as Settings › Staff sign-in has it", async () => {
    const sub = (w: Awaited<ReturnType<typeof open>>) =>
      w
        .findAll(".card-header")
        .find((h) => h.get("h2").text() === "Where you are signed in")!
        .get(".bc-sub")
        .text();
    let w = await open(sam);
    expect(sub(w)).toBe("A session ends after an hour unused, and after 12 hours at most.");
    w.unmount();
    useAdminSessionStore().rules = { ...FIRST_RULES, idle_minutes: 30, session_minutes: 8 * 60 };
    w = await open(sam);
    expect(sub(w)).toBe("A session ends after 30 minutes unused, and after 8 hours at most.");
    w.unmount();
  });

  it("leaves Emails to you out for staff and viewers, who are emailed none of them", async () => {
    for (const role of ["staff", "viewer"] as const) {
      const w = await open({ ...lee, role, must_choose_password: false });
      expect(w.findAll(".card-header h2").map((h) => h.text())).not.toContain("Emails to you");
      expect(fetchMock.mock.calls.map(([u]) => String(u))).not.toContain("/api/v1/admin/profile/notices");
      w.unmount();
    }
  });
});

// Two-step sign-in as it stands for Sam: on since Nov 20, when Sam turned it on, set up, with ten backup codes.
const two = (more: Partial<TwoStep> = {}): TwoStep => ({
  on: true,
  since: new Date(2026, 10, 20, 10, 5).toISOString(),
  by: "Sam Ortiz",
  set_up: true,
  backup_codes_left: 10,
  needs: "",
  ...more,
});
const withTwoStep = (more: Partial<TwoStep> = {}): Staff => ({ ...sam, two_step: two(more) });

// A set-up as the server begins one.
const begun: SetUp = {
  key: "KZXW 6YTB OI2D EMRV GA4T",
  qr_code: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"></svg>',
  backup_codes: ["7kq2-m9xd", "p4tn-8hwe", "c3vz-6rja", "x8mf-2ygk", "h5bw-n7qs"],
  set_up: "sealed-set-up",
};

type Page = Awaited<ReturnType<typeof open>>;
const card = (w: Page) => w.get('[data-test="profile-two-step"]');
const lines = (w: Page) =>
  card(w)
    .findAll(".bc-row-line")
    .map((l) => l.findAll("span").map((s) => s.text()));
const button = (w: Page, words: string) => w.findAll("button").find((b) => b.text() === words)!;
// The windows, each by its title: setting two-step sign-in up, and new backup codes.
const windowOf = (w: Page, title: (t: string) => boolean) =>
  w.findAll(".modal").find((m) => title(m.get(".modal-title").text()))!;
const setUpWindow = (w: Page) => windowOf(w, (t) => t.startsWith("Set up two-step sign-in"));
const codesWindow = (w: Page) => windowOf(w, (t) => t === "New backup codes");

describe("two-step sign-in on Your profile", () => {
  it("shows it while it is on, as drawn, first of the right column", async () => {
    const w = await open(withTwoStep());
    expect(w.get(".col-xl-5 > .card").attributes("data-test")).toBe("profile-two-step");
    expect(card(w).get(".card-header h2").text()).toBe("Two-step sign-in");
    const chip = card(w).get(".card-header .badge");
    expect([chip.text(), chip.classes()]).toEqual(["On", expect.arrayContaining(["bg-success-subtle"])]);
    expect(card(w).find(".card-body .bi-shield-lock-fill.text-success.fs-4").exists()).toBe(true);
    expect(card(w).get(".card-body .fw-semibold").text()).toBe(
      "Each sign-in asks for a code from your authenticator app",
    );
    expect(card(w).get(".card-body .fw-semibold + div").text()).toBe(
      "You turned it on for all staff on Nov 20, in Settings › Staff sign-in.",
    );
    expect(card(w).get('.card-body .fw-semibold + div a[href="/settings/signin"]').text()).toBe(
      "Settings › Staff sign-in",
    );
    expect(lines(w)).toEqual([
      ["Codes from", "An authenticator app"],
      ["Backup codes", "10 left, each works once"],
    ]);
    expect(card(w).get(".card-body > p").text()).toBe(
      "Lost your phone? Sign in with a backup code, or ask an Admin to reset your two-step sign-in.",
    );
    const foot = card(w).get(".card-footer");
    expect(foot.findAll("a, button").map((b) => b.text())).toEqual(["Set up on a new phone", "New backup codes"]);
    expect(foot.get("a").attributes("href")).toBe("/profile/two-step");
  });

  it("names who turned it on, as a page for whoever may open Staff sign-in", async () => {
    const w = await open({ ...withTwoStep({ by: "Alex Rivera" }), role: "staff", permissions: ["customers.read"] });
    expect(card(w).get(".card-body .fw-semibold + div").text()).toBe(
      "Alex Rivera turned it on for all staff on Nov 20, in Settings › Staff sign-in.",
    );
    expect(card(w).find(".card-body .fw-semibold + div a").exists()).toBe(false);
  });

  it("says when no backup codes are left, and when one is", async () => {
    let w = await open(withTwoStep({ backup_codes_left: 0 }));
    expect(lines(w)[1]).toEqual(["Backup codes", "None left"]);
    expect(
      card(w)
        .findAll(".card-body > p")
        .map((p) => p.text())[0],
    ).toBe("You have used all your backup codes. Make new ones, so that a lost phone does not lock you out.");
    w.unmount();
    w = await open(withTwoStep({ backup_codes_left: 1 }));
    expect(lines(w)[1]).toEqual(["Backup codes", "1 left, which works once"]);
  });

  it("offers to set it up now, for a session from before it was turned on", async () => {
    const w = await open(withTwoStep({ set_up: false, backup_codes_left: 0, since: null, by: "" }));
    expect(card(w).get(".card-header .badge").text()).toBe("Not set up");
    expect(card(w).find(".bi-shield-exclamation.text-warning").exists()).toBe(true);
    expect(card(w).get(".card-body .fw-semibold").text()).toBe("You have not set it up yet");
    expect(card(w).get(".card-body .fw-semibold + div").text()).toBe(
      "It is on for all staff, in Settings › Staff sign-in.",
    );
    expect(card(w).findAll(".bc-row-line")).toHaveLength(0);
    expect(card(w).get(".card-body > p").text()).toBe("Set it up now, or your next sign-in asks you to.");
    const now = card(w).get(".card-footer a");
    expect([now.text(), now.attributes("href"), now.classes()]).toEqual([
      "Set up now",
      "/profile/two-step",
      expect.arrayContaining(["btn-primary"]),
    ]);
  });

  it("shows nothing of it while it is off, and has no window to open", async () => {
    const w = await open(sam, "/profile/two-step");
    expect(w.find('[data-test="profile-two-step"]').exists()).toBe(false);
    expect(router.currentRoute.value.name).toBe("admin-profile");
    expect(asked(fetchMock)).not.toContain("POST /admin/two-step/setups");
  });

  it("sets it up on a new phone, in the window at its own address", async () => {
    const w = await open(withTwoStep({ backup_codes_left: 4 }), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
      "PUT /admin/two-step": { staff: withTwoStep({ backup_codes_left: 5 }) },
    });
    const win = setUpWindow(w);
    expect(win.get(".modal-title").text()).toBe("Set up two-step sign-in on a new phone");
    expect(win.get(".modal-body > p").text()).toBe(
      "Your old phone keeps working until you finish. Then only the new phone's codes, and the new backup codes, work.",
    );
    expect(win.findAll("h3").map((h) => h.text())).toEqual([
      "Scan this with the authenticator app on your new phone",
      "Type the code the app shows",
      "Keep your backup codes",
    ]);
    expect(win.text()).toContain(
      "Each works once, in place of a code, if your phone is lost. They are shown only now, and your old ones stop working when you finish.",
    );
    expect(win.findAll(".bc-work-codes li").map((li) => li.text())).toEqual(begun.backup_codes);
    expect(win.findAll(".modal-footer button").map((b) => b.text())).toEqual(["Cancel", "Finish"]);
    await win.get(".bc-work-code").setValue("482 913");
    await win.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/two-step")).toEqual({ set_up: "sealed-set-up", code: "482 913" });
    expect(useToastsStore().items.map((toast) => [toast.message, toast.detail])).toEqual([
      ["Two-step sign-in is set up on your new phone.", "Your old backup codes stopped working."],
    ]);
    expect(router.currentRoute.value.name).toBe("admin-profile");
    expect(lines(w)[1]).toEqual(["Backup codes", "5 left, each works once"]);
  });

  it("sets it up now, for a session from before it was turned on", async () => {
    const w = await open(withTwoStep({ set_up: false, backup_codes_left: 0 }), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
      "PUT /admin/two-step": { staff: withTwoStep({ backup_codes_left: 5 }) },
    });
    expect(setUpWindow(w).get(".modal-title").text()).toBe("Set up two-step sign-in");
    expect(setUpWindow(w).get(".modal-body > p").text()).toBe(
      "From then on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
    );
    expect(setUpWindow(w).get("h3").text()).toBe("Scan this with the authenticator app on your phone");
    await setUpWindow(w).get(".bc-work-code").setValue("482913");
    await setUpWindow(w).get("form").trigger("submit");
    await flushPromises();
    expect(useToastsStore().items.map((toast) => [toast.message, toast.detail])).toEqual([
      ["Two-step sign-in is set up.", undefined],
    ]);
    // The window keeps its words as it closes.
    expect(setUpWindow(w).get(".modal-title").text()).toBe("Set up two-step sign-in");
    expect(card(w).get(".card-header .badge").text()).toBe("On");
  });

  it("goes back to the profile when the window is put aside", async () => {
    const w = await open(withTwoStep(), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
    });
    expect(asked(fetchMock)).toContain("POST /admin/two-step/setups");
    // Bootstrap closes the window, by its Cancel, its close button, Escape or a click beside it, and says so.
    w.findAllComponents(BaseModal)
      .find((m) => String(m.props("title")).startsWith("Set up two-step sign-in"))!
      .vm.$emit("update:open", false);
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-profile");
    expect(asked(fetchMock)).not.toContain("PUT /admin/two-step");
  });

  it("makes new backup codes once asked, shows them once, and counts ten left", async () => {
    const ten = Array.from({ length: 10 }, (_, i) => `ab${i}c-d${i}ef`);
    const w = await open(withTwoStep({ backup_codes_left: 2 }), "/profile", {
      "POST /admin/two-step/backup-codes": () => json({ backup_codes: ten }, 201),
    });
    await button(w, "New backup codes").trigger("click");
    await flushPromises();
    const modal = () => codesWindow(w);
    expect(modal().get(".modal-body").text()).toBe(
      "Ten new codes, each of which works once in place of a code from your app. Your old ones stop working as soon as these are made.",
    );
    expect(
      modal()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Make new codes"]);
    expect(asked(fetchMock)).not.toContain("POST /admin/two-step/backup-codes");
    await modal().get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/two-step/backup-codes");
    expect(modal().get(".modal-body > p").text()).toBe(
      "Your old backup codes have stopped working. These are shown only now: keep them somewhere safe.",
    );
    expect(
      modal()
        .findAll(".bc-work-codes li")
        .map((li) => li.text()),
    ).toEqual(ten);
    expect(
      modal()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Done"]);
    expect(lines(w)[1]).toEqual(["Backup codes", "10 left, each works once"]);
  });

  it("says what the server refused of new backup codes", async () => {
    const w = await open(withTwoStep(), "/profile", {
      "POST /admin/two-step/backup-codes": () =>
        json({ error: "Set two-step sign-in up first: its backup codes come with it.", code: "conflict" }, 409),
    });
    await button(w, "New backup codes").trigger("click");
    const modal = () => codesWindow(w);
    await modal().get("form").trigger("submit");
    await flushPromises();
    expect(modal().get('[role="alert"]').text()).toBe("Set two-step sign-in up first: its backup codes come with it.");
    expect(lines(w)[1]).toEqual(["Backup codes", "10 left, each works once"]);
  });
});
