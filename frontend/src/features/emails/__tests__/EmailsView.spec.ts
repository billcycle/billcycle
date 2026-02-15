// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { json, lee, sam } from "@/__tests__/staff";
import BasePager from "@/components/BasePager.vue";
import type { ComingUp, Email, EmailPage, EmailRecord } from "@/features/emails/api";
import EmailsView from "@/features/emails/EmailsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

// The tests run at 5 PM on Dec 7 wherever they run, so that the times read the same in every time zone: today and
// yesterday, and Dec 2 before them. Bootstrap's panel opens and closes on the same clock, a few moments at a time.
const NOW = new Date(2026, 11, 7, 17, 0);
const at = (day: number, hour: number, minute: number) => new Date(2026, 11, day, hour, minute).toISOString();
const DAY = 86_400_000;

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
  created_at: at(2, 9, 12),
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
  1: {
    ...sent,
    message_id: "<5f1c0e9a7b2d4c3e@harborpine.example>",
    tries: [{ at: at(2, 9, 12), result: "sent", reply: "250 2.0.0 Ok: queued as 4F2A1C" }],
  },
  3: { ...waiting, message_id: "", tries: [{ at: at(7, 16, 55), result: "retry", reply: REFUSED }] },
  4: {
    ...given,
    message_id: "",
    tries: [
      { at: at(6, 16, 5), result: "retry", reply: REFUSED },
      { at: at(6, 16, 6), result: "retry", reply: REFUSED },
      { at: at(7, 16, 10), result: "failed", reply: `gave up after trying for 24 hours: ${REFUSED}` },
    ],
  },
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

// serve answers the page's calls as the server would: the list with list (or what list makes of the call's query),
// each email by its id, and what is coming up with coming, nothing unless it says.
function serve(
  list: EmailPage | ((query: URLSearchParams) => EmailPage),
  byId: Record<number, EmailRecord> = records,
  coming: ComingUp[] | (() => Response) = [],
) {
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), "http://billcycle.test");
    if (url.pathname === "/api/v1/admin/emails/coming-up") {
      return typeof coming === "function" ? coming() : json({ items: coming });
    }
    const id = /^\/api\/v1\/admin\/emails\/(\d+)$/.exec(url.pathname)?.[1];
    if (id === undefined) {
      return json(typeof list === "function" ? list(url.searchParams) : list);
    }
    const found = byId[Number(id)];
    return found ? json(found) : json({ error: `There is no email ${id}.`, code: "not_found" }, 404);
  });
}

// lists are the queries the page has listed emails with, in order.
const lists = () =>
  fetchMock.mock.calls
    .map(([input]) => new URL(String(input), "http://billcycle.test"))
    .filter((url) => url.pathname === "/api/v1/admin/emails")
    .map((url) => Object.fromEntries(url.searchParams));
// ago is the time days before from, as the When filter asks for it.
const ago = (days: number, from = NOW) => new Date(from.getTime() - days * DAY).toISOString();

const admin: Staff = { ...sam, permissions: [...sam.permissions, "records.read"] };
const Blank = { template: "<p>page</p>" };

async function open(path = "/emails", me: Staff = admin) {
  useAdminSessionStore().me = me;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails", name: "admin-emails", component: EmailsView },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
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
    expect(lists()).toEqual([{ since: ago(30), limit: "50", offset: "0" }]);
    expect(w.get("h1").text()).toBe("Emails");
    expect(settingsLinks(w)).toEqual(["Sending mail"]);
    expect(tabs(w)).toEqual([
      { label: "Sent", count: "3", href: "/emails", current: true },
      { label: "Outbox", count: "1", href: "/emails?status=queued", current: false },
      { label: "Failed", count: "1", href: "/emails?status=failed", current: false },
    ]);
    expect(options(w, "Kind")).toEqual(["Every kind", "Invoices", "Password resets"]);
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
    expect(w.find(".alert").exists()).toBe(false);
  });

  it("names a kind of email it has no words for by its own name", async () => {
    serve(page([email(9, { template: "statement" })]));
    const w = await open();
    expect(rows(w)[0]![2]).toBe("statement · Dec 2, 9:12 AM");
  });

  it("shows what waits in the outbox", async () => {
    serve(page([waiting]));
    const w = await open("/emails?status=queued");
    expect(lists()).toEqual([{ status: "queued", limit: "50", offset: "0" }]);
    expect(tabs(w).map((tab) => tab.current)).toEqual([false, true, false]);
    expect(w.find(".bc-filters").exists()).toBe(false);
    expect(w.get(".card-header h2").text()).toBe("Waiting to send");
    expect(w.get(".card-header .bc-sub").text()).toBe("Each is tried again after a minute, then every 5 minutes.");
    expect(rows(w).map((r) => r[1])).toEqual(["Choose a new password for BillCycle"]);
  });

  it("names an invoice email as one, and offers invoices among the kinds", async () => {
    serve(page([email(9, { template: "invoice", subject: "Invoice INV-2026-0004 from Fjord Works" })]));
    const w = await open();
    expect(rows(w)[0]![2]).toBe("Invoice · Dec 2, 9:12 AM");
    await w.get('select[aria-label="Kind"]').setValue("invoice");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ template: "invoice", since: ago(30), limit: "50", offset: "0" });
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
    expect(lists()).toEqual([{ status: "failed", limit: "50", offset: "0" }]);
    expect(w.get(".alert-danger").text()).toBe(
      "2 emails could not be delivered. Open one to see what the mail server answered.",
    );
    expect(rows(w).map((r) => r[4])).toEqual(["Failed", "Failed"]);
    const handled = w.findAll(".card").at(-1)!;
    expect(handled.get("h2").text()).toBe("How failures are handled");
    expect(handled.findAll("li").map((li) => li.get("b").text())).toEqual([
      "The mail server out of reach, or busy:",
      "An address or an email the server refuses:",
      "A link that runs out first,",
    ]);
  });

  it("says when one email failed, or that nothing has", async () => {
    serve(page([given]));
    let w = await open("/emails?status=failed");
    expect(w.get(".alert-danger b").text()).toBe("1 email could not be delivered.");
    wrapper!.unmount();

    serve(page([], { counts: { all: 3, queued: 0, failed: 0 } }));
    w = await open("/emails?status=failed");
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.find("table").exists()).toBe(false);
    expect(w.get(".card .fw-semibold").text()).toBe("Nothing has failed");
    expect(w.get(".card .text-body-secondary").text()).toBe(
      "An email the mail server will not take shows here, with what it answered.",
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
    // The clock has moved on while the words were typed.
    const typed = new Date();
    expect(lists()).toEqual([
      { since: ago(30), limit: "50", offset: "0" },
      { q: "lee", since: ago(30, typed), limit: "50", offset: "0" },
    ]);

    await w.get('select[aria-label="Kind"]').setValue("password_reset");
    await flushPromises();
    expect(lists().at(-1)).toEqual({
      q: "lee",
      template: "password_reset",
      since: ago(30, typed),
      limit: "50",
      offset: "0",
    });
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(lists().at(-1)).toEqual({
      q: "lee",
      template: "password_reset",
      since: ago(7, typed),
      limit: "50",
      offset: "0",
    });
    await w.get('select[aria-label="When"]').setValue("thisYear");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe(new Date(2026, 0, 1).toISOString());
    await w.get('select[aria-label="When"]').setValue("anyTime");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ q: "lee", template: "password_reset", limit: "50", offset: "0" });
    expect(lists()).toHaveLength(6);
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
    expect(shown()).toBe("1–50 of 120");
    expect([previous().element.disabled, next().element.disabled]).toEqual([true, false]);

    await next().trigger("click");
    await flushPromises();
    expect(lists().at(-1)!.offset).toBe("50");
    expect(shown()).toBe("51–100 of 120");
    await next().trigger("click");
    await flushPromises();
    expect(shown()).toBe("101–120 of 120");
    expect([previous().element.disabled, next().element.disabled]).toEqual([false, true]);

    const asked = lists().length;
    await w.get('select[aria-label="When"]').setValue("anyTime");
    await flushPromises();
    expect(lists()).toHaveLength(asked + 1);
    expect(lists().at(-1)).toEqual({ limit: "50", offset: "0" });
    expect(shown()).toBe("1–50 of 120");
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
      6: { ...held, message_id: "", tries: [] },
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
  const writer: Staff = { ...admin, permissions: [...admin.permissions, "documents.write"] };

  it("lists under what waits what BillCycle will send in the next 14 days, each leading to its draft", async () => {
    serve(page([], { counts: { all: 3, queued: 0, failed: 0 } }), records, [kestrel, harbor]);
    const w = await open("/emails?status=queued", writer);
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
    ).toEqual(["/invoices/drafts/7", "/invoices/drafts/9"]);
    expect(card(w).get("table").classes()).toContain("bc-rows-open");

    // A click anywhere on a row opens its draft; one on the link is the link's own.
    await card(w).findAll("tbody tr")[1]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/9");
  });

  it("leaves a click on what it is to the link", async () => {
    serve(page([]), records, [kestrel]);
    const w = await open("/emails?status=queued", writer);
    const push = vi.spyOn(router, "push");
    await card(w).get("tbody a").trigger("click");
    await flushPromises();
    expect(push).toHaveBeenCalledTimes(1);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/7");
  });

  it("opens no draft for a role that writes none", async () => {
    serve(page([]), records, [kestrel]);
    const w = await open("/emails?status=queued");
    expect(card(w).find("tbody a").exists()).toBe(false);
    expect(card(w).get("table").classes()).not.toContain("bc-rows-open");
    await card(w).get("tbody td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails?status=queued");
  });

  it("says when nothing is coming up", async () => {
    serve(page([]));
    const w = await open("/emails?status=queued");
    expect(card(w).find("table").exists()).toBe(false);
    expect(card(w).get(".card-body .fw-semibold").text()).toBe("Nothing coming up");
    expect(card(w).get(".card-body .small").text()).toBe("An invoice scheduled to be sent waits here until it goes.");
  });

  it("says when what is coming up could not be read", async () => {
    serve(page([]), records, () => json({ error: "The database is not answering.", code: "internal" }, 500));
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
