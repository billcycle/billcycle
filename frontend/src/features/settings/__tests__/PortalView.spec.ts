// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { PortalFacts, Setting, Settings, Value } from "@/features/settings/api";
import PortalView from "@/features/settings/PortalView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // A day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
const now = { at: "2026-12-09T15:00:00Z", by: "Sam Ortiz" };

// setting is a setting at its default, as the server sends it.
const setting = (name: string, value: Value, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "boolean" ? "boolean" : "text",
  value,
  default: value,
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});
const length = (name: string, value: string, choices: string[]) =>
  setting(name, value, { kind: "duration", recent: true, choices });

// settings are Settings › Customer portal as first start leaves it: everything customers can do on, staff told of a
// cancellation at the billing email under General, new customers invited, sign-in links that last 15 minutes, passwords
// taken, a device that stays signed in for 30 days, links in emails that last 90 days and pay and approve, and no notice.
function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const portal = [
    setting("pay", true),
    setting("approve", true),
    setting("save_methods", true),
    setting("autopay", true),
    setting("company_details", true),
    setting("people", true),
    setting("cancel", true),
    setting("tell_staff_at", ""),
    setting("invite", true),
    length("link_for", "15m", ["10m", "15m", "30m", "1h"]),
    setting("passwords", true),
    length("stay_for", "720h", ["24h", "168h", "720h", "2160h"]),
    length("links_for", "2160h", ["720h", "1440h", "2160h", "8760h"]),
    setting("approve_from_link", true),
    setting("pay_from_link", true),
    setting("notice", ""),
    setting("notice_from", ""),
    setting("notice_until", ""),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      {
        name: "general",
        settings: [
          setting("billing_email", "billing@fjord.example"),
          setting("time_zone", "America/New_York", { required: true }),
        ],
      },
      { name: "portal", settings: portal },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
  };
}

// facts are what the page says beside the settings, as drawn: 34 customers signed in, 1 invited and 5 never, and Harbor &
// Pine Dental's subscription the last cancelled, to run to the end of the month.
const FACTS = "GET /admin/settings/portal/facts";
function facts(more: Partial<PortalFacts> = {}): PortalFacts {
  return {
    customers: { signed_in: 34, invited: 1, never: 5 },
    last_cancelled: {
      id: 12,
      name: "Managed IT",
      customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      at: "2026-12-02T15:00:00Z",
      ends_on: "2026-12-31",
      ended: false,
    },
    last_revoked: null,
    ...more,
  };
}

const SAVE = "PATCH /admin/settings/portal";
// saved answers a save with the settings as they then stand.
const saved = (values: Record<string, Value>) =>
  json({
    changed: Object.keys(values),
    cleared: [],
    settings: settings(
      Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: now }])),
    ),
  });

const Blank = { template: "<p>page</p>" };
async function open(more: Answers = {}, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/settings": settings(), [FACTS]: facts(), ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      ...[
        "general",
        "branding",
        "invoicing",
        "taxes",
        "payments",
        "autopay",
        "late-fees",
        "custom-fields",
        "mail",
        "signin",
        "team",
        "roles",
        "server",
      ].map((name) => ({ path: `/settings/${name}`, name: `admin-settings-${name}`, component: Blank })),
      { path: "/settings/portal", name: "admin-settings-portal", component: PortalView },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
    ],
  });
  await router.push("/settings/portal");
  wrapper = mount(PortalView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// row is the row titled title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.find("h3").text().startsWith(title));
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
const bar = (w: VueWrapper) => w.get(".bc-savebar").text();

describe("Settings › Customer portal", () => {
  it("shows what customers can do, how they sign in, the links in emails and the notice, as drawn", async () => {
    const w = await open();
    expect(w.findAll(".bc-sec-head h2").map((h) => h.text())).toEqual([
      "What customers can do",
      "Signing in",
      "Links in emails",
      "Notice to customers",
    ]);
    expect(w.findAll(".bc-set h3 > span:first-child").map((h) => h.text())).toEqual([
      "Pay invoices",
      "Approve and decline quotes",
      "Save payment methods",
      "Autopay",
      "Company details",
      "People",
      "Cancel subscriptions",
      "Who has signed in",
      "Invite new customers",
      "Sign-in links last",
      "Passwords",
      "Stay signed in",
      "Links last",
      "Approve from the link",
      "Pay from the link",
      "Revoke every link",
      "Notice",
      "Show",
    ]);
    expect(w.findAll(".form-switch label").map((l) => l.text())).toEqual([
      "Pay online",
      "Approve and decline",
      "Save payment methods",
      "Turn autopay on and off",
      "Change company details",
      "Add and remove people",
      "Customers can cancel their subscriptions",
      "Send an invitation",
      "Customers may set a password",
      "Approve and decline from the link",
      "Pay from the link",
    ]);
    expect(w.findAll<HTMLInputElement>(".form-switch input").every((i) => i.element.checked)).toBe(true);
    expect(row(w, "Pay invoices").get("p").text()).toBe("By card, bank account or PayPal, as Payments allows.");
    expect(row(w, "Pay invoices").get("p a").attributes("href")).toBe("/settings/payments");
    expect(row(w, "Autopay").get("p a").attributes("href")).toBe("/settings/autopay");
    expect(row(w, "Pay invoices").get(".src").text()).toBe("Default: on");

    // Staff are told at the billing email under General until another is typed. Under it is the subscription a
    // customer cancelled last, whose customer and itself are a link each.
    const tell = row(w, "Cancel subscriptions").get<HTMLInputElement>("input[type=email]");
    expect(tell.element.value).toBe("");
    expect(tell.attributes("placeholder")).toBe("billing@fjord.example");
    const last = w.get("[data-test=last-cancelled]");
    expect(last.text()).toBe("Last: Harbor & Pine Dental, Dec 2; it ends Dec 31 · See it");
    expect(last.findAll("a").map((a) => a.attributes("href"))).toEqual([
      "/customers/harbor-pine-dental",
      "/subscriptions/12",
    ]);

    // Who has signed in, counted from the customers, each number in bold.
    const who = row(w, "Who has signed in");
    expect(who.text()).toContain("34 customers have signed in · 1 invited · 5 never");
    expect(who.findAll("b").map((b) => b.text())).toEqual(["34", "1", "5"]);
    expect(who.get("a").text()).toBe("See customers");
    expect(who.get("a").attributes("href")).toBe("/customers");
    expect(who.get(".src").text()).toBe("Counted from the customers");

    // The lengths are offered in words, and ask for the password again.
    const offered = (title: string) =>
      row(w, title)
        .findAll("option")
        .map((o) => o.text());
    expect(offered("Sign-in links last")).toEqual(["10 minutes", "15 minutes", "30 minutes", "1 hour"]);
    expect(offered("Stay signed in")).toEqual(["1 day", "7 days", "30 days", "90 days"]);
    expect(offered("Links last")).toEqual(["30 days", "60 days", "90 days", "1 year"]);
    expect(row(w, "Links last").get(".src").text()).toBe("Default: 90 days");
    expect(w.findAll(".bc-recent").length).toBe(4);
    expect(row(w, "Stay signed in").find(".bc-recent").exists()).toBe(true);
    expect(row(w, "Passwords").find(".bc-recent").exists()).toBe(false);

    expect(row(w, "Notice").get(".src").text()).toBe("Default: none");
    expect(row(w, "Notice").get("textarea").attributes("placeholder")).toBe("None");
    expect(row(w, "Show").get(".src").text()).toBe("Default: now, until taken down");
    expect(bar(w)).toContain("Every change here is saved when you press Save");
    // It is Customers' second, after Custom fields.
    const nav = w.findAll(".bc-sidenav a").map((a) => a.text());
    expect(nav.indexOf("Customer portal")).toBe(nav.indexOf("Custom fields") + 1);
    expect(w.get(".bc-sidenav a.router-link-active").text()).toBe("Customer portal");
    expect(w.get(".bc-sidenav a.router-link-active i").classes()).toContain("bi-window");
  });

  it("counts one customer in the singular, says a cancelled subscription ended, and says what could not be read", async () => {
    let w = await open({
      [FACTS]: facts({
        customers: { signed_in: 1, invited: 0, never: 0 },
        last_cancelled: { ...facts().last_cancelled!, ends_on: "2026-11-30", ended: true },
      }),
    });
    expect(row(w, "Who has signed in").text()).toContain("1 customer has signed in · 0 invited · 0 never");
    expect(w.get("[data-test=last-cancelled]").text()).toBe(
      "Last: Harbor & Pine Dental, Dec 2; it ended Nov 30 · See it",
    );
    w.unmount();

    // Before any is cancelled the line is left out; and counts that could not be read say so, in the server's words.
    w = await open({ [FACTS]: () => json({ error: "Something went wrong.", code: "internal" }, 500) });
    expect(w.find("[data-test=last-cancelled]").exists()).toBe(false);
    expect(row(w, "Who has signed in").get(".text-danger").text()).toBe("Something went wrong.");
    expect(row(w, "Who has signed in").find("a").exists()).toBe(false);
    w.unmount();
    w = await open({ [FACTS]: facts({ last_cancelled: null }) });
    expect(w.find("[data-test=last-cancelled]").exists()).toBe(false);
    expect(row(w, "Who has signed in").find("b").exists()).toBe(true);
  });

  it("saves what was changed, counting the cancel switch and its address as one", async () => {
    const w = await open({
      [SAVE]: () => saved({ pay: false, cancel: false, tell_staff_at: "desk@fjord.example", link_for: "1h" }),
    });
    await row(w, "Pay invoices").get("input").setValue(false);
    await row(w, "Cancel subscriptions").get("input[type=email]").setValue("desk@fjord.example");
    await row(w, "Cancel subscriptions").get("input[role=switch]").setValue(false);
    expect(bar(w)).toContain("2 unsaved changes");
    expect(row(w, "Cancel subscriptions").get(".src").text()).toBe("Not saved yet· was on");
    await row(w, "Sign-in links last").get("select").setValue("1h");
    expect(bar(w)).toContain("3 unsaved changes");

    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      pay: false,
      cancel: false,
      tell_staff_at: "desk@fjord.example",
      link_for: "1h",
    });
    expect(useToastsStore().items.map((i) => i.message)).toEqual(["Saved."]);
    expect(row(w, "Pay invoices").get(".src").text()).toBe("Changed by Sam Ortiz, Dec 9 · default onReset");
    expect(row(w, "Cancel subscriptions").get(".src").text()).toContain("Changed by Sam Ortiz, Dec 9 · default on");
    expect(row(w, "Sign-in links last").get(".src").text()).toContain("default 15 minutes");
  });

  it("turns each thing customers can do off and changes each length, and puts every default back with Reset", async () => {
    const w = await open({ [SAVE]: () => saved(sent(fetchMock, SAVE) as Record<string, Value>) });
    const switches = [
      "Pay invoices",
      "Approve and decline quotes",
      "Save payment methods",
      "Autopay",
      "Company details",
      "People",
      "Cancel subscriptions",
      "Invite new customers",
      "Passwords",
      "Approve from the link",
      "Pay from the link",
    ];
    const lengths = [
      ["Sign-in links last", "10m", "10 minutes"],
      ["Stay signed in", "24h", "1 day"],
      ["Links last", "720h", "30 days"],
    ] as const;
    for (const title of switches) {
      await row(w, title).get("input[role=switch]").setValue(false);
    }
    for (const [title, length] of lengths) {
      await row(w, title).get("select").setValue(length);
    }
    expect(bar(w)).toContain("14 unsaved changes");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      pay: false,
      approve: false,
      save_methods: false,
      autopay: false,
      company_details: false,
      people: false,
      cancel: false,
      invite: false,
      link_for: "10m",
      passwords: false,
      stay_for: "24h",
      links_for: "720h",
      approve_from_link: false,
      pay_from_link: false,
    });

    // Each now says it was changed, and Reset puts its default back as a change to save.
    for (const title of switches) {
      expect(row(w, title).get(".src").text()).toBe("Changed by Sam Ortiz, Dec 9 · default onReset");
      await row(w, title).get(".src button").trigger("click");
      expect(row(w, title).get(".src").text()).toBe("Not saved yet· was off");
      expect(row(w, title).get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    }
    for (const [title, , said] of lengths) {
      await row(w, title).get(".src button").trigger("click");
      expect(row(w, title).get(".src").text()).toBe(`Not saved yet· was ${said}`);
    }
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      pay: true,
      approve: true,
      save_methods: true,
      autopay: true,
      company_details: true,
      people: true,
      cancel: true,
      invite: true,
      link_for: "15m",
      passwords: true,
      stay_for: "720h",
      links_for: "2160h",
      approve_from_link: true,
      pay_from_link: true,
    });
  });

  it("says where staff are told, once an address is saved, and puts the default back", async () => {
    const w = await open({
      "GET /admin/settings": settings({ tell_staff_at: { value: "desk@fjord.example", changed: now } }),
    });
    await row(w, "Cancel subscriptions").get("input[role=switch]").setValue(false);
    expect(row(w, "Cancel subscriptions").get(".src").text()).toBe("Not saved yet· was on, told at desk@fjord.example");
    await w.get(".bc-savebar .btn-outline-secondary").trigger("click");
    await row(w, "Cancel subscriptions").get(".src button").trigger("click");
    expect(row(w, "Cancel subscriptions").get<HTMLInputElement>("input[type=email]").element.value).toBe("");
    expect(bar(w)).toContain("1 unsaved change");
  });

  it("says when a notice is shown, as customers will see it", async () => {
    const w = await open();
    expect(w.find("[data-test=notice-preview]").exists()).toBe(false);
    await row(w, "Notice").get("textarea").setValue("Our office is closed December 24 to January 1.");
    expect(bar(w)).toBe("1 unsaved change · shown at onceDiscardSave changes");
    // The band under the notice is the portal's own, drawn as customers will see it, and not announced as it is typed.
    const preview = w.get("[data-test=notice-preview]");
    expect(preview.get(".small").text()).toBe("As customers will see it");
    expect(preview.get(".bc-notice").text()).toBe("Our office is closed December 24 to January 1.");
    expect(preview.get(".bc-notice .bi").classes()).toContain("bi-megaphone");
    expect(preview.get(".bc-notice").attributes("role")).toBeUndefined();
    await row(w, "Show").get("input").setValue("2026-12-20");
    expect(bar(w)).toContain("2 unsaved changes · shown from Dec 20");
    expect(row(w, "Show").get(".src").text()).toBe("Not saved yet· was now, until taken down");
    await row(w, "Show").findAll("input")[1]!.setValue("2027-01-02");
    expect(bar(w)).toContain("2 unsaved changes · shown from Dec 20");
    // A first day already come shows it at once.
    await row(w, "Show").get("input").setValue("2026-12-09");
    expect(bar(w)).toContain("shown at once");
    // Days alone, without a notice, say nothing of one, and show none.
    await row(w, "Notice").get("textarea").setValue("");
    expect(bar(w)).toBe("1 unsaved changeDiscardSave changes");
    expect(w.find("[data-test=notice-preview]").exists()).toBe(false);
  });

  it("says a notice taken down is taken down at once, and what it was", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        notice: { value: "Closed for the holidays.", changed: now },
        notice_from: { value: "2026-12-20", changed: now },
        notice_until: { value: "2027-01-02", changed: now },
      }),
    });
    expect(row(w, "Show").get(".src").text()).toContain("Changed by Sam Ortiz, Dec 9 · default now, until taken down");
    await row(w, "Notice").get("textarea").setValue("");
    expect(bar(w)).toContain("1 unsaved change · taken down at once");
    expect(row(w, "Notice").get(".src").text()).toBe("Not saved yet· was Closed for the holidays.");
    await row(w, "Show").get("input").setValue("");
    expect(row(w, "Show").get(".src").text()).toBe("Not saved yet· was from Dec 20, until Jan 2, 2027");
  });

  it("takes a notice down, and shows the next at once, with Reset", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        notice: { value: "Closed for the holidays.", changed: now },
        notice_from: { value: "2026-12-20", changed: now },
        notice_until: { value: "2027-01-02", changed: now },
      }),
      [SAVE]: () => saved({}),
    });
    await row(w, "Notice").get(".src button").trigger("click");
    expect(row(w, "Notice").get<HTMLTextAreaElement>("textarea").element.value).toBe("");
    await row(w, "Show").get(".src button").trigger("click");
    expect(
      row(w, "Show")
        .findAll<HTMLInputElement>("input")
        .map((i) => i.element.value),
    ).toEqual(["", ""]);
    expect(bar(w)).toContain("2 unsaved changes · taken down at once");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ notice: "", notice_from: "", notice_until: "" });
  });

  it("says a refusal under the setting it names, and any other above the bar", async () => {
    const w = await open({
      [SAVE]: () =>
        json(
          {
            error: "The address staff are told at must be an email address, such as billing@example.com.",
            code: "validation",
            details: { setting: "tell_staff_at" },
          },
          400,
        ),
    });
    await row(w, "Cancel subscriptions").get("input[type=email]").setValue("desk");
    await w.get("form").trigger("submit");
    await flushPromises();
    const cancel = row(w, "Cancel subscriptions");
    expect(cancel.get(".invalid-feedback").text()).toBe(
      "The address staff are told at must be an email address, such as billing@example.com.",
    );
    expect(cancel.get("input[type=email]").classes()).toContain("is-invalid");

    answer(fetchMock, {
      "GET /admin/settings": settings(),
      [SAVE]: () => json({ error: "Your role cannot change settings.", code: "forbidden" }, 403),
    });
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("Your role cannot change settings.");
  });

  it("lets a role that may only look see the settings, not change them", async () => {
    const w = await open({}, viewer);
    expect(w.get("form > fieldset").attributes("disabled")).toBeDefined();
    expect(row(w, "Revoke every link").get("button").element.closest("fieldset[disabled]")).not.toBeNull();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    await w.get("form").trigger("submit");
    expect(sent(fetchMock, SAVE)).toBeUndefined();
  });

  it("says when the settings could not be read", async () => {
    const w = await open({
      "GET /admin/settings": () => json({ error: "The database is not answering.", code: "unavailable" }, 503),
    });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});

// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

const REVOKE = "POST /admin/settings/portal/revocations";
const revoked = { at: "2026-12-09T16:00:00Z", by: "Sam Ortiz", links: 38, sign_in_links: 3 };

// opening opens Revoke every link's window, and answers with the window.
async function opening(w: VueWrapper): Promise<HTMLElement> {
  const win = document.body.querySelector<HTMLElement>(".modal")!;
  const shown = once(win, "shown.bs.modal");
  await row(w, "Revoke every link").get("button").trigger("click");
  await shown;
  return win;
}
// type types why into the window's field.
function type(win: HTMLElement, why: string): void {
  const field = win.querySelector<HTMLInputElement>("input")!;
  field.value = why;
  field.dispatchEvent(new Event("input"));
}

describe("Revoke every link", () => {
  it("revokes every link in its window, saying why, then says who did it and when", async () => {
    let calls = 0;
    const w = await open({
      [REVOKE]: () =>
        ++calls === 1
          ? json(
              { error: "Say why every link is revoked.", code: "validation_failed", details: { field: "reason" } },
              422,
            )
          : json(revoked, 201),
    });
    const r = row(w, "Revoke every link");
    expect(r.get("p").text()).toBe(
      "Every link sent so far stops working at once. Customers who use one are offered a fresh link by email.",
    );
    expect(r.get("button").classes()).toContain("btn-outline-danger");
    expect(r.get("button i").classes()).toContain("bi-link-45deg");
    expect(r.find(".bc-recent").exists()).toBe(true);
    expect(r.get(".src").text()).toBe("Last done: never");

    const win = await opening(w);
    expect(win.querySelector(".modal-title")!.textContent).toBe("Revoke every link?");
    expect(win.querySelector(".modal-body p")!.textContent).toBe(
      "Every View invoice, Review quote and View receipt link sent so far stops working at once, for all 40 " +
        "customers, and so does every sign-in link not yet used.",
    );
    expect([...win.querySelectorAll("li")].map((li) => li.textContent)).toEqual([
      "A customer who opens an old link is offered a fresh one, sent to the email the invoice went to.",
      "Signed-in customers are not signed out.",
      "Links in emails sent after this work as usual.",
    ]);
    // Signed in more than fifteen minutes ago, the password is asked for first, as the window says.
    expect(win.querySelector(".alert-info")!.textContent!.trim()).toBe(
      "This asks for your password first: you last typed it more than 15 minutes ago.",
    );
    const field = win.querySelector<HTMLInputElement>("input")!;
    expect(field.placeholder).toBe("A forwarded email reached the wrong person");
    expect(win.querySelector(".form-text")!.textContent).toBe("Kept in Activity.");
    expect([...win.querySelectorAll(".modal-footer button")].map((b) => b.textContent!.trim())).toEqual([
      "Cancel",
      "Revoke every link",
    ]);

    // Sent without saying why, it is refused under the field, until why is typed.
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    expect(field.classList).toContain("is-invalid");
    expect(win.querySelector(".invalid-feedback")!.textContent).toBe("Say why every link is revoked.");
    type(win, "A forwarded email reached the wrong person");
    await flushPromises();
    expect(field.classList).not.toContain("is-invalid");

    const hidden = once(win, "hidden.bs.modal");
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, REVOKE)).toEqual({ reason: "A forwarded email reached the wrong person" });
    expect(useToastsStore().items.map((i) => i.message)).toEqual(["Every link was revoked: 41 stopped working."]);
    expect(row(w, "Revoke every link").get(".src").text()).toBe("Last done: Dec 9, by Sam Ortiz");
  });

  it("says when it was last done, and asks for the password only once the server wants it", async () => {
    const lately = { ...admin, recent_until: "2026-12-09T17:10:00Z" };
    let calls = 0;
    const w = await open(
      {
        [FACTS]: facts({ customers: { signed_in: 1, invited: 0, never: 0 }, last_revoked: revoked }),
        [REVOKE]: () =>
          ++calls === 1
            ? json({ error: "For this, type your password again.", code: "recent_sign_in_required" }, 403)
            : json({ ...revoked, links: 0, sign_in_links: 1 }, 201),
      },
      lately,
    );
    expect(row(w, "Revoke every link").get(".src").text()).toBe("Last done: Dec 9, by Sam Ortiz");
    const win = await opening(w);
    expect(win.querySelector(".alert-info")).toBeNull();
    expect(win.querySelector(".modal-body p")!.textContent).toContain("at once, for the one customer, and so does");

    type(win, "Again");
    const session = useAdminSessionStore();
    const hidden = once(win, "hidden.bs.modal");
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(true);
    await flushPromises();
    await hidden;
    expect(calls).toBe(2);
    expect(useToastsStore().items.map((i) => i.message)).toEqual(["Every link was revoked: one stopped working."]);
  });

  it("revokes once however often it is asked, and nothing when the window is closed", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open({ [REVOKE]: () => new Promise<Response>((resolve) => (answered = resolve)) });
    let win = await opening(w);
    const cancelled = once(win, "hidden.bs.modal");
    win.querySelector<HTMLButtonElement>("[data-bs-dismiss=modal]")!.click();
    await cancelled;
    expect(sent(fetchMock, REVOKE)).toBeUndefined();
    expect(useToastsStore().items).toEqual([]);

    win = await opening(w);
    type(win, "A forwarded email reached the wrong person");
    const form = win.querySelector("form")!;
    form.dispatchEvent(new Event("submit"));
    await flushPromises();
    expect(win.querySelector<HTMLButtonElement>("button[type=submit]")!.disabled).toBe(true);
    // Enter in the field asks again, while the first is on its way.
    form.dispatchEvent(new Event("submit"));
    const hidden = once(win, "hidden.bs.modal");
    answered(json(revoked, 201));
    await hidden;
    expect(asked(fetchMock).filter((a) => a === REVOKE)).toHaveLength(1);
    expect(useToastsStore().items).toHaveLength(1);
  });

  it("says they were revoked after its window was closed while they were being revoked", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open({ [REVOKE]: () => new Promise<Response>((resolve) => (answered = resolve)) });
    const win = await opening(w);
    type(win, "A forwarded email reached the wrong person");
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    const hidden = once(win, "hidden.bs.modal");
    win.querySelector<HTMLButtonElement>("[data-bs-dismiss=modal]")!.click();
    await hidden;
    expect(useToastsStore().items).toEqual([]);
    answered(json(revoked, 201));
    await flushPromises();
    expect(useToastsStore().items.map((i) => i.message)).toEqual(["Every link was revoked: 41 stopped working."]);
    expect(row(w, "Revoke every link").get(".src").text()).toBe("Last done: Dec 9, by Sam Ortiz");
  });

  it("doesn't say it was never done while that is not known, and says it once it is done here", async () => {
    const w = await open({
      [FACTS]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
      [REVOKE]: () => json(revoked, 201),
    });
    expect(row(w, "Revoke every link").get(".src").text()).toBe("");
    const win = await opening(w);
    // Nor for how many customers, which could not be counted.
    expect(win.querySelector(".modal-body p")!.textContent).toBe(
      "Every View invoice, Review quote and View receipt link sent so far stops working at once, and so does every " +
        "sign-in link not yet used.",
    );
    type(win, "A forwarded email reached the wrong person");
    const hidden = once(win, "hidden.bs.modal");
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    await hidden;
    expect(row(w, "Revoke every link").get(".src").text()).toBe("Last done: Dec 9, by Sam Ortiz");
  });

  it("says what else the server refused, and revokes nothing once the password is put aside", async () => {
    const w = await open({
      [REVOKE]: () => json({ error: "For this, type your password again.", code: "recent_sign_in_required" }, 403),
    });
    const win = await opening(w);
    type(win, "A forwarded email reached the wrong person");
    const session = useAdminSessionStore();
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await vi.waitFor(() => expect(session.confirming).toBe(true));
    session.answered(false);
    await flushPromises();
    expect(win.querySelector(".alert-danger")!.textContent).toBe("For this, type your password again.");
    expect(win.querySelector(".is-invalid")).toBeNull();
    expect(row(w, "Revoke every link").get(".src").text()).toBe("Last done: never");
    expect(useToastsStore().items).toEqual([]);
  });
});
