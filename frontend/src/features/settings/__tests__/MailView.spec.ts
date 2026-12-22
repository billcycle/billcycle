// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { BouncesTest, Health, MailTest, Setting, Settings } from "@/features/settings/api";
import DomainCheck from "@/features/settings/components/DomainCheck.vue";
import MailView from "@/features/settings/MailView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const stamp = { at: "2026-11-02T14:00:00Z", by: "Sam Ortiz" };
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
  changed: value ? stamp : null,
  ...more,
});

// Settings › Sending mail with a server that takes mail for the business, as the server sends it.
function view(
  change: Record<string, Partial<Setting>> = {},
  health: Record<string, Health> = { mail: "ok" },
): Settings {
  const mail: Setting[] = [
    setting("from_name", ""),
    setting("from_address", ""),
    setting("reply_to", ""),
    setting("copy_to", ""),
    setting("smtp_host", "mail.harborpine.example", { recent: true }),
    setting("smtp_port", 587, { kind: "integer", default: 587, changed: null }),
    setting("smtp_security", "starttls", { default: "starttls", changed: null, choices: ["starttls", "tls", "none"] }),
    setting("smtp_username", "billing@harborpine.example"),
    setting("smtp_password", null, { default: null, secret: true, set: true, recent: true, changed: stamp }),
    setting("smtp_timeout", "15s", { kind: "duration", default: "15s", changed: null }),
    setting("keep_trying", "24h", { kind: "duration", default: "24h", changed: null, choices: ["1h", "24h", "72h"] }),
    setting("dkim_selector", ""),
    setting("bounce_address", ""),
    setting("bounces", false, { kind: "boolean", default: false, changed: null }),
    setting("imap_host", "", { recent: true }),
    setting("imap_port", 993, { kind: "integer", default: 993, changed: null }),
    setting("imap_security", "tls", { default: "tls", changed: null, choices: ["tls", "starttls", "none"] }),
    setting("imap_username", ""),
    setting("imap_password", null, { default: null, secret: true, recent: true, changed: null }),
    setting("imap_folder", "INBOX", { default: "INBOX", changed: null }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      {
        name: "general",
        settings: [
          setting("business_name", "Harbor & Pine", { required: true }),
          setting("billing_email", "billing@harborpine.example", { required: true }),
        ],
      },
      { name: "mail", settings: mail },
    ],
    health,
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
// No server yet: email waits in the outbox.
const bare = () =>
  view(
    {
      smtp_host: { value: "", changed: null },
      smtp_username: { value: "", changed: null },
      smtp_password: { set: false, changed: null },
    },
    { mail: "warn" },
  );

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.providers", "records.read"] };
const outbox = { items: [], total: 5, limit: 1, offset: 0, counts: { all: 5, queued: 2, failed: 1 }, held: false };
const Blank = { template: "<p>page</p>" };

async function open(
  me: Staff = admin,
  settings: Settings | Response = view(),
  emails: Response | Promise<Response> = json(outbox),
) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(settings instanceof Response ? settings : json(settings));
  if (me.permissions.includes("records.read")) {
    fetchMock.mockReturnValueOnce(Promise.resolve(emails));
  }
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
      { path: "/settings/mail", name: "admin-settings-mail", component: MailView },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/emails", name: "admin-emails", component: Blank },
    ],
  });
  await router.push("/settings/mail");
  // Your domain reads the check itself, which DomainCheck.spec.ts tests: here it is what the page gives it.
  wrapper = mount(MailView, { global: { plugins: [router], stubs: { DomainCheck: true } } });
  await flushPromises();
  return wrapper;
}

// row is the row of a setting, found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text().startsWith(title));
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}

// source is a row's source line as it reads: its parts stand apart by the line's gap, not by spaces between them.
function source(w: VueWrapper, title: string): string {
  return row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
}

const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const saveButton = (w: VueWrapper) => w.get<HTMLButtonElement>('button[type="submit"]').element;

function button(w: VueWrapper, label: string) {
  const found = w.findAll("button").find((b) => b.text() === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}

// tested answers a test.
const tested = (more: Partial<MailTest>) =>
  json({ sent: true, server: "", log: false, reply: "", problem: "", setting: "", took_ms: 0, ...more });

// saved answers a save with the settings as they then stand.
function saved(change: Record<string, Partial<Setting>>, cleared: string[] = [], health?: Record<string, Health>) {
  const stamped = Object.fromEntries(
    Object.entries(change).map(([name, c]) => [
      name,
      { changed: { at: "2026-12-07T15:00:00Z", by: "Sam Ortiz" }, ...c },
    ]),
  );
  return json({ changed: Object.keys(change), cleared, settings: view(stamped, health) });
}

// refused answers a save or a test with what the server refuses, in a setting or in none of them.
const refused = (error: string, setting = "") =>
  json({ error, code: "validation_failed", details: setting ? { setting } : {} }, 422);

function sent(call: number): { method: string; path: string; body: unknown } {
  const [path, init] = fetchMock.mock.calls[call]!;
  return { method: init!.method!, path: String(path), body: JSON.parse(String(init!.body)) };
}

describe("Settings › Sending mail", () => {
  it("says where each value came from, and counts the outbox", async () => {
    const w = await open();
    expect(source(w, "From name")).toBe("Default: the business name");
    expect(row(w, "From name").get<HTMLInputElement>("input").element.placeholder).toBe("Harbor & Pine");
    expect(source(w, "From address")).toBe("Default: the billing email");
    expect(source(w, "Replies go to")).toBe("Default: the from address");
    expect(source(w, "Copy to staff")).toBe("Default: nobody");
    expect(source(w, "Server")).toBe("Changed by Sam Ortiz, Nov 2 · default none, port 587 Reset");
    expect(source(w, "Security")).toBe("Default: STARTTLS");
    expect(source(w, "Username")).toBe("Changed by Sam Ortiz, Nov 2 · default none Reset");
    expect(source(w, "Password")).toBe("Sealed and write-only · saved by Sam Ortiz, Nov 2");
    expect(source(w, "Give up after")).toBe("Default: 15 seconds");
    expect(row(w, "Give up after").get<HTMLInputElement>("input").element.value).toBe("15");
    expect(source(w, "When the server is down")).toBe("Default: 24 hours");
    expect(
      row(w, "When the server is down")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Keep trying for 1 hour", "Keep trying for 24 hours", "Keep trying for 3 days"]);

    expect(String(fetchMock.mock.calls[1]![0])).toBe("/api/v1/admin/emails?limit=1");
    expect(row(w, "The outbox").get(".src").text()).toBe("Counted from the outbox");
    expect(row(w, "The outbox").text()).toContain("2 emails waiting · 1 failed");
    const emails = row(w, "The outbox").get("a");
    expect([emails.text(), emails.attributes("href")]).toEqual(["Emails", "/emails"]);
    expect(w.get(".bc-sidenav .bc-dot").classes()).toContain("ok");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("waits for a test of a new server before saving it", async () => {
    const w = await open();
    await row(w, "Server").findAll("input")[0]!.setValue("smtp.harborpine.example");
    expect(source(w, "Server")).toBe("Not saved yet · was mail.harborpine.example, port 587");
    expect(source(w, "Password")).toBe("Not saved yet · removed with the old server");
    expect(bar(w)).toBe("1 unsaved change · a test must pass first");
    expect(saveButton(w).disabled).toBe(true);

    await row(w, "Password").get("button").trigger("click");
    expect(source(w, "Password")).toBe("Not saved yet · removes the sealed password");
    await row(w, "Password").get('input[type="password"]').setValue("s3cret-pass");
    expect(source(w, "Password")).toBe("Not saved yet · was the sealed password");
    expect(bar(w)).toBe("2 unsaved changes · a test must pass first");

    fetchMock.mockResolvedValueOnce(
      tested({ server: "smtp.harborpine.example:587", reply: "250 2.0.0 OK queued", took_ms: 640 }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(sent(2)).toEqual({
      method: "POST",
      path: "/api/v1/admin/settings/mail/tests",
      body: {
        to: "sam@harborpine.example",
        settings: { smtp_host: "smtp.harborpine.example", smtp_password: "s3cret-pass" },
      },
    });
    expect(w.get(".alert-success").text()).toBe(
      "Sent. smtp.harborpine.example took it in 0.6 seconds and answered 250 2.0.0 OK queued. Look for it in sam@harborpine.example's inbox.",
    );
    expect(bar(w)).toBe("2 unsaved changes · the server and the password ask you to sign in again");
    expect(saveButton(w).disabled).toBe(false);

    fetchMock.mockResolvedValueOnce(
      saved({ smtp_host: { value: "smtp.harborpine.example" }, smtp_password: { set: true } }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(3)).toEqual({
      method: "PATCH",
      path: "/api/v1/admin/settings/mail",
      body: { smtp_host: "smtp.harborpine.example", smtp_password: "s3cret-pass" },
    });
    expect(w.find(".bc-set.dirty").exists()).toBe(false);
    expect(source(w, "Password")).toBe("Sealed and write-only · saved by Sam Ortiz, Dec 7");
  });

  it("says why a test failed, marks what to look at, and keeps the save waiting", async () => {
    const w = await open();
    await row(w, "Password").get("button").trigger("click");
    await row(w, "Password").get('input[type="password"]').setValue("not-it");
    fetchMock.mockResolvedValueOnce(
      tested({
        sent: false,
        server: "mail.harborpine.example:587",
        problem: "mail.harborpine.example refused the sign-in: 535 5.7.8 Authentication failed",
        setting: "smtp_password",
        took_ms: 300,
      }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    const alert = w.get(".alert-danger");
    expect(alert.get("b").text()).toBe("mail.harborpine.example refused the sign-in:");
    expect(alert.text()).toBe(
      "mail.harborpine.example refused the sign-in: 535 5.7.8 Authentication failed. Check the username and password. Nothing was saved.",
    );
    expect(row(w, "Password").get("input").classes()).toContain("is-invalid");
    expect(row(w, "Password").get(".invalid-feedback").text()).toBe("Refused by the server");
    expect(bar(w)).toBe("1 unsaved change · a test must pass first");

    // What the test said is of what was typed: typed again, it has nothing to say.
    await row(w, "Password").get('input[type="password"]').setValue("this-one");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(row(w, "Password").find(".invalid-feedback").exists()).toBe(false);
  });

  it.each([
    ["the security", "smtp_security", "Security", "Check the security.", "Did not work with this server"],
    ["the from address", "from_address", "From address", "Check the from address.", "Refused by the server"],
    [
      "the address bounces go to",
      "bounce_address",
      "Bounces go to",
      "Check the address bounces go to.",
      "Refused by the server",
    ],
  ])("says what to look at when the server would not take %s", async (_, name, title, hint, under) => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(
      tested({ sent: false, problem: "mail.harborpine.example said no: 550 5.7.1 No.", setting: name }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe(
      `mail.harborpine.example said no: 550 5.7.1 No. ${hint} Nothing was saved.`,
    );
    expect(row(w, title).get(".invalid-feedback").text()).toBe(under);
  });

  it("marks the address a test went to when the server would not take it", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(
      tested({ sent: false, problem: "mail.harborpine.example refused sam@harborpine.example", setting: "to" }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    // A problem said in one part is all in bold.
    expect(w.get(".alert-danger b").text()).toBe("mail.harborpine.example refused sam@harborpine.example");
    expect(w.get(".alert-danger").text()).toMatch(/Check the address it went to\. Nothing was saved\.$/);
    expect(w.get(".bc-set-pad .invalid-feedback").text()).toBe("Refused by the server");
  });

  it("points at nothing when what went wrong is none of the settings'", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(
      tested({ sent: false, problem: "mail.harborpine.example hung up: the connection was closed" }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe(
      "mail.harborpine.example hung up: the connection was closed. Nothing was saved.",
    );
    expect(w.find(".is-invalid").exists()).toBe(false);
  });

  it("says by the button what stopped a test before it was sent", async () => {
    const w = await open();
    fetchMock.mockResolvedValueOnce(json({ error: "The database is not answering.", code: "unavailable" }, 503));
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find(".is-invalid").exists()).toBe(false);
  });

  it("sends one test at a time, however often Enter is pressed", async () => {
    const w = await open();
    let answer: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
    const to = w.get('input[aria-label="Send a test to"]');
    await to.trigger("keydown", { key: "Enter" });
    expect(button(w, "Send a test").attributes("disabled")).toBeDefined();
    expect(button(w, "Send a test").find(".spinner-border").exists()).toBe(true);
    await to.trigger("keydown", { key: "Enter" });
    expect(fetchMock).toHaveBeenCalledTimes(3);
    answer(tested({ took_ms: 1000, reply: "250 OK" }));
    await flushPromises();
    expect(w.get(".alert-success").text()).toContain("took it in 1 second and answered 250 OK.");
    expect(button(w, "Send a test").attributes("disabled")).toBeUndefined();
  });

  it("starts a failure's words as a sentence, and marks the server it could not reach", async () => {
    const w = await open();
    await row(w, "Server").findAll("input")[1]!.setValue("2525");
    fetchMock.mockResolvedValueOnce(
      tested({
        sent: false,
        problem: "could not reach mail.harborpine.example:2525: the connection was refused",
        setting: "smtp_host",
      }),
    );
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(w.get(".alert-danger b").text()).toBe("Could not reach mail.harborpine.example:2525:");
    expect(w.get(".alert-danger").text()).toContain("the connection was refused. Check the server and port.");
    expect(row(w, "Server").findAll("input")[0]!.classes()).toContain("is-invalid");
    expect(row(w, "Server").get(".invalid-feedback").text()).toBe("Could not reach it");
  });

  it("sends a test from the address field, and says what was wrong with the address", async () => {
    const w = await open();
    const to = w.get('input[aria-label="Send a test to"]');
    await to.setValue("sam");
    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "Send the test to an email address, such as you@example.com.",
          code: "validation_failed",
          details: { setting: "to" },
        },
        422,
      ),
    );
    await to.trigger("keydown", { key: "Enter" });
    await flushPromises();
    expect(sent(2)).toEqual({
      method: "POST",
      path: "/api/v1/admin/settings/mail/tests",
      body: { to: "sam", settings: {} },
    });
    expect(to.classes()).toContain("is-invalid");
    expect(w.get(".bc-set-pad .invalid-feedback").text()).toBe(
      "Send the test to an email address, such as you@example.com.",
    );
    expect(fetchMock).toHaveBeenCalledTimes(3);

    await to.setValue("sam@harborpine.example");
    expect(to.classes()).not.toContain("is-invalid");
  });

  it("keeps the sealed password, or removes it, as the person chooses", async () => {
    const w = await open();
    await row(w, "Password").get("button").trigger("click");
    expect(row(w, "Password").classes()).toContain("dirty");
    expect(source(w, "Password")).toBe("Not saved yet · removes the sealed password");
    await button(w, "Keep the saved one").trigger("click");
    expect(row(w, "Password").get<HTMLInputElement>("input").element.readOnly).toBe(true);
    expect(source(w, "Password")).toBe("Sealed and write-only · saved by Sam Ortiz, Nov 2");
    expect(w.find(".bc-set.dirty").exists()).toBe(false);
  });

  it("writes the seconds to wait as a length of time, and saves after a test in the log", async () => {
    const w = await open();
    await row(w, "Give up after").get("input").setValue("90");
    expect(source(w, "Give up after")).toBe("Not saved yet · was 15 seconds");
    expect(bar(w)).toBe("1 unsaved change · a test must pass first");
    fetchMock.mockResolvedValueOnce(tested({ log: true, took_ms: 1 }));
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(w.get(".alert-success").text()).toBe(
      "Written to the server's log. MAIL_SENDER=log is set, so email is written to the log rather than sent.",
    );
    expect(bar(w)).toBe("1 unsaved change");

    fetchMock.mockResolvedValueOnce(saved({ smtp_timeout: { value: "1m30s" } }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(3).body).toEqual({ smtp_timeout: "1m30s" });
    expect(row(w, "Give up after").get<HTMLInputElement>("input").element.value).toBe("90");
  });

  it("keeps seconds that are no number as typed, for the server to say what is wrong with them", async () => {
    const w = await open();
    const field = row(w, "Give up after").get<HTMLInputElement>("input");
    await field.setValue("a while");
    expect(field.element.value).toBe("a while");
    fetchMock.mockResolvedValueOnce(refused("Give up after must be a number of seconds.", "smtp_timeout"));
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(sent(2).body).toEqual({ to: "sam@harborpine.example", settings: { smtp_timeout: "a while" } });
    expect(row(w, "Give up after").get(".invalid-feedback").text()).toBe("Give up after must be a number of seconds.");
    expect(field.classes()).toContain("is-invalid");
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("writes a length of time it doesn't know as the server does", async () => {
    const w = await open(
      admin,
      view({ smtp_timeout: { default: "1500ms" }, keep_trying: { value: "1d", choices: ["1d"], default: "1d" } }),
    );
    await row(w, "Give up after").get("input").setValue("15");
    expect(source(w, "Give up after")).toBe("Default: 1500ms");
    expect(row(w, "When the server is down").get("option").text()).toBe("Keep trying for 1d");
    expect(source(w, "When the server is down")).toBe("Default: 1d");
  });

  it("puts each setting's default back with Reset, as a change to save", async () => {
    const own = {
      from_name: { value: "Harbor & Pine Billing", changed: stamp },
      from_address: { value: "accounts@harborpine.example", changed: stamp },
      reply_to: { value: "replies@harborpine.example", changed: stamp },
      copy_to: { value: "office@harborpine.example", changed: stamp },
      smtp_port: { value: 2525, changed: { at: "2026-12-01T14:00:00Z", by: "Lee Tran" } },
      smtp_security: { value: "tls", changed: stamp },
      smtp_timeout: { value: "1s", changed: stamp },
      keep_trying: { value: "72h", changed: stamp },
    };
    const w = await open(admin, view(own));
    // Set by whoever last changed the server or its port.
    expect(source(w, "Server")).toBe("Changed by Lee Tran, Dec 1 · default none, port 587 Reset");
    const was = [
      ["From name", "Harbor & Pine Billing"],
      ["From address", "accounts@harborpine.example"],
      ["Replies go to", "replies@harborpine.example"],
      ["Copy to staff", "office@harborpine.example"],
      ["Server", "mail.harborpine.example, port 2525"],
      ["Security", "TLS"],
      ["Username", "billing@harborpine.example"],
      ["Give up after", "1 second"],
      ["When the server is down", "3 days"],
    ] as const;
    for (const [title, value] of was) {
      await row(w, title)
        .findAll(".src button")
        .find((b) => b.text() === "Reset")!
        .trigger("click");
      expect(source(w, title)).toBe(`Not saved yet · was ${value}`);
    }
    // With no server left to try, nothing waits for a test.
    expect(bar(w)).toBe("9 unsaved changes · the server asks you to sign in again");
    fetchMock.mockResolvedValueOnce(json({ changed: [], cleared: [], settings: bare() }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(2).body).toEqual({
      from_name: "",
      from_address: "",
      reply_to: "",
      copy_to: "",
      smtp_host: "",
      smtp_port: 587,
      smtp_security: "starttls",
      smtp_username: "",
      smtp_timeout: "15s",
      keep_trying: "24h",
    });
    expect(source(w, "When the server is down")).toBe("Default: 24 hours");
  });

  it("saves who mail is from and how long it is tried, and tries the server's own settings first", async () => {
    const w = await open();
    await row(w, "Replies go to").get("input").setValue("replies@harborpine.example");
    await row(w, "Copy to staff").get("input").setValue("office@harborpine.example");
    await row(w, "When the server is down").get("select").setValue("1h");
    expect(bar(w)).toBe("3 unsaved changes");
    await row(w, "Security").get("select").setValue("tls");
    await row(w, "Username").get("input").setValue("post@harborpine.example");
    expect(bar(w)).toBe("5 unsaved changes · a test must pass first");
    // Enter in a field asks for a save, which waits for the test.
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(fetchMock).toHaveBeenCalledTimes(2);

    fetchMock.mockResolvedValueOnce(tested({ took_ms: 300, reply: "250 OK" }));
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    fetchMock.mockResolvedValueOnce(
      json({ changed: [], cleared: [], settings: view({ reply_to: { value: "replies@harborpine.example" } }) }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(3).body).toEqual({
      reply_to: "replies@harborpine.example",
      copy_to: "office@harborpine.example",
      smtp_security: "tls",
      smtp_username: "post@harborpine.example",
      keep_trying: "1h",
    });
    // With nothing changed, there is nothing to save.
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(fetchMock).toHaveBeenCalledTimes(4);
  });

  it("says above the bar what a save refused that has no row here", async () => {
    const w = await open();
    await row(w, "From name").get("input").setValue("Harbor & Pine Billing");
    fetchMock.mockResolvedValueOnce(refused("Changing this needs the Admin role."));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("Changing this needs the Admin role.");
    expect(w.find(".is-invalid").exists()).toBe(false);
    expect(row(w, "From name").get<HTMLInputElement>("input").element.value).toBe("Harbor & Pine Billing");
  });

  it("says a password is sealed where the server names nobody who saved it, and what a new one stands for", async () => {
    const w = await open(admin, view({ smtp_password: { changed: null } }));
    expect(source(w, "Password")).toBe("Sealed and write-only");
    w.unmount();
    const without = await open(admin, bare());
    await row(without, "Password").get("input").setValue("s3cret-pass");
    expect(source(without, "Password")).toBe("Not saved yet · was none");
  });

  it("says when there is no server, and saves without a test what does not need one", async () => {
    const w = await open(admin, bare());
    expect(w.get(".card:nth-of-type(2) .bc-sec-head").text()).toContain(
      "Until a server is set, every email waits in the outbox. Invoices can still be shared by their link.",
    );
    expect(w.get(".bc-sidenav .bc-dot").classes()).toContain("warn");
    expect(w.get(".bc-sidenav .visually-hidden").text()).toBe("Needs attention");
    expect(source(w, "Server")).toBe("Default: none, port 587");
    expect(source(w, "Username")).toBe("Default: none");
    expect(source(w, "Password")).toBe("Default: none");
    expect(row(w, "Password").find("button").exists()).toBe(false);
    expect(button(w, "Send a test").classes()).toContain("btn-outline-secondary");

    await row(w, "From name").get("input").setValue("Harbor & Pine Billing");
    await row(w, "From address").get("input").setValue("accounts@harborpine.example");
    expect(bar(w)).toBe("2 unsaved changes");
    expect(saveButton(w).disabled).toBe(false);
  });

  it("says when a save removed a password with its server", async () => {
    const w = await open(admin, view({ smtp_username: { value: "", changed: null } }));
    await row(w, "Server").findAll("input")[0]!.setValue("");
    expect(bar(w)).toBe("1 unsaved change · the server asks you to sign in again");
    fetchMock.mockResolvedValueOnce(
      saved({ smtp_host: { value: "" }, smtp_password: { set: false, changed: null } }, ["smtp_password"], {
        mail: "warn",
      }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(2).body).toEqual({ smtp_host: "" });
    expect(w.get(".alert-warning").text()).toBe("The sealed password was removed with the server it was typed for.");
    expect(w.get(".bc-sidenav .bc-dot").classes()).toContain("warn");
  });

  it("gives Your domain what it checks, as saved, and saves the selector typed in it", async () => {
    const w = await open(admin, view({ from_address: { value: "invoices@harborpine.example" } }));
    const domain = () => w.getComponent(DomainCheck);
    const subject = JSON.stringify(["invoices@harborpine.example", "", "mail.harborpine.example", "starttls", ""]);
    expect(domain().props()).toEqual({
      from: "invoices@harborpine.example",
      subject,
      selector: "",
      dirty: false,
      was: "none",
      error: "",
    });

    domain().vm.$emit("update:selector", "s1");
    await flushPromises();
    expect(domain().props()).toMatchObject({ selector: "s1", dirty: true, was: "none", subject });
    // A selector is no setting a mail server takes mail by, so it is saved without a test.
    expect(bar(w)).toBe("1 unsaved change");

    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "The DKIM selector must be the name before ._domainkey in DNS.",
          code: "validation_failed",
          details: { setting: "dkim_selector" },
        },
        422,
      ),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(2)).toEqual({ method: "PATCH", path: "/api/v1/admin/settings/mail", body: { dkim_selector: "s1" } });
    expect(domain().props("error")).toBe("The DKIM selector must be the name before ._domainkey in DNS.");
    expect(w.find(".alert-danger").exists()).toBe(false);

    fetchMock.mockResolvedValueOnce(
      saved({ from_address: { value: "invoices@harborpine.example" }, dkim_selector: { value: "s1" } }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(domain().props()).toMatchObject({
      selector: "s1",
      dirty: false,
      error: "",
      subject: JSON.stringify(["invoices@harborpine.example", "", "mail.harborpine.example", "starttls", "s1"]),
    });
  });

  it("checks the billing email's domain while mail is from it", async () => {
    const w = await open();
    expect(w.getComponent(DomainCheck).props()).toMatchObject({
      from: "billing@harborpine.example",
      subject: JSON.stringify(["billing@harborpine.example", "", "mail.harborpine.example", "starttls", ""]),
    });
  });

  it("says how the outbox stands when nothing failed or was sent, or it is not read", async () => {
    const counts = (all: number, queued: number, failed: number) =>
      json({ ...outbox, total: all, counts: { all, queued, failed } });
    const quiet = await open(admin, view(), counts(5, 0, 0));
    expect(row(quiet, "The outbox").get("div.min-w-0 fieldset > div").text()).toBe("Nothing waiting");
    quiet.unmount();
    const empty = await open(admin, view(), counts(0, 0, 0));
    expect(row(empty, "The outbox").get("fieldset").text()).toBe("Nothing sent yet");
    expect(row(empty, "The outbox").find("a").exists()).toBe(false);
    empty.unmount();
    const unread = await open(admin, view(), json({ error: "The database is not answering." }, 503));
    expect(row(unread, "The outbox").get("fieldset").text()).toBe("The database is not answering.");
    unread.unmount();
    // While it is being read, the row waits with nothing said.
    const reading = await open(admin, view(), new Promise<Response>(() => {}));
    expect(row(reading, "The outbox").get("fieldset").text()).toBe("");
  });

  it("says why the settings could not be read", async () => {
    const w = await open(admin, json({ error: "The database is not answering." }, 503));
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });

  it("shows a role that may only look what is set, and sends nothing", async () => {
    const viewer: Staff = { ...sam, id: 3, role: "viewer", permissions: ["settings.read"] };
    const w = await open(viewer);
    expect(w.get<HTMLFieldSetElement>("form > fieldset").element.disabled).toBe(true);
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    expect(w.findAll(".bc-set").some((r) => r.get("h3").text() === "The outbox")).toBe(false);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

describe("Settings › Sending mail › Bounced email", () => {
  // section is the section's card, and rowIn one of its rows, some of which are named as the mail server's are.
  const section = (w: VueWrapper) => w.findAll(".card").find((c) => c.find("h2").text() === "Bounced email")!;
  const rowIn = (w: VueWrapper, title: string) =>
    section(w)
      .findAll(".bc-set")
      .find((r) => r.get("h3").text().startsWith(title));
  const sourceIn = (w: VueWrapper, title: string) =>
    rowIn(w, title)!
      .findAll(".src > *")
      .map((part) => part.text())
      .join(" ");
  const fill = (w: VueWrapper, title: string, value: string) => rowIn(w, title)!.get("input").setValue(value);
  const flip = (w: VueWrapper, to: boolean) => rowIn(w, "Read the mailbox")!.get("input").setValue(to);
  // triedIt answers a try of the mailbox.
  const triedIt = (more: Partial<BouncesTest> = {}) =>
    json({
      signed_in: true,
      server: "imap.harborpine.example:993",
      folder: "INBOX",
      messages: 3,
      problem: "",
      setting: "",
      took_ms: 420,
      ...more,
    });
  async function tryIt(w: VueWrapper, answer: Response): Promise<void> {
    fetchMock.mockResolvedValueOnce(answer);
    await button(w, "Try the mailbox").trigger("click");
    await flushPromises();
  }
  // Bounces read from a mailbox, as saved.
  const reading: Record<string, Partial<Setting>> = {
    bounce_address: { value: "bounces@harborpine.example", changed: stamp },
    bounces: { value: true, changed: stamp },
    imap_host: { value: "imap.harborpine.example", changed: stamp },
    imap_port: { value: 143, changed: stamp },
    imap_security: { value: "starttls", changed: stamp },
    imap_username: { value: "bounces@harborpine.example", changed: stamp },
    imap_password: { set: true, changed: stamp },
    imap_folder: { value: "Bounces", changed: stamp },
  };

  it("says where bounces go, and asks for a mailbox only once it is to be read", async () => {
    const w = await open();
    const address = rowIn(w, "Bounces go to")!;
    const field = address.get<HTMLInputElement>("input").element;
    expect(sourceIn(w, "Bounces go to")).toBe("Default: the from address");
    expect(field.placeholder).toBe("billing@harborpine.example");
    expect(address.text()).toContain("Best at harborpine.example, since SPF is checked for this address’s domain.");
    await row(w, "From address").get("input").setValue("accounts@Pine.example");
    expect(field.placeholder).toBe("accounts@Pine.example");
    expect(address.text()).toContain("Best at pine.example,");
    await row(w, "From address").get("input").setValue("accounts");
    expect(address.text()).not.toContain("Best at");

    expect(sourceIn(w, "Read the mailbox")).toBe("Default: off");
    expect(rowIn(w, "Mailbox server")).toBeUndefined();
    await flip(w, true);
    expect(sourceIn(w, "Read the mailbox")).toBe("Not saved yet · was off");
    expect(sourceIn(w, "Mailbox server")).toBe("Default: none, port 993");
    expect(sourceIn(w, "Security")).toBe("Default: TLS");
    expect(sourceIn(w, "Username")).toBe("Default: none");
    expect(sourceIn(w, "Password")).toBe("Default: none");
    expect(sourceIn(w, "Folder")).toBe("Default: INBOX");
    expect(button(w, "Try the mailbox").classes()).toContain("btn-outline-secondary");
  });

  it("waits for a try of the mailbox before saving it, and sends the try nothing else", async () => {
    const w = await open();
    await row(w, "From name").get("input").setValue("Harbor & Pine Billing");
    await flip(w, true);
    expect(bar(w)).toBe("2 unsaved changes · the mailbox must be tried first");
    expect(saveButton(w).disabled).toBe(true);
    await fill(w, "Mailbox server", "imap.harborpine.example");
    await fill(w, "Username", "bounces@harborpine.example");
    await fill(w, "Password", "app-password");
    const typed = {
      imap_host: "imap.harborpine.example",
      imap_username: "bounces@harborpine.example",
      imap_password: "app-password",
    };

    await tryIt(w, triedIt());
    expect(sent(2)).toEqual({
      method: "POST",
      path: "/api/v1/admin/settings/mail/bounces/tests",
      body: { settings: typed },
    });
    expect(section(w).get(".alert-success").text()).toBe(
      "Signed in. imap.harborpine.example answered in 0.4 seconds, and INBOX holds 3 messages.",
    );
    expect(bar(w)).toBe("5 unsaved changes · the mailbox asks you to sign in again");

    // Typed again, it is to be tried again, and what the try said is gone.
    await fill(w, "Folder", "Bounces");
    expect(section(w).find(".alert").exists()).toBe(false);
    expect(bar(w)).toBe("6 unsaved changes · the mailbox must be tried first");
    await tryIt(w, triedIt({ folder: "Bounces", messages: 0, took_ms: 1000 }));
    expect(section(w).get(".alert-success").text()).toContain("answered in 1 second, and Bounces is empty.");

    fetchMock.mockResolvedValueOnce(saved({ ...reading, imap_port: {}, imap_security: {} }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(4).body).toEqual({
      from_name: "Harbor & Pine Billing",
      bounces: true,
      ...typed,
      imap_folder: "Bounces",
    });
    expect(sourceIn(w, "Password")).toBe("Sealed and write-only · saved by Sam Ortiz, Nov 2");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
    expect(button(w, "Try the mailbox").classes()).toContain("btn-outline-primary");
  });

  it("reads a port as a whole number from any keyboard, and leaves the server to refuse what is not one", async () => {
    const w = await open(admin, view(reading));
    const ports = [w.get('[aria-label="Port"]'), w.get('[aria-label="Mailbox port"]')];
    expect(ports.map((p) => (p.element as HTMLInputElement).value)).toEqual(["587", "143"]);
    fetchMock.mockImplementation(() => Promise.resolve(tested({ took_ms: 300, reply: "250 OK" })));
    await ports[0]!.setValue("２５２５");
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(sent(2).body).toMatchObject({ settings: { smtp_port: 2525 } });
    await ports[0]!.setValue("the usual one");
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(sent(3).body).toMatchObject({ settings: { smtp_port: "the usual one" } });
    fetchMock.mockImplementation(() => Promise.resolve(triedIt()));
    await ports[1]!.setValue("９９３");
    await button(w, "Try the mailbox").trigger("click");
    await flushPromises();
    expect(sent(4).body).toEqual({ settings: { imap_port: 993 } });
    await ports[1]!.setValue("");
    await button(w, "Try the mailbox").trigger("click");
    await flushPromises();
    expect(sent(5).body).toEqual({ settings: { imap_port: "" } });
  });

  it.each([
    ["imap_host", "Mailbox server (IMAP)", "Check the server and port. ", "Could not reach it"],
    ["imap_security", "Security", "Check the security. ", "Did not work with this server"],
    ["imap_password", "Password", "Check the username and password. ", "Refused by the server"],
    ["imap_folder", "Folder", "Check the folder. ", "Could not be opened"],
    ["", "", "", ""],
  ])("says why a try failed, and marks what to look at: %s", async (name, title, hint, under) => {
    const w = await open(admin, view(reading));
    await fill(w, "Username", "post@harborpine.example");
    await tryIt(w, triedIt({ signed_in: false, messages: 0, setting: name, problem: "imap said no: NO, not today" }));
    const alert = section(w).get(".alert-danger");
    expect(alert.get("b").text()).toBe("Imap said no:");
    expect(alert.text()).toBe(`Imap said no: NO, not today. ${hint}Nothing was saved.`);
    const marked = section(w)
      .findAll(".bc-set")
      .filter((r) => r.find(".invalid-feedback").exists())
      .map((r) => [r.get("h3 span").text(), r.get(".invalid-feedback").text()]);
    expect(marked).toEqual(under ? [[title, under]] : []);
    expect(bar(w)).toBe("1 unsaved change · the mailbox must be tried first");
  });

  it("says what was wrong with what was typed, under its row or by the button", async () => {
    const w = await open();
    await flip(w, true);
    await tryIt(w, refused("The mailbox's server must be set for bounced email to be read.", "imap_host"));
    expect(rowIn(w, "Mailbox server")!.get(".invalid-feedback").text()).toBe(
      "The mailbox's server must be set for bounced email to be read.",
    );
    expect(section(w).find(".alert").exists()).toBe(false);
    await tryIt(w, json({ error: "The database is not answering.", code: "unavailable" }, 503));
    expect(section(w).get(".alert-danger").text()).toBe("The database is not answering.");
  });

  it("tries the mailbox once at a time", async () => {
    const w = await open(admin, view(reading));
    let answer: (r: Response) => void = () => {};
    fetchMock.mockImplementationOnce(() => new Promise((resolve) => (answer = resolve)));
    const press = button(w, "Try the mailbox");
    await press.trigger("click");
    expect(press.find(".spinner-border").exists()).toBe(true);
    (press.element as HTMLButtonElement).disabled = false;
    await press.trigger("click");
    expect(fetchMock).toHaveBeenCalledTimes(3);
    answer(triedIt({ messages: 1 }));
    await flushPromises();
    expect(section(w).get(".alert-success").text()).toContain("INBOX holds 1 message.");
  });

  it("says what a save refused under its row, and saves without a try once the mailbox is not read", async () => {
    const w = await open(admin, view(reading));
    await fill(w, "Folder", "Returned");
    await tryIt(w, triedIt({ folder: "Returned" }));
    fetchMock.mockResolvedValueOnce(refused("The folder is one line.", "imap_folder"));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(rowIn(w, "Folder")!.get(".invalid-feedback").text()).toBe("The folder is one line.");
    expect(w.find(".alert-danger").exists()).toBe(false);

    await fill(w, "Folder", "Another");
    expect(bar(w)).toBe("1 unsaved change · the mailbox must be tried first");
    await flip(w, false);
    expect(bar(w)).toBe("2 unsaved changes");
    expect(rowIn(w, "Folder")).toBeUndefined();
  });

  it("says when a save removed the mailbox's password with its server, and which servers ask for a sign-in", async () => {
    const w = await open(admin, view(reading));
    await fill(w, "Mailbox server", "mail.pine.example");
    expect(sourceIn(w, "Password")).toBe("Not saved yet · removed with the old server");
    await tryIt(w, triedIt());
    expect(bar(w)).toBe("1 unsaved change · the mailbox asks you to sign in again");
    await row(w, "Password").get("button").trigger("click");
    await row(w, "Password").get('input[type="password"]').setValue("s3cret-pass");
    fetchMock.mockResolvedValueOnce(tested({ reply: "250 OK" }));
    await button(w, "Send a test").trigger("click");
    await flushPromises();
    expect(bar(w)).toBe("2 unsaved changes · the mail server and the mailbox ask you to sign in again");
    fetchMock.mockResolvedValueOnce(
      saved({ ...reading, imap_host: { value: "mail.pine.example" }, imap_password: { changed: null } }, [
        "imap_password",
      ]),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(section(w).get(".alert-warning").text()).toBe(
      "The sealed password was removed with the server it was typed for.",
    );
    // The mail server's own section says nothing of it.
    expect(w.findAll(".alert-warning")).toHaveLength(1);
  });

  it("puts each default back with Reset, and leaves a password the environment sets to it", async () => {
    const w = await open(
      admin,
      view({ ...reading, imap_password: { set: true, pinned: "BILLCYCLE_IMAP_PASSWORD", changed: null } }),
    );
    expect(sourceIn(w, "Password")).toBe(
      "BILLCYCLE_IMAP_PASSWORD Set in the server's environment, so it is changed there",
    );
    const was = [
      ["Bounces go to", "bounces@harborpine.example"],
      ["Mailbox server", "imap.harborpine.example, port 143"],
      ["Security", "STARTTLS"],
      ["Username", "bounces@harborpine.example"],
      ["Folder", "Bounces"],
      ["Read the mailbox", "on"],
    ] as const;
    for (const [title, value] of was) {
      const reset = rowIn(w, title)!.get(".src button");
      await reset.trigger("click");
      expect(sourceIn(w, title)).toBe(`Not saved yet · was ${value}`);
    }
    expect(rowIn(w, "Mailbox server")).toBeUndefined();
  });

  it("lets each control of the mailbox be typed", async () => {
    const w = await open(admin, view(reading));
    await fill(w, "Bounces go to", "returned@harborpine.example");
    await rowIn(w, "Mailbox server")!.findAll("input")[1]!.setValue("993");
    await rowIn(w, "Security")!.get("select").setValue("tls");
    await tryIt(w, triedIt());
    expect(sent(2).body).toEqual({ settings: { imap_port: 993, imap_security: "tls" } });
    // The address is one the mail server takes mail by, so it waits for a test too.
    expect(bar(w)).toBe("3 unsaved changes · a test must pass first");
  });
});
