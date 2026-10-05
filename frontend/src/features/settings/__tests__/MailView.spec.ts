// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { Health, MailTest, Setting, Settings } from "@/features/settings/api";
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
    stripe: { webhook_url: "", events: [], last_event_at: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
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

async function open(me: Staff = admin, settings = view()) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(json(settings));
  if (me.permissions.includes("records.read")) {
    fetchMock.mockResolvedValueOnce(json(outbox));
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
    const subject = JSON.stringify(["invoices@harborpine.example", "mail.harborpine.example", "starttls", ""]);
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
      subject: JSON.stringify(["invoices@harborpine.example", "mail.harborpine.example", "starttls", "s1"]),
    });
  });

  it("checks the billing email's domain while mail is from it", async () => {
    const w = await open();
    expect(w.getComponent(DomainCheck).props()).toMatchObject({
      from: "billing@harborpine.example",
      subject: JSON.stringify(["billing@harborpine.example", "mail.harborpine.example", "starttls", ""]),
    });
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
