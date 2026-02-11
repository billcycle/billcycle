// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { Home, Setup } from "@/features/home/api";
import HomeView from "@/features/home/HomeView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// home is the first start, nothing set but the first Admin, with what is given set over it.
function home(setup: Partial<Setup> = {}, business: Partial<Home> = {}): Home {
  return {
    business_name: "",
    currency: "USD",
    time_zone: "UTC",
    ...business,
    setup: { business: false, mail: false, from: "", tested: false, team: 1, ...setup },
  };
}
// Harbor & Pine Dental's business, as Settings › General names it.
const harborPine = { business_name: "Harbor & Pine Dental", time_zone: "America/New_York" };

// An Admin may take every step; Billing may name the business, and nothing else on the list.
const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing", "settings.providers"] };
const billing: Staff = {
  ...sam,
  name: "Lee Chen",
  role: "billing",
  permissions: ["settings.read", "settings.billing", "settings.payments"],
};
const Blank = { template: "<p>page</p>" };

async function open(answer: Home | Response, me: Staff = admin) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(answer instanceof Response ? answer : json(answer));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-home", component: HomeView },
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/invoices/new", name: "admin-invoice-new", component: Blank },
    ],
  });
  await router.push("/");
  wrapper = mount(HomeView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// steps are the setup list's, each as it reads: its name, what it says, and Done or its button.
const steps = (w: VueWrapper) =>
  w
    .findAll(".list-group-item")
    .map((li) => li.findAll(".fw-semibold, .small, .btn").map((part) => part.text()))
    .map((parts) => parts.join(" | "));
const sub = (w: VueWrapper) => w.find(".bc-head .bc-sub");

describe("admin's home, on the first day", () => {
  it("lists every step left at the first start, each with the button that takes it there", async () => {
    const w = await open(home());
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/v1/admin/home");
    expect(w.get("h1").text()).toBe("Welcome to BillCycle");
    expect(sub(w).text()).toBe("Set up in a few minutes");
    expect(w.get(".card h2").text()).toBe("Set up BillCycle");
    expect(steps(w)).toEqual([
      "Your business | Its name, contact details, time zone and currency | Fill in",
      "Sending mail | Your mail server, and the address email is from | Set up",
      "Add your team | Each with a temporary password | Add",
    ]);
    expect(w.findAll(".list-group-item .btn").map((b) => b.attributes("href"))).toEqual([
      "/settings/general",
      "/settings/mail",
      "/settings/team",
    ]);
    // Each button is described by its step's name, as "Add" alone says little.
    for (const button of w.findAll(".list-group-item .btn")) {
      const named = w.find(`[id="${button.attributes("aria-describedby")}"]`);
      expect(named.exists() && named.text()).toBeTruthy();
    }
    expect(w.get('[role="progressbar"]').attributes("aria-valuenow")).toBe("0");
    expect(w.text()).toContain("0 of 3 done");
  });

  it("says what each step done was set to", async () => {
    const w = await open(
      home({ business: true, mail: true, from: "billing@harborpine.example", tested: true, team: 1 }, harborPine),
    );
    expect(sub(w).text()).toBe("Harbor & Pine Dental · set up in a few minutes");
    expect(steps(w)).toEqual([
      "Your business | Harbor & Pine Dental · US dollars · Eastern time | Done",
      "Sending mail | From billing@harborpine.example, test sent | Done",
      "Add your team | Each with a temporary password | Add",
    ]);
    expect(w.get('[role="progressbar"]').attributes("aria-valuenow")).toBe("67");
    expect(w.text()).toContain("2 of 3 done");
  });

  it("names a zone with no everyday name by its own name, mail not tested by its address alone, and the team", async () => {
    const w = await open(
      home(
        { business: true, mail: true, from: "accounts@harborpine.example", team: 3 },
        { business_name: "Harbor & Pine Dental", currency: "EUR", time_zone: "Europe/Dublin" },
      ),
    );
    // Every step done: the list is gone, and with it the few minutes.
    expect(w.find(".list-group").exists()).toBe(false);
    expect(sub(w).text()).toBe("Harbor & Pine Dental");

    wrapper?.unmount();
    const left = await open(
      home(
        { mail: true, from: "accounts@harborpine.example", team: 3 },
        { business_name: "", currency: "EUR", time_zone: "Europe/Dublin" },
      ),
    );
    expect(steps(left)).toEqual([
      "Your business | Its name, contact details, time zone and currency | Fill in",
      "Sending mail | From accounts@harborpine.example | Done",
      "Add your team | 3 people can sign in | Done",
    ]);
  });

  it("leaves the list out for somebody who may not take every step", async () => {
    const w = await open(home({}, harborPine), billing);
    expect(w.find(".list-group").exists()).toBe(false);
    expect(sub(w).text()).toBe("Harbor & Pine Dental");
    expect(w.findAll(".bc-kpi")).toHaveLength(4);
  });

  it("shows the four figures at nothing, in the business's currency", async () => {
    const tiles = async (h: Home) =>
      (await open(h)).findAll(".bc-kpi").map((k) => [k.get(".lbl").text(), k.get(".val").text(), k.get(".sub").text()]);
    expect(await tiles(home())).toEqual([
      ["Outstanding", "$0.00", "No invoices yet"],
      ["Overdue", "$0.00", "Nothing overdue"],
      ["Collected, last 30 days", "$0.00", "No payments yet"],
      ["Monthly recurring", "$0.00", "No subscriptions yet"],
    ]);
    wrapper?.unmount();
    expect((await tiles(home({}, { currency: "EUR" })))[0]).toEqual(["Outstanding", "€0.00", "No invoices yet"]);
  });

  it("says how each card fills, with no way on to a page not built", async () => {
    // This Admin writes no invoices, so the Billed card offers no New invoice.
    const w = await open(home());
    const cards = w
      .findAll(".card")
      .filter((c) => c.find(".bc-empty").exists())
      .map((c) => [c.get("h2").text(), c.get(".bc-empty-title").text(), c.get(".bc-empty p").text()]);
    expect(cards).toEqual([
      [
        "Billed and collected",
        "No invoices yet",
        "Invoices you send, and the ones subscriptions send for you, show here with what they bring in.",
      ],
      ["Needs attention", "Nothing needs you", "Failed charges, overdue invoices and bounced emails land here."],
    ]);
    expect(w.findAll(".bc-empty .btn")).toHaveLength(0);
  });

  it("offers a New invoice in the Billed card to a role that writes invoices", async () => {
    const w = await open(home(), { ...billing, permissions: [...billing.permissions, "documents.write"] });
    const make = w.findAll(".bc-empty .btn");
    expect(make.map((b) => [b.text(), b.attributes("href")])).toEqual([["New invoice", "/invoices/new"]]);
    expect(make[0]!.element.closest(".card")!.querySelector("h2")!.textContent).toBe("Billed and collected");
  });

  it("says why when the page cannot be read", async () => {
    const w = await open(json({ error: "The database did not answer.", code: "internal" }, 500));
    expect(w.get(".alert-danger").text()).toBe("The database did not answer.");
    expect(w.find(".bc-kpis").exists()).toBe(false);
  });
});
