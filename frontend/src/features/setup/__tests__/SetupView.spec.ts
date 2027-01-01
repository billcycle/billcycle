// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { firstDay } from "@/__tests__/home";
import { json, sam } from "@/__tests__/staff";
import type { Home } from "@/features/home/api";
import type { MailTest, Setting, Settings } from "@/features/settings/api";
import SetupBusiness from "@/features/setup/components/SetupBusiness.vue";
import SetupDone from "@/features/setup/components/SetupDone.vue";
import SetupMail from "@/features/setup/components/SetupMail.vue";
import SetupPayments from "@/features/setup/components/SetupPayments.vue";
import SetupView from "@/features/setup/SetupView.vue";
import { i18n } from "@/i18n";
import { LANGUAGES } from "@/i18n/languages";
import { useAdminSessionStore, type SetupState } from "@/stores/adminSession";
import { useLanguageStore } from "@/stores/language";
import { setBusinessZone } from "@/utils/dates";

// The server, as each test has it answer: a call is answered by the next answer given for its method and path, and a
// call nothing answers fails the test. The password is checked once typing pauses, on a clock the tests keep.
const fetchMock = vi.fn<typeof fetch>();
const answers = new Map<string, Response[]>();
const route = (input: unknown, init?: RequestInit) =>
  `${init?.method ?? "GET"} ${String(input).replace("/api/v1", "")}`;
function answer(at: string, ...responses: Response[]): void {
  answers.set(at, [...(answers.get(at) ?? []), ...responses]);
}
// sent are the bodies sent to a method and path, in order.
const sent = (at: string): unknown[] =>
  fetchMock.mock.calls
    .filter(([input, init]) => route(input, init) === at)
    .map(([, init]) => JSON.parse(String(init!.body)));

let wrapper: VueWrapper | null = null;
beforeEach(() => {
  answers.clear();
  fetchMock.mockImplementation((input, init) => {
    const next = answers.get(route(input, init))?.shift();
    return next ? Promise.resolve(next) : Promise.reject(new Error(`nothing answers ${route(input, init)}`));
  });
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "clipboard");
  i18n.global.locale.value = "en";
  document.documentElement.lang = "";
});

const PASSWORD = "harbor-lantern-26-fig";
// The browser's own time zone, which the business starts in; the server's is one nobody running the tests is in.
const here = Intl.DateTimeFormat().resolvedOptions().timeZone;

// A new install, with the thirty minutes running until 10:42 on this computer's clock.
const open_until = new Date(2026, 11, 7, 10, 42).toISOString();
const empty = (more: Partial<SetupState> = {}): SetupState => ({
  required: true,
  closed: false,
  open_until,
  database: { engine: "mariadb", name: "billcycle", host: "db.harborpine.lan" },
  ...more,
});

const setting = (name: string, value: Setting["value"], more: Partial<Setting> = {}): Setting => ({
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

// Every setting the steps ask for, as the server sends them on a new install, the business as given; the card fee is
// off unless one is given, and PayPal's is off.
function settings(business: { name?: string; email?: string } = {}, fee: number | null = null): Settings {
  return {
    sections: [
      {
        name: "general",
        settings: [
          setting("business_name", business.name ?? "", { required: true }),
          setting("legal_name", ""),
          setting("address", ""),
          setting("billing_email", business.email ?? "", { required: true }),
          setting("phone", ""),
          setting("time_zone", "Pacific/Chatham", { default: "Pacific/Chatham", required: true }),
          setting("currency", "USD", { default: "USD", required: true, choices: ["CAD", "EUR", "USD"] }),
          setting("language", "en", { default: "en", required: true, choices: Object.keys(LANGUAGES) }),
        ],
      },
      {
        name: "mail",
        settings: [
          setting("from_name", ""),
          setting("from_address", ""),
          setting("smtp_host", "", { recent: true }),
          setting("smtp_port", 587, { kind: "integer", default: 587 }),
          setting("smtp_security", "starttls", { default: "starttls", choices: ["starttls", "tls", "none"] }),
          setting("smtp_username", ""),
          setting("smtp_password", "", { default: null, value: null, secret: true, recent: true }),
        ],
      },
      {
        name: "stripe",
        settings: [
          setting("stripe_publishable_key", "", { recent: true }),
          setting("stripe_secret_key", "", { default: null, value: null, secret: true, recent: true }),
          setting("stripe_webhook_secret", "", { default: null, value: null, secret: true, recent: true }),
          setting("stripe_account", ""),
          setting("stripe_account_name", ""),
        ],
      },
      {
        name: "paypal",
        settings: [
          setting("paypal_client_id", "", { recent: true }),
          setting("paypal_secret", "", { default: null, value: null, secret: true, recent: true }),
          setting("paypal_live", false, { kind: "boolean", default: false }),
          setting("paypal_webhook_id", ""),
          setting("paypal_account_name", ""),
          setting("paypal_account_email", ""),
          setting("paypal_vault", false, { kind: "boolean", default: false }),
        ],
      },
      {
        name: "payments",
        settings: [
          setting("card_fee", fee !== null, { kind: "boolean", default: false }),
          setting("card_fee_percent", fee ?? 3, { kind: "number", default: 3 }),
          setting("paypal_fee", false, { kind: "boolean", default: false }),
          setting("paypal_fee_percent", 3.5, { kind: "number", default: 3.5 }),
        ],
      },
    ],
    health: { mail: "warn" },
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
const named = () => settings({ name: "Harbor & Pine", email: "sam@harborpine.example" });
// withPayPal is the settings with PayPal's as given, its secret saved with its client ID.
function withPayPal(values: Record<string, Setting["value"]>): Settings {
  const view = named();
  for (const s of view.sections.find((section) => section.name === "paypal")!.settings) {
    if (s.name in values) {
      s.value = values[s.name]!;
    }
    if (s.name === "paypal_secret") {
      s.set = !!values.paypal_client_id;
    }
  }
  return view;
}
const saved = (view: Settings, changed: string[]) => json({ changed, cleared: [], settings: view });
const tested = (more: Partial<MailTest> = {}) =>
  json({ sent: true, server: "", log: false, reply: "", problem: "", setting: "", took_ms: 0, ...more });
const home = (setup: Partial<Home["setup"]> = {}): Home => ({
  business_name: "Harbor & Pine",
  currency: "USD",
  time_zone: "America/New_York",
  setup: {
    business: true,
    payments: true,
    cards: true,
    provider: "dev",
    live: false,
    keys: false,
    paypal: true,
    paypal_live: false,
    mail: true,
    from: "billing@harborpine.example",
    tested: true,
    team: 1,
    customers: 0,
    ...setup,
  },
  ...firstDay(),
});

const Blank = { template: "<p>page</p>" };
let router: Router;
function makeRouter(): Router {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/setup", name: "admin-setup", component: SetupView },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
      { path: "/", name: "admin-home", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
    ],
  });
  return router;
}

// open opens the setup page as the guard leaves it: with how setup stands asked of the server.
async function open(state: SetupState = empty()): Promise<VueWrapper> {
  useAdminSessionStore().setup = state;
  await makeRouter().push("/setup");
  wrapper = mount(SetupView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// step mounts one step on its own, with Sam signed in, as the page does once the account is made.
async function step(component: unknown, props: Record<string, unknown> = {}): Promise<VueWrapper> {
  useAdminSessionStore().me = sam;
  await makeRouter().push("/setup");
  wrapper = mount(component as typeof SetupMail, { props, global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// field is the control a label names: the label that says just that, else the first that starts with it, as PayPal's
// Secret and Stripe's Secret key are told apart.
function field(w: VueWrapper, label: string) {
  const labels = w.findAll("label");
  const found = labels.find((l) => l.text() === label) ?? labels.find((l) => l.text().startsWith(label));
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return w.get(`[id="${found.attributes("for")}"]`);
}
function button(w: VueWrapper, label: string) {
  const found = w.findAll("button").find((b) => b.text() === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}
const said = (text: string) => text.replace(/\s+/g, " ").trim();
// database is the database box as it reads: its sentence, and the variables that set it.
function database(w: VueWrapper): [string, string[]] {
  const box = w.get('[role="status"]');
  const tags = box.get(".gap-1");
  return [said(box.text().replace(tags.text(), "")), tags.findAll(".bc-envtag").map((tag) => tag.text())];
}
// steps are the steps as they read: the mark (its number, or a tick once done), the words, and which is the one now.
const steps = (w: VueWrapper) =>
  w.findAll(".bc-steps li").map((li) => {
    const [mark, words] = li.findAll(":scope > span");
    return [
      mark!.find("i.bi-check-lg").exists() ? "✓" : mark!.text(),
      said(words!.text()),
      li.classes().join(" "),
      li.attributes("aria-current") ?? "",
    ];
  });
const lines = (w: VueWrapper) =>
  w
    .findAll(".list-group")
    .at(0)!
    .findAll("li")
    .map((li) => [li.get(".fw-semibold").text(), li.get(".small").text()]);

async function submit(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

// typeAccount fills in the first account, with the password checked by the server as it would be.
async function typeAccount(w: VueWrapper): Promise<void> {
  await field(w, "Your name").setValue("Sam Ortiz");
  await field(w, "Username").setValue("SOrtiz");
  await field(w, "Email").setValue("sam@harborpine.example");
  answer("POST /admin/setup/checks", json({ is_common: false }));
  await field(w, "Password").setValue(PASSWORD);
  vi.advanceTimersByTime(300);
  await flushPromises();
  await field(w, "Type it again").setValue(PASSWORD);
}

describe("setting BillCycle up", () => {
  it("makes the first Admin, names the business, sets up mail, and says what was set", async () => {
    const w = await open();

    // The account, with the database the server's environment gave, and until when the page is open.
    expect(w.get("h1").text()).toBe("Set up BillCycle");
    expect(said(w.get(".badge").text())).toBe("Open until 10:42 AM");
    expect(database(w)).toEqual([
      "The database is connected. MariaDB, billcycle on db.harborpine.lan, and empty until now. It comes from the " +
        "server's environment, so it is changed there, not here.",
      ["DB_DRIVER", "DB_HOST", "DB_NAME", "DB_USER", "DB_PASSWORD"],
    ]);
    expect(steps(w)).toEqual([
      ["1", "Account", "now", "step"],
      ["2", "Business", "", ""],
      ["3", "Payments", "", ""],
      ["4", "Mail", "", ""],
      ["5", "Done", "", ""],
    ]);
    const next = () => w.get<HTMLButtonElement>('button[type="submit"]').element;
    expect(next().disabled).toBe(true);
    await typeAccount(w);
    expect(next().disabled).toBe(false);

    answer("POST /admin/setup", json({ username: "sortiz" }, 201));
    answer("POST /admin/sessions", json({ staff: sam }, 201));
    answer("GET /admin/settings", json(settings()));
    await submit(w);
    expect(sent("POST /admin/setup")).toEqual([
      { name: "Sam Ortiz", username: "SOrtiz", email: "sam@harborpine.example", password: PASSWORD },
    ]);
    expect(sent("POST /admin/sessions")).toEqual([{ username: "sortiz", password: PASSWORD }]);

    // The business, starting with the Admin's email and the browser's time zone; the window no longer matters.
    expect(w.get("h2").text()).toBe("Your business");
    expect(document.activeElement).toBe(w.get("h2").element);
    expect(w.find(".badge").exists()).toBe(false);
    expect(steps(w)).toEqual([
      ["✓", "Account, done", "done", ""],
      ["2", "Business", "now", "step"],
      ["3", "Payments", "", ""],
      ["4", "Mail", "", ""],
      ["5", "Done", "", ""],
    ]);
    expect(field(w, "Billing email").element).toHaveProperty("value", "sam@harborpine.example");
    expect(field(w, "Time zone").element).toHaveProperty("value", here);
    expect(field(w, "Currency").element).toHaveProperty("value", "USD");
    // No going back to the account, which is made; the logo's box is the one other button.
    expect(
      w
        .get(".card")
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["choose a file", "Continue"]);
    await field(w, "Business name").setValue("Harbor & Pine");
    answer("PATCH /admin/settings/general", saved(named(), ["business_name", "billing_email", "time_zone"]));
    answer("GET /admin/settings", json(named()), json(named()), json(named()));
    await submit(w);
    expect(sent("PATCH /admin/settings/general")).toEqual([
      { business_name: "Harbor & Pine", billing_email: "sam@harborpine.example", time_zone: here },
    ]);

    // Payments: Stripe's keys and PayPal's, each checked with its provider before they are saved, and the fee a payment
    // through each carries.
    expect(w.get("h2").text()).toBe("Payments");
    expect(document.activeElement).toBe(w.get("h2").element);
    expect(steps(w)).toEqual([
      ["✓", "Account, done", "done", ""],
      ["✓", "Business, done", "done", ""],
      ["3", "Payments", "now", "step"],
      ["4", "Mail", "", ""],
      ["5", "Done", "", ""],
    ]);
    expect(
      w.findAll(".border.rounded-3").map((box) => [box.get(".fw-semibold").text(), said(box.get(".badge").text())]),
    ).toEqual([
      ["Stripe", "Optional"],
      ["PayPal", "Optional"],
    ]);
    expect(field(w, "Card processing fee").element).toHaveProperty("value", "0");
    expect(field(w, "PayPal processing fee").element).toHaveProperty("value", "0");
    expect(button(w, "Check with Stripe").attributes("disabled")).toBeDefined();
    await field(w, "Publishable key").setValue("pk_live_51Pharbor");
    await field(w, "Secret key").setValue("rk_live_51Ppine");
    answer(
      "POST /admin/settings/stripe/checks",
      json({ account: { id: "acct_1Pharbor", name: "Harbor & Pine LLC", live: true }, problems: [] }),
    );
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    const keys = { stripe_publishable_key: "pk_live_51Pharbor", stripe_secret_key: "rk_live_51Ppine" };
    expect(sent("POST /admin/settings/stripe/checks")).toEqual([keys]);
    expect(said(w.get('[role="status"]').text())).toBe("Harbor & Pine LLC, live mode");
    await field(w, "Card processing fee").setValue("2.9");
    expect(button(w, "Check with PayPal").attributes("disabled")).toBeDefined();
    await field(w, "Client ID").setValue("AZx7mQharbor");
    await field(w, "Secret").setValue("EJk2pine");
    const hookless =
      "No webhook of the app sends events to https://billing.harborpine.example/api/v1/webhooks/paypal. Add one in " +
      "PayPal’s developer dashboard, with these events: PAYMENT.CAPTURE.COMPLETED.";
    answer(
      "POST /admin/settings/paypal/checks",
      json({
        account: { name: "Harbor & Pine LLC", email: "billing@harborpine.example", live: true, vault: true },
        webhook_id: "",
        problems: [hookless],
      }),
    );
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    const paypalKeys = { paypal_client_id: "AZx7mQharbor", paypal_secret: "EJk2pine" };
    expect(sent("POST /admin/settings/paypal/checks")).toEqual([paypalKeys]);
    expect(w.findAll('[role="status"]').map((status) => said(status.text()))).toEqual([
      "Harbor & Pine LLC, live mode",
      "Harbor & Pine LLC, live",
    ]);
    expect(
      w
        .findAll(".border.rounded-3")[1]!
        .findAll("ul li")
        .map((li) => li.text()),
    ).toEqual([hookless]);
    // A percent with a comma, and its sign, is read as it is meant.
    await field(w, "PayPal processing fee").setValue("3,49%");
    answer("PATCH /admin/settings/stripe", saved(named(), Object.keys(keys)));
    answer("PATCH /admin/settings/paypal", saved(named(), Object.keys(paypalKeys)));
    answer(
      "PATCH /admin/settings/payments",
      saved(named(), ["card_fee", "card_fee_percent", "paypal_fee", "paypal_fee_percent"]),
    );
    answer("GET /admin/settings", json(named()));
    await submit(w);
    expect(sent("PATCH /admin/settings/stripe")).toEqual([keys]);
    expect(sent("PATCH /admin/settings/paypal")).toEqual([paypalKeys]);
    expect(sent("PATCH /admin/settings/payments")).toEqual([
      { card_fee: true, card_fee_percent: 2.9, paypal_fee: true, paypal_fee_percent: 3.49 },
    ]);

    // Sending mail, tried before it is saved, from somebody other than the business's own.
    expect(w.get("h2").text()).toBe("Sending mail");
    expect(field(w, "Send as").attributes("placeholder")).toBe("Harbor & Pine <sam@harborpine.example>");
    expect(field(w, "Send a test to").element).toHaveProperty("value", "sam@harborpine.example");
    await field(w, "Mail server").setValue("smtp.harborpine.example");
    await field(w, "Port").setValue("465/tls");
    await field(w, "Username").setValue("billing@harborpine.example");
    await field(w, "Password").setValue("s3cret-pass");
    await field(w, "Send as").setValue("Harbor & Pine Billing <billing@harborpine.example>");
    answer("POST /admin/settings/mail/tests", tested({ server: "smtp.harborpine.example:465", reply: "250 OK" }));
    await button(w, "Send test").trigger("click");
    await flushPromises();
    const typed = {
      from_name: "Harbor & Pine Billing",
      from_address: "billing@harborpine.example",
      smtp_host: "smtp.harborpine.example",
      smtp_port: 465,
      smtp_security: "tls",
      smtp_username: "billing@harborpine.example",
      smtp_password: "s3cret-pass",
    };
    expect(sent("POST /admin/settings/mail/tests")).toEqual([{ to: "sam@harborpine.example", settings: typed }]);
    expect(said(w.get(".alert-success").text())).toMatch(
      /^The mail server took the test at .+\. Look for it at sam@harborpine\.example\.$/,
    );
    answer("PATCH /admin/settings/mail", saved(named(), Object.keys(typed)));
    answer(
      "GET /admin/home",
      json(home({ payments: false, cards: false, paypal: false, provider: "stripe", live: true, keys: true })),
    );
    answer("GET /admin/settings", json(withPayPal({ paypal_client_id: "AZx7mQharbor", paypal_live: true })));
    await submit(w);
    expect(sent("PATCH /admin/settings/mail")).toEqual([typed]);

    // Done: what was saved, as the server says it, and what can wait.
    expect(w.get("h1").text()).toBe("BillCycle is ready");
    expect(document.activeElement).toBe(w.get("h1").element);
    expect(steps(w)).toEqual([
      ["✓", "Account, done", "done", ""],
      ["✓", "Business, done", "done", ""],
      ["✓", "Payments, done", "done", ""],
      ["✓", "Mail, done", "done", ""],
      ["✓", "Done, done", "done", ""],
    ]);
    expect(lines(w)).toEqual([
      ["Database", "MariaDB, billcycle on db.harborpine.lan, from the server's environment"],
      ["Admin", "Sam Ortiz, signs in as sortiz"],
      ["Business", "Harbor & Pine · US dollars · Eastern time"],
      ["Payments", "Stripe’s and PayPal’s keys are saved: add their payment events to finish"],
      ["Mail", "From billing@harborpine.example, test sent"],
    ]);
    const links = w.findAll("a.btn").map((a) => [a.text(), a.attributes("href")]);
    expect(links).toEqual([
      ["Open", "/settings/data/import"],
      ["Open", "/settings/team"],
      ["Open", "/settings/signin"],
      ["Open BillCycle", "/"],
    ]);
    // The import comes first of what can wait, each Open described by what it opens.
    const later = w.findAll("h2 + .list-group .list-group-item");
    expect(later.map((li) => [li.get(".fw-semibold").text(), li.get(".small").text()])).toEqual([
      ["Import from another system", "Customers, invoices, quotes and payments, with their numbers"],
      ["Add your team", "Each with a temporary password, or from the directory"],
      ["Turn on directory sign-in", "AD or LDAP, with groups for roles"],
    ]);
    for (const li of later) {
      expect(w.get(`[id="${li.get("a.btn").attributes("aria-describedby")}"]`).text()).toBe(
        li.get(".fw-semibold").text(),
      );
    }
  });

  it("names the field the server refused, and makes nobody", async () => {
    const w = await open();
    await typeAccount(w);
    const refusal =
      "A username is up to 64 letters, digits, dots, dashes and underscores, starting with a letter or digit.";
    answer(
      "POST /admin/setup",
      json({ error: refusal, code: "validation_failed", details: { field: "username" } }, 422),
    );
    await submit(w);
    expect(field(w, "Username").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(refusal);
    expect(sent("POST /admin/sessions")).toEqual([]);
    expect(w.get("h2").text()).toBe("Your account");
  });

  it("says how to open setup again when its thirty minutes ran out while the account was typed", async () => {
    const w = await open();
    await typeAccount(w);
    answer("POST /admin/setup", json({ error: "Setup has closed.", code: "setup_closed" }, 403));
    answer("GET /admin/setup", json(empty({ closed: true, database: null })));
    await submit(w);
    expect(w.get("h1").text()).toBe("Setup has closed");
  });

  it("leads to signing in when an account was made meanwhile, elsewhere", async () => {
    const w = await open();
    await typeAccount(w);
    answer(
      "POST /admin/setup",
      json({ error: "BillCycle has been set up already. Sign in to go on.", code: "not_found" }, 404),
    );
    answer("GET /admin/setup", json({ required: false, closed: false, open_until: null, database: null }));
    await submit(w);
    expect(router.currentRoute.value.name).toBe("admin-sign-in");
  });

  it.each(["UTC", "Asia/Kolkata"])(
    "says until when it is open by the browser's clock, whatever zone the server says before one is chosen (%s)",
    async (zone) => {
      const w = await open();
      setBusinessZone(zone);
      await flushPromises();
      expect(said(w.get(".badge").text())).toBe("Open until 10:42 AM");
    },
  );

  it("names a database in a file without a server", async () => {
    const w = await open(empty({ database: { engine: "sqlite", name: "billcycle.db", host: "" } }));
    expect(database(w)).toEqual([
      "The database is connected. SQLite, billcycle.db, and empty until now. It comes from the server's " +
        "environment, so it is changed there, not here.",
      ["DB_DRIVER", "DB_NAME"],
    ]);
  });
});

describe("setup once its thirty minutes are up", () => {
  it("says how to open it again, with the command to copy", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    const w = await open(empty({ closed: true, database: null }));
    expect(w.get("h1").text()).toBe("Setup has closed");
    expect(
      w
        .get("main")
        .findAll("li")
        .map((li) => li.text()),
    ).toEqual([
      "restart BillCycle. While the database is still empty, the page opens again for 30 minutes; or",
      "run this on the server, which asks the same questions:",
    ]);
    expect(w.get(".bc-code span").text()).toBe("billcycle setup");
    await w.get('.bc-code button[aria-label="Copy"]').trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("billcycle setup");
    expect(w.get(".bc-code button").text()).toBe("Copied");
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(w.get(".bc-code button").text()).toBe("");
  });

  it("leaves the command to select where the browser has no clipboard", async () => {
    const w = await open(empty({ closed: true, database: null }));
    expect(w.get(".bc-code span").text()).toBe("billcycle setup");
    expect(w.find(".bc-code button").exists()).toBe(false);
  });
});

describe("the business, as setup asks for it", () => {
  it("asks for the business's name before going on, without asking the server", async () => {
    answer("GET /admin/settings", json(settings()));
    const w = await step(SetupBusiness);
    await submit(w);
    expect(field(w, "Business name").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(
      "Type the business's name. It is on every invoice, receipt and email.",
    );
    expect(sent("PATCH /admin/settings/general")).toEqual([]);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("sends the language setup is read in with the business, which new customers are then written to in", async () => {
    // The server writes into the page the language the browser asks for.
    document.documentElement.lang = "de";
    answer("GET /admin/settings", json(settings()), json(named()));
    answer("PATCH /admin/settings/general", saved(named(), ["business_name", "language"]));
    const w = await step(SetupBusiness);
    await useLanguageStore().settled();
    await w.get('input[autocomplete="organization"]').setValue("Harbor & Pine");
    await submit(w);
    expect(sent("PATCH /admin/settings/general")).toEqual([expect.objectContaining({ language: "de" })]);
    expect(w.emitted("done")).toHaveLength(1);
  });

  it("names the setting the server refused", async () => {
    answer("GET /admin/settings", json(settings()));
    const w = await step(SetupBusiness);
    await field(w, "Business name").setValue("Harbor & Pine");
    await field(w, "Billing email").setValue("billing");
    const refusal = "The billing email must be an email address.";
    answer(
      "PATCH /admin/settings/general",
      json({ error: refusal, code: "validation_failed", details: { setting: "billing_email" } }, 422),
    );
    await submit(w);
    expect(field(w, "Billing email").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(refusal);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("keeps the email and time zone already chosen, and goes on saving nothing when nothing changed", async () => {
    const view = named();
    view.sections[0]!.settings[5] = setting("time_zone", "America/Chicago", {
      default: "Pacific/Chatham",
      required: true,
      changed: { at: "2026-12-07T15:20:00Z", by: "Sam Ortiz" },
    });
    answer("GET /admin/settings", json(view));
    const w = await step(SetupBusiness);
    expect(field(w, "Time zone").element).toHaveProperty("value", "America/Chicago");
    await submit(w);
    expect(sent("PATCH /admin/settings/general")).toEqual([]);
    expect(w.emitted("done")).toHaveLength(1);
  });
});

// withLogo is the settings with the branding's logo saved as file id, served where given.
function withLogo(id: number, url: string): Settings {
  const view = named();
  view.sections.push({ name: "branding", settings: [setting("logo", id, { kind: "integer", default: 0 })] });
  view.pictures = { logo: url, logo_dark: "", icon: "" };
  return view;
}
// chooseLogo picks a file in the logo's file input, as the browser's chooser does, and waits while it is read and
// uploaded.
async function chooseLogo(w: VueWrapper, file: File): Promise<void> {
  const input = w.get('input[type="file"]');
  Object.defineProperty(input.element, "files", { value: [file], configurable: true });
  await input.trigger("change");
  await vi.waitFor(() => expect(w.find(".bc-upload .spinner-border").exists()).toBe(false));
  await flushPromises();
}
const png = () => new File(["\x89PNG"], "harbor-pine.png", { type: "image/png" });
const uploadedLogo = (id: number) =>
  json(
    { id, purpose: "logo", name: "harbor-pine.png", content_type: "image/png", bytes: 4, width: 1200, height: 232 },
    201,
  );

describe("the business's logo, as setup asks for it", () => {
  it("offers a box to drop it in, which it may go on without", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupBusiness);
    const box = w.get(".bc-upload");
    expect(said(box.text())).toBe(
      "Drop your logo here, or choose a file. SVG or PNG. It goes on invoices, emails and the portal.",
    );
    expect(box.find(".bi-upload").exists()).toBe(true);
    expect(w.find("img").exists()).toBe(false);
    answer("PATCH /admin/settings/general", saved(named(), ["time_zone"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/branding")).toEqual([]);
    expect(w.emitted("done")).toHaveLength(1);
  });

  it("uploads the logo chosen, shows it, and saves it to the branding with the business", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupBusiness);
    answer("POST /admin/settings/branding/files", uploadedLogo(21));
    await chooseLogo(w, png());
    const [, init] = fetchMock.mock.calls.find(([input]) => String(input).endsWith("/branding/files"))!;
    const form = init!.body as FormData;
    expect(form.get("purpose")).toBe("logo");
    expect((form.get("file") as File).name).toBe("harbor-pine.png");
    expect(w.get("img").attributes("src")).toMatch(/^data:image\/png;base64,/);
    expect(w.get("img").attributes("alt")).toBe("Your logo");

    await field(w, "Phone").setValue("(207) 555-0199");
    answer("PATCH /admin/settings/general", saved(named(), ["phone"]));
    answer("PATCH /admin/settings/branding", saved(withLogo(21, "/brand/logo-9f.png"), ["logo"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/general")).toEqual([{ phone: "(207) 555-0199", time_zone: here }]);
    expect(sent("PATCH /admin/settings/branding")).toEqual([{ logo: 21 }]);
    expect(w.emitted("done")).toHaveLength(1);
  });

  it("shows the logo saved already, and saves it again only once another is chosen", async () => {
    answer("GET /admin/settings", json(withLogo(21, "/brand/logo-9f.png")));
    const w = await step(SetupBusiness);
    expect(w.get("img").attributes("src")).toBe("/brand/logo-9f.png");
    answer("PATCH /admin/settings/general", saved(named(), ["time_zone"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/branding")).toEqual([]);
    expect(w.emitted("done")).toHaveLength(1);
  });

  it("says why a logo was refused, and goes on only once it is saved", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupBusiness);
    const narrow = "A logo must be at least 400 pixels wide; this one is 200.";
    answer(
      "POST /admin/settings/branding/files",
      json({ error: narrow, code: "validation_failed", details: { field: "file" } }, 422),
    );
    await chooseLogo(w, png());
    expect(w.get(".invalid-feedback").text()).toBe(narrow);
    expect(w.get('input[type="file"]').attributes("aria-describedby")).toBe(
      w.get(".invalid-feedback").attributes("id"),
    );
    expect(w.find("img").exists()).toBe(false);

    await chooseLogo(w, new File(["<html>"], "logo.svg", { type: "image/svg+xml" }));
    expect(w.get(".invalid-feedback").text()).toBe("The file is not an SVG that can be read. Try it again as a PNG.");

    answer("POST /admin/settings/branding/files", uploadedLogo(22));
    await chooseLogo(w, png());
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    const gone = "The logo chosen is no longer there. Choose it again.";
    answer("PATCH /admin/settings/general", saved(named(), ["time_zone"]));
    answer(
      "PATCH /admin/settings/branding",
      json({ error: gone, code: "validation_failed", details: { setting: "logo" } }, 422),
    );
    await submit(w);
    expect(w.get(".invalid-feedback").text()).toBe(gone);
    expect(w.emitted("done")).toBeUndefined();
  });
});

describe("sending mail, as setup asks for it", () => {
  it("says when a test did not go through, and why", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    await field(w, "Mail server").setValue("smtp.harborpine.example");
    answer(
      "POST /admin/settings/mail/tests",
      tested({ sent: false, problem: "The mail server refused the password.", setting: "smtp_password" }),
    );
    await button(w, "Send test").trigger("click");
    await flushPromises();
    expect(said(w.get(".alert-danger").text())).toBe(
      "The test did not go through. The mail server refused the password.",
    );
  });

  it("says when the test was written to the server's log", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    answer("POST /admin/settings/mail/tests", tested({ log: true }));
    await button(w, "Send test").trigger("click");
    await flushPromises();
    expect(said(w.get(".alert-success").text())).toMatch(
      /^Written to the server's log at .+, as MAIL_SENDER=log is set/,
    );
  });

  it("says when by the business's clock, now that it keeps a time zone, wherever the browser is", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"], now: new Date("2026-12-07T15:42:00Z") });
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    setBusinessZone("Asia/Kolkata");
    for (const [test, says] of [
      [tested({ log: true }), "Written to the server's log at 9:12 PM, "],
      [tested({ server: "smtp.harborpine.example:587" }), "The mail server took the test at 9:12 PM. "],
    ] as const) {
      answer("POST /admin/settings/mail/tests", test);
      await button(w, "Send test").trigger("click");
      await flushPromises();
      expect(said(w.get(".alert-success").text())).toContain(says);
    }
  });

  it("leaves whichever half of Send as is the business's own to follow the business", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    await field(w, "Send as").setValue("Harbor & Pine <sam@harborpine.example>");
    await submit(w);
    expect(sent("PATCH /admin/settings/mail")).toEqual([]);
    expect(w.emitted("done")).toHaveLength(1);

    await field(w, "Send as").setValue('"Pat Moss" <sam@harborpine.example>');
    answer("PATCH /admin/settings/mail", saved(named(), ["from_name"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/mail")).toEqual([{ from_name: "Pat Moss" }]);
  });

  it("starts Send as as who mail is from, the business filling in the half not set", async () => {
    const view = named();
    view.sections[1]!.settings[0] = setting("from_name", "Harbor & Pine Billing");
    answer("GET /admin/settings", json(view));
    const w = await step(SetupMail);
    expect(field(w, "Send as").element).toHaveProperty("value", "Harbor & Pine Billing <sam@harborpine.example>");
  });

  it("says what it cannot read of Send as, and saves nothing", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    await field(w, "Send as").setValue("Harbor & Pine <billing@");
    await submit(w);
    expect(field(w, "Send as").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe("Type an address, or a name and an address in <>.");
    expect(w.emitted("done")).toBeUndefined();
  });

  it("goes back, or on without saving anything", async () => {
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupMail);
    await field(w, "Mail server").setValue("smtp.harborpine.example");
    await button(w, "Back").trigger("click");
    await button(w, "Skip for now").trigger("click");
    expect([w.emitted("back"), w.emitted("done")]).toEqual([[[]], [[]]]);
    expect(sent("PATCH /admin/settings/mail")).toEqual([]);
  });
});

describe("payments, as setup asks for them", () => {
  // payments mounts the step with its three forms read: Stripe's keys, PayPal's, and the fees.
  async function payments(view: Settings = named()): Promise<VueWrapper> {
    answer("GET /admin/settings", json(view), json(view), json(view));
    return step(SetupPayments);
  }
  const refusal = (error: string, setting = "", status = 422, code = "validation_failed") =>
    json({ error, code, details: setting ? { setting } : {} }, status);

  it("says what Stripe answered of a restricted key, and the problems it found", async () => {
    const w = await payments();
    await field(w, "Secret key").setValue("rk_test_51Pharbor");
    answer(
      "POST /admin/settings/stripe/checks",
      json({ account: { id: "", name: "", live: false }, problems: ["Card payments are not turned on."] }),
    );
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    expect(said(w.get('[role="status"]').text())).toBe("A restricted key, test mode");
    expect(w.findAll("ul li").map((li) => li.text())).toEqual(["Card payments are not turned on."]);
    // A key changed after a check is checked again.
    await field(w, "Secret key").setValue("rk_test_51Ppine");
    expect(w.find('[role="status"]').exists()).toBe(false);
  });

  it("says why Stripe could not be asked", async () => {
    const w = await payments();
    await field(w, "Secret key").setValue("sk_live_51Pwrong");
    const why = "Stripe refused the secret key. Check that it was copied whole, and that it hasn't been rolled since.";
    answer("POST /admin/settings/stripe/checks", refusal(why, "stripe_secret_key"));
    await button(w, "Check with Stripe").trigger("click");
    await flushPromises();
    expect(said(w.get('[role="alert"]').text())).toBe(why);
  });

  it("names the key the server refused, and saves no fee", async () => {
    const w = await payments();
    await field(w, "Secret key").setValue("sk_live_51Pwrong");
    const why = "Stripe's secret key goes with the publishable key.";
    answer("PATCH /admin/settings/stripe", refusal(why, "stripe_secret_key"));
    await submit(w);
    expect(field(w, "Secret key").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(why);
    expect(sent("PATCH /admin/settings/payments")).toEqual([]);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("says a refusal that names no field above the buttons", async () => {
    const w = await payments();
    await field(w, "Publishable key").setValue("pk_live_51Pharbor");
    await field(w, "Secret key").setValue("sk_live_51Ppine");
    const why = "Stripe could not be reached. Try again in a moment.";
    answer("PATCH /admin/settings/stripe", refusal(why, "", 503, "unavailable"));
    await submit(w);
    expect(said(w.get(".alert-danger").text())).toBe(why);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("names the fee the server refused", async () => {
    const w = await payments();
    await field(w, "Card processing fee").setValue("12");
    const why = "The card fee's percent must be from 0 to 10, to two decimal places at most.";
    answer("PATCH /admin/settings/payments", refusal(why, "card_fee_percent"));
    await submit(w);
    expect(sent("PATCH /admin/settings/stripe")).toEqual([]);
    expect(sent("PATCH /admin/settings/payments")).toEqual([{ card_fee: true, card_fee_percent: 12 }]);
    expect(field(w, "Card processing fee").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(why);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("asks for a percent it can read, and sends nothing", async () => {
    const w = await payments();
    await field(w, "Card processing fee").setValue("three");
    await submit(w);
    expect(w.get(".invalid-feedback").text()).toBe("Type a percent, such as 3 or 2.9, or 0 for none.");
    expect(fetchMock.mock.calls.filter(([, init]) => init?.method === "PATCH")).toEqual([]);
    await field(w, "Card processing fee").setValue("3");
    expect(w.find(".invalid-feedback").exists()).toBe(false);
  });

  it("starts the fee as it stands, turns it off with 0, and keeps a saved key unless another is typed", async () => {
    const view = named();
    const stripe = view.sections.find((s) => s.name === "stripe")!;
    stripe.settings[1] = setting("stripe_secret_key", null, { default: null, secret: true, set: true, recent: true });
    const fee = settings({ name: "Harbor & Pine", email: "sam@harborpine.example" }, 2.5).sections.at(-1)!;
    view.sections[view.sections.length - 1] = fee;
    const w = await payments(view);
    expect(field(w, "Card processing fee").element).toHaveProperty("value", "2.5");
    expect(field(w, "Secret key").attributes("placeholder")).toBe("Saved and sealed. Type another to replace it.");
    await field(w, "Card processing fee").setValue("0");
    answer("PATCH /admin/settings/payments", saved(named(), ["card_fee"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/stripe")).toEqual([]);
    expect(sent("PATCH /admin/settings/payments")).toEqual([{ card_fee: false }]);
    expect(w.emitted("done")).toEqual([[]]);
  });

  it("goes back, or on without saving anything", async () => {
    const w = await payments();
    await field(w, "Secret key").setValue("sk_live_51Ppine");
    await button(w, "Back").trigger("click");
    await button(w, "Skip for now").trigger("click");
    expect([w.emitted("back"), w.emitted("done")]).toEqual([[[]], [[]]]);
    expect(fetchMock.mock.calls.filter(([, init]) => init?.method === "PATCH")).toEqual([]);
  });

  it("says what PayPal answered of keys from an account it doesn't name, and checks keys again once changed", async () => {
    const w = await payments();
    await field(w, "Client ID").setValue("AZx7mQharbor");
    await field(w, "Secret").setValue("EJk2pine");
    answer(
      "POST /admin/settings/paypal/checks",
      json({
        account: { name: "", email: "", live: false, vault: false },
        webhook_id: "WH-6RJ12345AB0K3",
        problems: [],
      }),
    );
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(said(w.get('[role="status"]').text())).toBe("An unnamed account, sandbox");
    expect(w.find("ul").exists()).toBe(false);
    await field(w, "Client ID").setValue("AZx7mQpine");
    expect(w.find('[role="status"]').exists()).toBe(false);
  });

  it("says why PayPal could not be asked", async () => {
    const w = await payments();
    await field(w, "Client ID").setValue("AZx7mQharbor");
    await field(w, "Secret").setValue("EJk2wrong");
    const why = "PayPal refused the keys, live and sandbox. Check that both are the same app’s, copied whole.";
    answer("POST /admin/settings/paypal/checks", refusal(why, "paypal_secret"));
    await button(w, "Check with PayPal").trigger("click");
    await flushPromises();
    expect(said(w.get('[role="alert"]').text())).toBe(why);
    // A secret changed after a refusal is checked again.
    await field(w, "Secret").setValue("EJk2pine");
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it.each([
    ["the client ID", "paypal_client_id", "Client ID", "PayPal's client ID goes with the secret."],
    ["the secret", "paypal_secret", "Secret", "PayPal refused the keys, live and sandbox."],
  ])("names %s the server refused, saves Stripe's keys before, and saves no fee", async (_, setting, label, why) => {
    const w = await payments();
    await field(w, "Publishable key").setValue("pk_live_51Pharbor");
    await field(w, "Secret key").setValue("sk_live_51Ppine");
    await field(w, "Client ID").setValue("AZx7mQharbor");
    await field(w, "Secret").setValue("EJk2pine");
    await field(w, "PayPal processing fee").setValue("3.49");
    answer("PATCH /admin/settings/stripe", saved(named(), ["stripe_publishable_key", "stripe_secret_key"]));
    answer("PATCH /admin/settings/paypal", refusal(why, setting));
    await submit(w);
    expect(sent("PATCH /admin/settings/paypal")).toEqual([
      { paypal_client_id: "AZx7mQharbor", paypal_secret: "EJk2pine" },
    ]);
    expect(field(w, label).classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(why);
    expect(sent("PATCH /admin/settings/payments")).toEqual([]);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("names PayPal's fee the server refused, and asks for a percent it can read", async () => {
    const w = await payments();
    await field(w, "PayPal processing fee").setValue("three");
    await submit(w);
    expect(w.get(".invalid-feedback").text()).toBe("Type a percent, such as 3 or 2.9, or 0 for none.");
    expect(field(w, "PayPal processing fee").classes()).toContain("is-invalid");
    expect(fetchMock.mock.calls.filter(([, init]) => init?.method === "PATCH")).toEqual([]);
    await field(w, "PayPal processing fee").setValue("12");
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    const why = "PayPal's fee's percent must be from 0 to 10, to two decimal places at most.";
    answer("PATCH /admin/settings/payments", refusal(why, "paypal_fee_percent"));
    await submit(w);
    expect(sent("PATCH /admin/settings/payments")).toEqual([{ paypal_fee: true, paypal_fee_percent: 12 }]);
    expect(field(w, "PayPal processing fee").classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe(why);
    expect(w.emitted("done")).toBeUndefined();
  });

  it("starts PayPal's fee as it stands, turns it off with 0, and keeps a saved secret unless another is typed", async () => {
    const view = withPayPal({ paypal_client_id: "AZx7mQharbor" });
    const fees = view.sections.at(-1)!.settings;
    fees.find((f) => f.name === "paypal_fee")!.value = true;
    fees.find((f) => f.name === "paypal_fee_percent")!.value = 3.25;
    const w = await payments(view);
    expect(field(w, "Client ID").element).toHaveProperty("value", "AZx7mQharbor");
    expect(field(w, "Secret").attributes("placeholder")).toBe("Saved and sealed. Type another to replace it.");
    expect(field(w, "PayPal processing fee").element).toHaveProperty("value", "3.25");
    await field(w, "PayPal processing fee").setValue("0");
    answer("PATCH /admin/settings/payments", saved(named(), ["paypal_fee"]));
    await submit(w);
    expect(sent("PATCH /admin/settings/paypal")).toEqual([]);
    expect(sent("PATCH /admin/settings/payments")).toEqual([{ paypal_fee: false }]);
    expect(w.emitted("done")).toEqual([[]]);
  });

  it("says why the settings could not be read", async () => {
    answer("GET /admin/settings", json({ error: "The database did not answer.", code: "unavailable" }, 503));
    answer("GET /admin/settings", json(named()));
    const w = await step(SetupPayments);
    expect(w.get(".alert-danger").text()).toBe("The database did not answer.");
    expect(w.find(".border.rounded-3").exists()).toBe(false);
  });
});

describe("what setup set", () => {
  // done mounts Done with how the home page says setup stands, and PayPal's settings as given.
  async function done(setup: Partial<Home["setup"]>, paypal: Record<string, Setting["value"]> = {}) {
    answer("GET /admin/home", json(home(setup)));
    answer("GET /admin/settings", json(withPayPal(paypal)));
    return step(SetupDone, { database: null });
  }
  const icons = (w: VueWrapper) =>
    w
      .findAll(".list-group")
      .at(0)!
      .findAll("li > i")
      .map((i) => (i.classes().includes("bi-check-circle-fill") ? "done" : "waits"));

  it("says mail waits when it was skipped", async () => {
    const w = await done({ mail: false, from: "", tested: false });
    expect(lines(w)).toEqual([
      ["Admin", "Sam Ortiz, signs in as sortiz"],
      ["Business", "Harbor & Pine · US dollars · Eastern time"],
      ["Payments", "The development stand-ins take them for Stripe and PayPal, and move no money"],
      ["Mail", "Not set up yet: email waits until it is, under Settings › Sending mail."],
    ]);
    expect(icons(w)).toEqual(["done", "done", "done", "waits"]);
  });

  // Stripe as Home says it, PayPal from its settings: keys alone, or connected once PayPal named the app's webhook.
  const stripeWaits = { payments: false, cards: false, paypal: false, provider: "stripe" };
  const keys = { paypal_client_id: "AZx7mQharbor" };
  const hooked = { ...keys, paypal_webhook_id: "WH-6RJ12345AB0K3" };
  it.each([
    [
      "neither",
      stripeWaits,
      {},
      "Not set up yet: customers pay online once Stripe or PayPal is connected, under Settings › Payments.",
      "waits",
    ],
    ["Stripe connected", { provider: "stripe", live: false, keys: true }, {}, "Stripe connected, test mode", "done"],
    ["PayPal's keys", stripeWaits, keys, "PayPal’s keys are saved: add its payment events to finish", "waits"],
    ["PayPal connected", stripeWaits, hooked, "PayPal connected, sandbox mode", "done"],
    [
      "both keys",
      { ...stripeWaits, keys: true },
      keys,
      "Stripe’s and PayPal’s keys are saved: add their payment events to finish",
      "waits",
    ],
    [
      "Stripe connected, PayPal's keys",
      { provider: "stripe", live: true, keys: true },
      keys,
      "Stripe connected, live mode; PayPal’s keys are saved: add its payment events to finish",
      "done",
    ],
    [
      "Stripe's keys, PayPal connected",
      { ...stripeWaits, keys: true },
      { ...hooked, paypal_live: true },
      "Stripe’s keys are saved: add its payment events to finish; PayPal connected, live mode",
      "done",
    ],
    [
      "the stand-in",
      {},
      hooked,
      "The development stand-ins take them for Stripe and PayPal, and move no money",
      "done",
    ],
  ])("says payments as they stand: %s", async (_, setup, paypal, words, icon) => {
    const w = await done(setup, paypal);
    expect(lines(w)[2]).toEqual(["Payments", words]);
    expect(icons(w)[2]).toBe(icon);
  });

  const admin = ["Admin", "Sam Ortiz, signs in as sortiz"];
  it.each([
    ["the home page", "GET /admin/home", "GET /admin/settings", json(named()), [admin]],
    [
      "PayPal's settings",
      "GET /admin/settings",
      "GET /admin/home",
      json(home()),
      [
        admin,
        ["Business", "Harbor & Pine · US dollars · Eastern time"],
        ["Payments", "The development stand-ins take them for Stripe and PayPal, and move no money"],
        ["Mail", "From billing@harborpine.example, test sent"],
      ],
    ],
  ])("says why when %s cannot be read", async (_, fails, reads, read, shown) => {
    answer(fails, json({ error: "The database did not answer.", code: "unavailable" }, 503));
    answer(reads, read);
    const w = await step(SetupDone, { database: null });
    expect(w.get(".alert-danger").text()).toBe("The database did not answer.");
    expect(lines(w)).toEqual(shown);
  });
});
