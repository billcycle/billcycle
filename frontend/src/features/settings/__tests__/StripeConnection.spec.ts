// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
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

// State is Stripe's connection: none, as first start leaves it, or connected by Alex with test keys, a signing secret
// or not.
type State = "none" | "connected" | "unsigned";

// settings are Stripe's in a state, with some of them changed. Connected and signed, its last event came this morning;
// without the secret, none has come.
function settings(state: State, change: Record<string, Partial<Setting>> = {}): Settings {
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
        ].map((s) => ({ ...s, ...change[s.name] })),
      },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: {
      webhook_url: HOOK,
      events: EVENTS,
      last_event_at: state === "connected" ? new Date(2026, 11, 10, 11, 40).toISOString() : null,
      wallets: state === "connected" ? { domain: "billing.example.com", problem: "Apple Pay is off." } : null,
    },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: state === "connected",
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
  };
}
const answered = (problems: string[] = [], wallets: StripeCheck["wallets"] = null): StripeCheck => ({
  account: { id: "acct_1P7Qx2AbCd7Qx2", name: "Fjord Works LLC", live: false },
  problems,
  wallets,
});
const SAVE = "PATCH /admin/settings/stripe";
const CHECK = "POST /admin/settings/stripe/checks";

async function open(state: State, more: Answers = {}, me = admin): Promise<VueWrapper> {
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
// typeKeys types the two keys, and checked has them checked with Stripe, as far as the steps' Save.
const PUBLISHABLE = "input[placeholder='pk_live_…']";
const SECRET = "input[placeholder='sk_live_… or rk_live_…']";
const SIGNING = "input[placeholder='whsec_…']";
const typeKeys = async (w: VueWrapper, publishable: string, key: string): Promise<void> => {
  await w.get(PUBLISHABLE).setValue(publishable);
  await w.get(SECRET).setValue(key);
};
const checked = async (w: VueWrapper): Promise<void> => {
  await typeKeys(w, "pk_test_51Example", "sk_test_51Example");
  await button(w, "Check with Stripe").trigger("click");
  await flushPromises();
};
// modal is the window, which is put at the end of the page; once is when it has opened or closed.
const modal = () => document.querySelector<HTMLElement>(".modal")!;
const once = (event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> =>
  new Promise((resolve) => modal().addEventListener(event, () => resolve(), { once: true }));
// replacing opens the window of a row's Replace: the third row's for the secret key, the fourth's for the signing
// secret.
async function replacing(w: VueWrapper, row: number): Promise<DOMWrapper<HTMLElement>> {
  const shown = once("shown.bs.modal");
  await w.findAll(".bc-set")[row]!.get("button").trigger("click");
  await shown;
  return new DOMWrapper(modal());
}
// closing presses a button of the window that closes it, and waits until it has.
async function closing(words: string): Promise<void> {
  const hidden = once("hidden.bs.modal");
  await inWindow(words).trigger("click");
  await flushPromises();
  await hidden;
  await flushPromises();
}
const inWindow = (words: string): DOMWrapper<HTMLButtonElement> =>
  new DOMWrapper(modal()).findAll<HTMLButtonElement>(".modal-footer button").find((b) => b.text() === words)!;
// refused is the server's refusal of a setting ("" for one it doesn't name).
const refused = (error: string, setting = "") =>
  json({ error, code: "validation_failed", details: setting ? { setting } : {} }, 422);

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

  it("tells the page how Apple Pay and Google Pay stand, and again once Check connection has looked", async () => {
    let wallets: StripeCheck["wallets"] = { domain: "billing.example.com", problem: "" };
    const w = await open("connected", { [CHECK]: () => json(answered([], wallets)) });
    const told = () => w.emitted("wallets");
    expect(told()).toEqual([[{ domain: "billing.example.com", problem: "Apple Pay is off." }]]);
    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(told()).toHaveLength(2);
    expect(told()![1]).toEqual([{ domain: "billing.example.com", problem: "" }]);

    // A check that did not look at them leaves what is known.
    wallets = null;
    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(told()).toHaveLength(2);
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

  it("keeps the signing secret typed while the keys are saved, and no key typed then, whose box has gone", async () => {
    const late = held();
    const w = await open("none", { [CHECK]: answered(), [SAVE]: late.answer });
    await checked(w);
    await button(w, "Save").trigger("click");
    await w.get(SIGNING).setValue("whsec_example");
    await w.get(PUBLISHABLE).setValue("pk_test_another");
    await late.give({ changed: [], cleared: [], settings: settings("unsigned") });
    expect(toasts()).toEqual(["Stripe is connected."]);
    expect(w.get<HTMLInputElement>(SIGNING).element.value).toBe("whsec_example");
    await button(w, "Save secret").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ stripe_webhook_secret: "whsec_example" });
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

  it("says a restricted key's mode, which is all Stripe tells it of the account", async () => {
    const w = await open("none", { [CHECK]: { account: { id: "", name: "", live: true }, problems: [] } });
    await checked(w);
    expect(w.get(".alert-success").text()).toBe("Stripe answered. A restricted key, in live mode.");
  });

  it("names a connected account as far as its keys may read it, and says when they are live", async () => {
    const restricted = settings("connected", {
      // A key with nothing to leave out of its middle is shown whole.
      stripe_publishable_key: { value: "pk_live_51Short" },
      stripe_account: { value: "" },
      stripe_account_name: { value: "" },
      stripe_secret_key: { changed: null },
    });
    const w = await open("connected", { "GET /admin/settings": restricted });
    const account = w.findAll(".bc-set")[0]!;
    expect(account.get(".fw-semibold").text()).toBe("A restricted key can’t read the account’s name");
    expect(account.get(".badge").text()).toBe("Live");
    expect(account.find(".font-monospace").exists()).toBe(false);
    // Nor is it said who connected it, where the server names nobody.
    expect(account.find(".src").exists()).toBe(false);
    expect(w.findAll(".bc-set")[1]!.get<HTMLInputElement>("input").element.value).toBe("pk_live_51Short");
  });

  it.each([
    ["the publishable key", "stripe_publishable_key", PUBLISHABLE],
    ["the secret key", "stripe_secret_key", SECRET],
    ["the signing secret", "stripe_webhook_secret", SIGNING],
  ])("says under %s what the server refused in it at Save, and keeps what was typed", async (_, name, field) => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => refused("That is not one of Stripe's keys.", name),
    });
    await checked(w);
    await w.get(SIGNING).setValue("whsec_Example");
    await button(w, "Save").trigger("click");
    await flushPromises();
    const at = w.get<HTMLInputElement>(field);
    expect(at.classes()).toContain("is-invalid");
    expect(w.findAll(".is-invalid")).toHaveLength(1);
    expect(at.element.parentElement!.querySelector(".invalid-feedback")!.textContent!.trim()).toBe(
      "That is not one of Stripe's keys.",
    );
    expect(at.element.value).not.toBe("");
    // Said under the key, it is not said over Save as well.
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(toasts()).toEqual([]);
  });

  it("says over Save what went wrong with none of the keys", async () => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => json({ error: "Stripe could not be reached. Try again in a moment.", code: "unavailable" }, 503),
    });
    await checked(w);
    await button(w, "Save").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("Stripe could not be reached. Try again in a moment.");
    expect(w.find(".is-invalid").exists()).toBe(false);
    expect(now(w)).toBe("3Add the payment events");
  });

  it("says what stands in the way of a connected account's events, and what stopped a check", async () => {
    let down = false;
    const problem = `Stripe sends ${HOOK} only some of the events.`;
    const w = await open("connected", {
      [CHECK]: () =>
        down
          ? json({ error: "Stripe could not be reached. Try again in a moment.", code: "unavailable" }, 503)
          : json(answered([problem])),
    });
    await button(w, "Check connection").trigger("click");
    await flushPromises();
    // With something in the way, the events are not said to be on.
    expect(w.get(".alert-success").text()).toBe("Stripe answered. Fjord Works LLC, test mode.");
    expect(w.findAll(".alert-warning li").map((li) => li.text())).toEqual([problem]);

    down = true;
    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(w.find(".alert-success").exists()).toBe(false);
    expect(w.get(".alert-danger").text()).toBe("Stripe could not be reached. Try again in a moment.");
  });

  it("replaces the signing secret, which Stripe can't check", async () => {
    const w = await open("connected", {
      [SAVE]: () => json({ changed: ["stripe_webhook_secret"], cleared: [], settings: settings("connected") }),
    });
    const win = await replacing(w, 3);
    expect(win.get(".modal-title").text()).toBe("Replace Stripe’s signing secret");
    expect(win.get(".modal-body p").text()).toBe(
      "The new secret is sealed. Events signed with the old one are refused from then on.",
    );
    expect(win.get("label").text()).toBe("New signing secret");
    expect(win.find(".form-text").exists()).toBe(false);
    expect(win.findAll(".modal-footer button").map((b) => b.text())).toEqual(["Cancel", "Save secret"]);
    expect(inWindow("Save secret").attributes("disabled")).toBeDefined();
    await win.get("input[type=password]").setValue(" whsec_New ");
    await closing("Save secret");
    expect(sent(fetchMock, SAVE)).toEqual({ stripe_webhook_secret: "whsec_New" });
    expect(toasts()).toEqual(["The key is saved."]);
  });

  it("says in the window what Stripe refused of a new key, or the server at its save", async () => {
    let taken = false;
    const w = await open("connected", {
      [CHECK]: () => (taken ? json(answered()) : refused("Stripe refused the secret key.", "stripe_secret_key")),
      [SAVE]: () => refused("The key is of another Stripe account.", "stripe_secret_key"),
    });
    const win = await replacing(w, 2);
    await win.get("input[type=password]").setValue("sk_test_51Other");
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    expect(win.get(".invalid-feedback").text()).toBe("Stripe refused the secret key.");
    expect(win.get("input[type=password]").classes()).toContain("is-invalid");
    expect(inWindow("Save key").attributes("disabled")).toBeDefined();

    taken = true;
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    expect(win.get(".alert-success").text()).toBe("Stripe answered. Fjord Works LLC, test mode.");
    await inWindow("Save key").trigger("click");
    await flushPromises();
    // The window stays, with what the server said and the key as typed; the page under it says nothing of its own.
    expect(win.get(".invalid-feedback").text()).toBe("The key is of another Stripe account.");
    expect(win.get<HTMLInputElement>("input[type=password]").element.value).toBe("sk_test_51Other");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(toasts()).toEqual([]);
  });

  it("says in a notice what the server refused of a new key once the window was closed", async () => {
    const late = held();
    const w = await open("connected", { [CHECK]: answered(), [SAVE]: late.answer });
    const win = await replacing(w, 2);
    await win.get("input[type=password]").setValue("sk_test_51Other");
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    await inWindow("Save key").trigger("click");
    await closing("Cancel");
    await late.give(refused("The key is of another Stripe account.", "stripe_secret_key"));
    expect(toasts()).toEqual(["The key is of another Stripe account."]);
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("forgets what Stripe said of a new key once the window is put aside", async () => {
    let taken = false;
    const w = await open("connected", {
      [CHECK]: () => (taken ? json(answered()) : refused("Stripe refused the secret key.", "stripe_secret_key")),
    });
    const win = await replacing(w, 2);
    await win.get("input[type=password]").setValue("sk_test_51Other");
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    await closing("Cancel");
    // The saved key was not refused.
    expect(w.find(".alert-danger").exists()).toBe(false);

    taken = true;
    await replacing(w, 2);
    await win.get("input[type=password]").setValue("sk_test_51New");
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    // What it says of the new key is said in the window alone, and goes with it.
    expect(w.find(".alert-success").exists()).toBe(false);
    await closing("Cancel");
    expect(w.find(".alert-success").exists()).toBe(false);
  });

  it("saves the signing secret alone after a new key that was not saved is put aside", async () => {
    let reached = false;
    const w = await open("unsigned", {
      [CHECK]: answered(),
      [SAVE]: () =>
        reached
          ? json({ changed: ["stripe_webhook_secret"], cleared: [], settings: settings("connected") })
          : json({ error: "Stripe could not be reached. Try again in a moment.", code: "unavailable" }, 503),
    });
    const win = await replacing(w, 2);
    await win.get("input[type=password]").setValue("sk_test_51Other");
    await inWindow("Check with Stripe").trigger("click");
    await flushPromises();
    await inWindow("Save key").trigger("click");
    await flushPromises();
    expect(win.get(".invalid-feedback").text()).toBe("Stripe could not be reached. Try again in a moment.");
    await closing("Cancel");

    reached = true;
    await w.get(SIGNING).setValue("whsec_Example");
    await button(w, "Save secret").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ stripe_webhook_secret: "whsec_Example" });
  });

  it("says under the signing secret what the server refused in it", async () => {
    const w = await open("unsigned", {
      [SAVE]: () => refused("Stripe's signing secrets start with whsec_.", "stripe_webhook_secret"),
    });
    await w.get(SIGNING).setValue("sk_test_51Example");
    await button(w, "Save secret").trigger("click");
    await flushPromises();
    expect(w.get(".invalid-feedback").text()).toBe("Stripe's signing secrets start with whsec_.");
    expect(w.get(SIGNING).classes()).toContain("is-invalid");
    expect(w.find(".alert-warning").exists()).toBe(true);
    expect(toasts()).toEqual([]);
  });

  it("is only read by those who may not connect providers", async () => {
    const w = await open("connected", {}, billing);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(button(w, "Check connection").attributes("disabled")).toBeDefined();
    expect(asked(fetchMock)).toEqual(["GET /admin/settings"]);
  });

  it("says why its keys could not be read", async () => {
    const w = await open("none", {
      "GET /admin/settings": () => json({ error: "The database is not answering." }, 503),
    });
    expect(w.get("[role=alert]").text()).toBe("The database is not answering.");
    expect(w.find("fieldset").exists()).toBe(false);
    // The page's own rows are there all the same, and there is nothing to check.
    expect(w.find(".rows").exists()).toBe(true);
    expect(w.findAll("button").filter((b) => b.text() === "Check connection")).toEqual([]);
  });

  // The clipboard the page copies with, whose writing does what the test says; a browser has one only on a page served
  // over HTTPS or from the computer it is opened on.
  describe("the payment events' address", () => {
    const clipboard = (writeText: () => Promise<void>): void => {
      Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    };
    afterEach(() => Reflect.deleteProperty(navigator, "clipboard"));

    it.each(["none", "connected"] as const)("is copied whole, and says so for a moment: %s", async (state) => {
      vi.useFakeTimers({ now: new Date(2026, 11, 10, 12), toFake: ["Date", "setTimeout", "clearTimeout"] });
      const writeText = vi.fn(() => Promise.resolve());
      clipboard(writeText);
      const w = await open(state, { [CHECK]: answered() });
      if (state === "none") {
        await checked(w);
      }
      const copy = w.get("button[aria-label='Copy address']");
      expect(copy.get("i").classes()).toContain("bi-copy");
      await copy.trigger("click");
      await flushPromises();
      expect(writeText).toHaveBeenCalledExactlyOnceWith(HOOK);
      expect(copy.get("i").classes()).toContain("bi-check-lg");
      await vi.advanceTimersByTimeAsync(2000);
      expect(copy.get("i").classes()).toContain("bi-copy");
    });

    it("says nothing when the browser doesn't let the page copy it", async () => {
      clipboard(() => Promise.reject(new DOMException("Not allowed", "NotAllowedError")));
      const w = await open("connected");
      const copy = w.get("button[aria-label='Copy address']");
      await copy.trigger("click");
      await flushPromises();
      expect(copy.get("i").classes()).toContain("bi-copy");
      expect(w.get(".bc-code span").classes()).toContain("user-select-all");
    });
  });
});
