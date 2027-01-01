// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type {
  Health,
  ServerDirectory,
  ServerDirectoryStep,
  ServerEvents,
  ServerReport,
  ServerWorker,
  Setting,
  Settings,
} from "@/features/settings/api";
import ServerView from "@/features/settings/ServerView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { setBusinessZone } from "@/utils/dates";

// The tests run at 5 PM on Dec 7 wherever they run, so that the times read the same in every time zone. The page's
// look every minute runs on the same clock.
const NOW = new Date(2026, 11, 7, 17, 0);
const at = (day: number, hour: number, minute: number) => new Date(2026, 11, day, hour, minute).toISOString();

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
// answers are the server's, by "METHOD path", each given once, in order.
let answers: Record<string, Array<() => Response>> = {};
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  vi.setSystemTime(NOW);
  answers = {};
  fetchMock.mockImplementation(async (input, init) => {
    const key = `${init?.method ?? "GET"} ${String(input)}`;
    const answer = answers[key]?.shift();
    if (!answer) {
      throw new Error(`nothing to answer ${key}`);
    }
    return answer();
  });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

function answer(key: string, ...bodies: Array<() => Response>): void {
  (answers[key] ??= []).push(...bodies);
}
const calls = (key: string) => fetchMock.mock.calls.filter(([p, i]) => `${i?.method ?? "GET"} ${String(p)}` === key);

const setting = (name: string, value: Setting["value"], more: Partial<Setting> = {}): Setting => ({
  name,
  kind: "text",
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

// The server's settings, as the server sends every setting: the level at info, debug for an hour once chosen.
function view(change: Record<string, Partial<Setting>> = {}, debugEndsAt: string | null = null): Settings {
  const server = [
    setting("log_level", "info", { choices: ["debug", "info", "warn", "error"] }),
    setting("debug_for", "1h", { choices: ["1h", "24h", "until_changed"] }),
    ...Object.entries({
      subscriptions_at: "06:00",
      milestones_at: "06:00",
      autopay_at: "07:00",
      reminders_at: "07:00",
      domain_check_at: "06:00",
      card_expiry_at: "09:00",
    }).map(([name, at]) => setting(name, at, { choices: ["00:00", "06:00", "07:00", "09:00", "18:30"] })),
  ].map((s) => ({ ...s, ...change[s.name] }));
  const general = [{ ...setting("time_zone", "America/New_York"), ...change.time_zone }];
  return {
    sections: [
      { name: "general", settings: general },
      { name: "server", settings: server },
    ],
    health: { mail: "ok", server: "ok" },
    debug_ends_at: debugEndsAt,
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

const worker = (name: string, more: Partial<ServerWorker> = {}): ServerWorker => ({
  name,
  every_seconds:
    {
      mail: 10,
      bounces: 300,
      payment_events: 15,
      sending: 60,
      reminders: 86_400,
      subscriptions: 86_400,
      milestones: 86_400,
      card_expiry: 86_400,
      domain_check: 86_400,
    }[name] ?? 3600,
  runs_at:
    {
      subscriptions: "06:00",
      milestones: "06:00",
      autopay: "07:00",
      reminders: "07:00",
      domain_check: "06:00",
      card_expiry: "09:00",
    }[name] ?? null,
  state: "ok",
  last_run_at:
    {
      mail: at(7, 16, 59),
      bounces: at(7, 16, 56),
      payment_events: at(7, 16, 59),
      reminders: at(7, 7, 0),
      subscriptions: at(7, 6, 0),
      milestones: at(7, 6, 0),
      card_expiry: at(7, 9, 0),
      domain_check: at(7, 6, 0),
    }[name] ?? at(7, 16, 0),
  failing_since: null,
  problem: "",
  late: false,
  count: { reminders: 3, subscriptions: 12, milestones: 2, card_expiry: 1, domain_check: 1 }[name] ?? 0,
  next_on: null,
  ...more,
});

// Stripe's events, the last this afternoon, all processed.
const stripe = (more: Partial<ServerEvents> = {}): ServerEvents => ({
  state: "ok",
  provider: "stripe",
  last_at: at(7, 16, 2),
  failed: 0,
  catch_up_failing_since: null,
  catch_up_problem: "",
  ...more,
});

// A server where everything runs: MariaDB, mail last sent this morning, Stripe's last event this afternoon, every
// worker lately.
function report(more: Partial<ServerReport> = {}): ServerReport {
  return {
    version: "1.0.0",
    started_at: new Date(2026, 10, 30, 2, 14).toISOString(),
    checked_at: NOW.toISOString(),
    database: {
      state: "ok",
      engine: "mariadb",
      version: "11.4.2",
      where: "10.0.4.12",
      took_ms: 2,
      missing: [],
      problem: "",
    },
    mail: {
      state: "ok",
      held: false,
      failing_since: null,
      problem: "",
      last_sent_at: at(7, 9, 31),
      last_subject: "Choose a new password for BillCycle",
      queued: 0,
    },
    events: [stripe()],
    failed_events: 0,
    workers: [
      worker("subscriptions"),
      worker("milestones"),
      worker("reminders"),
      worker("mail"),
      worker("bounces"),
      worker("domain_check"),
      worker("payment_events"),
      worker("card_expiry"),
      worker("sending"),
      worker("cleanup"),
    ],
    environment: {
      addr: "0.0.0.0:8080",
      public_url: "https://billing.harborpine.example",
      admin_addr: "",
      admin_url: "",
      app_env: "production",
      app_env_built_in: false,
      log_format: "json",
      database_driver: "mysql",
      database: "10.0.4.12:3306/billcycle",
      secret_key_set: true,
      trusted_proxies: ["10.0.4.1"],
      mail_sender: "smtp",
      billing_provider: "stripe",
    },
    directory: null,
    health: { mail: "ok", server: "ok" },
    ...more,
  };
}

// Mail failing since 9:40 AM, with two emails waiting for it.
const FAILING = "could not reach mail.harborpine.example:587: it did not answer in time";
const failing = (): ServerReport => {
  const r = report();
  return report({
    mail: { ...r.mail, state: "danger", failing_since: at(7, 9, 40), problem: FAILING, queued: 2 },
    workers: [worker("mail", { state: "danger", failing_since: at(7, 9, 40), problem: FAILING }), worker("cleanup")],
    health: { mail: "danger", server: "danger" },
  });
};

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.server"] };
const billing: Staff = { ...sam, name: "Lee Chen", role: "billing", permissions: ["settings.read"] };
const Blank = { template: "<p>page</p>" };

async function open(me: Staff = admin, r: ServerReport = report(), settings: Settings = view()) {
  useAdminSessionStore().me = me;
  answer("GET /api/v1/admin/settings", () => json(settings));
  answer("GET /api/v1/admin/server", () => json(r));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: ServerView },
      { path: "/settings/data", name: "admin-settings-data", component: Blank },
      { path: "/payment-events/:event?", name: "admin-payment-events", component: Blank },
      { path: "/emails", name: "admin-emails", component: Blank },
    ],
  });
  await router.push("/settings/server");
  wrapper = mount(ServerView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// section is a section of the page, by its title.
function section(w: VueWrapper, title: string) {
  const found = w.findAll("section.card").find((s) => s.get("h2").text() === title);
  if (!found) {
    throw new Error(`no section ${title}`);
  }
  return found;
}
// items are a section's list, each item's words as they read.
const items = (w: VueWrapper, title: string) =>
  section(w, title)
    .findAll(".list-group-item")
    .map((li) =>
      li
        .findAll(".fw-semibold, .small > div, .small.text-nowrap, .small.text-body-secondary")
        .map((x) => x.text())
        .join(" | "),
    );
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text().startsWith(title));
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
const source = (w: VueWrapper, title: string) =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const dot = (w: VueWrapper, label: string) =>
  w
    .findAll(".bc-sidenav a")
    .find((a) => a.text().startsWith(label))!
    .find(".bc-dot");

describe("Settings › Server", () => {
  it("says how each part stands, how each worker last fared, and what the environment set", async () => {
    const w = await open();
    expect(items(w, "Health")).toEqual([
      "BillCycle 1.0.0 | Up since Nov 30, 2:14 AM | Running",
      "Database | MariaDB 11.4.2 at 10.0.4.12 answered in 2 ms. Its tables are up to date. | Running",
      "Stripe | Last payment event today, 4:02 PM. All processed. | Running",
      "Mail | Last sent today, 9:31 AM. | Running",
    ]);
    expect(items(w, "Workers")).toEqual([
      "Subscriptions | Issues the day’s subscription invoices and emails them, and ends cancelled subscriptions when the period paid for runs out. Daily at 6:00 AM. | Last run today, 6:00 AM | 12 invoices issued",
      "Milestones | Drafts the invoices of the day’s milestones, for staff to send. Daily at 6:00 AM. | Last run today, 6:00 AM | 2 invoices drafted",
      "Reminders and late fees | Sends reminders and adds late fees, as Late fees sets them. Daily at 7:00 AM. | Last run today, 7:00 AM | 3 reminders sent",
      "Mail | Sends what is in the outbox, and tries again when the server is down. Every 10 seconds. | Last run today, 4:59 PM | Sent: Choose a new password for BillCycle",
      "Bounced email | Reads the mailbox bounces go to, and marks the emails that came back as failed. Every 5 minutes. | Last run today, 4:56 PM | Nothing new",
      "Domain check | Checks that your domain lets the mail server send for it: SPF, DKIM and DMARC. Daily at 6:00 AM. | Last run today, 6:00 AM | 1 record needs a look",
      "Payment events | Records what Stripe and PayPal report, and retries any that failed. As events arrive. | Last run today, 4:59 PM | All processed",
      "Card expiry | Reminds customers whose saved card is about to expire. Daily at 9:00 AM. | Last run today, 9:00 AM | 1 card ending this month",
      "Scheduled sends | Sends the invoices scheduled to be sent later, when their time comes. Every minute. | Last run today, 4:00 PM | Done",
      "Clean-up | Removes expired sign-in links, password reset links, support codes and sessions. Every hour. | Last run today, 4:00 PM | Done",
    ]);
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(dot(w, "Server").classes()).toContain("ok");
    expect(dot(w, "Sending mail").classes()).toContain("ok");

    const env = (title: string) => row(w, title).get<HTMLInputElement>("input").element;
    expect(env("Listen address").value).toBe("0.0.0.0:8080");
    expect(source(w, "Listen address")).toBe("ADDR Set in the server's environment, so it is changed there");
    expect(env("Public address").value).toBe("https://billing.harborpine.example");
    expect([env("Admin's own address").value, env("Admin's own address").placeholder]).toEqual(["", "Not set"]);
    expect(row(w, "Admin's own address").get("p").text()).toContain(
      "Not set: admin is at /admin on the public address.",
    );
    expect(source(w, "Admin's own address")).toBe(
      "ADMIN_ADDR ADMIN_PUBLIC_URL Set in the server's environment, so it is changed there",
    );
    expect(env("Running as").value).toBe("production");
    expect(source(w, "Running as")).toBe("APP_ENV Set in the server's environment, so it is changed there");
    expect(env("Log format").value).toBe("json");
    expect(env("Database").value).toBe("10.0.4.12:3306/billcycle");
    expect(row(w, "Database").get("p").text()).toBe(
      "MariaDB here; MySQL, PostgreSQL and SQLite work too. The password is never shown.",
    );
    expect(source(w, "Database")).toBe(
      "DB_DRIVER DB_HOST DB_PORT DB_NAME DB_USER DB_PASSWORD Set in the server's environment, so it is changed there",
    );
    expect(env("Secret key").value).toBe("Set · never shown");
    expect(env("Trusted proxies").value).toBe("10.0.4.1");
    expect([env("Development stand-ins").value, env("Development stand-ins").placeholder]).toEqual(["", "Not set"]);
    expect(row(w, "Listen address").get("fieldset").attributes("disabled")).toBeDefined();
  });

  it("says a release runs in production because it was built to, naming no variable to change", async () => {
    const r = report();
    const w = await open(admin, { ...r, environment: { ...r.environment, app_env_built_in: true } });
    expect(source(w, "Running as")).toBe("Built in, so nothing on the server changes it");
    expect(row(w, "Running as").get("fieldset").attributes("disabled")).toBeDefined();
    expect(source(w, "Log format")).toBe("LOG_FORMAT Set in the server's environment, so it is changed there");
  });

  it("says where admin is, and listens, when it has an address of its own", async () => {
    const r = report();
    const environment = {
      ...r.environment,
      admin_addr: "10.0.4.12:8081",
      admin_url: "https://admin.harborpine.example",
    };
    const w = await open(admin, { ...r, environment });
    const own = row(w, "Admin's own address");
    expect(own.get<HTMLInputElement>("input").element.value).toBe("https://admin.harborpine.example");
    expect(own.get("p").text()).toBe(
      "Admin is here alone, off the public address, on a listener of its own at 10.0.4.12:8081.",
    );
  });

  it("says mail is failing at the top, in Health, among the workers and in the side nav", async () => {
    const w = await open(admin, failing());
    const alarm = w.get(".alert-danger");
    expect(alarm.text()).toContain(
      "Mail is failing since 9:40 AM. Emails wait in the outbox, and go out once the mail server answers.",
    );
    expect(alarm.get("a").attributes("href")).toBe("/settings/mail");
    expect(items(w, "Health")[3]).toBe(
      "Mail | Could not reach mail.harborpine.example:587 since 9:40 AM: it did not answer in time. | Failing",
    );
    const mail = section(w, "Workers").findAll(".list-group-item")[0]!;
    expect(mail.classes()).toContain("list-group-item-danger");
    expect(items(w, "Workers")[0]).toContain(
      "Last run today, 4:59 PM | Failing since 9:40 AM · mail waits in the outbox",
    );
    expect(dot(w, "Server").classes()).toContain("danger");
    expect(dot(w, "Sending mail").classes()).toContain("danger");
    expect(w.findAll(".bc-sidenav .visually-hidden").map((s) => s.text())).toEqual(["Failing", "Failing"]);
  });

  it("says how the directory does while it is on, and that it is left alone after it refused the bind account", async () => {
    const step = (more: Partial<ServerDirectoryStep>): ServerDirectoryStep => ({
      name: "reach",
      server: "ldaps://dc1.harborpine.example",
      why: "not_answering",
      detail: "connection refused",
      ...more,
    });
    const directory = (more: Partial<ServerDirectory>): ServerDirectory => ({
      state: "ok",
      server: "ldaps://dc1.harborpine.example:636",
      took_ms: 84,
      failed: [],
      unusable: "",
      asked_at: at(7, 16, 59),
      next_at: at(7, 17, 0),
      ...more,
    });
    const said = async (d: ServerDirectory, health: Health) => {
      wrapper?.unmount();
      const w = await open(admin, report({ directory: d, health: { mail: "ok", signin: health, server: health } }));
      return [items(w, "Health").at(-1), dot(w, "Staff sign-in").classes(health)];
    };
    expect(await said(directory({}), "ok")).toEqual([
      "Directory | dc1.harborpine.example answered in 84 ms. | Running",
      true,
    ]);
    expect(
      await said(
        directory({ state: "warn", server: "ldap://dc2.harborpine.example", took_ms: 0, failed: [step({})] }),
        "warn",
      ),
    ).toEqual([
      "Directory | dc1.harborpine.example is not answering: connection refused. dc2.harborpine.example answered in " +
        "under 1 ms. | Needs a look",
      true,
    ]);
    const refused = step({ name: "bind", why: "refused", detail: "invalid credentials (LDAP 49)" });
    expect(
      await said(directory({ state: "danger", server: "", failed: [refused], next_at: at(7, 17, 14) }), "danger"),
    ).toEqual([
      "Directory | dc1.harborpine.example refused the bind account: invalid credentials (LDAP 49). It is asked again at " +
        "5:14 PM, not sooner, so that the directory does not lock the account out. | Failing",
      true,
    ]);
    const others: [Partial<ServerDirectoryStep>, string][] = [
      [{ why: "not_trusted", detail: "x509: unknown authority" }, "showed a certificate that is not trusted here"],
      [{ why: "not_encrypted", detail: "StartTLS refused" }, "would not encrypt the connection"],
      [{ name: "bind", why: "otherwise", detail: "busy" }, "would not take the bind account"],
      [{ name: "base", why: "otherwise", detail: "no such object (LDAP 32)" }, "could not search the base DN"],
    ];
    for (const [more, words] of others) {
      const s = step(more);
      expect((await said(directory({ state: "danger", server: "", failed: [s] }), "danger"))[0]).toBe(
        `Directory | dc1.harborpine.example ${words}: ${s.detail}. | Failing`,
      );
    }
    expect(
      (
        await said(directory({ state: "danger", server: "", unusable: "Give the bind account's password." }), "danger")
      )[0],
    ).toBe("Directory | The saved settings cannot be used: Give the bind account's password. | Failing");
  });

  it("says a database that doesn't answer, or lacks what this version needs", async () => {
    const r = report();
    const down = await open(
      admin,
      report({
        // Not answering, it doesn't say what it is: the environment's driver does.
        database: {
          ...r.database,
          state: "danger",
          engine: "",
          version: "",
          problem: "dial tcp 10.0.4.12:3306: connection refused",
        },
        health: { mail: "ok", server: "danger" },
      }),
    );
    expect(items(down, "Health")[1]).toBe(
      "Database | The database at 10.0.4.12 did not answer: dial tcp 10.0.4.12:3306: connection refused | Failing",
    );
    expect(row(down, "Database").get("p").text()).toBe(
      "MySQL here; MariaDB, PostgreSQL and SQLite work too. The password is never shown.",
    );
    down.unmount();

    const old = await open(
      admin,
      report({ database: { ...r.database, state: "danger", missing: ["exports", "payments.provider_fee"] } }),
    );
    expect(items(old, "Health")[1]).toBe(
      "Database | MariaDB 11.4.2 at 10.0.4.12 answered in 2 ms. It is missing what this version needs: exports and payments.provider_fee. | Failing",
    );
  });

  it("names an engine and a worker it has no words for as the server does", async () => {
    const r = report();
    const w = await open(
      admin,
      report({
        database: { ...r.database, engine: "cockroachdb", version: "24.3" },
        environment: { ...r.environment, database_driver: "cockroachdb" },
        workers: [worker("archive")],
      }),
    );
    expect(items(w, "Health")[1]).toContain("cockroachdb 24.3 at 10.0.4.12 answered in 2 ms.");
    expect(row(w, "Database").find("p").exists()).toBe(false);
    expect(source(w, "Database")).toBe("DB_DRIVER Set in the server's environment, so it is changed there");
    expect(items(w, "Workers")).toEqual(["archive |  | Last run today, 4:00 PM | Done"]);
  });

  it("says mail written to the log, mail that has not been needed yet, and trouble said in a word", async () => {
    const r = report();
    const quiet = { last_sent_at: null, last_subject: "" };
    const health = async (more: Partial<ServerReport>) => {
      const w = await open(admin, report({ ...more, workers: [worker("mail")] }));
      const said = [items(w, "Health").at(-1), items(w, "Workers")[0]!.split(" | ").at(-1)];
      w.unmount();
      wrapper = null;
      return said;
    };
    expect(await health({ environment: { ...r.environment, mail_sender: "log" } })).toEqual([
      "Mail | Each email is written to the server's log instead of being sent, as MAIL_SENDER=log says. | Running",
      "Sent: Choose a new password for BillCycle",
    ]);
    expect(await health({ mail: { ...r.mail, ...quiet } })).toEqual([
      "Mail | Nothing sent yet. | Running",
      "Nothing sent yet",
    ]);
    // What went wrong is a sentence of its own, however the server put it.
    const trouble = (problem: string) =>
      health({ mail: { ...r.mail, state: "danger", failing_since: at(7, 9, 40), problem } });
    expect((await trouble("the mail server hung up"))[0]).toBe(
      "Mail | The mail server hung up since 9:40 AM. | Failing",
    );
    expect((await trouble("the mail server said no: 550 Go away."))[0]).toBe(
      "Mail | The mail server said no since 9:40 AM: 550 Go away. | Failing",
    );
  });

  it("says a worker that is late, and what went wrong for one in trouble", async () => {
    const w = await open(
      admin,
      report({
        workers: [
          worker("mail", { state: "warn", late: true, last_run_at: at(7, 16, 40) }),
          worker("cleanup", {
            state: "danger",
            failing_since: at(6, 23, 0),
            problem: "delete ended sessions: database is locked",
          }),
        ],
        health: { mail: "ok", server: "danger" },
      }),
    );
    expect(items(w, "Workers")[0]).toContain("Last run today, 4:40 PM | Late: it should have run again by now");
    expect(items(w, "Workers")[1]).toContain(
      "Last run today, 4:00 PM | Failing since yesterday, 11:00 PM | Delete ended sessions: database is locked",
    );
  });

  it("says mail held for want of a server, the stand-ins, and a worker not run yet", async () => {
    const r = report();
    const w = await open(
      admin,
      report({
        mail: { ...r.mail, state: "warn", held: true, last_sent_at: null, last_subject: "" },
        events: [stripe({ provider: "dev", last_at: null }), stripe({ provider: "dev_paypal", last_at: null })],
        workers: [worker("mail", { last_run_at: null }), worker("cleanup")],
        environment: {
          ...r.environment,
          mail_sender: "log",
          billing_provider: "dev",
          secret_key_set: false,
          database_driver: "sqlite",
          database: "billcycle.db",
        },
        database: { ...r.database, engine: "sqlite", version: "3.47.2", where: "billcycle.db", took_ms: 0 },
      }),
    );
    expect(items(w, "Health").slice(1)).toEqual([
      "Database | SQLite 3.47.2 in billcycle.db answered in under 1 ms. Its tables are up to date. | Running",
      "Stripe stand-in | Last payment event none yet. All processed. | Running",
      "PayPal stand-in | Last payment event none yet. All processed. | Running",
      "Mail | Email waits in the outbox until Sending mail has a server and an address to send from. | Needs a look",
    ]);
    expect(items(w, "Workers")[0]).toContain("Every 10 seconds. | Not run yet");
    expect(row(w, "Secret key").get<HTMLInputElement>("input").element.value).toBe(
      "Not set · the published development key",
    );
    expect(row(w, "Development stand-ins").get<HTMLInputElement>("input").element.value).toBe(
      "MAIL_SENDER=log, BILLING_PROVIDER=dev",
    );
    expect(row(w, "Development stand-ins").get("p").text()).toBe(
      "MAIL_SENDER=log writes mail to the log, and BILLING_PROVIDER=dev stands in for Stripe and PayPal. Production refuses both.",
    );
    expect(source(w, "Development stand-ins")).toBe(
      "MAIL_SENDER BILLING_PROVIDER Set in the server's environment, so it is changed there",
    );
    expect(source(w, "Database")).toBe("DB_DRIVER DB_NAME Set in the server's environment, so it is changed there");
  });

  it("says the payment events that ran out of tries, and the catch-up's trouble, on the provider's row", async () => {
    const w = await open(
      admin,
      report({
        events: [
          stripe({
            state: "warn",
            last_at: at(6, 15, 12),
            failed: 2,
            catch_up_failing_since: at(7, 9, 0),
            catch_up_problem: "could not ask the payment provider for its events: Stripe did not answer",
          }),
        ],
        failed_events: 2,
        workers: [worker("payment_events", { state: "warn" })],
        health: { mail: "ok", server: "warn" },
      }),
    );
    expect(items(w, "Health")[2]).toBe(
      "Stripe | Last payment event yesterday, 3:12 PM. 2 events failed to process. Could not ask the payment provider for its events since 9:00 AM: Stripe did not answer. | Needs a look",
    );
    expect(items(w, "Workers")).toEqual([
      "Payment events | Records what Stripe and PayPal report, and retries any that failed. As events arrive. | Last run today, 4:59 PM | 2 events waiting for a replay",
    ]);
    expect(dot(w, "Server").classes()).toContain("warn");
    // The events waiting lead to Payment events' Failed, for a role that may read them, as the drawing has it.
    expect(section(w, "Workers").find(".bc-set-run a").exists()).toBe(false);
    w.unmount();
    wrapper = null;
    const reads = await open(
      { ...admin, permissions: [...admin.permissions, "records.read"] },
      report({
        events: [stripe({ state: "warn", last_at: at(6, 15, 12), failed: 2 })],
        failed_events: 2,
        workers: [worker("payment_events", { state: "warn" })],
      }),
    );
    const link = section(reads, "Workers").get(".bc-set-run a");
    expect([link.text(), link.attributes("href")]).toEqual([
      "2 events waiting for a replay",
      "/payment-events?status=failed",
    ]);
  });

  it("has a row for each provider, names one it has no name for, and has none for no provider", async () => {
    const health = async (events: ServerEvents[]) => {
      const w = await open(admin, report({ events }));
      const said = items(w, "Health").slice(2, -1);
      w.unmount();
      wrapper = null;
      return said;
    };
    expect(await health([stripe({ provider: "acme", state: "warn", failed: 1 })])).toEqual([
      "acme | Last payment event today, 4:02 PM. 1 event failed to process. | Needs a look",
    ]);
    // Each provider the server takes payments through says how its own events stand, the card provider's first.
    expect(
      await health([
        stripe(),
        stripe({
          provider: "paypal",
          state: "warn",
          last_at: null,
          catch_up_failing_since: at(7, 9, 0),
          catch_up_problem: "could not ask the payment provider for its events: PayPal did not answer",
        }),
      ]),
    ).toEqual([
      "Stripe | Last payment event today, 4:02 PM. All processed. | Running",
      "PayPal | Last payment event none yet. All processed. Could not ask the payment provider for its events since 9:00 AM: PayPal did not answer. | Needs a look",
    ]);
    expect(await health([])).toEqual([]);
  });

  it("counts every provider's events waiting on the payment events worker's row", async () => {
    // A provider the server no longer takes payments through has no row, though its events waiting are counted.
    const w = await open(
      admin,
      report({
        events: [stripe()],
        failed_events: 1,
        workers: [worker("payment_events", { state: "warn" })],
      }),
    );
    expect(items(w, "Health")[2]).toBe("Stripe | Last payment event today, 4:02 PM. All processed. | Running");
    expect(items(w, "Workers")).toEqual([
      "Payment events | Records what Stripe and PayPal report, and retries any that failed. As events arrive. | Last run today, 4:59 PM | 1 event waiting for a replay",
    ]);
  });

  it("says how many invoices the reminders' last run reminded, and when none were due", async () => {
    const w = await open(
      admin,
      report({
        workers: [
          worker("reminders", { count: 1 }),
          worker("reminders", { count: 0 }),
          worker("reminders", { last_run_at: null, count: 0 }),
        ],
      }),
    );
    expect(items(w, "Workers")).toEqual([
      "Reminders and late fees | Sends reminders and adds late fees, as Late fees sets them. Daily at 7:00 AM. | Last run today, 7:00 AM | 1 reminder sent",
      "Reminders and late fees | Sends reminders and adds late fees, as Late fees sets them. Daily at 7:00 AM. | Last run today, 7:00 AM | No reminders due",
      "Reminders and late fees | Sends reminders and adds late fees, as Late fees sets them. Daily at 7:00 AM. | Not run yet",
    ]);
  });

  it("says how many invoices the subscriptions' last run issued, and when none were due", async () => {
    const w = await open(
      admin,
      report({ workers: [worker("subscriptions", { count: 1 }), worker("subscriptions", { count: 0 })] }),
    );
    expect(items(w, "Workers").map((i) => i.split(" | ").at(-1))).toEqual(["1 invoice issued", "None due"]);
  });

  it("says how many invoices the milestones' last run drafted, and when none were due", async () => {
    const w = await open(
      admin,
      report({
        workers: [
          worker("milestones", { count: 1 }),
          worker("milestones", { count: 0 }),
          worker("milestones", { last_run_at: null, count: 0 }),
        ],
      }),
    );
    expect(items(w, "Workers")).toEqual([
      "Milestones | Drafts the invoices of the day’s milestones, for staff to send. Daily at 6:00 AM. | Last run today, 6:00 AM | 1 invoice drafted",
      "Milestones | Drafts the invoices of the day’s milestones, for staff to send. Daily at 6:00 AM. | Last run today, 6:00 AM | None due",
      "Milestones | Drafts the invoices of the day’s milestones, for staff to send. Daily at 6:00 AM. | Not run yet",
    ]);
  });

  it("says how many tries autopay's last run made, and when none were due", async () => {
    const w = await open(
      admin,
      report({
        workers: [worker("autopay", { count: 1 }), worker("autopay", { count: 3 }), worker("autopay", { count: 0 })],
      }),
    );
    expect(items(w, "Workers")[0]).toBe(
      "Autopay | Charges invoices on autopay, and tries again on the days set. Daily at 7:00 AM. | Last run today, 4:00 PM | 1 try made",
    );
    expect(items(w, "Workers").map((i) => i.split(" | ").at(-1))).toEqual([
      "1 try made",
      "3 tries made",
      "No tries due",
    ]);
  });

  it("says the day autopay next tries a charge after what its last run did, with its year when not this year's", async () => {
    const w = await open(
      admin,
      report({
        workers: [
          worker("autopay", { count: 0, next_on: "2026-12-14" }),
          worker("autopay", { count: 2, next_on: "2027-01-04" }),
          worker("autopay", { count: 0, next_on: null }),
          worker("autopay", { last_run_at: null, next_on: "2026-12-14" }),
        ],
      }),
    );
    expect(items(w, "Workers").map((i) => i.split(" | ").at(-1))).toEqual([
      "No tries due · next Dec 14",
      "2 tries made · next Jan 4, 2027",
      "No tries due",
      "Not run yet",
    ]);
  });

  it("says how many saved cards end this month, as card expiry's last run found", async () => {
    const w = await open(
      admin,
      report({ workers: [worker("card_expiry", { count: 2 }), worker("card_expiry", { count: 0 })] }),
    );
    expect(items(w, "Workers").map((i) => i.split(" | ").at(-1))).toEqual([
      "2 cards ending this month",
      "No card ends this month",
    ]);
  });

  it("says how many records the domain check found need a look, leading to Sending mail, and when none do", async () => {
    const w = await open(
      admin,
      report({
        workers: [
          worker("domain_check", { count: 2 }),
          worker("domain_check", { count: 0 }),
          worker("domain_check", {
            state: "danger",
            failing_since: at(7, 6, 0),
            problem: "SPF could not be looked up: lookup example.com on 192.0.2.53:53: i/o timeout",
          }),
        ],
      }),
    );
    expect(items(w, "Workers").map((i) => i.split(" | ").slice(3))).toEqual([
      ["2 records need a look"],
      ["Nothing needs a look"],
      ["Failing since 6:00 AM", "SPF could not be looked up: lookup example.com on 192.0.2.53:53: i/o timeout"],
    ]);
    const links = section(w, "Workers").findAll(".bc-set-run a");
    expect(links.map((a) => [a.text(), a.attributes("href")])).toEqual([["2 records need a look", "/settings/mail"]]);
  });

  it("says how many emails came back, leading to Emails, and when none did", async () => {
    const back = { workers: [worker("bounces", { count: 2 }), worker("bounces", { count: 0 })] };
    const w = await open({ ...admin, permissions: [...admin.permissions, "records.read"] }, report(back));
    expect(items(w, "Workers").map((i) => i.split(" | ").at(-1))).toEqual(["2 emails came back", "Nothing new"]);
    const links = () =>
      section(wrapper!, "Workers")
        .findAll(".bc-set-run a")
        .map((a) => [a.text(), a.attributes("href")]);
    expect(links()).toEqual([["2 emails came back", "/emails?status=failed"]]);
    w.unmount();
    // Whoever may not read the emails is told, and led nowhere.
    await open(admin, report(back));
    expect(links()).toEqual([]);
  });

  it("checks again at Check now, and every minute on its own", async () => {
    const w = await open();
    answer("GET /api/v1/admin/server", () => json(report()));
    const check = w.findAll("button").find((b) => b.text() === "Check now")!;
    await check.trigger("click");
    await flushPromises();
    expect(calls("GET /api/v1/admin/server")).toHaveLength(2);

    // A minute on, mail has started failing: the page says so, and reads the settings again too.
    answer("GET /api/v1/admin/server", () => json(failing()));
    answer("GET /api/v1/admin/settings", () => json(view()));
    vi.advanceTimersByTime(60_000);
    await flushPromises();
    expect(calls("GET /api/v1/admin/server")).toHaveLength(3);
    expect(calls("GET /api/v1/admin/settings")).toHaveLength(2);
    expect(w.get(".alert-danger").text()).toContain("Mail is failing since 9:40 AM.");
    expect(dot(w, "Server").classes()).toContain("danger");

    // A check that fails keeps what the last one said, and says it could not check.
    answer("GET /api/v1/admin/server", () => json({ error: "Something went wrong.", code: "unavailable" }, 503));
    await check.trigger("click");
    await flushPromises();
    expect(section(w, "Health").text()).toContain("Could not check again: Something went wrong.");
    expect(items(w, "Health")[3]).toContain("Failing");
  });

  it("turns debug on for an hour, warns while it is on, and says when it ends", async () => {
    const w = await open();
    expect(source(w, "Log level")).toBe("Default: info");
    expect(row(w, "Log level").findAll("select")).toHaveLength(1);
    expect(w.find(".alert-warning").exists()).toBe(false);

    await row(w, "Log level").get("select").setValue("debug");
    const selects = row(w, "Log level").findAll("select");
    expect(selects).toHaveLength(2);
    expect(selects[1]!.findAll("option").map((o) => o.text())).toEqual([
      "Back to info after 1 hour",
      "Back to info after 1 day",
      "Until changed",
    ]);
    expect((selects[1]!.element as HTMLSelectElement).value).toBe("1h");
    expect(source(w, "Log level")).toBe("Not saved yet · was info");
    expect(w.get(".alert-warning").text()).toBe(
      "Debug logs hold customers' names and email addresses. Keep it on only while you need it.",
    );
    expect(bar(w)).toBe("1 unsaved change");

    const stamp = { at: at(7, 17, 0), by: "Sam Ortiz" };
    answer("PATCH /api/v1/admin/settings/server", () =>
      json({
        changed: ["log_level"],
        cleared: [],
        settings: view({ log_level: { value: "debug", changed: stamp } }, at(7, 18, 0)),
      }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    const [, init] = calls("PATCH /api/v1/admin/settings/server")[0]!;
    expect(JSON.parse(String(init!.body))).toEqual({ log_level: "debug" });
    expect(source(w, "Log level")).toBe("Changed by Sam Ortiz, Dec 7 · default info Reset");
    expect(row(w, "Log level").get(".form-text").text()).toBe("Goes back to info at 6:00 PM.");
    expect(w.find(".alert-warning").exists()).toBe(true);
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("sets when the workers that run once a day do, by the business's clock, and says so above once saved", async () => {
    const w = await open();
    const times = section(w, "When the daily workers run");
    expect(times.get(".bc-sec-head p").text()).toBe(
      "Each runs once a day at the time set here, in the business's time zone (Eastern). Set to a time already past, it runs within a minute, unless it has run today.",
    );
    expect(times.findAll(".bc-set").map((r) => [r.get("h3").text(), r.get("select").element.value])).toEqual([
      ["Subscriptions", "06:00"],
      ["Milestones", "06:00"],
      ["Autopay", "07:00"],
      ["Reminders and late fees", "07:00"],
      ["Domain check", "06:00"],
      ["Card expiry", "09:00"],
    ]);
    const subscriptions = () => row(w, "Subscriptions");
    expect(subscriptions().get("p").text()).toBe(
      "12:00 AM is the start of the day, so each invoice goes out as its day begins.",
    );
    expect(row(w, "Autopay").get("p").text()).toBe(
      "Invoices made after this time, to be charged the same day, are charged within a minute.",
    );
    expect(row(w, "Milestones").find("p").exists()).toBe(false);
    expect(
      subscriptions()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["12:00 AM", "6:00 AM", "7:00 AM", "9:00 AM", "6:30 PM"]);
    expect(source(w, "Subscriptions")).toBe("Default: 6:00 AM");

    await subscriptions().get("select").setValue("00:00");
    await row(w, "Card expiry").get("select").setValue("18:30");
    await row(w, "Log level").get("select").setValue("warn");
    expect(source(w, "Subscriptions")).toBe("Not saved yet · was 6:00 AM");
    expect(bar(w)).toBe("3 unsaved changes");
    await row(w, "Log level").get("select").setValue("info");
    await row(w, "Card expiry").get("select").setValue("09:00");
    expect(bar(w)).toBe("1 unsaved change");

    const stamp = { at: at(7, 17, 0), by: "Sam Ortiz" };
    answer("PATCH /api/v1/admin/settings/server", () =>
      json({
        changed: ["subscriptions_at"],
        cleared: [],
        settings: view({ subscriptions_at: { value: "00:00", default: "06:00", changed: stamp } }),
      }),
    );
    answer("GET /api/v1/admin/server", () =>
      json(report({ workers: [worker("subscriptions", { runs_at: "00:00" })] })),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(JSON.parse(String(calls("PATCH /api/v1/admin/settings/server")[0]![1]!.body))).toEqual({
      subscriptions_at: "00:00",
    });
    expect(source(w, "Subscriptions")).toBe("Changed by Sam Ortiz, Dec 7 · default 6:00 AM Reset");
    expect(items(w, "Workers")[0]).toContain("Daily at 12:00 AM.");

    await subscriptions().get(".src button").trigger("click");
    expect(subscriptions().get("select").element.value).toBe("06:00");
    expect(source(w, "Subscriptions")).toBe("Not saved yet · was 12:00 AM");
  });

  it("says a worker's time in the zone somebody sees times in too, and what the server refused of it", async () => {
    const w = await open({ ...admin, time_zone: "America/Chicago" }, report(), view({ time_zone: { value: "UTC" } }));
    setBusinessZone("UTC");
    await flushPromises();
    expect(section(w, "When the daily workers run").get(".bc-sec-head p").text()).toContain(
      "in the business's time zone (UTC).",
    );
    const under = () => row(w, "Subscriptions").get(".form-text").text();
    expect(under()).toBe("12:00 AM in the time zone you see times in.");
    await row(w, "Subscriptions").get("select").setValue("00:00");
    expect(under()).toBe("6:00 PM in the time zone you see times in.");

    const why = "The time subscriptions run must be on the hour or half past it, such as 06:00 or 18:30.";
    answer("PATCH /api/v1/admin/settings/server", () =>
      json({ error: why, code: "validation_failed", details: { setting: "subscriptions_at" } }, 422),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Subscriptions").get(".invalid-feedback").text()).toBe(why);
    expect(row(w, "Subscriptions").get("select").classes()).toContain("is-invalid");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(calls("GET /api/v1/admin/server")).toHaveLength(1);
  });

  it("leaves a level being changed alone when it looks again by itself", async () => {
    const w = await open();
    await row(w, "Log level").get("select").setValue("warn");
    answer("GET /api/v1/admin/server", () => json(report()));
    vi.advanceTimersByTime(60_000);
    await flushPromises();
    expect(calls("GET /api/v1/admin/server")).toHaveLength(2);
    expect(calls("GET /api/v1/admin/settings")).toHaveLength(1);
    expect(row(w, "Log level").get<HTMLSelectElement>("select").element.value).toBe("warn");
  });

  it("saves for how long debug lasts, and says what the server refused of it, or of nothing here", async () => {
    const w = await open();
    // With nothing changed, there is nothing to save.
    await w.get("form").trigger("submit");
    await row(w, "Log level").get("select").setValue("debug");
    await row(w, "Log level").findAll("select")[1]!.setValue("until_changed");
    const refuse = (error: string, details: Record<string, string>) =>
      answer("PATCH /api/v1/admin/settings/server", () => json({ error, code: "validation_failed", details }, 422));
    refuse("The log level is one of debug, info, warn and error.", { setting: "log_level" });
    await w.get("form").trigger("submit");
    await flushPromises();
    const sent = calls("PATCH /api/v1/admin/settings/server");
    expect(sent).toHaveLength(1);
    expect(JSON.parse(String(sent[0]![1]!.body))).toEqual({ log_level: "debug", debug_for: "until_changed" });
    expect(row(w, "Log level").get(".invalid-feedback").text()).toBe(
      "The log level is one of debug, info, warn and error.",
    );
    expect(row(w, "Log level").get("select").classes()).toContain("is-invalid");
    expect(w.find(".alert-danger").exists()).toBe(false);

    refuse("Changing this needs the Admin role.", {});
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Log level").find(".invalid-feedback").exists()).toBe(false);
    expect(w.get(".alert-danger").text()).toBe("Changing this needs the Admin role.");
    expect(row(w, "Log level").get<HTMLSelectElement>("select").element.value).toBe("debug");
  });

  it("goes back to the level at first start with Reset, and offers a level or a time it has no words for", async () => {
    const stamp = { at: at(7, 9, 0), by: "Sam Ortiz" };
    const w = await open(
      admin,
      report(),
      view({
        log_level: { value: "debug", changed: stamp, choices: ["trace", "debug", "info"] },
        debug_for: { value: "24h", changed: stamp, choices: ["1h", "24h", "72h"] },
      }),
    );
    const offered = (n: number) =>
      row(w, "Log level")
        .findAll("select")
        [n]!.findAll("option")
        .map((o) => o.text());
    expect(offered(0)).toEqual(["trace", "debug", "info"]);
    expect(offered(1)).toEqual(["Back to info after 1 hour", "Back to info after 1 day", "72h"]);
    await row(w, "Log level").get(".src button").trigger("click");
    expect(source(w, "Log level")).toBe("Not saved yet · was debug for 1 day");
    expect(
      row(w, "Log level")
        .findAll<HTMLSelectElement>("select")
        .map((x) => x.element.value),
    ).toEqual(["info"]);
    answer("PATCH /api/v1/admin/settings/server", () => json({ changed: [], cleared: [], settings: view() }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(JSON.parse(String(calls("PATCH /api/v1/admin/settings/server")[0]![1]!.body))).toEqual({
      log_level: "info",
      debug_for: "1h",
    });
  });

  it("tells today from yesterday and tomorrow by the day where the business is, wherever the browser is", async () => {
    // Half past ten at night on the 7th in New York, and nine in the morning of the 8th in Kolkata.
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    const stamp = { at: "2026-12-07T14:40:00Z", by: "Sam Ortiz" };
    const late = worker("cleanup", {
      state: "danger",
      last_run_at: "2026-12-08T03:00:00Z",
      failing_since: "2026-12-07T14:40:00Z",
      problem: "delete ended sessions: database is locked",
    });
    const w = await open(
      admin,
      report({ workers: [late], health: { mail: "ok", server: "danger" } }),
      view(
        { log_level: { value: "debug", changed: stamp }, debug_for: { value: "24h", changed: stamp } },
        "2026-12-08T14:40:00Z",
      ),
    );
    setBusinessZone("America/New_York");
    await flushPromises();
    const said = () => [
      items(w, "Workers")[0]!.split(" | ").slice(2, 4).join(" | "),
      row(w, "Log level").get(".form-text").text(),
    ];
    expect(said()).toEqual([
      "Last run today, 10:00 PM | Failing since 9:40 AM",
      "Goes back to info on Dec 8 at 9:40 AM.",
    ]);
    setBusinessZone("Asia/Kolkata");
    await flushPromises();
    expect(said()).toEqual([
      "Last run today, 8:30 AM | Failing since yesterday, 8:10 PM",
      "Goes back to info at 8:10 PM.",
    ]);
  });

  it("says when each daily worker runs in the zone somebody chose to see times in, beside when it last did", async () => {
    vi.setSystemTime(new Date("2026-12-08T15:00:00Z"));
    const ran = (name: string, last_run_at: string) => worker(name, { last_run_at, count: 0 });
    const daily = [
      ran("subscriptions", "2026-12-08T11:00:00Z"),
      ran("milestones", "2026-12-08T11:00:00Z"),
      ran("domain_check", "2026-12-08T11:00:00Z"),
      ran("autopay", "2026-12-08T12:00:00Z"),
      ran("reminders", "2026-12-08T12:00:00Z"),
      ran("card_expiry", "2026-12-08T14:00:00Z"),
    ];
    const w = await open({ ...admin, time_zone: "America/Chicago" }, report({ workers: daily }));
    setBusinessZone("America/New_York");
    await flushPromises();
    const said = () =>
      items(w, "Workers").map((line) => {
        const [name, what, last] = line.split(" | ");
        return [name, what!.slice(what!.indexOf("Daily at")), last];
      });
    expect(said()).toEqual([
      ["Subscriptions", "Daily at 5:00 AM.", "Last run today, 5:00 AM"],
      ["Milestones", "Daily at 5:00 AM.", "Last run today, 5:00 AM"],
      ["Domain check", "Daily at 5:00 AM.", "Last run today, 5:00 AM"],
      ["Autopay", "Daily at 6:00 AM.", "Last run today, 6:00 AM"],
      ["Reminders and late fees", "Daily at 6:00 AM.", "Last run today, 6:00 AM"],
      ["Card expiry", "Daily at 8:00 AM.", "Last run today, 8:00 AM"],
    ]);
    useAdminSessionStore().changed({ time_zone: "" });
    await flushPromises();
    expect(said()[0]).toEqual(["Subscriptions", "Daily at 6:00 AM.", "Last run today, 6:00 AM"]);
  });

  it("says debug that lasts a day ends tomorrow, and how long it lasted once changed", async () => {
    const stamp = { at: at(7, 9, 0), by: "Sam Ortiz" };
    const w = await open(
      admin,
      report(),
      view({ log_level: { value: "debug", changed: stamp }, debug_for: { value: "24h", changed: stamp } }, at(8, 9, 0)),
    );
    expect(row(w, "Log level").get(".form-text").text()).toBe("Goes back to info on Dec 8 at 9:00 AM.");
    await row(w, "Log level").get("select").setValue("info");
    expect(source(w, "Log level")).toBe("Not saved yet · was debug for 1 day");
    expect(row(w, "Log level").find(".form-text").exists()).toBe(false);
  });

  it("is read-only for a role that may only look, and locked when LOG_LEVEL decides it", async () => {
    let w = await open(billing);
    expect(w.get("form fieldset").attributes("disabled")).toBeDefined();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    w.unmount();
    wrapper = null;

    w = await open(admin, report(), view({ log_level: { value: "debug", default: "debug", pinned: "LOG_LEVEL" } }));
    expect(source(w, "Log level")).toBe("LOG_LEVEL Set in the server's environment, so it is changed there");
    expect(row(w, "Log level").get("fieldset").attributes("disabled")).toBeDefined();
  });

  it("says why the settings could not be read, beside a report that was", async () => {
    answer("GET /api/v1/admin/settings", () => json({ error: "The database is not answering." }, 503));
    const w = await open();
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.findAll("section.card").map((s) => s.get("h2").text())).toEqual([
      "Health",
      "Workers",
      "From the server's environment",
    ]);
  });

  it("says the first report that fails", async () => {
    useAdminSessionStore().me = admin;
    answer("GET /api/v1/admin/settings", () => json(view()));
    answer("GET /api/v1/admin/server", () => json({ error: "Something went wrong.", code: "unavailable" }, 503));
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        "general",
        "branding",
        "invoicing",
        "taxes",
        "payments",
        "autopay",
        "late-fees",
        "custom-fields",
        "portal",
        "templates",
        "mail",
        "signin",
        "team",
        "roles",
        "server",
        "data",
      ].map((n) => ({
        path: `/settings/${n}`,
        name: `admin-settings-${n}`,
        component: Blank,
      })),
    });
    await router.push("/settings/server");
    wrapper = mount(ServerView, { global: { plugins: [router] } });
    await flushPromises();
    expect(wrapper.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(wrapper.findAll("section.card").map((s) => s.get("h2").text())).toEqual([
      "When the daily workers run",
      "Logging",
    ]);
  });
});
