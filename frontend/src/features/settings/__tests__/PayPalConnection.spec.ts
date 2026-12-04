// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { PayPalCheck, Setting, Settings, Value } from "@/features/settings/api";
import PayPalConnection from "@/features/settings/components/PayPalConnection.vue";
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
const EVENTS = [
  "PAYMENT.CAPTURE.COMPLETED",
  "PAYMENT.CAPTURE.DENIED",
  "PAYMENT.CAPTURE.REFUNDED",
  "CUSTOMER.DISPUTE.CREATED",
  "CUSTOMER.DISPUTE.UPDATED",
  "CUSTOMER.DISPUTE.RESOLVED",
  "VAULT.PAYMENT-TOKEN.CREATED",
  "VAULT.PAYMENT-TOKEN.DELETED",
];
const HOOK = "https://billing.example.com/api/v1/webhooks/paypal";
const CLIENT = "AXq7ExampleClientIDOfTheFjordWorksApp0Vd3P";
const WEBHOOK = "WH-6RJ12345AB678901C-0K3";

const setting = (name: string, value: Value | null, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "boolean" ? "boolean" : "text",
  value,
  default: typeof value === "boolean" ? false : "",
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});

// State is PayPal's connection: none, as first start leaves it; connected by Alex with live keys, the webhook found,
// and saving allowed; the keys saved before the webhook was added; or connected to an account PayPal doesn't name, in
// the sandbox, and without saving.
type State = "none" | "connected" | "unhooked" | "unnamed";

// settings are PayPal's in a state, with some of them changed. Connected, its last event came this morning, and 14
// payments came through it.
function settings(state: State, change: Record<string, Partial<Setting>> = {}): Settings {
  const on = state !== "none";
  const by = on ? { changed: alex } : {};
  return {
    sections: [
      {
        name: "paypal",
        settings: [
          setting("paypal_client_id", on ? CLIENT : "", { recent: true, ...by }),
          setting("paypal_secret", null, {
            default: null,
            secret: true,
            set: on,
            recent: true,
            changed: on ? alex : null,
          }),
          setting("paypal_live", on && state !== "unnamed", by),
          setting("paypal_webhook_id", on && state !== "unhooked" ? WEBHOOK : "", by),
          setting("paypal_account_name", on && state !== "unnamed" ? "Fjord Works LLC" : "", by),
          setting("paypal_account_email", on && state !== "unnamed" ? "billing@fjordworks.example" : "", by),
          setting("paypal_vault", on && state !== "unnamed", by),
        ].map((s) => ({ ...s, ...change[s.name] })),
      },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: {
      webhook_url: HOOK,
      events: EVENTS,
      last_event_at: state === "connected" ? new Date(2026, 11, 10, 11, 40).toISOString() : null,
      payments: on ? 14 : 0,
      ready: state === "connected",
      saving: state === "connected",
      autopay: 0,
    },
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
// answered is PayPal's answer to a check: by default, the connected app's.
const answered = (more: Partial<PayPalCheck> = {}): PayPalCheck => ({
  account: { name: "Fjord Works LLC", email: "billing@fjordworks.example", live: true, vault: true },
  webhook_id: WEBHOOK,
  problems: [],
  ...more,
});
const SAVE = "PATCH /admin/settings/paypal";
const CHECK = "POST /admin/settings/paypal/checks";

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
  wrapper = mount(PayPalConnection, {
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
const typeKeys = async (w: VueWrapper, client: string, secret: string): Promise<void> => {
  const [id, key] = w.findAll("input[placeholder='From your PayPal app']");
  await id!.setValue(client);
  await key!.setValue(secret);
};
const checked = async (w: VueWrapper): Promise<void> => {
  await typeKeys(w, CLIENT, "EKm4ExampleSecret");
  await button(w, "Check with PayPal").trigger("click");
  await flushPromises();
};
// refused is the server's refusal of a setting.
const refused = (error: string, setting: string) =>
  json({ error, code: "validation_failed", details: { setting } }, 422);
// modal is the window, which is put at the end of the page; once is when it has opened or closed.
const modal = () => document.querySelector<HTMLElement>(".modal")!;
const once = (event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> =>
  new Promise((resolve) => modal().addEventListener(event, () => resolve(), { once: true }));

describe("PayPal's connection", () => {
  it("connects PayPal in the drawing's steps: the app's keys, Check with PayPal, the payment events, and Save", async () => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => json({ changed: [], cleared: [], settings: settings("connected") }),
    });
    expect(w.findAll(".bc-steps li").map((li) => li.text())).toEqual([
      "1Paste the app’s keys",
      "2Check with PayPal",
      "3Add the payment events",
      "4Save",
    ]);
    expect(now(w)).toBe("1Paste the app’s keys");
    expect(button(w, "Check with PayPal").attributes("disabled")).toBeDefined();
    expect(w.get("a.btn").text()).toBe("Use sandbox keys first");
    expect(w.get("a.btn").attributes("href")).toBe("https://developer.paypal.com/dashboard/applications/sandbox");
    expect(w.get(".form-text").text()).toBe("From a REST app in PayPal’s developer dashboard, live mode.");
    expect(w.find(".rows").exists()).toBe(true);
    expect(w.emitted("state")!.at(-1)).toEqual([{ connected: false, vault: false }]);

    await typeKeys(w, CLIENT, "EKm4ExampleSecret");
    expect(now(w)).toBe("2Check with PayPal");
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({ paypal_client_id: CLIENT, paypal_secret: "EKm4ExampleSecret" });
    expect(w.get(".alert-success").text()).toBe(
      "PayPal answered. Fjord Works LLC, live mode. PayPal lets the app save accounts for autopay.",
    );
    expect(now(w)).toBe("4Save");
    expect(w.get(".bc-code").text()).toBe(HOOK);
    expect(w.findAll(".bc-chips .badge").map((b) => b.text())).toEqual(EVENTS);
    expect(w.get(".font-monospace.small").text()).toBe("WH-6RJ••••••••••0K3");

    await button(w, "Save").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ paypal_client_id: CLIENT, paypal_secret: "EKm4ExampleSecret" });
    expect(toasts()).toContain("PayPal is connected.");
    expect(w.find(".bc-steps").exists()).toBe(false);
    expect(w.emitted("state")!.at(-1)).toEqual([{ connected: true, vault: true }]);
  });

  it("says what PayPal refused, and what stands in the way of its events", async () => {
    let refuse = true;
    const missing = `No webhook of the app sends events to ${HOOK}.`;
    const w = await open("none", {
      [CHECK]: () =>
        refuse
          ? json({ error: "PayPal refused the keys, live and sandbox.", code: "validation_failed", details: {} }, 422)
          : json(answered({ webhook_id: "", problems: [missing], account: { ...answered().account, vault: false } })),
      [SAVE]: () => json({ changed: [], cleared: [], settings: settings("unhooked") }),
    });
    await typeKeys(w, CLIENT, "EKm4Other");
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("PayPal refused the keys, live and sandbox.");
    expect(now(w)).toBe("2Check with PayPal");

    refuse = false;
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(w.get(".alert-success").text()).toBe(
      "PayPal answered. Fjord Works LLC, live mode. PayPal doesn’t let the app save accounts for autopay yet.",
    );
    expect(w.get(".alert-warning").text()).toBe(missing);
    expect(now(w)).toBe("3Add the payment events");
    expect(w.text()).not.toContain("The ID PayPal gave it");

    // Saved without the webhook, the keys are kept, and PayPal waits for its events.
    await button(w, "Save").trigger("click");
    await flushPromises();
    expect(toasts()).toContain("PayPal’s keys are saved. It takes payments once the app sends its events here.");
    expect(w.find(".bc-steps").exists()).toBe(false);
  });

  it("checks the keys again once one is changed", async () => {
    const w = await open("none", { [CHECK]: answered() });
    await typeKeys(w, CLIENT, "EKm4ExampleSecret");
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(now(w)).toBe("4Save");
    await typeKeys(w, CLIENT, "EKm4Other");
    expect(w.find(".alert-success").exists()).toBe(false);
    expect(now(w)).toBe("2Check with PayPal");
  });

  it("shows a connected account as drawn, and Check connection tries its keys again", async () => {
    const w = await open("connected", { [CHECK]: answered() });
    const rows = w.findAll(".bc-set");
    expect(rows.map((r) => r.get("h3").text())).toEqual([
      "Account",
      "Client ID",
      "SecretAsks you to sign in again",
      "Payment events",
    ]);
    expect(rows[0]!.text()).toContain("Fjord Works LLC");
    expect(rows[0]!.get(".badge").text()).toBe("Live");
    expect(rows[0]!.text()).toContain("billing@fjordworks.example");
    expect(rows[0]!.get(".src").text()).toBe("Connected by Alex Rivera, Nov 2");
    expect(rows[1]!.get("p").text()).toBe("Identifies the app to PayPal, with its secret.");
    expect(rows[1]!.get<HTMLInputElement>("input").element.value).toBe("AXq7••••••••••••••••Vd3P");
    expect(rows[2]!.get(".src").text()).toBe("Sealed and write-only · saved by Alex Rivera, Nov 2");
    expect(rows[3]!.get(".bc-code").text()).toBe(HOOK);
    expect(rows[3]!.findAll(".bc-chips .badge")).toHaveLength(8);
    expect(rows[3]!.get(".font-monospace.small").text()).toBe("WH-6RJ••••••••••0K3");
    expect(rows[3]!.get(".src").text()).toBe("Last event today, 11:40 AM");
    expect(rows[3]!.find(".src .bc-dot.ok").exists()).toBe(true);

    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({});
    expect(w.get(".alert-success").text()).toBe(
      "PayPal answered. Fjord Works LLC, live mode. PayPal lets the app save accounts for autopay; " +
        "the payment events are verified and all 8 are on.",
    );
    // What PayPal said is what was saved.
    expect(w.text()).not.toContain("Save PayPal’s answer");
  });

  // The drawing's answer says the app can take and refund payments; the check cannot tell, so it is not said.
  it.each([
    [true, "PayPal lets the app save accounts for autopay; the payment events are verified and all 8 are on."],
    [
      false,
      "PayPal doesn’t let the app save accounts for autopay yet; the payment events are verified and all 8 are on.",
    ],
  ])(
    "says in one sentence whether PayPal lets the app save accounts and that its events are on: %s",
    async (vault, said) => {
      const w = await open("connected", { [CHECK]: answered({ account: { ...answered().account, vault } }) });
      await button(w, "Check connection").trigger("click");
      await flushPromises();
      expect(w.get(".alert-success").text()).toBe(`PayPal answered. Fjord Works LLC, live mode. ${said}`);
    },
  );

  it("saves what PayPal says once it differs from what was saved with the keys", async () => {
    const w = await open("unhooked", {
      [CHECK]: answered(),
      [SAVE]: () => json({ changed: ["paypal_webhook_id"], cleared: [], settings: settings("connected") }),
    });
    const events = w.findAll(".bc-set").at(-1)!;
    expect(events.get(".alert-warning").text()).toBe(
      "PayPal takes no payments until the app sends its events to this address. Add it to the app with these events, check the connection, and save PayPal’s answer.",
    );
    expect(events.get(".src").text()).toBe("Default: none yet");

    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(w.text()).toContain("That isn’t what was saved with the keys.");
    await button(w, "Save PayPal’s answer").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({});
    expect(toasts()).toContain("PayPal’s answer is saved.");
    expect(w.find(".alert-success").exists()).toBe(false);
    expect(w.findAll(".bc-set").at(-1)!.get(".font-monospace.small").text()).toBe("WH-6RJ••••••••••0K3");
  });

  it("says what PayPal couldn't, at a check or a save of its answer", async () => {
    let down = false;
    const w = await open("unnamed", {
      [CHECK]: () =>
        down
          ? json(
              { error: "PayPal could not be reached. Try again in a moment.", code: "unavailable", details: {} },
              503,
            )
          : json(answered({ account: { name: "", email: "", live: false, vault: true } })),
      [SAVE]: () =>
        json({ error: "PayPal could not be reached. Try again in a moment.", code: "unavailable", details: {} }, 503),
    });
    const account = w.findAll(".bc-set")[0]!;
    expect(account.get(".fw-semibold").text()).toBe("PayPal doesn’t name the account to the app");
    expect(account.get(".badge").text()).toBe("Sandbox");
    expect(w.emitted("state")!.at(-1)).toEqual([{ connected: true, vault: false }]);

    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(w.get(".alert-success").text()).toBe(
      "PayPal answered. Sandbox mode. PayPal lets the app save accounts for autopay; the payment events are verified and all 8 are on.",
    );
    await button(w, "Save PayPal’s answer").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("PayPal could not be reached. Try again in a moment.");

    down = true;
    await button(w, "Check connection").trigger("click");
    await flushPromises();
    expect(w.find(".alert-success").exists()).toBe(false);
    expect(w.get(".alert-danger").text()).toBe("PayPal could not be reached. Try again in a moment.");
  });

  it("leads from PayPal's last event to Payment events, for a role that may read them", async () => {
    const w = await open("connected", {}, { ...admin, permissions: [...admin.permissions, "records.read"] });
    const row = w.findAll(".bc-set")[3]!;
    expect(row.get(".src").text()).toBe("Last event today, 11:40 AM · Payment events");
    expect(row.get(".src a").attributes("href")).toBe("/payment-events");
  });

  it("replaces the secret once PayPal has taken the new one", async () => {
    const w = await open("connected", {
      [CHECK]: answered(),
      [SAVE]: () => json({ changed: ["paypal_secret"], cleared: [], settings: settings("connected") }),
    });
    const shown = once("shown.bs.modal");
    useAdminSessionStore().rules = { ...FIRST_RULES, recent_minutes: 10 };
    await w.findAll(".bc-set")[2]!.get("button").trigger("click");
    await shown;
    expect(modal().querySelector(".modal-title")!.textContent).toBe("Replace PayPal’s secret");
    // How long a typed password counts is the server's.
    expect(modal().querySelector('[role="note"]')!.textContent!.trim()).toBe(
      "Changing a key needs a sign-in in the last 10 minutes, so you may be asked for your password first.",
    );
    const field = modal().querySelector<HTMLInputElement>("input[type=password]")!;
    field.value = "EKm4New";
    field.dispatchEvent(new Event("input"));
    await flushPromises();
    const [, checkButton, saveButton] = Array.from(modal().querySelectorAll<HTMLButtonElement>(".modal-footer button"));
    expect(saveButton!.disabled).toBe(true);
    checkButton!.click();
    await flushPromises();
    expect(sent(fetchMock, CHECK)).toEqual({ paypal_secret: "EKm4New" });
    expect(modal().querySelector(".alert-success")!.textContent).toContain("Fjord Works LLC, live mode.");
    expect(saveButton!.disabled).toBe(false);
    // The window's answer is not Check connection's.
    expect(w.find(".alert-success").exists()).toBe(false);
    const hidden = once("hidden.bs.modal");
    saveButton!.click();
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, SAVE)).toEqual({ paypal_secret: "EKm4New" });
    expect(toasts()).toContain("The secret is saved.");
    expect(w.find(".alert-success").exists()).toBe(false);
  });

  it.each([
    ["in a notice what the server refused of a new secret", { setting: "paypal_secret" }, ["Not the app's."], 0],
    ["on the page what else went wrong with it", {}, [], 1],
  ])("says %s, once the window was closed", async (_, details, noticed, alerts) => {
    const late = held();
    const w = await open("connected", { [CHECK]: answered(), [SAVE]: late.answer });
    const shown = once("shown.bs.modal");
    await w.findAll(".bc-set")[2]!.get("button").trigger("click");
    await shown;
    const win = new DOMWrapper(modal());
    await win.get("input[type=password]").setValue("EKm4New");
    const [cancel, checkButton, saveButton] = win.findAll(".modal-footer button");
    await checkButton!.trigger("click");
    await flushPromises();
    await saveButton!.trigger("click");
    const hidden = once("hidden.bs.modal");
    await cancel!.trigger("click");
    await hidden;
    await late.give(json({ error: "Not the app's.", code: "validation_failed", details }, 422));
    expect(toasts()).toEqual(noticed);
    expect(w.findAll(".alert-danger").map((a) => a.text())).toEqual(Array(alerts).fill("Not the app's."));
  });

  it("says in the window what PayPal refused of a new secret", async () => {
    const w = await open("connected", {
      [CHECK]: () =>
        json({ error: "PayPal refused the keys, live and sandbox.", code: "validation_failed", details: {} }, 422),
    });
    const shown = once("shown.bs.modal");
    await w.findAll(".bc-set")[2]!.get("button").trigger("click");
    await shown;
    const field = modal().querySelector<HTMLInputElement>("input[type=password]")!;
    field.value = "EKm4Other";
    field.dispatchEvent(new Event("input"));
    await flushPromises();
    const [cancel, checkButton, saveButton] = Array.from(
      modal().querySelectorAll<HTMLButtonElement>(".modal-footer button"),
    );
    checkButton!.click();
    await flushPromises();
    expect(modal().querySelector(".invalid-feedback")!.textContent!.trim()).toBe(
      "PayPal refused the keys, live and sandbox.",
    );
    expect(saveButton!.disabled).toBe(true);
    const hidden = once("hidden.bs.modal");
    cancel!.click();
    await hidden;
    await flushPromises();
    // Closed, what PayPal said of the new secret goes with the window.
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("keeps the window open, with what the server refused of a new secret at its save", async () => {
    const w = await open("connected", {
      [CHECK]: answered(),
      [SAVE]: () => refused("The secret is of another PayPal app.", "paypal_secret"),
    });
    const shown = once("shown.bs.modal");
    await w.findAll(".bc-set")[2]!.get("button").trigger("click");
    await shown;
    const win = new DOMWrapper(modal());
    const pressed = async (words: string): Promise<void> => {
      await win
        .findAll(".modal-footer button")
        .find((b) => b.text() === words)!
        .trigger("click");
      await flushPromises();
    };
    await win.get("input[type=password]").setValue("EKm4Other");
    await pressed("Check with PayPal");
    await pressed("Save secret");
    expect(win.get(".invalid-feedback").text()).toBe("The secret is of another PayPal app.");
    expect(win.get<HTMLInputElement>("input[type=password]").element.value).toBe("EKm4Other");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(toasts()).toEqual([]);
  });

  it("says the mode of an app whose account PayPal doesn't name, and shows a short ID whole", async () => {
    const w = await open("none", {
      [CHECK]: answered({ account: { name: "", email: "", live: true, vault: true }, webhook_id: "WH-6RJ0K3" }),
    });
    await checked(w);
    expect(w.get(".alert-success").text()).toBe(
      "PayPal answered. Live mode. PayPal lets the app save accounts for autopay.",
    );
    expect(w.get(".font-monospace.small").text()).toBe("WH-6RJ0K3");
  });

  it.each([
    ["the client ID", "paypal_client_id", 0],
    ["the secret", "paypal_secret", 1],
  ])("says under %s what the server refused in it at Save, and keeps what was typed", async (_, name, at) => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => refused("That is not one of the app's keys.", name),
    });
    await checked(w);
    await button(w, "Save").trigger("click");
    await flushPromises();
    const keys = w.findAll<HTMLInputElement>("input[placeholder='From your PayPal app']");
    expect(keys.map((k) => k.classes().includes("is-invalid"))).toEqual([at === 0, at === 1]);
    expect(keys[at]!.element.parentElement!.querySelector(".invalid-feedback")!.textContent).toBe(
      "That is not one of the app's keys.",
    );
    expect(keys.map((k) => k.element.value)).toEqual([CLIENT, "EKm4ExampleSecret"]);
    // Said under the key, it is not said over Save as well.
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(toasts()).toEqual([]);
  });

  it("says over Save what went wrong with neither key", async () => {
    const w = await open("none", {
      [CHECK]: answered(),
      [SAVE]: () => json({ error: "PayPal could not be reached. Try again in a moment.", code: "unavailable" }, 503),
    });
    await checked(w);
    await button(w, "Save").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("PayPal could not be reached. Try again in a moment.");
    expect(w.find(".is-invalid").exists()).toBe(false);
  });

  it("says nothing of who connected it where the server names nobody", async () => {
    const w = await open("connected", {
      "GET /admin/settings": settings("connected", { paypal_secret: { changed: null } }),
    });
    expect(w.findAll(".bc-set")[0]!.find(".src").exists()).toBe(false);
    expect(w.findAll(".bc-set")[2]!.find(".src").exists()).toBe(false);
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
    expect(w.find(".rows").exists()).toBe(true);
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
