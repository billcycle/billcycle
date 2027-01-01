// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { held } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, lee, sam } from "@/__tests__/staff";
import BasePager from "@/components/BasePager.vue";
import type { ComingTry, ComingUp, Email, EmailPage, EmailRecord } from "@/features/emails/api";
import ResendModal from "@/features/emails/components/ResendModal.vue";
import EmailsView from "@/features/emails/EmailsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useToastsStore } from "@/stores/toasts";
import { setBusinessZone } from "@/utils/dates";

// The tests run at 5 PM on Dec 7 wherever they run, so that the times read the same in every time zone: today and
// yesterday, and Dec 2 before them. Bootstrap's panel opens and closes on the same clock, a few moments at a time.
const NOW = new Date(2026, 11, 7, 17, 0);
const at = (day: number, hour: number, minute: number) => new Date(2026, 11, day, hour, minute).toISOString();

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
let router: Router;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  // What Bootstrap started is let finish, as it would be on a page, so that nothing it put on the page is left over.
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const REFUSED = "dial tcp 203.0.113.5:587: connect: connection refused";
const email = (id: number, more: Partial<Email> = {}): Email => ({
  id,
  template: "password_reset",
  language: "en",
  to_name: "Sam Ortiz",
  to_address: "sam@harborpine.example",
  staff_id: 1,
  subject: "Choose a new password for BillCycle",
  status: "sent",
  attempts: 1,
  next_attempt_at: null,
  expires_at: null,
  last_error: "",
  sent_at: at(2, 9, 12),
  bounced_at: null,
  created_at: at(2, 9, 12),
  customer: null,
  handled: false,
  resendable: false,
  ...more,
});
// detail is an email's record, with what only the record says: nothing carried, from nobody yet, not dealt with, and
// its words not kept, unless more says.
const detail = (e: Email, more: Partial<EmailRecord> = {}): EmailRecord => ({
  ...e,
  message_id: "",
  tries: [],
  invoice: null,
  credit_note: null,
  quote: null,
  from_name: "",
  from_address: "",
  handled_at: null,
  handled_by: "",
  resent_as: null,
  kept: false,
  billing: false,
  ...more,
});

// Three emails, newest first, as the server lists them: one waiting to be tried again, one given up on, one sent.
const waiting = email(3, {
  to_name: "Lee Chen",
  to_address: "lee@harborpine.example",
  staff_id: 2,
  status: "queued",
  next_attempt_at: at(7, 17, 5),
  expires_at: at(7, 17, 10),
  last_error: REFUSED,
  sent_at: null,
  created_at: at(7, 16, 55),
});
const given = email(4, {
  to_name: "Jordan Park",
  to_address: "jordan@harborpine.example",
  staff_id: 3,
  status: "failed",
  attempts: 3,
  last_error: `gave up after trying for 24 hours: ${REFUSED}`,
  sent_at: null,
  created_at: at(6, 16, 5),
});
const sent = email(1);

const records: Record<number, EmailRecord> = {
  1: detail(sent, {
    message_id: "<5f1c0e9a7b2d4c3e@harborpine.example>",
    tries: [{ at: at(2, 9, 12), result: "sent", reply: "250 2.0.0 Ok: queued as 4F2A1C" }],
  }),
  3: detail(waiting, { tries: [{ at: at(7, 16, 55), result: "retry", reply: REFUSED }] }),
  4: detail(given, {
    tries: [
      { at: at(6, 16, 5), result: "retry", reply: REFUSED },
      { at: at(6, 16, 6), result: "retry", reply: REFUSED },
      { at: at(7, 16, 10), result: "failed", reply: `gave up after trying for 24 hours: ${REFUSED}` },
    ],
  }),
  // Two emails copied to staff: one whose copy went, and one whose copy the server refused.
  21: detail(email(21), {
    tries: [
      { at: at(2, 9, 12), result: "sent", reply: "250 2.0.0 Ok" },
      { at: at(2, 9, 12), result: "copied", reply: "books@harborpine.example" },
    ],
  }),
  22: detail(email(22), {
    tries: [
      { at: at(2, 9, 12), result: "sent", reply: "250 2.0.0 Ok" },
      { at: at(2, 9, 12), result: "not_copied", reply: REFUSED },
    ],
  }),
  // One that the mail server took, and that came back a day after a server further on said it was late.
  23: detail(email(23, { status: "failed", last_error: "552 5.2.2 Mailbox full", bounced_at: at(3, 10, 30) }), {
    tries: [
      { at: at(2, 9, 12), result: "sent", reply: "250 2.0.0 Ok" },
      { at: at(2, 13, 12), result: "delayed", reply: "452 4.2.2 Mailbox full, try later" },
      { at: at(3, 10, 30), result: "bounced", reply: "552 5.2.2 Mailbox full" },
    ],
  }),
};

const counted = { all: 3, queued: 1, failed: 1 };
const page = (items: Email[], more: Partial<EmailPage> = {}): EmailPage => ({
  items,
  total: items.length,
  limit: 50,
  offset: 0,
  counts: counted,
  held: false,
  ...more,
});
const everything = page([waiting, given, sent]);

// isLatest is whether a query is Sent's read of the latest failure, which it warns of.
const isLatest = (query: URLSearchParams) => query.get("status") === "failed" && query.get("limit") === "1";

// serve answers the page's calls as the server would: the list with list (or what list makes of the call's query), and
// the latest failure from it, each email by its id, and what is coming up with coming, nothing unless it says. What the
// page sends or changes is answered by act, when it is given.
function serve(
  list: EmailPage | ((query: URLSearchParams) => EmailPage),
  byId: Record<number, EmailRecord> = records,
  coming: ComingUp[] | (() => Response) = [],
  act?: (method: string, path: string, body: unknown) => Response | Promise<Response>,
) {
  fetchMock.mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://billcycle.test");
    const method = init?.method ?? "GET";
    if (method !== "GET" && act) {
      return act(method, url.pathname, init?.body ? JSON.parse(String(init.body)) : undefined);
    }
    if (url.pathname === "/api/v1/admin/emails/coming-up") {
      return typeof coming === "function" ? coming() : json({ items: coming });
    }
    const id = /^\/api\/v1\/admin\/emails\/(\d+)$/.exec(url.pathname)?.[1];
    if (id === undefined) {
      const listed = typeof list === "function" ? list(url.searchParams) : list;
      if (isLatest(url.searchParams)) {
        return json({ ...listed, items: listed.items.filter((e) => e.status === "failed" && !e.handled).slice(0, 1) });
      }
      return json(listed);
    }
    const found = byId[Number(id)];
    return found ? json(found) : json({ error: `There is no email ${id}.`, code: "not_found" }, 404);
  });
}

// lists are the queries the page has listed emails with, in order, leaving out Sent's read of the latest failure.
const lists = () =>
  fetchMock.mock.calls
    .map(([input]) => new URL(String(input), "http://billcycle.test"))
    .filter((url) => url.pathname === "/api/v1/admin/emails" && !isLatest(url.searchParams))
    .map((url) => Object.fromEntries(url.searchParams));
// kindsAsked are the kinds the last list asked for, each given once.
const kindsAsked = () =>
  fetchMock.mock.calls
    .map(([input]) => new URL(String(input), "http://billcycle.test"))
    .filter((url) => url.pathname === "/api/v1/admin/emails" && !isLatest(url.searchParams))
    .at(-1)
    ?.searchParams.getAll("template");
// latests is how many times Sent has read the latest failure.
const latests = () =>
  fetchMock.mock.calls.filter(([input]) => isLatest(new URL(String(input), "http://billcycle.test").searchParams))
    .length;
// start is when the day began that was days before today, as the When filter asks for it: the last 30 days are today and
// the 29 before it.
const start = (days: number) => new Date(2026, 11, 7 - days).toISOString();

const admin: Staff = { ...sam, permissions: [...sam.permissions, "records.read"] };
const Blank = { template: "<p>page</p>" };

async function open(path = "/emails", me: Staff = admin) {
  useAdminSessionStore().me = me;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails", name: "admin-emails", component: EmailsView },
      { path: "/emails/:id(\\d+)", name: "admin-email-message", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/emails/coming-up/reminders/:number/:day", name: "admin-email-coming-reminder", component: Blank },
      { path: "/emails/coming-up/invoices/:id", name: "admin-email-coming-invoice", component: Blank },
      { path: "/emails/coming-up/runs/:id/:day", name: "admin-email-coming-run", component: Blank },
      { path: "/emails/coming-up/quotes/:number", name: "admin-email-coming-quote", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: Blank },
    ],
  });
  await router.push(path);
  wrapper = mount(EmailsView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// tabs are the tabs as they read: each one's words, its count, where it goes, and whether it is the one shown.
function tabs(w: VueWrapper) {
  return w.findAll(".bc-tabs .nav-link").map((tab) => {
    const badge = tab.find(".badge");
    return {
      label: tab.element.firstChild?.textContent?.trim(),
      count: badge.exists() ? badge.text() : null,
      href: tab.attributes("href"),
      current: tab.attributes("aria-current") === "page",
    };
  });
}

// rows are the table's rows as they read: when, the subject, its kind (and the time again, for a phone), the address
// and the name, the status and what it adds. A row of one cell says why there are none.
function rows(w: VueWrapper): string[][] {
  return w.findAll("tbody tr").map((tr) => {
    const cells = tr.findAll("td");
    if (cells.length === 1) {
      return [cells[0]!.text()];
    }
    const [when, subject, to, status] = cells;
    const added = status!.find(".bc-cell-sub");
    return [
      when!.text(),
      subject!.get("a").text(),
      subject!.get(".bc-cell-sub").text(),
      to!.text().replace(/\s+/g, " "),
      status!.get(".bc-badge").text(),
      added.exists() ? added.text() : "",
    ];
  });
}

const options = (w: VueWrapper, label: string) =>
  w
    .get(`select[aria-label="${label}"]`)
    .findAll("option")
    .map((o) => o.text());
const settingsLinks = (w: VueWrapper) => w.findAll('a[href="/settings/mail"]').map((a) => a.text());

// The panel is put at the end of the page, outside the view, as Bootstrap's are.
function panel(): HTMLElement {
  const found = document.querySelector<HTMLElement>(".bc-panel");
  if (!found) {
    throw new Error("no panel");
  }
  return found;
}
const panelTitle = () => panel().querySelector(".offcanvas-title")!;
// record is the delivery record's list, as pairs of what is said and what it says.
const record = () =>
  [...panel().querySelectorAll("dl > dt")].map((dt) => [
    dt.textContent!.trim(),
    dt.nextElementSibling!.textContent!.trim(),
  ]);
// delivery is the record's tries as they read, newest first: what happened, and when.
const delivery = () =>
  [...panel().querySelectorAll(".bc-tl > li")].map((li) => {
    const when = li.querySelector(".when")!.textContent!.trim();
    return [li.textContent!.replace(when, "").replace(/\s+/g, " ").trim(), when];
  });

describe("Emails", () => {
  it("lists every email with where it stands, and counts each tab", async () => {
    serve(everything);
    const w = await open();
    // Sent's count is of the period its list shows.
    expect(lists()).toEqual([{ since: start(29), sent_since: start(29), limit: "50", offset: "0" }]);
    expect(w.get("h1").text()).toBe("Emails");
    expect(settingsLinks(w)).toEqual(["Sending mail"]);
    // Email templates leads to every email's template, beside Sending mail, as drawn.
    expect(
      w.findAll(".bc-head .bc-acts a").map((a) => [a.text(), a.attributes("href"), a.find(".bi").classes()[1]]),
    ).toEqual([
      ["Email templates", "/settings/templates", "bi-envelope-paper"],
      ["Sending mail", "/settings/mail", "bi-send"],
    ]);
    expect(tabs(w)).toEqual([
      { label: "Sent", count: "3", href: "/emails", current: true },
      { label: "Outbox", count: "1", href: "/emails?status=queued", current: false },
      { label: "Failed", count: "1", href: "/emails?status=failed", current: false },
    ]);
    expect(options(w, "Kind")).toEqual([
      "Every kind",
      "Invoices",
      "Reminders",
      "Receipts",
      "Autopay",
      "Subscriptions",
      "Quotes",
      "Support codes",
      "Sign-in links",
      "Staff notices",
    ]);
    expect(options(w, "When")).toEqual(["Last 30 days", "Last 7 days", "This year", "Any time"]);
    expect(rows(w)).toEqual([
      [
        "Today, 4:55 PM",
        "Choose a new password for BillCycle",
        "Password reset · Today, 4:55 PM",
        "lee@harborpine.example Lee Chen",
        "Queued",
        "Next try 5:05 PM",
      ],
      [
        "Yesterday, 4:05 PM",
        "Choose a new password for BillCycle",
        "Password reset · Yesterday, 4:05 PM",
        "jordan@harborpine.example Jordan Park",
        "Failed",
        "",
      ],
      [
        "Dec 2, 9:12 AM",
        "Choose a new password for BillCycle",
        "Password reset · Dec 2, 9:12 AM",
        "sam@harborpine.example Sam Ortiz",
        "Sent",
        "",
      ],
    ]);
    expect(w.find(".pagination").exists()).toBe(false);
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("names a kind of email it has no words for by its own name", async () => {
    serve(page([email(9, { template: "postcard" })]));
    const w = await open();
    expect(rows(w)[0]![2]).toBe("postcard · Dec 2, 9:12 AM");
  });

  it("shows what waits in the outbox", async () => {
    serve(page([waiting]));
    const w = await open("/emails?status=queued");
    // Sent's count is of its period on every tab, though Sent's filters do not bound the Outbox.
    expect(lists()).toEqual([{ status: "queued", sent_since: start(29), limit: "50", offset: "0" }]);
    expect(tabs(w).map((tab) => tab.current)).toEqual([false, true, false]);
    expect(w.find(".bc-filters").exists()).toBe(false);
    expect(w.get(".card-header h2").text()).toBe("Waiting to send");
    expect(w.get(".card-header .bc-sub").text()).toBe("Each is tried again after a minute, then every 5 minutes.");
    expect(rows(w).map((r) => r[1])).toEqual(["Choose a new password for BillCycle"]);
  });

  it("names an invoice email as one, and offers invoices among the kinds, with credit notes and statements", async () => {
    serve(
      page([
        email(9, { template: "invoice", subject: "Invoice INV-2026-0004 from Fjord Works" }),
        email(8, { template: "credit_note", subject: "Credit note CN-2026-0007" }),
        email(7, { template: "statement", subject: "Your statement, December 2, 2026" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Invoice · Dec 2, 9:12 AM",
      "Credit note · Dec 2, 9:12 AM",
      "Statement · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("invoice");
    await flushPromises();
    expect(kindsAsked()).toEqual(["invoice", "credit_note", "statement"]);
  });

  it("names each reminder by its kind, and lists both kinds under Reminders, with the late fee's email", async () => {
    serve(
      page([
        email(9, { template: "reminder", subject: "Payment reminder: due in 3 days" }),
        email(8, { template: "overdue", subject: "Overdue: invoice was due Nov 24" }),
        email(7, { template: "late_fee", subject: "Late fee added to your invoice" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Reminder · Dec 2, 9:12 AM",
      "Overdue reminder · Dec 2, 9:12 AM",
      "Late fee · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("reminders");
    await flushPromises();
    expect(kindsAsked()).toEqual(["reminder", "overdue", "late_fee"]);
    await w.get('select[aria-label="Kind"]').setValue("");
    await flushPromises();
    expect(kindsAsked()).toEqual([]);
  });

  it("names the emails saying a bank payment started or was returned as such, and lists them with the receipts", async () => {
    serve(
      page([
        email(10, { template: "bank_returned", subject: "Your bank payment was returned" }),
        email(9, { template: "bank_started", subject: "Payment received: pending until your bank clears it" }),
        email(8, { template: "receipt", subject: "Receipt for your payment" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Bank payment returned · Dec 2, 9:12 AM",
      "Bank payment started · Dec 2, 9:12 AM",
      "Receipt · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("receipts");
    await flushPromises();
    expect(kindsAsked()).toEqual(["receipt", "bank_started", "bank_returned"]);
  });

  it("names the emails of a subscription's run skipped, its end and its cancellation, with those telling staff of one and of a change asked for, and its new amount, and lists those to staff as staff notices", async () => {
    serve(
      page([
        email(15, { template: "subscription_amount", subject: "Website care changes to $85.00 a month" }),
        email(14, { template: "subscription_change", subject: "Wildflower Florist asked for a change to Hosting" }),
        email(13, {
          template: "subscription_cancelled_staff",
          subject: "Wildflower Florist cancelled their subscription",
        }),
        email(12, { template: "subscription_cancelled", subject: "Your subscription is cancelled: it ends Dec 31" }),
        email(10, { template: "subscription_ended", subject: "Your subscription has ended" }),
        email(9, { template: "subscription_skipped", subject: "Your January invoice is skipped" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Subscription amount changed · Dec 2, 9:12 AM",
      "Change asked for, to staff · Dec 2, 9:12 AM",
      "Cancellation, to staff · Dec 2, 9:12 AM",
      "Cancellation · Dec 2, 9:12 AM",
      "Subscription ended · Dec 2, 9:12 AM",
      "Subscription run skipped · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("subscriptions");
    await flushPromises();
    expect(kindsAsked()).toEqual([
      "subscription_skipped",
      "subscription_ended",
      "subscription_cancelled",
      "subscription_amount",
    ]);
    // Every email to staff is a staff notice, as the drawing's filter has it, a password reset among them.
    await w.get('select[aria-label="Kind"]').setValue("staff_notices");
    await flushPromises();
    expect(kindsAsked()).toEqual([
      "subscription_cancelled_staff",
      "subscription_change",
      "autopay_stopped",
      "quote_decided",
      "project_budget",
      "password_reset",
    ]);
  });

  it("names the emails saying autopay is on, carrying a support code or a link to turn it on, or that a card is about to expire, those of its charges, and the ask for a payment method, and lists support codes by themselves", async () => {
    serve(
      page([
        email(18, { template: "autopay_paused", subject: "Autopay is paused: please choose another method" }),
        email(17, { template: "method_request", subject: "Please add a payment method" }),
        email(16, { template: "autopay_removed", subject: "Autopay is paused: your PayPal account was removed" }),
        email(15, { template: "autopay_stopped", subject: "Autopay stopped for Harbor Pine Dental" }),
        email(14, { template: "autopay_new_card", subject: "Please update the card autopay charges" }),
        email(13, { template: "autopay_failed", subject: "Autopay failed: we'll try again Dec 9" }),
        email(12, { template: "autopay_before", subject: "Autopay charges $2,407.42 on Dec 5" }),
        email(11, { template: "card_expiring", subject: "Your Visa ••4242 expires soon" }),
        email(10, { template: "autopay_link", subject: "Turn on autopay for Website care" }),
        email(9, { template: "support_code", subject: "Your support code" }),
        email(8, { template: "autopay_on", subject: "Autopay is on" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Autopay paused · Dec 2, 9:12 AM",
      "Payment method asked for · Dec 2, 9:12 AM",
      "PayPal account removed · Dec 2, 9:12 AM",
      "Autopay stopped · Dec 2, 9:12 AM",
      "New card asked for · Dec 2, 9:12 AM",
      "Autopay failed · Dec 2, 9:12 AM",
      "Before an autopay charge · Dec 2, 9:12 AM",
      "Card expiring · Dec 2, 9:12 AM",
      "Link to turn on autopay · Dec 2, 9:12 AM",
      "Support code · Dec 2, 9:12 AM",
      "Autopay on · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("autopay");
    await flushPromises();
    expect(kindsAsked()).toEqual([
      "autopay_on",
      "autopay_link",
      "card_expiring",
      "autopay_before",
      "autopay_failed",
      "autopay_new_card",
      "autopay_removed",
      "autopay_paused",
      "method_request",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("support_codes");
    await flushPromises();
    expect(kindsAsked()).toEqual(["support_code"]);
  });

  it("names a quote's emails, and lists its reminders and signed copies with it under Quotes", async () => {
    serve(
      page([
        email(11, { template: "quote_approved", subject: "Quote approved: Second office" }),
        email(10, { template: "quote_decided", subject: "Harbor & Pine Dental approved QUO-2026-0090" }),
        email(9, { template: "quote_reminder", subject: "A reminder: quote QUO-2026-0090 is valid until Dec 30" }),
        email(8, { template: "quote", subject: "Quote QUO-2026-0090 from Fjord Works" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual([
      "Quote approved · Dec 2, 9:12 AM",
      "Quote answered, to staff · Dec 2, 9:12 AM",
      "Quote reminder · Dec 2, 9:12 AM",
      "Quote · Dec 2, 9:12 AM",
    ]);
    await w.get('select[aria-label="Kind"]').setValue("quotes");
    await flushPromises();
    expect(kindsAsked()).toEqual(["quote", "quote_reminder", "quote_approved"]);
  });

  it("names a portal invitation as drawn, and lists it with the sign-in links", async () => {
    serve(
      page([
        email(9, { template: "portal_invite", subject: "Welcome to Fjord Works billing" }),
        email(8, { template: "signin_link", subject: "Your link to sign in to Fjord Works billing" }),
      ]),
    );
    const w = await open();
    expect(rows(w).map((r) => r[2])).toEqual(["Portal invite · Dec 2, 9:12 AM", "Sign-in link · Dec 2, 9:12 AM"]);
    await w.get('select[aria-label="Kind"]').setValue("signin_links");
    await flushPromises();
    expect(kindsAsked()).toEqual(["signin_link", "portal_invite"]);
  });

  it("says when nothing waits in the outbox", async () => {
    serve(page([], { counts: { all: 3, queued: 0, failed: 1 } }));
    const w = await open("/emails?status=queued");
    expect(tabs(w).map((tab) => tab.count)).toEqual(["3", null, "1"]);
    expect(w.find("table").exists()).toBe(false);
    expect(w.get(".card").find(".card-header .bc-sub").exists()).toBe(false);
    expect(w.get(".card .fw-semibold").text()).toBe("Nothing waiting to send");
    expect(w.get(".card .text-body-secondary").text()).toBe(
      "Every email has gone to the mail server. An email waits here only while the server cannot be reached, and is tried again after a minute, then every 5 minutes.",
    );
  });

  it("shows what failed, and how failures are handled", async () => {
    const refused = email(5, { status: "failed", last_error: "550 5.1.1 No such user", sent_at: null });
    serve(page([given, refused], { counts: { all: 3, queued: 0, failed: 2 } }));
    const w = await open("/emails?status=failed");
    expect(lists()).toEqual([{ status: "failed", sent_since: start(29), limit: "50", offset: "0" }]);
    expect(w.get(".alert-danger").text()).toBe(
      "2 emails could not be delivered. Whoever it went to does not know it failed, so fix the address or resend it.",
    );
    expect(rows(w).map((r) => r[4])).toEqual(["Failed", "Failed"]);
    const handled = w.findAll(".card").at(-1)!;
    expect(handled.get("h2").text()).toBe("How failures are handled");
    expect(handled.findAll("li").map((li) => li.get("b").text())).toEqual([
      "The mail server out of reach, or busy:",
      "An address or an email the server refuses:",
      "An email that is sent and then comes back:",
      "A link that runs out first,",
    ]);
  });

  it("says when one email failed, or that nothing has", async () => {
    serve(page([given]));
    let w = await open("/emails?status=failed");
    expect(w.get(".alert-danger").text()).toBe(
      "1 email could not be delivered. Whoever it went to does not know it failed, so fix the address or resend it.",
    );
    wrapper!.unmount();

    // One to a customer says the customer does not know, as drawn; a notice to staff about a customer does not.
    const harbor = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
    serve(page([{ ...given, template: "receipt", staff_id: null, customer: harbor }]));
    w = await open("/emails?status=failed");
    expect(w.get(".alert-danger").text()).toBe(
      "1 email could not be delivered. The customer does not know it failed, so fix the address or resend it.",
    );
    wrapper!.unmount();
    serve(page([{ ...given, template: "autopay_stopped", customer: harbor }]));
    w = await open("/emails?status=failed");
    expect(w.get(".alert-danger").text()).toContain("Whoever it went to does not know it failed");
    wrapper!.unmount();

    serve(page([], { counts: { all: 3, queued: 0, failed: 0 } }));
    w = await open("/emails?status=failed");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.find("table").exists()).toBe(false);
    expect(w.get(".card .fw-semibold").text()).toBe("Nothing has failed");
    expect(w.get(".card .text-body-secondary").text()).toBe(
      "An email the mail server will not take, or one that comes back, shows here with the reason.",
    );
    expect(w.findAll(".card").at(-1)!.get("h2").text()).toBe("How failures are handled");
  });

  it("searches a moment after typing stops, and filters by kind and how far back", async () => {
    serve(everything);
    const w = await open();
    await w.get('input[type="search"]').setValue("le");
    vi.advanceTimersByTime(100);
    await w.get('input[type="search"]').setValue("  lee ");
    vi.advanceTimersByTime(249);
    await flushPromises();
    expect(lists()).toHaveLength(1);
    vi.advanceTimersByTime(1);
    await flushPromises();
    expect(lists()).toEqual([
      { since: start(29), sent_since: start(29), limit: "50", offset: "0" },
      { q: "lee", since: start(29), sent_since: start(29), limit: "50", offset: "0" },
    ]);

    await w.get('select[aria-label="Kind"]').setValue("support_codes");
    await flushPromises();
    expect(lists().at(-1)).toEqual({
      q: "lee",
      template: "support_code",
      since: start(29),
      sent_since: start(29),
      limit: "50",
      offset: "0",
    });
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(lists().at(-1)).toEqual({
      q: "lee",
      template: "support_code",
      since: start(6),
      sent_since: start(6),
      limit: "50",
      offset: "0",
    });
    await w.get('select[aria-label="When"]').setValue("thisYear");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe(new Date(2026, 0, 1).toISOString());
    expect(lists().at(-1)!.sent_since).toBe(new Date(2026, 0, 1).toISOString());
    await w.get('select[aria-label="When"]').setValue("anyTime");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ q: "lee", template: "support_code", limit: "50", offset: "0" });
    expect(lists()).toHaveLength(6);
  });

  it("asks for whole days where the business is, and dates the list by them, once it knows its zone", async () => {
    // One in the morning of the 8th in Kolkata.
    vi.setSystemTime(new Date("2026-12-07T19:30:00Z"));
    const went = (id: number, sent_at: string) => email(id, { sent_at, created_at: sent_at });
    serve(page([went(2, "2026-12-07T18:30:00Z"), went(1, "2026-12-07T18:29:00Z")]));
    const w = await open();
    setBusinessZone("Asia/Kolkata");
    await flushPromises();
    const since = "2026-11-08T18:30:00.000Z";
    expect(lists().at(-1)).toEqual({ since, sent_since: since, limit: "50", offset: "0" });
    expect(rows(w).map((r) => r[0])).toEqual(["Today, 12:00 AM", "Yesterday, 11:59 PM"]);
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe("2026-12-01T18:30:00.000Z");
    await w.get('select[aria-label="When"]').setValue("thisYear");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe("2025-12-31T18:30:00.000Z");
  });

  it("says when there is no email yet, or none that matches the filters", async () => {
    serve(page([], { counts: { all: 0, queued: 0, failed: 0 } }));
    const w = await open();
    expect(tabs(w).map((tab) => tab.count)).toEqual(["0", null, null]);
    expect(w.get(".bc-empty-title").text()).toBe("No email yet");
    expect(w.find("table").exists()).toBe(false);

    serve(page([]));
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(w.find(".bc-empty").exists()).toBe(false);
    expect(rows(w)).toEqual([["No email matches these filters."]]);
  });

  it("pages through a long list, and goes back to the first page when a filter changes", async () => {
    serve((query) =>
      page(
        Array.from({ length: 50 }, (_, i) => email(i + 1)),
        { total: 120, offset: Number(query.get("offset")), counts: { all: 120, queued: 0, failed: 0 } },
      ),
    );
    const w = await open();
    const shown = () => w.getComponent(BasePager).get("span").text();
    const previous = () => w.get<HTMLButtonElement>('button[aria-label="Previous page"]');
    const next = () => w.get<HTMLButtonElement>('button[aria-label="Next page"]');
    const onPage = () => w.get('.pagination [aria-current="page"]').text();
    expect(shown()).toBe("50 of 120 emails");
    expect(onPage()).toBe("1");
    expect([previous().element.disabled, next().element.disabled]).toEqual([true, false]);

    await next().trigger("click");
    await flushPromises();
    expect(lists().at(-1)!.offset).toBe("50");
    expect(shown()).toBe("50 of 120 emails");
    expect(onPage()).toBe("2");
    await next().trigger("click");
    await flushPromises();
    expect(shown()).toBe("20 of 120 emails");
    expect(onPage()).toBe("3");
    expect([previous().element.disabled, next().element.disabled]).toEqual([false, true]);

    const asked = lists().length;
    await w.get('select[aria-label="When"]').setValue("anyTime");
    await flushPromises();
    expect(lists()).toHaveLength(asked + 1);
    expect(lists().at(-1)).toEqual({ limit: "50", offset: "0" });
    expect(shown()).toBe("50 of 120 emails");
  });

  it("says when email waits for a server, and where to give it one", async () => {
    const held = email(6, {
      status: "queued",
      attempts: 0,
      next_attempt_at: at(7, 16, 58),
      expires_at: at(7, 17, 13),
      sent_at: null,
      created_at: at(7, 16, 58),
    });
    serve(page([held], { held: true, counts: { all: 1, queued: 1, failed: 0 } }), {
      6: detail(held),
    });
    const w = await open();
    expect(w.get(".alert-warning .flex-grow-1").text()).toBe(
      "Email is waiting in the outbox. It goes out once Sending mail has a server to send it through.",
    );
    expect(settingsLinks(w)).toEqual(["Sending mail", "Sending mail"]);
    expect(rows(w)[0]!.slice(4)).toEqual(["Queued", "Waits for a server"]);

    await router.push("/emails?email=6");
    await flushPromises();
    expect(record()).toEqual([
      ["To", "sam@harborpine.example"],
      ["Name", "Sam Ortiz"],
      ["Kind", "Password reset"],
      ["Queued", "Today, 4:58 PM"],
      ["Next try", "Once Sending mail has a server"],
      ["Link runs out", "Today, 5:13 PM"],
    ]);
    expect(delivery()).toEqual([["Put in the outbox", "Today, 4:58 PM"]]);
  });

  it("does not offer Sending mail to someone who may not see it", async () => {
    serve(page([], { held: true, counts: { all: 0, queued: 0, failed: 0 } }));
    const w = await open("/emails", { ...lee, permissions: ["records.read"], must_choose_password: false });
    expect(w.get(".alert-warning").text()).toContain("Email is waiting in the outbox.");
    expect(settingsLinks(w)).toEqual([]);
    expect(w.find('a[href="/settings/templates"]').exists()).toBe(false);
  });

  it("says when the list could not be read", async () => {
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    const w = await open();
    expect(w.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
    expect(w.find("table").exists()).toBe(false);
  });

  it("opens an email beside the list from its row, with what became of it", async () => {
    serve(everything);
    const w = await open();
    expect(panel().classList.contains("show")).toBe(false);
    await w.findAll("tbody tr")[2]!.get("td").trigger("click");
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/emails?email=1");
    expect(panel().classList.contains("show")).toBe(true);
    expect(panelTitle().querySelector(".min-w-0")!.textContent).toBe("Choose a new password for BillCycle");
    expect(panelTitle().querySelector(".bc-badge")!.textContent).toBe("Sent");
    expect(record()).toEqual([
      ["To", "sam@harborpine.example"],
      ["Name", "Sam Ortiz"],
      ["Kind", "Password reset"],
      ["Queued", "Dec 2, 9:12 AM"],
      ["Sent", "Dec 2, 9:12 AM"],
      ["Message-ID", "<5f1c0e9a7b2d4c3e@harborpine.example>"],
    ]);
    expect(delivery()).toEqual([
      ["Taken by the mail server: 250 2.0.0 Ok: queued as 4F2A1C", "Dec 2, 9:12 AM"],
      ["Put in the outbox", "Dec 2, 9:12 AM"],
    ]);

    // Another email opens in the same panel, from its link, and says when it is tried next.
    await w.findAll("tbody tr")[0]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?email=3");
    expect(panelTitle().querySelector(".bc-badge")!.textContent).toBe("Queued");
    expect(record().slice(3)).toEqual([
      ["Queued", "Today, 4:55 PM"],
      ["Next try", "Today, 5:05 PM"],
      ["Link runs out", "Today, 5:10 PM"],
    ]);
    expect(delivery()).toEqual([
      [`Not sent: ${REFUSED}`, "Today, 4:55 PM"],
      ["Put in the outbox", "Today, 4:55 PM"],
    ]);

    // Back closes it.
    router.back();
    await flushPromises();
    router.back();
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/emails");
    expect(panel().classList.contains("show")).toBe(false);
  });

  it("says why an email failed, and leaves the address when it is closed", async () => {
    serve(page([given], { counts: { all: 3, queued: 0, failed: 1 } }));
    await open("/emails?status=failed&email=4");
    vi.advanceTimersByTime(10);
    expect(record()).toEqual([
      ["To", "jordan@harborpine.example"],
      ["Name", "Jordan Park"],
      ["Kind", "Password reset"],
      ["Queued", "Yesterday, 4:05 PM"],
      ["Why", `Gave up after trying for 24 hours: ${REFUSED}`],
    ]);
    expect(delivery()).toEqual([
      [`Failed: gave up after trying for 24 hours: ${REFUSED}`, "Today, 4:10 PM"],
      [`Not sent: ${REFUSED}`, "Yesterday, 4:06 PM"],
      [`Not sent: ${REFUSED}`, "Yesterday, 4:05 PM"],
      ["Put in the outbox", "Yesterday, 4:05 PM"],
    ]);

    panel().querySelector<HTMLButtonElement>(".btn-close")!.click();
    vi.advanceTimersByTime(10);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=failed");
    expect(panel().classList.contains("show")).toBe(false);
  });

  it("says that an email was copied to staff, or why it was not", async () => {
    serve(everything);
    await open("/emails?email=21");
    expect(delivery()).toEqual([
      ["Copied to books@harborpine.example", "Dec 2, 9:12 AM"],
      ["Taken by the mail server: 250 2.0.0 Ok", "Dec 2, 9:12 AM"],
      ["Put in the outbox", "Dec 2, 9:12 AM"],
    ]);
    await router.push("/emails?email=22");
    await flushPromises();
    expect(delivery()[0]).toEqual([`Not copied to staff: ${REFUSED}`, "Dec 2, 9:12 AM"]);
  });

  it("says that an email came back, when and why, and what was said of it before", async () => {
    serve(page([records[23]!]));
    const w = await open("/emails?status=failed&email=23");
    expect(w.findAll("tbody td").at(-1)!.text()).toBe("Bounced");
    expect(panelTitle().textContent).toContain("Bounced");
    expect(record().slice(-3)).toEqual([
      ["Sent", "Dec 2, 9:12 AM"],
      ["Came back", "Dec 3, 10:30 AM"],
      ["Why", "552 5.2.2 Mailbox full"],
    ]);
    expect(delivery()).toEqual([
      ["Came back: 552 5.2.2 Mailbox full", "Dec 3, 10:30 AM"],
      ["Not delivered yet: 452 4.2.2 Mailbox full, try later", "Dec 2, 1:12 PM"],
      ["Taken by the mail server: 250 2.0.0 Ok", "Dec 2, 9:12 AM"],
      ["Put in the outbox", "Dec 2, 9:12 AM"],
    ]);
  });

  it("says when an email cannot be read", async () => {
    serve(everything);
    await open("/emails?email=99");
    expect(panelTitle().textContent!.trim()).toBe("Email");
    expect(panel().querySelector(".alert-danger")!.textContent).toBe("There is no email 99.");
  });
});

describe("Coming up", () => {
  // Two invoices scheduled to be sent: one to Kestrel Law tomorrow morning, to one address, and one without a title to
  // Harbor & Pine Dental on Monday, to two.
  const kestrel: ComingUp = {
    kind: "invoice",
    send_at: "2026-12-08T13:00:00Z",
    local: "2026-12-08T08:00",
    emails: 1,
    draft_id: 7,
    customer: { slug: "kestrel-law", name: "Kestrel Law" },
    title: "Website redesign",
    total: 227_412,
    currency: "USD",
  };
  const harbor: ComingUp = {
    ...kestrel,
    send_at: "2026-12-14T13:00:00Z",
    local: "2026-12-14T08:00",
    emails: 2,
    draft_id: 9,
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    title: "",
    total: 50_000,
  };
  const card = (w: VueWrapper) => w.findAll(".card").find((c) => c.find("h2").text() === "Coming up")!;
  // comingRows are Coming up's rows as they read: when, what (and who, for a phone), who, and how many emails.
  const comingRows = (w: VueWrapper) =>
    card(w)
      .findAll("tbody tr")
      .map((tr) => tr.findAll("td").map((td) => td.text()));
  const comings = () =>
    fetchMock.mock.calls.filter(([input]) => String(input).endsWith("/admin/emails/coming-up")).length;
  it("lists under what waits what BillCycle will send in the next 14 days, each leading to its email", async () => {
    serve(page([], { counts: { all: 3, queued: 0, failed: 0 } }), records, [kestrel, harbor]);
    const w = await open("/emails?status=queued");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["Waiting to send", "Coming up"]);
    expect(card(w).get(".bc-sub").text()).toBe("What BillCycle will send in the next 14 days, as things stand today");
    expect(
      card(w)
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["When", "What", "Who", "Emails"]);
    expect(comingRows(w)).toEqual([
      [
        "Tue, Dec 8, 8:00 AM",
        "Scheduled invoiceKestrel Law, Website redesign, $2,274.12",
        "Kestrel Law, Website redesign, $2,274.12",
        "1 email",
      ],
      [
        "Mon, Dec 14, 8:00 AM",
        "Scheduled invoiceHarbor & Pine Dental, $500.00",
        "Harbor & Pine Dental, $500.00",
        "2 emails",
      ],
    ]);
    expect(
      card(w)
        .findAll("tbody a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/emails/coming-up/invoices/7", "/emails/coming-up/invoices/9"]);
    expect(
      card(w)
        .findAll("tbody tr")
        .map((tr) => tr.classes("bc-row-open")),
    ).toEqual([true, true]);

    // A click anywhere on a row opens its email; one on the link is the link's own.
    await card(w).findAll("tbody tr")[1]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails/coming-up/invoices/9");
  });

  it("leaves a click on what it is to the link", async () => {
    serve(page([]), records, [kestrel]);
    const w = await open("/emails?status=queued");
    const push = vi.spyOn(router, "push");
    await card(w).get("tbody a").trigger("click");
    await flushPromises();
    expect(push).toHaveBeenCalledTimes(1);
    expect(router.currentRoute.value.fullPath).toBe("/emails/coming-up/invoices/7");
  });

  // The reminders that go out on their own: on Saturday the one before Copperline's invoice is due, then on Sunday the
  // reminders of ten due in three days and the overdue email of Harbor's, three days late, to its two addresses, and on
  // Monday the overdue emails of three a week late.
  const copperline: ComingUp = {
    kind: "reminder",
    send_at: "2026-12-12T12:00:00Z",
    local: "2026-12-12T07:00",
    emails: 1,
    customer: { slug: "copperline-logistics", name: "Copperline Logistics" },
    due_on: "2026-12-15",
    invoices: 1,
    number: "INV-2026-0402",
  };
  const ten: ComingUp = {
    ...copperline,
    send_at: "2026-12-13T12:00:00Z",
    local: "2026-12-13T07:00",
    emails: 10,
    customer: null,
    due_on: "2026-12-16",
    invoices: 10,
    number: "",
  };
  const harborLate: ComingUp = {
    ...copperline,
    kind: "overdue",
    send_at: "2026-12-13T12:00:00Z",
    local: "2026-12-13T07:00",
    emails: 2,
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    due_on: "2026-12-10",
    number: "INV-2026-0358",
  };
  const weekLate: ComingUp = {
    ...ten,
    kind: "overdue",
    send_at: "2026-12-14T12:00:00Z",
    local: "2026-12-14T07:00",
    emails: 3,
    due_on: "2026-12-07",
    invoices: 3,
  };

  it("lists the reminders that go out on their own, a row for each day's step, naming the invoice or counting them", async () => {
    serve(page([]), records, [kestrel, copperline, ten, harborLate, weekLate]);
    const w = await open("/emails?status=queued");
    expect(comingRows(w)).toEqual([
      [
        "Tue, Dec 8, 8:00 AM",
        "Scheduled invoiceKestrel Law, Website redesign, $2,274.12",
        "Kestrel Law, Website redesign, $2,274.12",
        "1 email",
      ],
      [
        "Sat, Dec 12, 7:00 AM",
        "ReminderCopperline Logistics, INV-2026-0402, due Dec 15",
        "Copperline Logistics, INV-2026-0402, due Dec 15",
        "1 email",
      ],
      ["Sun, Dec 13, 7:00 AM", "Reminders10 invoices due Dec 16", "10 invoices due Dec 16", "10 emails"],
      [
        "Sun, Dec 13, 7:00 AM",
        "Overdue reminderHarbor & Pine Dental, INV-2026-0358, due Dec 10",
        "Harbor & Pine Dental, INV-2026-0358, due Dec 10",
        "2 emails",
      ],
      ["Mon, Dec 14, 7:00 AM", "Overdue reminders3 invoices due Dec 7", "3 invoices due Dec 7", "3 emails"],
    ]);
    // The scheduled invoice opens its email, and a reminder of one invoice the email it will be, on its day; a day's
    // reminders of several open nothing.
    expect(
      card(w)
        .findAll("tbody tr")
        .map((tr) => tr.classes("bc-row-open")),
    ).toEqual([true, true, false, true, false]);
    expect(
      card(w)
        .findAll("tbody a")
        .map((a) => a.attributes("href")),
    ).toEqual([
      "/emails/coming-up/invoices/7",
      "/emails/coming-up/reminders/INV-2026-0402/2026-12-12",
      "/emails/coming-up/reminders/INV-2026-0358/2026-12-13",
    ]);
    await card(w).findAll("tbody tr")[2]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=queued");
    await card(w).findAll("tbody tr")[3]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails/coming-up/reminders/INV-2026-0358/2026-12-13");
  });

  // The subscriptions' runs that email their invoices: on Thursday Juniper Ridge's alone, and on Tuesday seven, of
  // which the first is Harbor & Pine Dental's Managed IT, eight addresses in all.
  const juniper: ComingUp = {
    kind: "runs",
    send_at: "2026-12-10T11:00:00Z",
    local: "2026-12-10T06:00",
    emails: 1,
    customer: { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" },
    runs: 1,
    subscriptions: 1,
    autopay: 0,
    run: { subscription: { id: 4, name: "Website hosting" }, on: "2026-12-10", total: 4_500, currency: "USD" },
  };
  const seven: ComingUp = {
    ...juniper,
    send_at: "2026-12-15T11:00:00Z",
    local: "2026-12-15T06:00",
    emails: 8,
    customer: null,
    runs: 7,
    subscriptions: 7,
    run: { subscription: { id: 1, name: "Managed IT" }, on: "2026-12-15", total: 95_000, currency: "USD" },
  };

  it("lists the subscriptions' runs, a row for each day, naming the customer or counting them, each opening its email", async () => {
    serve(page([]), records, [juniper, seven]);
    const w = await open("/emails?status=queued");
    expect(comingRows(w)).toEqual([
      [
        "Thu, Dec 10, 6:00 AM",
        "New invoiceJuniper Ridge Veterinary's subscription, $45.00",
        "Juniper Ridge Veterinary's subscription, $45.00",
        "1 email",
      ],
      ["Tue, Dec 15, 6:00 AM", "New invoices7 subscriptions", "7 subscriptions", "8 emails"],
    ]);
    // Each day opens the email its first run will send, which the others' are but for whom they bill, as drawn.
    expect(
      card(w)
        .findAll("tbody a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/emails/coming-up/runs/4/2026-12-10", "/emails/coming-up/runs/1/2026-12-15"]);
    await card(w).findAll("tbody tr")[1]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails/coming-up/runs/1/2026-12-15");
  });

  it("says which runs autopay pays that day, with a receipt, as drawn", async () => {
    serve(page([]), records, [
      { ...juniper, autopay: 1 },
      { ...seven, autopay: 2 },
    ]);
    const w = await open("/emails?status=queued");
    expect(comingRows(w).map((r) => r[2])).toEqual([
      "Juniper Ridge Veterinary's subscription, $45.00, paid by autopay with a receipt",
      "7 subscriptions, 2 paid by autopay with a receipt",
    ]);
  });

  // Autopay's tries: at Atlas Freight's invoice on Monday, at the invoice Kestrel Law's run of December 15 will issue,
  // which has no number yet, and three more as Settings › Autopay and the customers have it; and the emails before its
  // charges on Friday.
  const tryAt = (more: Partial<ComingTry["try"]>, customer = "Atlas Freight"): ComingUp => ({
    kind: "autopay_try",
    send_at: "2026-12-14T12:00:00Z",
    local: "2026-12-14T07:00",
    emails: 1,
    customer: { slug: customer.toLowerCase().replaceAll(" ", "-"), name: customer },
    try: { number: "INV-2026-0412", subscription: null, run_on: "", bank: false, receipt: true, notice: true, ...more },
  });

  it("lists autopay's tries and the emails before its charges, saying what each sends, and opening nothing", async () => {
    serve(page([]), records, [
      tryAt({}),
      tryAt(
        { number: "", subscription: { id: 1, name: "Managed IT" }, run_on: "2026-12-15", notice: false },
        "Kestrel Law",
      ),
      tryAt({ bank: true }),
      tryAt({ bank: true, notice: false }),
      tryAt({ receipt: false }),
      {
        kind: "autopay_before",
        send_at: "2026-12-18T12:00:00Z",
        local: "2026-12-18T07:00",
        emails: 2,
        customer: null,
        before: { on: "2026-12-21", customers: ["Juniper Ridge Veterinary", "Kestrel Law"] },
      },
    ]);
    const w = await open("/emails?status=queued");
    expect(comingRows(w)).toEqual([
      [
        "Mon, Dec 14, 7:00 AM",
        "Autopay tryAtlas Freight, INV-2026-0412: a receipt if the charge goes through, or a notice if it fails",
        "Atlas Freight, INV-2026-0412: a receipt if the charge goes through, or a notice if it fails",
        "1 email",
      ],
      [
        "Mon, Dec 14, 7:00 AM",
        "Autopay tryKestrel Law, Managed IT of Dec 15: a receipt if the charge goes through",
        "Kestrel Law, Managed IT of Dec 15: a receipt if the charge goes through",
        "1 email",
      ],
      [
        "Mon, Dec 14, 7:00 AM",
        "Autopay tryAtlas Freight, INV-2026-0412: word that the payment started if it goes through, or a notice if it fails",
        "Atlas Freight, INV-2026-0412: word that the payment started if it goes through, or a notice if it fails",
        "1 email",
      ],
      [
        "Mon, Dec 14, 7:00 AM",
        "Autopay tryAtlas Freight, INV-2026-0412: word that the payment started if it goes through",
        "Atlas Freight, INV-2026-0412: word that the payment started if it goes through",
        "1 email",
      ],
      [
        "Mon, Dec 14, 7:00 AM",
        "Autopay tryAtlas Freight, INV-2026-0412: a notice if the charge fails",
        "Atlas Freight, INV-2026-0412: a notice if the charge fails",
        "1 email",
      ],
      [
        "Fri, Dec 18, 7:00 AM",
        "Before an autopay chargeJuniper Ridge Veterinary and Kestrel Law, charged Dec 21",
        "Juniper Ridge Veterinary and Kestrel Law, charged Dec 21",
        "2 emails",
      ],
    ]);
    expect(card(w).findAll("tbody a")).toHaveLength(0);
    expect(card(w).findAll("tbody tr.bc-row-open")).toHaveLength(0);
    await card(w).findAll("tbody tr")[0]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=queued");
  });

  it("lists the reminders of quotes in their last week, a row for each quote, each opening its email", async () => {
    const quote: ComingUp = {
      kind: "quote_reminder",
      send_at: "2026-12-23T12:00:00Z",
      local: "2026-12-23T07:00",
      emails: 3,
      customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      quote: { number: "QUO-2026-0090", title: "Second office", valid_until: "2026-12-30" },
    };
    serve(page([]), records, [quote]);
    const w = await open("/emails?status=queued");
    expect(comingRows(w)).toEqual([
      [
        "Wed, Dec 23, 7:00 AM",
        "Quote reminderHarbor & Pine Dental, QUO-2026-0090, valid until Dec 30",
        "Harbor & Pine Dental, QUO-2026-0090, valid until Dec 30",
        "3 emails",
      ],
    ]);
    expect(card(w).get("tbody a").attributes("href")).toBe("/emails/coming-up/quotes/QUO-2026-0090");
    await card(w).get("tbody tr td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails/coming-up/quotes/QUO-2026-0090");
  });

  it("says when nothing is coming up", async () => {
    serve(page([]));
    const w = await open("/emails?status=queued");
    expect(card(w).find("table").exists()).toBe(false);
    expect(card(w).get(".card-body .fw-semibold").text()).toBe("Nothing coming up");
    expect(card(w).get(".card-body .small").text()).toBe(
      "An invoice scheduled to be sent, a subscription's next invoice, or a reminder to go out on its own, waits here until it goes.",
    );
  });

  it("says when what is coming up could not be read", async () => {
    serve(page([]), records, () => json({ error: "The database is not answering.", code: "unavailable" }, 503));
    const w = await open("/emails?status=queued");
    expect(card(w).get(".alert-danger").text()).toBe("The database is not answering.");
  });

  it("is read each time Outbox is opened, and not on the other tabs", async () => {
    serve(everything);
    await open();
    expect(comings()).toBe(0);
    await router.push("/emails?status=queued");
    await flushPromises();
    expect(comings()).toBe(1);
    await router.push("/emails?status=failed");
    await flushPromises();
    await router.push("/emails?status=queued");
    await flushPromises();
    expect(comings()).toBe(2);
  });
});

describe("Failures", () => {
  // Harbor & Pine Dental's invoice, which their mailbox refused this morning: an email that can be sent again, to the
  // address their invoices go to, whose words were kept.
  const harbor = { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" };
  const FULL = "552 5.2.2 Mailbox full";
  const bounced = email(8, {
    template: "invoice",
    to_name: "Dana Fields",
    to_address: "dana@harborpine.example",
    staff_id: null,
    subject: "New invoice: Website redesign",
    status: "failed",
    last_error: FULL,
    sent_at: null,
    created_at: at(7, 9, 24),
    customer: harbor,
    resendable: true,
  });
  const bouncedRecord = detail(bounced, {
    tries: [{ at: at(7, 9, 24), result: "failed", reply: FULL }],
    invoice: { number: "INV-2026-0042", status: "due" },
    from_name: "Fjord Works",
    from_address: "billing@fjord.example",
    kept: true,
    billing: true,
  });
  // dealt is the bounce as it is once somebody has dealt with it, at 5 PM, and how.
  const dealt = (more: Partial<EmailRecord>): EmailRecord => ({
    ...bouncedRecord,
    handled: true,
    resendable: false,
    handled_at: at(7, 17, 0),
    ...more,
  });
  const withBounce = { ...records, 8: bouncedRecord };
  const failedPage = page([bounced, given], { counts: { all: 4, queued: 0, failed: 2 } });
  const resender: Staff = { ...admin, permissions: [...admin.permissions, "records.resend", "customers.edit"] };

  const toasts = () => useToastsStore().items.map((toast) => [toast.kind, toast.message]);
  // opened lets Bootstrap finish opening the window, as it would on a page, so that it is not left opening when the
  // test ends.
  async function opened(): Promise<void> {
    await flushPromises();
    vi.advanceTimersByTime(500);
    await flushPromises();
  }
  // actions are what can be done about the opened failure, as they read.
  const actions = () =>
    [...(panel().querySelector(".offcanvas-body > .d-flex.mb-4")?.children ?? [])].map((a) => a.textContent!.trim());
  const action = (label: string) =>
    [...panel().querySelectorAll<HTMLElement>(".offcanvas-body > .d-flex.mb-4 > *")].find(
      (a) => a.textContent!.trim() === label,
    )!;

  it("warns on Sent of the latest failure nobody has dealt with, and opens it", async () => {
    serve(page([waiting, bounced, given, sent], { counts: { all: 4, queued: 1, failed: 2 } }), withBounce);
    const w = await open();
    expect(latests()).toBe(1);
    const warning = w.get(".alert-warning");
    expect(warning.get(".flex-grow-1").text()).toBe(
      "An invoice could not be delivered. The email to dana@harborpine.example on Dec 7 failed, and BillCycle " +
        "stopped trying. One more is waiting on Failed.",
    );
    expect(warning.get("a").text()).toBe("Open");
    await warning.get("a").trigger("click");
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/emails?email=8");
    expect(panelTitle().querySelector(".min-w-0")!.textContent).toBe("New invoice: Website redesign");

    // It is read again with each page of the list.
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(latests()).toBe(2);
  });

  it("names the kind of email that failed, and says no more when it is the only one", async () => {
    serve(everything);
    let w = await open();
    expect(w.get(".alert-warning .flex-grow-1").text()).toBe(
      "A password reset could not be delivered. The email to jordan@harborpine.example on Dec 6 failed, and " +
        "BillCycle stopped trying.",
    );
    wrapper!.unmount();

    // One that the mail server took was sent, and came back.
    serve(page([records[23]!], { counts: { all: 1, queued: 0, failed: 1 } }));
    w = await open();
    expect(w.get(".alert-warning .flex-grow-1").text()).toBe(
      "A password reset could not be delivered. The email to sam@harborpine.example on Dec 2 was sent, and came back.",
    );
    wrapper!.unmount();

    const postcard = email(9, { template: "postcard", status: "failed", sent_at: null });
    serve(page([postcard], { counts: { all: 1, queued: 0, failed: 1 } }));
    w = await open();
    expect(w.get(".alert-warning b").text()).toBe("An email could not be delivered.");

    for (const [template, said] of [
      ["credit_note", "A credit note could not be delivered."],
      ["statement", "A statement could not be delivered."],
      ["quote", "A quote could not be delivered."],
      ["quote_reminder", "A reminder about a quote could not be delivered."],
    ]) {
      wrapper!.unmount();
      serve(
        page([email(9, { template, status: "failed", sent_at: null })], { counts: { all: 1, queued: 0, failed: 1 } }),
      );
      w = await open();
      expect(w.get(".alert-warning b").text()).toBe(said);
    }
  });

  it("warns of nothing when nothing has failed, nor on the other tabs", async () => {
    serve(page([sent], { counts: { all: 1, queued: 0, failed: 0 } }));
    let w = await open();
    expect(w.find(".alert-warning").exists()).toBe(false);
    wrapper!.unmount();

    serve(failedPage, withBounce);
    w = await open("/emails?status=failed");
    expect(w.find(".alert-warning").exists()).toBe(false);
    expect(latests()).toBe(0);
  });

  it("offers Resend on each failure that can be sent again, to a role that may", async () => {
    serve(failedPage, withBounce);
    let w = await open("/emails?status=failed", resender);
    expect(w.findAll("tbody .btn").map((b) => b.text())).toEqual(["Resend"]);
    expect(rows(w)[0]![3]).toBe("dana@harborpine.example Harbor & Pine Dental");
    expect(rows(w)[1]![3]).toBe("jordan@harborpine.example Jordan Park");

    // The row's record is read for the window, which opens over the list as it is.
    await w.get("tbody .btn").trigger("click");
    await opened();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=failed");
    const modal = w.getComponent(ResendModal);
    expect(modal.props("open")).toBe(true);
    expect(modal.props("record")).toEqual(bouncedRecord);
    wrapper!.unmount();

    serve(failedPage, withBounce);
    w = await open("/emails?status=failed");
    expect(w.find("tbody .btn").exists()).toBe(false);
  });

  it("opens the window for the row pressed last, with the address of that one", async () => {
    const lost = { ...bounced, id: 9, to_address: "pat@juniperstreet.example", to_name: "Pat Reyes" };
    const reads: Record<string, ReturnType<typeof held>> = { 8: held(), 9: held() };
    serve(page([bounced, lost], { counts: { all: 4, queued: 0, failed: 2 } }));
    const served = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((input, init) => {
      const read = reads[String(input).split("/").pop()!];
      return read ? Promise.resolve(read.answer()) : served(input, init);
    });
    const w = await open("/emails?status=failed", resender);
    const [first, second] = w.findAll("tbody .btn");
    await first!.trigger("click");
    await second!.trigger("click");
    await reads[8]!.give(bouncedRecord);
    expect(w.findComponent(ResendModal).exists()).toBe(false);
    await reads[9]!.give({ ...bouncedRecord, ...lost });
    await opened();
    expect(w.getComponent(ResendModal).props("record").id).toBe(9);
    expect(document.querySelector<HTMLInputElement>(".modal input[type=email]")!.value).toBe(
      "pat@juniperstreet.example",
    );
  });

  it("says when the record for the window cannot be read", async () => {
    serve(failedPage);
    const w = await open("/emails?status=failed", resender);
    await w.get("tbody .btn").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "There is no email 8."]]);
    expect(w.findComponent(ResendModal).exists()).toBe(false);
  });

  it("opens a failure with what can be done about it, as the drawing has it", async () => {
    serve(failedPage, withBounce);
    await open("/emails?status=failed&email=8", resender);
    vi.advanceTimersByTime(10);
    expect(actions()).toEqual(["Resend", "Change the address", "Mark as handled"]);
    expect(action("Change the address").getAttribute("href")).toBe("/customers/harbor-pine-dental/edit");
    expect(record()).toEqual([
      ["To", "dana@harborpine.example"],
      ["Name", "Dana Fields"],
      ["Customer", "Harbor & Pine Dental"],
      ["Kind", "Invoice"],
      ["Queued", "Today, 9:24 AM"],
      ["Why", FULL],
    ]);
    expect(panel().querySelector("dl a")!.getAttribute("href")).toBe("/customers/harbor-pine-dental");
    const message = panel().querySelector("hr + div")!;
    expect(message.querySelector("span")!.textContent).toBe("The message, as it was sent");
    expect(message.querySelector("a")!.textContent!.trim()).toBe("See the message");
    expect(message.querySelector("a")!.getAttribute("href")).toBe("/emails/8");
  });

  it("offers each action only to a role that may, and only what fits the email", async () => {
    serve(failedPage, withBounce);
    await open("/emails?status=failed&email=8");
    expect(panel().querySelector(".offcanvas-body > .d-flex.mb-4")).toBeNull();
    wrapper!.unmount();

    serve(failedPage, withBounce);
    await open("/emails?status=failed&email=8", { ...admin, permissions: [...admin.permissions, "records.resend"] });
    expect(actions()).toEqual(["Resend", "Mark as handled"]);
    wrapper!.unmount();

    // A password reset is not sent again from here, and goes to no customer.
    serve(failedPage, withBounce);
    await open("/emails?status=failed&email=4", resender);
    expect(actions()).toEqual(["Mark as handled"]);
    expect(panel().querySelector("hr")).toBeNull();
    wrapper!.unmount();

    // Nor is an email that went.
    serve(everything, { ...records, 1: { ...records[1]!, kept: true } });
    await open("/emails?email=1", resender);
    expect(panel().querySelector(".offcanvas-body > .d-flex.mb-4")).toBeNull();
    expect(panel().querySelector("hr + div span")!.textContent).toBe("The message, as it was sent");
  });

  it("says a queued email's message is as it will be sent", async () => {
    serve(everything, { ...records, 3: { ...records[3]!, kept: true } });
    await open("/emails?status=queued&email=3", resender);
    expect(panel().querySelector("hr + div span")!.textContent).toBe("The message, as it will be sent");
  });

  it("marks a failure handled, and says who did and when", async () => {
    let done = false;
    serve(
      () => page(done ? [given] : [bounced, given], { counts: { all: 4, queued: 0, failed: done ? 1 : 2 } }),
      withBounce,
      [],
      (method, path) => {
        expect([method, path]).toEqual(["PUT", "/api/v1/admin/emails/8/handled"]);
        done = true;
        return json(dealt({ handled_by: "Sam Ortiz" }));
      },
    );
    const w = await open("/emails?status=failed&email=8", resender);
    // The rail counts what the page counted.
    expect(useFailedEmailsStore().count).toBe(2);
    const listed = lists().length;
    action("Mark as handled").click();
    await flushPromises();
    expect(toasts()).toEqual([["success", "Marked as handled."]]);
    expect(useFailedEmailsStore().count).toBe(1);
    expect(panel().querySelector(".offcanvas-body > .d-flex.mb-4")).toBeNull();
    expect(record()).toContainEqual(["Handled", "Marked as handled by Sam Ortiz, today, 5:00 PM"]);
    expect(lists()).toHaveLength(listed + 1);
    expect(rows(w).map((r) => r[1])).toEqual(["Choose a new password for BillCycle"]);
    expect(w.get(".alert-danger b").text()).toBe("1 email could not be delivered.");
  });

  it("says what the server refuses when marking one handled, over its record read again", async () => {
    let refused = false;
    const theirs = dealt({ handled_by: "Lee Chen", handled_at: at(7, 16, 59) });
    serve(
      failedPage,
      {
        ...records,
        get 8() {
          return refused ? theirs : bouncedRecord;
        },
      },
      [],
      () => {
        refused = true;
        return json({ error: "Lee Chen dealt with this email already.", code: "conflict" }, 409);
      },
    );
    const w = await open("/emails?status=failed&email=8", resender);
    action("Mark as handled").click();
    await flushPromises();
    expect(panel().querySelector(".alert-danger")!.textContent).toBe("Lee Chen dealt with this email already.");
    expect(record()).toContainEqual(["Handled", "Marked as handled by Lee Chen, today, 4:59 PM"]);
    expect(actions()).toEqual([]);
    expect(toasts()).toEqual([]);

    // Another email opened in the panel leaves it behind.
    await w.findAll("tbody tr")[1]!.get("a").trigger("click");
    await flushPromises();
    expect(panel().querySelector(".alert-danger")).toBeNull();
  });

  it("keeps what came of marking one handled out of the record opened since, and names it", async () => {
    let mark = held();
    serve(failedPage, withBounce, [], () => mark.answer());
    await open("/emails?status=failed&email=8", resender);
    action("Mark as handled").click();
    await flushPromises();
    await router.push("/emails?status=failed&email=4");
    await flushPromises();
    await mark.give(dealt({ handled_by: "Sam Ortiz" }));
    expect(record()[0]).toEqual(["To", "jordan@harborpine.example"]);
    expect(notices()).toEqual(["New invoice: Website redesign Marked as handled."]);

    mark = held();
    action("Mark as handled").click();
    await flushPromises();
    await router.push("/emails?status=failed&email=8");
    await flushPromises();
    await mark.give(json({ error: "Lee Chen dealt with this email already.", code: "conflict" }, 409));
    expect(panel().querySelector(".alert-danger")).toBeNull();
    expect(notices().at(-1)).toBe("Choose a new password for BillCycle Lee Chen dealt with this email already.");
  });

  it("marks one handled once however often it is asked while marking", async () => {
    let release: (r: Response) => void = () => {};
    serve(
      failedPage,
      withBounce,
      [],
      () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    );
    await open("/emails?status=failed&email=8", resender);
    const marking = () => fetchMock.mock.calls.filter(([, init]) => init?.method === "PUT").length;
    action("Mark as handled").click();
    await flushPromises();
    expect((action("Mark as handled") as HTMLButtonElement).disabled).toBe(true);
    expect((action("Resend") as HTMLButtonElement).disabled).toBe(true);
    action("Mark as handled").dispatchEvent(new Event("click"));
    expect(marking()).toBe(1);
    release(json(dealt({ handled_by: "Sam Ortiz" })));
    await flushPromises();
    expect(marking()).toBe(1);
  });

  it("resends from the record, and leads to the email that sent it again", async () => {
    serve(failedPage, withBounce);
    const w = await open("/emails?status=failed&email=8", resender);
    action("Resend").click();
    await opened();
    const modal = w.getComponent(ResendModal);
    expect(modal.props("open")).toBe(true);
    expect(modal.props("record")).toEqual(bouncedRecord);

    const listed = lists().length;
    modal.vm.$emit("resent", dealt({ handled_by: "Sam Ortiz", resent_as: 9 }), "accounts@harborpine.example");
    await flushPromises();
    expect(toasts()).toEqual([["success", "Sent INV-2026-0042 again, to accounts@harborpine.example."]]);
    expect(record()).toContainEqual(["Handled", "Sent again by Sam Ortiz, today, 5:00 PM See the new email"]);
    expect(lists()).toHaveLength(listed + 1);

    panel().querySelector<HTMLAnchorElement>("dl a.small")!.click();
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=failed&email=9");
  });

  it("leaves the opened record as it is when the email resent from a row is another", async () => {
    serve(failedPage, withBounce);
    const w = await open("/emails?status=failed&email=4", resender);
    await w.get("tbody .btn").trigger("click");
    await opened();
    w.getComponent(ResendModal).vm.$emit(
      "resent",
      dealt({ handled_by: "Sam Ortiz", resent_as: 9 }),
      "dana@harborpine.example",
    );
    await flushPromises();
    expect(toasts()).toEqual([["success", "Sent INV-2026-0042 again, to dana@harborpine.example."]]);
    expect(record()[0]).toEqual(["To", "jordan@harborpine.example"]);
  });
});
