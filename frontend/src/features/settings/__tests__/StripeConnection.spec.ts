// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, StripeCheck } from "@/features/settings/api";
import StripeConnection from "@/features/settings/components/StripeConnection.vue";
import { FIRST_RULES, useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ now: new Date(2026, 11, 10, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: ["settings.read", "settings.payments", "settings.providers"] };
const billing: Staff = { ...sam, role: "billing", permissions: ["settings.read", "settings.payments"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const EVENTS = ["payment_intent.succeeded", "payment_intent.payment_failed"];
const HOOK = "https://billing.example.com/api/v1/webhooks/stripe";

const setting = (name: string, value: string, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: "text",
  value,
  default: "",
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});
const secret = (name: string, set: boolean): Setting =>
  setting(name, "", { value: null, default: null, secret: true, set, recent: true, changed: set ? alex : null });

// settings are Stripe's: none, as first start leaves them, or connected by Alex with test keys, a signing secret or
// not. Connected and signed, its last event came this morning; without the secret, none has come.
function settings(state: "none" | "connected" | "unsigned"): Settings {
  const on = state !== "none";
  return {
    sections: [
      {
        name: "stripe",
        settings: [
          setting("stripe_publishable_key", on ? "pk_test_51P7Qx2ExampleKeyhT3k" : "", {
            recent: true,
            changed: on ? alex : null,
          }),
          secret("stripe_secret_key", on),
          secret("stripe_webhook_secret", state === "connected"),
          setting("stripe_account", on ? "acct_1P7Qx2AbCd7Qx2" : "", { changed: on ? alex : null }),
          setting("stripe_account_name", on ? "Fjord Works LLC" : "", { changed: on ? alex : null }),
        ],
      },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: {
      webhook_url: HOOK,
      events: EVENTS,
      last_event_at: state === "connected" ? new Date(2026, 11, 10, 11, 40).toISOString() : null,
    },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: state === "connected",
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
  };
}
const answered = (problems: string[] = []): StripeCheck => ({
  account: { id: "acct_1P7Qx2AbCd7Qx2", name: "Fjord Works LLC", live: false },
  problems,
});
const SAVE = "PATCH /admin/settings/stripe";
const CHECK = "POST /admin/settings/stripe/checks";

async function open(state: "none" | "connected" | "unsigned", more: Answers = {}, me = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/settings": settings(state), ...more });
  const page = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/payments", name: "admin-settings-payments", component: page },
      { path: "/payment-events/:event?", name: "admin-payment-events", component: page },
    ],
  });
  await router.push("/settings/payments");
  wrapper = mount(StripeConnection, {
    slots: { default: "<p class='rows'>the page's rows</p>" },
    attachTo: document.body,
    global: { plugins: [router] },
  });
  await flushPromises();
  return wrapper;
}
const toasts = () => useToastsStore().items.map((i) => i.message);
const button = (w: VueWrapper, words: string) => {
  const found = w.findAll("button").find((b) => b.text() === words);
  if (!found) {
    throw new Error(`no button ${words}`);
  }
  return found;
};
const now = (w: VueWrapper) => w.get(".bc-steps [aria-current=step]").text();
// modal is the window, which is put at the end of the page; once is when it has opened or closed.
const modal = () => document.querySelector<HTMLElement>(".modal")!;
const once = (event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> =>
  new Promise((resolve) => modal().addEventListener(event, () => resolve(), { once: true }));

describe("Stripe's connection", () => {
  it("connects Stripe in the drawing's steps: the keys, Check with Stripe, the payment events, and Save", async () => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => json({ changed: [], cleared: [], settings: settings("connected") }),
    });
    expect(w.findAll(".bc-steps li").map((li) => li.text())).toEqual([
      "1Paste your keys",
      "2Check with Stripe",
      "3Add the payment events",
      "4Save",
    ]);
    expect(now(w)).toBe("1Paste your keys");
    expect(button(w, "Check with Stripe").attributes("disabled")).toBeDefined();
    expect(w.get("a.btn").attributes("href")).toBe("https://dashboard.stripe.com/test/apikeys");
    expect(w.find(".rows").exists()).toBe(true);

    await w.get("input[placeholder='pk_live_…']").setValue("pk_test_51Example");
    await w.get("input[placeholder='sk_live_… or rk_live_…']").setValue("sk_test_51Example");
    expect(now(w)).toBe("2Check with Stripe");
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({
      stripe_publishable_key: "pk_test_51Example",
      stripe_secret_key: "sk_test_51Example",
    });
    expect(w.get(".alert-success").text()).toBe("Stripe answered. Fjord Works LLC, test mode.");
    expect(now(w)).toBe("3Add the payment events");
    expect(w.get(".bc-code").text()).toBe(HOOK);
    expect(w.findAll(".bc-chips .badge").map((b) => b.text())).toEqual(EVENTS);

    await w.get("input[placeholder='whsec_…']").setValue("whsec_Example");
    expect(now(w)).toBe("4Save");
    await button(w, "Save").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      stripe_publishable_key: "pk_test_51Example",
      stripe_secret_key: "sk_test_51Example",
      stripe_webhook_secret: "whsec_Example",
    });
    expect(toasts()).toContain("Stripe is connected.");
    expect(w.find(".bc-steps").exists()).toBe(false);
  });

  it("says what Stripe refused, and what stands in the way of its events", async () => {
    let refuse = true;
    const w = await open("none", {
      [CHECK]: () =>
        refuse
          ? json({ error: "Stripe refused the secret key.", code: "validation_failed", details: {} }, 422)
          : json(answered(["No webhook endpoint in Stripe sends events to " + HOOK + "."])),
    });
    await w.get("input[placeholder='pk_live_…']").setValue("pk_test_51Example");
    await w.get("input[placeholder='sk_live_… or rk_live_…']").setValue("sk_test_51Other");
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("Stripe refused the secret key.");
    expect(now(w)).toBe("2Check with Stripe");

    refuse = false;
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    expect(w.get(".alert-warning").text()).toBe(`No webhook endpoint in Stripe sends events to ${HOOK}.`);
    await w.get("input[placeholder='sk_live_… or rk_live_…']").setValue("sk_test_51Example");
    expect(w.find(".alert-success").exists()).toBe(false);
    expect(now(w)).toBe("2Check with Stripe");
  });

  it("shows a connected account as drawn, and Check connection tries its keys again", async () => {
    const w = await open("connected", { [CHECK]: answered() });
    const rows = w.findAll(".bc-set");
    expect(rows.map((r) => r.get("h3").text())).toEqual([
      "Account",
      "Publishable key",
      "Secret keyAsks you to sign in again",
      "Payment events",
    ]);
    expect(rows[0]!.text()).toContain("Fjord Works LLC");
    expect(rows[0]!.text()).toContain("Test");
    expect(rows[0]!.text()).toContain("acct_1P••••7Qx2");
    expect(rows[0]!.get(".src").text()).toBe("Connected by Alex Rivera, Nov 2");
    expect(rows[1]!.get<HTMLInputElement>("input").element.value).toBe("pk_test_51P••••••••••••••hT3k");
    expect(rows[2]!.get(".src").text()).toBe("Sealed and write-only · saved by Alex Rivera, Nov 2");
    expect(rows[3]!.get(".bc-code").text()).toBe(HOOK);
    expect(rows[3]!.findAll(".src").map((s) => s.text())).toEqual([
      "Sealed and write-only · saved by Alex Rivera, Nov 2",
      "Last event today, 11:40 AM",
    ]);
    expect(rows[3]!.find(".src .bc-dot.ok").exists()).toBe(true);

    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({});
    expect(w.get(".alert-success").text()).toBe(
      "Stripe answered. Fjord Works LLC, test mode. The payment events are signed and all 2 are on.",
    );
  });

  it("leads from Stripe's last event to Payment events, for a role that may read them", async () => {
    const w = await open("connected", {}, { ...admin, permissions: [...admin.permissions, "records.read"] });
    const row = w.findAll(".bc-set")[3]!;
    expect(row.findAll(".src").map((s) => s.text())).toEqual([
      "Sealed and write-only · saved by Alex Rivera, Nov 2",
      "Last event today, 11:40 AM · Payment events",
    ]);
    expect(row.get(".src a").attributes("href")).toBe("/payment-events");
  });

  it("replaces the secret key once Stripe has taken the new one", async () => {
    const w = await open("connected", {
      [CHECK]: answered(),
      [SAVE]: () => json({ changed: ["stripe_secret_key"], cleared: [], settings: settings("connected") }),
    });
    const shown = once("shown.bs.modal");
    useAdminSessionStore().rules = { ...FIRST_RULES, recent_minutes: 10 };
    await w.findAll(".bc-set")[2]!.get("button").trigger("click");
    await shown;
    expect(modal().querySelector(".modal-title")!.textContent).toBe("Replace Stripe’s secret key");
    // How long a typed password counts is the server's.
    expect(modal().querySelector('[role="note"]')!.textContent!.trim()).toBe(
      "Changing a key needs a sign-in in the last 10 minutes, so you may be asked for your password first.",
    );
    const field = modal().querySelector<HTMLInputElement>("input[type=password]")!;
    field.value = "rk_test_51New";
    field.dispatchEvent(new Event("input"));
    await flushPromises();
    const [, checkButton, saveButton] = Array.from(modal().querySelectorAll<HTMLButtonElement>(".modal-footer button"));
    expect(saveButton!.disabled).toBe(true);
    checkButton!.click();
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({ stripe_secret_key: "rk_test_51New" });
    expect(saveButton!.disabled).toBe(false);
    const hidden = once("hidden.bs.modal");
    saveButton!.click();
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, SAVE)).toEqual({ stripe_secret_key: "rk_test_51New" });
    expect(toasts()).toContain("The key is saved.");
  });

  it("asks for the signing secret when the keys were saved without one", async () => {
    const w = await open("unsigned", {
      [SAVE]: () => json({ changed: ["stripe_webhook_secret"], cleared: [], settings: settings("connected") }),
    });
    expect(w.get(".alert-warning").text()).toBe("Stripe takes no payments until the signing secret is saved.");
    expect(w.findAll(".bc-set .src").at(-1)!.text()).toBe("Default: none yet");
    expect(button(w, "Save secret").attributes("disabled")).toBeDefined();
    await w.get("input[placeholder='whsec_…']").setValue("whsec_Example");
    await button(w, "Save secret").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ stripe_webhook_secret: "whsec_Example" });
    expect(toasts()).toContain("The signing secret is saved.");
    expect(w.find(".alert-warning").exists()).toBe(false);
  });

  it("is only read by those who may not connect providers", async () => {
    const w = await open("connected", {}, billing);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(button(w, "Check connection").attributes("disabled")).toBeDefined();
    expect(asked(fetchMock)).toEqual(["GET /admin/settings"]);
  });
});
