// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { json, lee, sam } from "@/__tests__/staff";
import BaseModal from "@/components/BaseModal.vue";
import type { Session } from "@/features/profile/api";
import ProfileView from "@/features/profile/ProfileView.vue";
import type { SetUp } from "@/features/two-step/api";
import { i18n } from "@/i18n";
import { LANGUAGES } from "@/i18n/languages";
import { FIRST_RULES, useAdminSessionStore, type Staff, type TwoStep } from "@/stores/adminSession";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";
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
  i18n.global.locale.value = "en";
  document.documentElement.lang = "";
});

const Blank = { template: "<p>page</p>" };
let router: Router;
const failing = () => json({ error: "internal error", code: "internal_error" }, 500);
const refused = (error: string, field: string, code = "validation_failed", status = 422) =>
  json({ error, code, details: { field } }, status);
const toasts = () => useToastsStore().items.map((toast) => [toast.kind, toast.message]);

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

type Page = Awaited<ReturnType<typeof open>>;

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
      "BillCycle's admin is shown in it. Customers get their own.",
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

  // field is one of the details by its label, and what is said under it.
  const field = (w: Page, label: string) =>
    w.get<HTMLInputElement>(
      `[id="${w
        .findAll("label")
        .find((l) => l.text() === label)!
        .attributes("for")}"]`,
    );
  const details = (w: Page) => w.findAll("form.card").find((c) => c.get("h2").text() === "Details")!;
  const saves = (w: Page) => details(w).get<HTMLButtonElement>('button[type="submit"]').element;

  it("saves a new name and email once one is changed, says so, and goes by them from then on", async () => {
    const w = await open(sam, "/profile", {
      "PATCH /admin/profile": { ...sam, name: "Samantha Ortiz", email: "samantha@harborpine.example" },
    });
    expect(saves(w).disabled).toBe(true);
    await field(w, "Name").setValue("Sam Ortiz ");
    expect(saves(w).disabled).toBe(true);
    await field(w, "Name").setValue(" Samantha Ortiz ");
    await field(w, "Email").setValue("samantha@harborpine.example");
    expect(saves(w).disabled).toBe(false);
    await details(w).trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/profile")).toEqual({
      name: "Samantha Ortiz",
      email: "samantha@harborpine.example",
      time_zone: "",
      language: "",
    });
    expect(toasts()).toEqual([["success", "Saved."]]);
    expect(useAdminSessionStore().me).toMatchObject({ name: "Samantha Ortiz", email: "samantha@harborpine.example" });
    expect(field(w, "Name").element.value).toBe("Samantha Ortiz");
    expect(saves(w).disabled).toBe(true);
  });

  // needsPassword refuses a change of the details until the password has been typed again, and then saves what is sent.
  const needsPassword = (typed: { again: boolean }): Answers => ({
    "PATCH /admin/profile": () =>
      typed.again
        ? json({ ...sam, ...(sent(fetchMock, "PATCH /admin/profile") as object) })
        : json({ error: "For this, type your password again.", code: "recent_sign_in_required" }, 403),
    // The session answers with whoever is signed in, whom the page then has anew.
    "POST /admin/sessions/current/confirmations": () => {
      typed.again = true;
      return json({ staff: { ...sam, recent_until: "2026-12-08T17:15:00Z" } }, 201);
    },
  });
  const patches = () => asked(fetchMock).filter((a) => a === "PATCH /admin/profile");

  it("asks for the password again before another email, and saves what was typed once it is", async () => {
    const w = await open(sam, "/profile", needsPassword({ again: false }));
    await field(w, "Name").setValue("Samantha Ortiz");
    await field(w, "Email").setValue("samantha@harborpine.example");
    await details(w).trigger("submit");
    await flushPromises();
    const session = useAdminSessionStore();
    expect([session.confirming, saves(w).disabled, toasts()]).toEqual([true, true, []]);

    await session.confirm("harbor-lantern-41");
    session.answered(true);
    await flushPromises();
    expect(patches()).toHaveLength(2);
    expect(sent(fetchMock, "PATCH /admin/profile")).toEqual({
      name: "Samantha Ortiz",
      email: "samantha@harborpine.example",
      time_zone: "",
      language: "",
    });
    expect(toasts()).toEqual([["success", "Saved."]]);
    expect(session.me).toMatchObject({ name: "Samantha Ortiz", email: "samantha@harborpine.example" });
    expect(details(w).find('[role="alert"]').exists()).toBe(false);
  });

  it("saves nothing once the password is put aside, says so, and keeps what was typed", async () => {
    const w = await open(sam, "/profile", needsPassword({ again: false }));
    await field(w, "Email").setValue("samantha@harborpine.example");
    await details(w).trigger("submit");
    await flushPromises();
    useAdminSessionStore().answered(false);
    await flushPromises();
    expect(patches()).toHaveLength(1);
    expect(details(w).get('[role="alert"]').text()).toBe("For this, type your password again.");
    expect(field(w, "Email").element.value).toBe("samantha@harborpine.example");
    expect([toasts(), useAdminSessionStore().me?.email, saves(w).disabled]).toEqual([[], sam.email, false]);
  });

  it.each([
    ["Name", "name", "Type a name.", "samantha@"],
    ["Email", "email", "“samantha@” is not an email address.", "samantha@"],
    ["Show times in", "time_zone", "The time zone must be one by its name, such as America/New_York.", "Asia/Kabul"],
    ["Language", "language", "Choose a language from the list.", "de"],
  ])("says under %s what the server refused of it, and keeps what was typed", async (label, name, error, typed) => {
    const w = await open(sam, "/profile", { "PATCH /admin/profile": () => refused(error, name) });
    await field(w, label).setValue(typed);
    await details(w).trigger("submit");
    await flushPromises();
    expect(field(w, label).classes()).toContain("is-invalid");
    expect(
      details(w)
        .findAll(".invalid-feedback")
        .map((f) => f.text()),
    ).toEqual([error]);
    expect(details(w).find('[role="alert"]').exists()).toBe(false);
    expect(field(w, label).element.value).toBe(typed);
    expect([toasts(), useAdminSessionStore().me]).toEqual([[], sam]);
    expect(saves(w).disabled).toBe(false);
  });

  it("keeps a name typed while the last is saved, still to be saved, and takes the rest as saved", async () => {
    const late = held();
    const w = await open(sam, "/profile", { "PATCH /admin/profile": late.answer });
    await field(w, "Name").setValue("Samantha");
    await field(w, "Email").setValue(" samantha@harborpine.example ");
    await details(w).trigger("submit");
    await field(w, "Name").setValue("Samantha Ortiz");
    await late.give({ ...sam, name: "Samantha", email: "samantha@harborpine.example" });
    expect(field(w, "Name").element.value).toBe("Samantha Ortiz");
    expect(field(w, "Email").element.value).toBe("samantha@harborpine.example");
    expect(saves(w).disabled).toBe(false);
  });

  it("leaves what is typed in the details as it is while anything else of the profile changes", async () => {
    const w = await open(sam);
    await field(w, "Name").setValue("Samantha Ortiz");
    useAdminSessionStore().changed({ password_changed_at: "2026-12-08T17:00:00Z", email: "sam@harborpine.example" });
    await flushPromises();
    expect(field(w, "Name").element.value).toBe("Samantha Ortiz");
    expect(field(w, "Email").element.value).toBe("sam@harborpine.example");
  });

  it("says under the details what else kept them from being saved", async () => {
    const w = await open(sam, "/profile", { "PATCH /admin/profile": failing });
    await field(w, "Name").setValue("Samantha Ortiz");
    await details(w).trigger("submit");
    await flushPromises();
    expect(details(w).get('[role="alert"]').text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(details(w).find(".is-invalid").exists()).toBe(false);
  });

  // keeps tells the page which zone the business keeps, as it hears it with the business's other facts.
  const keeps = (time_zone: string) =>
    (useBusinessStore().facts = {
      name: "Harbor & Pine",
      email: "billing@harborpine.example",
      phone: "",
      version: "1.0.0",
      site: "billing.harborpine.example",
      time_zone,
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    });
  // zone is Show times in, the second of the details' lists, after the language's.
  const zone = (w: Page) => details(w).findAll<HTMLSelectElement>("select")[1]!;
  // offered are the zones under Show times in: the business's and those with an everyday name, by their words, and the
  // rest, in their group.
  const offered = (w: Page) => {
    const words = (group: string) =>
      zone(w)
        .findAll(`${group} > option`)
        .map((o) => o.text());
    return { first: words("select"), rest: words("optgroup") };
  };

  it("offers to show times in the business's zone, those with an everyday name, and every other", async () => {
    keeps("America/New_York");
    const w = await open(sam);
    expect(field(w, "Show times in").element).toBe(zone(w).element);
    expect(zone(w).element.value).toBe("");
    expect(offered(w).first).toEqual([
      "The business's time zone (Eastern)",
      "Central",
      "Mountain",
      "Arizona",
      "Pacific",
    ]);
    expect(zone(w).get("optgroup").attributes("label")).toBe("Other time zones");
    expect(offered(w).rest.slice(0, 2)).toEqual(["UTC", "Africa/Abidjan"]);
    expect(offered(w).rest).toContain("Europe/London");
    expect(offered(w).rest).not.toContain("America/Chicago");
  });

  it.each([
    // By its own name where it has no everyday one, and so left out of the rest.
    ["Europe/London", "", "The business's time zone (Europe/London)", ["Eastern", "Central"], false],
    // Offered by its own name too to whoever chose it before the business moved there, who keeps it wherever that goes.
    ["America/Chicago", "America/Chicago", "The business's time zone (Central)", ["Eastern", "Central"], true],
    ["Europe/London", "Europe/London", "The business's time zone (Europe/London)", ["Eastern", "Central"], true],
    // One that this browser does not list, or not by that name, is offered while it is the one saved.
    ["America/Chicago", "US/Alaska", "The business's time zone (Central)", ["Eastern", "Mountain"], true],
    // Before the page knows it, there is none to leave out.
    ["", "", "The business's time zone", ["Eastern", "Central"], true],
  ])("names the business's zone, and offers it again to nobody but whoever saved it (%j, %j)", async (...row) => {
    const [kept, saved, first, next, others] = row;
    keeps(kept);
    const w = await open({ ...sam, time_zone: saved });
    expect(offered(w).first.slice(0, 3)).toEqual([first, ...next]);
    expect(offered(w).rest.includes("Europe/London")).toBe(others);
    expect(zone(w).element.value).toBe(saved);
    expect(offered(w).rest.includes("US/Alaska")).toBe(saved === "US/Alaska");
  });

  it("goes on offering the business's zone to whoever chose it before the page knew whose it is", async () => {
    const w = await open(sam);
    expect(offered(w).first.slice(0, 2)).toEqual(["The business's time zone", "Eastern"]);
    await zone(w).setValue("America/New_York");
    keeps("America/New_York");
    await flushPromises();
    expect([zone(w).element.value, offered(w).first[1]]).toEqual(["America/New_York", "Eastern"]);
    await zone(w).setValue("America/Denver");
    expect(offered(w).first).toEqual([
      "The business's time zone (Eastern)",
      "Central",
      "Mountain",
      "Arizona",
      "Pacific",
    ]);
  });

  it("shows times in the zone chosen from the moment it is saved, and in the business's again", async () => {
    vi.setSystemTime(new Date("2026-12-08T17:00:00Z"));
    keeps("America/New_York");
    let saved = "America/Chicago";
    const w = await open(sam, "/profile", {
      "GET /admin/profile/sessions": {
        items: [
          {
            id: 9,
            created_at: "2026-12-08T05:30:00Z",
            last_seen_at: "2026-12-08T16:58:00Z",
            ip_address: "203.0.113.7",
            device: "computer",
            current: true,
          },
        ],
      },
      "PATCH /admin/profile": () => json({ ...sam, time_zone: saved }),
    });
    const signedIn = () => w.get(".list-group-item .small").text();
    expect(signedIn()).toBe("Signed in today, 12:30 AM · 203.0.113.7");
    expect(saves(w).disabled).toBe(true);

    await zone(w).setValue("America/Chicago");
    // Chosen is not yet saved.
    expect([signedIn(), saves(w).disabled]).toEqual(["Signed in today, 12:30 AM · 203.0.113.7", false]);
    await details(w).trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/profile")).toEqual({
      name: "Sam Ortiz",
      email: "sam@harborpine.example",
      time_zone: "America/Chicago",
      language: "",
    });
    expect(toasts()).toEqual([["success", "Saved."]]);
    expect(signedIn()).toBe("Signed in yesterday, 11:30 PM · 203.0.113.7");
    expect([zone(w).element.value, saves(w).disabled]).toEqual(["America/Chicago", true]);

    saved = "";
    await zone(w).setValue("");
    await details(w).trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/profile")).toMatchObject({ time_zone: "" });
    expect(signedIn()).toBe("Signed in today, 12:30 AM · 203.0.113.7");
  });

  it("offers to show admin in the browser's language, named, or in any BillCycle writes in, each by its own name", async () => {
    const w = await open(sam);
    const language = field(w, "Language");
    expect(language.findAll("option").map((o) => [o.text(), o.attributes("value")])).toEqual([
      ["Your browser's (English)", ""],
      ...Object.entries(LANGUAGES).map(([code, name]) => [name, code]),
    ]);
    expect(language.element.value).toBe("");
  });

  it("names no language as the browser's when it asks for none BillCycle writes in", async () => {
    vi.stubGlobal("navigator", { ...navigator, languages: ["cy-GB"] });
    const w = await open(sam);
    expect(field(w, "Language").find("option").text()).toBe("Your browser's language");
  });

  it("saves the language chosen, turns admin to it, and says so in it", async () => {
    const w = await open(sam, "/profile", { "PATCH /admin/profile": { ...sam, language: "es" } });
    await field(w, "Language").setValue("es");
    expect(saves(w).disabled).toBe(false);
    await details(w).trigger("submit");
    await flushPromises();
    await useLanguageStore().settled();
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/profile")).toMatchObject({ language: "es" });
    expect(useAdminSessionStore().me?.language).toBe("es");
    expect(i18n.global.locale.value).toMatch(/^es/);
    expect(i18n.global.t("profile.saved")).not.toBe("Saved.");
    expect(toasts()).toEqual([["success", i18n.global.t("profile.saved")]]);
  });

  it("lets a directory account choose its zone and language, beside the name and email the directory keeps", async () => {
    const farah: Staff = { ...sam, source: "directory", directory_group: "CN=Accounting,DC=example,DC=com" };
    const w = await open(farah, "/profile", { "PATCH /admin/profile": { ...farah, time_zone: "America/Phoenix" } });
    expect([field(w, "Name").element.readOnly, saves(w).disabled]).toEqual([true, true]);
    await zone(w).setValue("America/Phoenix");
    expect(saves(w).disabled).toBe(false);
    await details(w).trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/profile")).toEqual({
      name: "Sam Ortiz",
      email: "sam@harborpine.example",
      time_zone: "America/Phoenix",
      language: "",
    });
    expect([toasts(), useAdminSessionStore().me?.time_zone]).toEqual([[["success", "Saved."]], "America/Phoenix"]);
    expect(saves(w).disabled).toBe(true);
  });

  it("keeps what was typed and chosen while something else about them changes", async () => {
    const w = await open(sam);
    await field(w, "Name").setValue("Samantha Ortiz");
    await zone(w).setValue("America/Denver");
    useAdminSessionStore().changed({ password_changed_at: "2026-12-08T17:00:00Z" });
    await flushPromises();
    expect([field(w, "Name").element.value, zone(w).element.value]).toEqual(["Samantha Ortiz", "America/Denver"]);
    expect(saves(w).disabled).toBe(false);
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

describe("where you are signed in", () => {
  const SESSIONS = "GET /admin/profile/sessions";
  const session = (id: number, more: Partial<Session> = {}): Session => ({
    id,
    created_at: new Date(2026, 11, 8, 9, 12).toISOString(),
    last_seen_at: new Date(2026, 11, 8, 11, 58).toISOString(),
    ip_address: "203.0.113.7",
    device: "computer",
    current: false,
    ...more,
  });
  const phone = session(8, { device: "phone", created_at: new Date(2026, 11, 7, 16, 5).toISOString() });
  const here = session(9, { current: true });
  const tablet = session(4, { device: "tablet", created_at: new Date(2026, 10, 2, 9, 12).toISOString() });
  const list = { [SESSIONS]: { items: [phone, here, tablet] } };
  const listed = (w: Page) => w.findAll(".list-group-item").map((li) => li.text().replace(/\s+/g, " "));
  const out = (w: Page, at: number) => w.findAll(".list-group-item")[at]!.get<HTMLButtonElement>("button");
  const everywhere = (w: Page) => button(w, "Sign out everywhere else").element as HTMLButtonElement;
  const reads = () => asked(fetchMock).filter((a) => a === SESSIONS);

  it("lists this browser first, as where you are, then the others, each with Sign out", async () => {
    const w = await open(sam, "/profile", list);
    expect(listed(w)).toEqual([
      "This computer You are hereSigned in today, 9:12 AM · 203.0.113.7",
      "Phone Signed in yesterday, 4:05 PM · 203.0.113.7Sign out",
      "Tablet Signed in Nov 2, 9:12 AM · 203.0.113.7Sign out",
    ]);
    expect(everywhere(w).disabled).toBe(false);
  });

  it("offers no way out of anywhere else while there is nowhere else", async () => {
    const w = await open(sam, "/profile", { [SESSIONS]: { items: [here] } });
    expect(listed(w)).toHaveLength(1);
    expect(everywhere(w).disabled).toBe(true);
  });

  it("signs out of one of them, and reads the list again", async () => {
    const w = await open(sam, "/profile", list);
    let end: (r: Response) => void = () => {};
    answer(fetchMock, {
      "DELETE /admin/profile/sessions/8": () => new Promise<Response>((resolve) => (end = resolve)),
      [SESSIONS]: { items: [here, tablet] },
    });
    await out(w, 1).trigger("click");
    // One at a time: the others wait until this one has ended.
    expect([out(w, 2).element.disabled, everywhere(w).disabled]).toEqual([true, true]);
    end(new Response(null, { status: 204 }));
    await flushPromises();
    expect(asked(fetchMock).slice(-2)).toEqual(["DELETE /admin/profile/sessions/8", SESSIONS]);
    expect(listed(w)).toHaveLength(2);
    expect([out(w, 1).element.disabled, toasts()]).toEqual([false, []]);
  });

  it("signs out everywhere else at once", async () => {
    const w = await open(sam, "/profile", list);
    answer(fetchMock, { "DELETE /admin/profile/sessions": { signed_out: 2 }, [SESSIONS]: { items: [here] } });
    await button(w, "Sign out everywhere else").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).slice(-2)).toEqual(["DELETE /admin/profile/sessions", SESSIONS]);
    expect(listed(w)).toHaveLength(1);
  });

  it("says why one could not be signed out of, and stops listing one that had ended already", async () => {
    const w = await open(sam, "/profile", list);
    answer(fetchMock, {
      "DELETE /admin/profile/sessions/8": () => json({ error: "You are not signed in there.", code: "not_found" }, 404),
      [SESSIONS]: { items: [here, tablet] },
    });
    await out(w, 1).trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "You are not signed in there."]]);
    expect(listed(w)).toHaveLength(2);
    expect(out(w, 1).element.disabled).toBe(false);
  });

  it("says why the list could not be read", async () => {
    const w = await open(sam, "/profile", { [SESSIONS]: failing });
    expect(w.get('.col-xl-5 > [role="alert"]').text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
    expect(w.find(".list-group").exists()).toBe(false);
  });

  it("is read again once the password is changed, which signs out everywhere else", async () => {
    const w = await open(sam, "/profile", { ...list, "PUT /admin/profile/password": { signed_out: [phone, tablet] } });
    expect(reads()).toHaveLength(1);
    answer(fetchMock, {
      "PUT /admin/profile/password": { signed_out: [phone, tablet] },
      [SESSIONS]: { items: [here] },
    });
    for (const [at, typed] of ["harbor-lantern-41", "quiet-ledger-maple-77", "quiet-ledger-maple-77"].entries()) {
      await w.findAll('input[type="password"]')[at]!.setValue(typed);
    }
    await w
      .findAll("form.card")
      .find((c) => c.get("h2").text() === "Password")!
      .trigger("submit");
    await flushPromises();
    expect(reads()).toHaveLength(2);
    expect(listed(w)).toHaveLength(1);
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

  it("says under the code what the server refused of it, and stays open for another", async () => {
    const w = await open(withTwoStep(), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
      "PUT /admin/two-step": () => refused("That is not the code the app shows for this key.", "code"),
    });
    await setUpWindow(w).get(".bc-work-code").setValue("123 456");
    await setUpWindow(w).get("form").trigger("submit");
    await flushPromises();
    expect(setUpWindow(w).get(".invalid-feedback").text()).toBe("That is not the code the app shows for this key.");
    expect(router.currentRoute.value.name).toBe("admin-profile-two-step");
    expect(toasts()).toEqual([]);
  });

  it("says in a notice what the server refused of the code once the window was put aside", async () => {
    const late = held();
    const w = await open(withTwoStep(), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
      "PUT /admin/two-step": late.answer,
    });
    await setUpWindow(w).get(".bc-work-code").setValue("123 456");
    await setUpWindow(w).get("form").trigger("submit");
    await router.push("/profile");
    await late.give(refused("That is not the code the app shows for this key.", "code"));
    expect(toasts()).toEqual([["danger", "That is not the code the app shows for this key."]]);
  });

  it("says why a key could not be made, and makes one when asked again", async () => {
    const w = await open(withTwoStep(), "/profile/two-step", { "POST /admin/two-step/setups": failing });
    const alert = () => setUpWindow(w).find('[role="alert"]');
    const finish = () => setUpWindow(w).get<HTMLButtonElement>(".modal-footer button[type=submit]").element;
    expect(alert().text()).toMatch(/^Something went wrong on the server\. Try again in a moment\.\s*Start again$/);
    expect(setUpWindow(w).find(".bc-work-qr").exists()).toBe(false);
    expect(finish().disabled).toBe(true);
    let made: (r: Response) => void = () => {};
    answer(fetchMock, { "POST /admin/two-step/setups": () => new Promise<Response>((resolve) => (made = resolve)) });
    await alert().get("button").trigger("click");
    expect(setUpWindow(w).get('[role="status"]').text()).toBe("Making your key");
    made(json(begun, 201));
    await flushPromises();
    expect(alert().exists()).toBe(false);
    expect(setUpWindow(w).findAll(".bc-work-codes li")).toHaveLength(begun.backup_codes.length);
    expect(finish().disabled).toBe(false);
  });

  it("starts again with a new key for a set-up that has ended", async () => {
    const w = await open(withTwoStep(), "/profile/two-step", {
      "POST /admin/two-step/setups": () => json(begun, 201),
      "PUT /admin/two-step": () =>
        refused("That set-up has ended. Start again for a new key.", "set_up", "conflict", 409),
    });
    await setUpWindow(w).get(".bc-work-code").setValue("482913");
    await setUpWindow(w).get("form").trigger("submit");
    await flushPromises();
    expect(setUpWindow(w).get('[role="alert"]').text()).toContain("That set-up has ended.");
    expect(setUpWindow(w).find(".bc-work-qr").exists()).toBe(false);
    answer(fetchMock, {
      "POST /admin/two-step/setups": () => json({ ...begun, key: "ABCD EFGH IJKL MNOP QRST" }, 201),
    });
    await setUpWindow(w).get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(setUpWindow(w).get('[data-test="two-step-key"]').text()).toBe("ABCD EFGH IJKL MNOP QRST");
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
