// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { app } from "@/content/app";
import { visaKept } from "@/features/payments/__tests__/payments";
import type { Joins, Quote, QuoteEmail, StartedInvoice } from "@/features/quotes/api";
import QuoteView from "@/features/quotes/QuoteView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { sentQuote } from "./quotes";

// Opening the portal is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the quote's today is.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  localStorage.clear();
});
let wrapper: VueWrapper | null = null;
// jsdom's own clipboard, which is none, put back after a test that gives the page one.
const clipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  vi.mocked(leaveFor).mockClear();
  if (clipboard) {
    Object.defineProperty(navigator, "clipboard", clipboard);
  } else {
    delete (navigator as { clipboard?: unknown }).clipboard;
  }
});

// The roles, by what they may do with a quote sent: Billing sends, writes and views as the customer; a viewer reads.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "documents.write", "quotes.send", "customers.view_as"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
// Billing as it is: it sends invoices too, so it may approve a quote for its customer.
const approver: Staff = { ...biller, permissions: [...biller.permissions, "invoices.send"] };

const QUOTE = "/admin/quotes/QUO-2026-0090";
// Redtail Outfitters' quote, which ran out on December 3 unanswered.
const ranOut = sentQuote({
  number: "QUO-2026-0086",
  status: "expired",
  customer: { slug: "redtail-outfitters", name: "Redtail Outfitters" },
  title: "Online store",
  valid_until: "2026-12-03",
  monthly_total: 0,
  link: "",
});
const email: QuoteEmail = {
  to: ["cody@redtail.example"],
  subject: "Quote: Online store",
  message: "Hi Cody,\n\nHere is the quote again.",
  attach_pdf: true,
  valid_until: "2027-01-07",
};

const Blank = { template: "<p>page</p>" };
async function open(at = "/quotes/QUO-2026-0090", more: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    [`GET ${QUOTE}`]: sentQuote(),
    "GET /admin/quotes/QUO-2026-0086": ranOut,
    ...more,
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes/new", name: "admin-quote-new", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: QuoteView },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: { template: "<p>editor</p>" } },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const actions = () =>
  wrapper!
    .findAll(".bc-head .bc-acts > button, .bc-head .bc-acts > a, .bc-head .bc-acts > .dropdown > button")
    .map((b) => b.text() || b.attributes("aria-label"));
const summary = () => new DOMWrapper(wrapper!.findAll(".card")[0]!.element);
const summaryButtons = () =>
  summary()
    .findAll(".d-grid > *")
    .map((b) => b.text());
const stands = () =>
  wrapper!
    .findAll(".bc-tl li")
    .map((li) => li.text().replace(li.get(".when").text(), "") + " | " + li.get(".when").text());
const toasts = () => useToastsStore().items.map((t) => t.message);
const approving = () => wrapper!.find('[data-test="when-approved"]');
const approves = () =>
  approving()
    .findAll("li")
    .map(
      (li) =>
        `${li
          .get("i")
          .classes()
          .find((c) => c.startsWith("bi-"))} ${li.text()}`,
    );
// Harbor & Pine Dental's Managed IT, which the quote's monthly lines join: $950.00 a month, charged to their Visa.
const managed: Joins = {
  id: 4,
  name: "Managed IT & website care",
  status: "active",
  amount: 95_000,
  monthly: 95_000,
  charges: { status: "on", method: visaKept, charge_on: "issued", fixed: false },
  starts_on: "2026-06-01",
};

describe("a quote waiting on its customer", () => {
  it("is drawn as its customer reads it, with what it comes to, how soon it runs out, its link and where it stands", async () => {
    await open();
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0090Pending");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · Second office: network, phones and website");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(useTitleStore().own).toBe("QUO-2026-0090");
    expect(actions()).toEqual(["Send a reminder", "PDF", "View as customer", "More"]);
    expect(wrapper!.get(".bc-head .bc-acts > a").attributes("href")).toBe("/api/v1/admin/quotes/QUO-2026-0090/pdf");
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);

    expect(wrapper!.get(".bc-sheet").attributes("aria-label")).toBe("Quote QUO-2026-0090");
    expect(wrapper!.get(".bc-sheet .bc-sheet-party b").text()).toBe("Harbor & Pine Dental");
    expect(summary().get(".bc-label").text()).toBe("One-time total");
    expect(summary().get(".bc-figure").text()).toBe("$9,138.95");
    expect(summary().findAll("p")[0]!.text()).toBe("then $390.00 a month");
    expect(summaryButtons()).toEqual(["Send a reminder", "Edit and resend"]);
    expect(summary().get('a[href="/quotes/QUO-2026-0090/edit"]').text()).toBe("Edit and resend");
    expect(summary().findAll("p")[1]!.text()).toBe("Valid until Dec 30, in 3 weeks.");
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/q/0090-Lk4d");
    expect(summary().find(".bc-code button").exists()).toBe(false);
    expect(summary().findAll("p")[2]!.text()).toBe(
      "Opens this quote only, to read, approve or decline. Safe to forward.",
    );

    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "Where it stands",
      "When it is approved",
    ]);
    expect(approves()).toEqual([
      "bi-receipt An invoice for all $9,138.95 is sent at once.",
      "bi-arrow-repeat $390.00 a month starts a subscription of its own, on the 1st after approval.",
    ]);
    expect(stands()).toEqual([
      "Viewed by Dana Whitlock | Dec 1, 10:24 AM",
      "Sent to office@harborpine.example and 2 others by Alex Rivera | Nov 30, 2:15 PM",
      "Written by Alex Rivera | Nov 30, 1:40 PM",
    ]);
    expect(noted()).toEqual(["quote:QUO-2026-0090"]);
  });

  it("says the link opens the quote without signing in while Settings › Customer portal keeps links from answering", async () => {
    await open();
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, approve_from_link: false },
      notice: "",
      can_pay: false,
    };
    await flushPromises();
    expect(summary().findAll("p")[2]!.text()).toBe("Opens this quote only, without signing in. Safe to forward.");
  });

  it("greys the link out for a role that may not send invoices, which is not given it, and says why", async () => {
    Object.defineProperty(navigator, "clipboard", { value: { writeText: vi.fn() }, configurable: true });
    const facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjordworks.example",
      time_zone: "America/New_York",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    useBusinessStore().facts = facts;
    await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: sentQuote({ link: "" }) }, viewer);
    expect(summary().findAll("p")[1]!.text()).toBe("Valid until Dec 30, in 3 weeks.");
    expect(summary().get("hr + div").text()).toBe("The customer’s link");
    const box = summary().get(".bc-code");
    expect(box.classes()).toContain("text-body-secondary");
    expect(box.text()).toBe("billing.fjordworks.example/q/…");
    expect(box.get("span").classes()).not.toContain("user-select-all");
    const why = "Admins and Billing can copy it: approving the quote with it bills the customer.";
    const button = box.get<HTMLButtonElement>("button");
    expect(button.element.disabled).toBe(true);
    expect(button.attributes("title")).toBe(why);
    expect(button.attributes("aria-label")).toBe("Copy link");
    const about = summary().get('[data-test="link-about"]');
    expect(about.text()).toBe(why);
    expect(about.find(".bi-lock").exists()).toBe(true);

    // While a quote's link answers nothing, it is still theirs to copy.
    useBusinessStore().facts = { ...facts, portal: { ...firstStart, approve_from_link: false } };
    await flushPromises();
    expect(about.text()).toBe("Admins and Billing can copy it.");
  });

  it("says when it bills nothing monthly, and leaves the link out while none opens it", async () => {
    await open(
      "/quotes/QUO-2026-0090",
      { [`GET ${QUOTE}`]: sentQuote({ monthly_total: 0, link: "", title: "" }) },
      approver,
    );
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental");
    expect(summary().findAll("p")[0]!.text()).toBe("Nothing monthly");
    expect(summary().find("hr").exists()).toBe(false);
    expect(summary().find(".bc-code").exists()).toBe(false);
  });

  it("says what approving it sets going: the deposit at once, the subscription it joins, and the rest later", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({
        one_time_as: "deposit",
        deposit_percent: 25,
        deposit: 228_474,
        monthly_as: "add",
        subscription: managed,
      }),
    });
    expect(summary().findAll("p")[0]!.text()).toBe("then $390.00 a month · 25% deposit, $2,284.74");
    expect(approves()).toEqual([
      "bi-receipt The deposit invoice, $2,284.74 (25%), is sent at once, due on receipt.",
      "bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month, charged to Visa ••4242 by autopay.",
      "bi-hourglass-split The other $6,854.21 is invoiced when the work is done.",
    ]);
  });

  it("says the one-time part is billed with the next invoice of the subscription it joins, or its own's first", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ one_time_as: "subscription", monthly_as: "add", subscription: managed }),
    });
    expect(approves()).toEqual([
      "bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month, charged to Visa ••4242 by autopay.",
      "bi-receipt The one-time part, $9,138.95, is billed with its next invoice.",
    ]);

    wrapper!.unmount();
    await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: sentQuote({ one_time_as: "subscription" }) });
    expect(approves()).toEqual([
      "bi-arrow-repeat $390.00 a month starts a subscription of its own, on the 1st after approval.",
      "bi-receipt The one-time part, $9,138.95, is billed with its first invoice.",
    ]);
  });

  it("says what approving sets going when nothing is invoiced yet, and a subscription emailed to pay", async () => {
    const emailed = { ...managed, charges: { ...managed.charges!, status: "paused" as const } };
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ one_time_as: "later", monthly_as: "add", subscription: emailed }),
    });
    expect(approves()).toEqual([
      "bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month.",
      "bi-hourglass-split The one-time part, $9,138.95, waits for you to invoice it.",
    ]);
    // A quote that bills nothing monthly says nothing of the subscription.
    wrapper!.unmount();
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ monthly_total: 0, monthly_as: "add", subscription: managed }),
    });
    expect(approves()).toEqual(["bi-receipt An invoice for all $9,138.95 is sent at once."]);
  });

  it.each([
    ["Ledyard Bank ••3307", { method: "bank_account" as const, brand: "", bank: "Ledyard Bank", last4: "3307" }],
    ["PayPal", { method: "paypal" as const, brand: "", bank: "", last4: "" }],
  ])("says the subscription is charged to %s, where autopay charges it", async (name, method) => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({
        subtotal: 0,
        total: 0,
        one_time_as: "invoice",
        monthly_as: "add",
        subscription: { ...managed, charges: { ...managed.charges!, method } },
      }),
    });
    expect(approves()).toEqual([
      `bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month, charged to ${name} by autopay.`,
    ]);
  });

  it("leaves out what approving does once there is nothing it would do, and once it is not waiting", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ subtotal: 0, total: 0, monthly_total: 0, one_time_as: "later" }),
    });
    expect(approving().exists()).toBe(false);
    wrapper!.unmount();
    await open("/quotes/QUO-2026-0086");
    expect(approving().exists()).toBe(false);
  });

  it("sends a reminder at once, from the head or the summary, and says to whom", async () => {
    const reminded = sentQuote({ reminded_at: "2026-12-08T17:00:00Z" });
    await open("/quotes/QUO-2026-0090", { [`POST ${QUOTE}/reminders`]: reminded });
    await wrapper!
      .findAll(".bc-head .bc-acts > button")
      .find((b) => b.text() === "Send a reminder")!
      .trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${QUOTE}/reminders`);
    expect(toasts()).toEqual([
      "Sent a reminder to office@harborpine.example, dana@harborpine.example, it@harborpine.example.",
    ]);
    await summary().get(".d-grid > button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === `POST ${QUOTE}/reminders`)).toHaveLength(2);
  });

  it("says which quote a reminder was for, once the page has been left", async () => {
    const late = held();
    const router = await open("/quotes/QUO-2026-0090", { [`POST ${QUOTE}/reminders`]: late.answer });
    await summary().get(".d-grid > button").trigger("click");
    await router.push("/nowhere");
    await late.give(sentQuote({ send_to: ["office@harborpine.example"] }));
    expect(notices()).toEqual(["QUO-2026-0090 Sent a reminder to office@harborpine.example."]);
  });

  it("says why a reminder was not sent", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`POST ${QUOTE}/reminders`]: () => json({ error: "QUO-2026-0090 was approved.", code: "conflict" }, 409),
    });
    await summary().get(".d-grid > button").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("QUO-2026-0090 was approved.");
  });

  it("is viewed in the customer's portal, at the quote", async () => {
    await open("/quotes/QUO-2026-0090", {
      "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-08T18:00:00Z" }, 201),
    });
    const view = wrapper!.findAll(".bc-head .bc-acts > button").find((b) => b.text() === "View as customer")!;
    expect(view.find(".bi-eye").exists()).toBe(true);
    await view.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/customers/harbor-pine-dental/views");
    expect(leaveFor).toHaveBeenCalledWith("/quotes/QUO-2026-0090");
  });

  it("copies into a new quote from More", async () => {
    const router = await open();
    await wrapper!.get(".dropdown-menu a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/new?from=QUO-2026-0090");
  });

  it("copies the whole link, and says so on the button for a moment", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await open();
    const button = summary().get(".bc-code button");
    expect(button.attributes("aria-label")).toBe("Copy link");
    vi.useFakeTimers();
    await button.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("https://billing.fjordworks.example/q/0090-Lk4d");
    expect(button.text()).toBe("Copied");
    await vi.advanceTimersByTimeAsync(2000);
    expect(button.text()).toBe("");
  });

  it("leaves the link to be selected when the browser will not copy it", async () => {
    const writeText = vi.fn(() => Promise.reject(new DOMException("Denied", "NotAllowedError")));
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await open();
    await summary().get(".bc-code button").trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalled();
    expect(summary().get(".bc-code button").text()).toBe("");
  });

  it("is only read by a role that may neither send nor write quotes", async () => {
    await open("/quotes/QUO-2026-0090", {}, viewer);
    expect(actions()).toEqual(["PDF"]);
    expect(summary().find(".d-grid").exists()).toBe(false);
    expect(summary().findAll("p")[1]!.text()).toBe("Valid until Dec 30, in 3 weeks.");
    expect(summary().findAll("p")[1]!.classes()).not.toContain("mt-2");
    expect(document.body.querySelector(".modal")).toBeNull();
  });

  it("prints the fields a customer is shown on the sheet, and lists those kept for staff alone last", async () => {
    const q = sentQuote();
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({
        sent_as: {
          ...q.sent_as!,
          fields: [
            { name: "Wanted by", kind: "date", value: "2027-01-15", on_pdf: true, in_portal: true },
            { name: "Batch", kind: "text", value: "Q-1", on_pdf: false, in_portal: false },
          ],
          customer_fields: [
            { name: "Account manager", kind: "one_of", value: "Priya Nair", on_pdf: false, in_portal: true },
          ],
        },
      }),
    });
    const sheet = wrapper!.get("article");
    expect(sheet.findAll(".bc-sheet-facts dd").at(-1)!.text()).toBe("Jan 15, 2027");
    expect(sheet.get(".bc-sheet-party").text()).toContain("Account manager: Priya Nair");
    expect(sheet.text()).not.toContain("Q-1");
    const cards = wrapper!.findAll(".col-xl-4 > .card");
    expect(cards.at(-1)!.attributes("data-test")).toBe("staff-fields");
    expect(
      cards
        .at(-1)!
        .findAll("dt, dd")
        .map((d) => d.text()),
    ).toEqual(["Batch", "Q-1"]);
  });
});

describe("a quote that ran out", () => {
  it("says so over it, and offers to extend and resend it, or copy it into a new quote", async () => {
    await open("/quotes/QUO-2026-0086");
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0086Expired");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBeUndefined();
    expect(actions()).toEqual(["PDF", "More"]);
    const alert = wrapper!.get(".alert-warning");
    expect(alert.get("b").text()).toBe("Ran out on December 3, 2026");
    expect(alert.get(".flex-grow-1").text()).toBe(
      "Ran out on December 3, 2026 without an answer. It cannot be approved now; extend it to send it again with a new date.",
    );
    expect(alert.get(".bc-alert-act button").text()).toBe("Extend and resend");
    expect(
      summary()
        .findAll("p")
        .map((p) => p.text()),
    ).toEqual(["Nothing monthly"]);
    expect(summaryButtons()).toEqual(["Extend and resend", "Copy into a new quote"]);
    expect(summary().get(".d-grid > button").classes()).toContain("btn-primary");
    expect(summary().find('.d-grid > a[href="/quotes/new?from=QUO-2026-0086"]').exists()).toBe(true);
    expect(stands()[0]).toBe("Ran out, never approved | Dec 3");
  });

  it("is extended with a new last day and sent again, and says so", async () => {
    const extended = sentQuote({
      number: "QUO-2026-0086",
      valid_until: "2027-01-14",
      send_to: ["cody@redtail.example"],
    });
    await open("/quotes/QUO-2026-0086", {
      "GET /admin/quotes/QUO-2026-0086/outgoing": email,
      "POST /admin/quotes/QUO-2026-0086/send": extended,
    });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".alert-warning .bc-alert-act button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Extend and resend QUO-2026-0086");
    const valid = win().get<HTMLInputElement>('input[type="date"]');
    expect(valid.element.value).toBe("2027-01-07");
    expect(valid.attributes("min")).toBe("2026-12-08");
    await valid.setValue("2027-01-14");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, "POST /admin/quotes/QUO-2026-0086/send")).toEqual({
      to: ["cody@redtail.example"],
      subject: "Quote: Online store",
      message: "Hi Cody,\n\nHere is the quote again.",
      attach_pdf: true,
      valid_until: "2027-01-14",
    });
    expect(toasts()).toEqual(["Sent QUO-2026-0086 to cody@redtail.example."]);
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0086Pending");
  });

  it("is extended from the summary too, and copied for a role that writes but does not send", async () => {
    await open("/quotes/QUO-2026-0086", { "GET /admin/quotes/QUO-2026-0086/outgoing": email });
    const shown = once("shown.bs.modal");
    await summary().get(".d-grid > button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Extend and resend QUO-2026-0086");
    wrapper!.unmount();
    wrapper = null;

    await open("/quotes/QUO-2026-0086", {}, { ...biller, permissions: ["customers.read", "documents.write"] });
    expect(wrapper!.get(".alert-warning").classes()).not.toContain("bc-alert-acts");
    expect(wrapper!.find(".alert-warning .bc-alert-act").exists()).toBe(false);
    expect(summaryButtons()).toEqual(["Copy into a new quote"]);
    wrapper!.unmount();
    wrapper = null;

    await open("/quotes/QUO-2026-0086", {}, viewer);
    expect(summary().find(".d-grid").exists()).toBe(false);
    expect(summary().get("p").classes()).toContain("mb-0");
  });

  it("is extended, and not copied, by a role that sends but does not write", async () => {
    const sender: Staff = { ...sam, role: "staff", permissions: ["customers.read", "quotes.send"] };
    await open("/quotes/QUO-2026-0086", {}, sender);
    expect(summaryButtons()).toEqual(["Extend and resend"]);
    expect(actions()).toEqual(["PDF"]);
  });
});

describe("a quote approved for its customer", () => {
  // Harbor & Pine Dental's quote, approved by Dana by phone on December 7 and recorded by Sam Ortiz the next afternoon:
  // its deposit invoice sent, and its monthly lines added to Managed IT.
  const decided = (more: Partial<Quote> = {}): Quote =>
    sentQuote({
      status: "approved",
      one_time_as: "deposit",
      deposit_percent: 25,
      deposit: 228_474,
      monthly_as: "add",
      subscription: managed,
      decision: {
        answer: "approved",
        version: 1,
        by: "Dana Whitfield",
        through: "staff",
        staff_link: false,
        given_as: "phone",
        given_on: "2026-12-07",
        decided_at: new Date(2026, 11, 8, 15, 4).toISOString(),
        recorded_by: "Sam Ortiz",
        typed_name: "",
        reason: "",
        ip_address: "",
        browser: "",
        system: "",
        device: "",
        proof: null,
      },
      started: {
        made: false,
        waiting: null,
        billed_from: { monthly: "", once: "" },
        moves: [],
        invoices: [
          {
            id: 41,
            number: "INV-2026-0042",
            part: "deposit",
            status: "due",
            total: 228_474,
            balance: 228_474,
            issued_on: "2026-12-08",
            due_on: "2026-12-08",
            scheduled: false,
          },
        ],
        invites: [],
      },
      ...more,
    });
  const headings = () => wrapper!.findAll(".card-header h2").map((h) => h.text());
  const approval = () =>
    wrapper!
      .get('[data-test="approval"]')
      .findAll("dt")
      .map((dt) => `${dt.text()}: ${(dt.element.nextElementSibling as HTMLElement).textContent}`);
  const started = () =>
    wrapper!.findAll('[data-test="started"] .list-group-item').map((a) => ({
      icon: a
        .get(".bc-org i")
        .classes()
        .find((c) => c.startsWith("bi-")),
      text: [
        ...a.findAll(".d-block").map((s) => s.text()),
        a.find(".bc-badge").exists() ? a.get(".bc-badge").text() : "",
      ]
        .filter(Boolean)
        .join(" | "),
      href: a.attributes("href"),
      badge: a.find(".bc-badge").exists()
        ? (a.get(".bc-badge").attributes("data-status") ?? a.get(".bc-badge").attributes("data-tone"))
        : undefined,
    }));

  it("is approved for them first in the summary, for a role that sends invoices", async () => {
    await open("/quotes/QUO-2026-0090", {}, approver);
    expect(summaryButtons()).toEqual(["Approve for them", "Send a reminder", "Edit and resend"]);
    const approve = summary().get(".d-grid > button");
    expect(approve.classes()).toContain("btn-primary");
    expect(approve.find(".bi-check2-circle").exists()).toBe(true);
    wrapper!.unmount();
    wrapper = null;

    // A role that sends invoices but not quotes approves alone.
    await open(
      "/quotes/QUO-2026-0090",
      {},
      { ...sam, role: "billing", permissions: ["customers.read", "invoices.send"] },
    );
    expect(summaryButtons()).toEqual(["Approve for them"]);
    expect(summary().findAll("p")[1]!.classes()).toContain("mt-2");
    wrapper!.unmount();
    wrapper = null;

    // One that ran out cannot be approved.
    await open("/quotes/QUO-2026-0086", {}, approver);
    expect(summaryButtons()).not.toContain("Approve for them");
  });

  it("records the yes in the window, and shows what it started in place of where it stands", async () => {
    await open("/quotes/QUO-2026-0090", { [`POST ${QUOTE}/approve`]: decided() }, approver);
    const shown = once("shown.bs.modal");
    await summary().get(".d-grid > button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Approve for Harbor & Pine Dental");
    await win().get("select").setValue("phone");
    await win().get('input[type="date"]').setValue("2026-12-07");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, `POST ${QUOTE}/approve`)).toEqual({
      by: "Dana Whitfield",
      how: "phone",
      on: "2026-12-07",
      version: 1,
      proof: 0,
    });
    expect(toasts()).toEqual(["QUO-2026-0090 is approved."]);

    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0090Approved");
    expect(actions()).toEqual(["PDF", "More"]);
    const alert = wrapper!.get(".alert-success");
    expect(alert.text()).toBe(
      "Approved by Dana Whitfield on December 7, 2026, by phone, recorded by Sam Ortiz. It started what is listed on the right.",
    );
    expect(alert.get("b").text()).toBe("Approved by Dana Whitfield");
    expect(alert.find(".bi-check-circle-fill").exists()).toBe(true);
    expect(wrapper!.get(".bc-sheet-notes").text()).toContain(
      "ApprovedDana Whitfield approved it on December 7, 2026. Thank you.",
    );
    // What is left of the one-time part, less the deposit, is invoiced from the summary once the work is done.
    expect(summaryButtons()).toEqual(["Invoice the rest"]);
    expect(summary().find('[data-test="signed-copy"]').exists()).toBe(false);
    expect(summary().get("p").classes()).toContain("mb-0");
    expect(headings()).toEqual(["The approval", "What it started"]);
    expect(wrapper!.get('[data-test="approval"] .bc-sub').text()).toBe("Kept with the quote");
    expect(approval()).toEqual([
      "Approved by: Dana Whitfield",
      "When: Dec 7, 2026",
      "How: By phone",
      "Recorded by: Sam Ortiz, Dec 8, 2026, 3:04 PM",
    ]);
    expect(started()).toEqual([
      {
        icon: "bi-arrow-repeat",
        text: "Subscription: Managed IT & website care | $390.00 a month added to it | Active",
        href: "/subscriptions/4",
        badge: "ok",
      },
      {
        icon: "bi-receipt",
        text: "Deposit invoice INV-2026-0042 | $2,284.74, due on receipt | Due",
        href: "/invoices/INV-2026-0042",
        badge: "due",
      },
    ]);
    // The window is gone with the button that opened it.
    expect([...document.body.querySelectorAll(".modal-title")].map((m) => m.textContent)).not.toContain(
      "Approve for Harbor & Pine Dental",
    );
  });

  it("lists the proof of a yes given to staff, which downloads", async () => {
    const proof = { id: 31, name: "Re Your quote.eml", content_type: "message/rfc822", bytes: 120 };
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({ decision: { ...decided().decision!, given_as: "email", proof } }),
    });
    expect(approval()).toEqual([
      "Approved by: Dana Whitfield",
      "When: Dec 7, 2026",
      "How: By email",
      "Proof: Re Your quote.eml",
      "Recorded by: Sam Ortiz, Dec 8, 2026, 3:04 PM",
    ]);
    const link = wrapper!.get('[data-test="approval"] a[data-test="proof"]');
    expect(link.attributes("href")).toBe("/api/v1/admin/files/31");
    expect(link.attributes("download")).toBe("");
  });

  it("lists a subscription it made, invoices being sent or part paid, and the invites sent since", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        subscription: { ...managed, id: 9, name: "Managed IT", status: "scheduled", starts_on: "2027-01-01" },
        started: {
          made: true,
          waiting: null,
          billed_from: { monthly: "", once: "" },
          moves: [],
          invoices: [
            {
              id: 41,
              number: "",
              part: "deposit",
              status: "draft",
              total: 228_474,
              balance: 0,
              issued_on: "2026-12-08",
              due_on: "2026-12-08",
              scheduled: true,
            },
            {
              id: 42,
              number: "INV-2026-0043",
              part: "one_time",
              status: "due",
              total: 913_895,
              balance: 413_895,
              issued_on: "2026-12-08",
              due_on: "2027-01-07",
              scheduled: false,
            },
            {
              id: 43,
              number: "",
              part: "one_time",
              status: "draft",
              total: 10_000,
              balance: 0,
              issued_on: "2026-12-08",
              due_on: "2026-12-08",
              scheduled: true,
            },
          ],
          // Dana has signed in since; the office's link and Jamie's invite wait.
          invites: [
            {
              kind: "invited",
              to: "Dana Whitfield",
              email: "dana@harborpine.example",
              by: "Sam Ortiz",
              sent_at: new Date(2026, 11, 4, 15, 48).toISOString(),
              active: true,
            },
            {
              kind: "link_sent",
              to: "",
              email: "office@harborpine.example",
              by: "Alex Rivera",
              sent_at: new Date(2026, 11, 8, 9, 0).toISOString(),
              active: false,
            },
            {
              kind: "invited",
              to: "Jamie Cole",
              email: "jamie@harborpine.example",
              by: "Sam Ortiz",
              sent_at: new Date(2026, 11, 8, 10, 0).toISOString(),
              active: false,
            },
          ],
        },
      }),
    });
    expect(started()).toEqual([
      {
        icon: "bi-arrow-repeat",
        text: "Subscription: Managed IT | $390.00 a month from January 1, 2027 | Scheduled",
        href: "/subscriptions/9",
        badge: "accent",
      },
      {
        icon: "bi-receipt",
        text: "Deposit invoice | $2,284.74, being sent | Scheduled",
        href: "/invoices/drafts/41",
        badge: "accent",
      },
      {
        icon: "bi-receipt",
        text: "Invoice INV-2026-0043 | $9,138.95, due Jan 7, 2027 | Part paid",
        href: "/invoices/INV-2026-0043",
        badge: "due",
      },
      {
        icon: "bi-receipt",
        text: "Invoice | $100.00, being sent | Scheduled",
        href: "/invoices/drafts/43",
        badge: "accent",
      },
      {
        icon: "bi-person-check",
        text: "Portal invite to Dana Whitfield | Sent by Sam Ortiz on Dec 4 | Active",
        href: "/customers/harbor-pine-dental",
        badge: "ok",
      },
      {
        icon: "bi-person-check",
        text: "Sign-in link to office@harborpine.example | Sent by Alex Rivera on Dec 8 | Sent",
        href: "/customers/harbor-pine-dental",
        badge: "accent",
      },
      {
        icon: "bi-person-check",
        text: "Portal invite to Jamie Cole | Sent by Sam Ortiz on Dec 8 | Invited",
        href: "/customers/harbor-pine-dental",
        badge: "accent",
      },
    ]);
  });

  it("lists the one-time part its subscription bills with a run, by its lines, until that run", async () => {
    const part = { on: "2027-01-01", amount: 909_000, with: 39_000 };
    const [setup, it] = sentQuote().lines;
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        one_time_as: "subscription",
        lines: [setup!, { ...setup!, description: "Cabling" }, { ...setup!, description: "Phones" }, it!],
        subscription: { ...managed, id: 9, name: "Managed IT", status: "scheduled", starts_on: "2027-01-01" },
        started: {
          made: true,
          waiting: part,
          invoices: [],
          invites: [],
          billed_from: { monthly: "2027-01-01", once: "2027-01-01" },
          moves: [],
        },
      }),
    });
    expect(started()).toEqual([
      {
        icon: "bi-arrow-repeat",
        text: "Subscription: Managed IT | $390.00 a month from January 1, 2027 | Scheduled",
        href: "/subscriptions/9",
        badge: "accent",
      },
      {
        icon: "bi-receipt",
        text: "Network setup and 2 more, $9,090.00 | On the first invoice, Jan 1, 2027, with January's $390.00",
        href: "/subscriptions/9",
        badge: undefined,
      },
    ]);
    // The sheet says under each line when the subscription bills it.
    expect(wrapper!.findAll(".bc-lines td .desc").map((d) => d.text())).toEqual([
      ...Array(3).fill("Billed with the first invoice, Jan 1"),
      "Monthly, from Jan 1, 2027",
    ]);

    // Added to a subscription, at a run that bills nothing besides; a line alone is named by itself.
    wrapper!.unmount();
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        one_time_as: "subscription",
        started: {
          made: false,
          waiting: { ...part, amount: 680_000, with: 0 },
          invoices: [],
          invites: [],
          billed_from: { monthly: "", once: "" },
          moves: [],
        },
      }),
    });
    expect(started()[1]!.text).toBe("Network setup, $6,800.00 | On the next invoice, Jan 1, 2027");
  });

  it.each([
    [false, 39_000, "On the next invoice, Jan 1, 2027, with January's $390.00"],
    [true, 0, "On the first invoice, Jan 1, 2027"],
  ])("says what the run that bills it bills besides (its own subscription: %s, %d cents)", async (made, with_, sub) => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        one_time_as: "subscription",
        started: {
          made,
          waiting: { on: "2027-01-01", amount: 680_000, with: with_ },
          invoices: [],
          invites: [],
          billed_from: { monthly: "", once: "" },
          moves: [],
        },
      }),
    });
    expect(started()[1]!.text).toBe(`Network setup, $6,800.00 | ${sub}`);
  });

  it("invoices the rest from the summary, less the deposit, and opens the draft, for a role that writes", async () => {
    const deposit: StartedInvoice = {
      id: 12,
      number: "INV-2026-0042",
      part: "deposit",
      status: "paid",
      total: 228_474,
      balance: 0,
      issued_on: "2026-12-07",
      due_on: "2026-12-07",
      scheduled: false,
    };
    const rest: StartedInvoice = {
      id: 13,
      number: "",
      part: "one_time",
      status: "draft",
      total: 685_421,
      balance: 685_421,
      issued_on: "2026-12-08",
      due_on: "2027-01-07",
      scheduled: false,
    };
    const begun = {
      made: false,
      waiting: null,
      invoices: [deposit],
      invites: [],
      billed_from: { monthly: "", once: "" },
      moves: [],
    };
    const router = await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({ started: begun }),
      [`POST ${QUOTE}/rest`]: decided({ started: { ...begun, invoices: [deposit, rest] } }),
    });
    expect(summaryButtons()).toEqual(["Invoice the rest"]);
    expect(summary().get(".d-grid > button").classes()).toContain("btn-primary");
    await wrapper!.get('[data-test="invoice-rest"]').trigger("click");
    await flushPromises();
    expect(fetchMock.mock.calls.some(([u, i]) => String(u).endsWith(`${QUOTE}/rest`) && i?.method === "POST")).toBe(
      true,
    );
    expect(toasts()).toEqual(["The rest is drafted, less the deposit. Send it when the work is done."]);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/13");

    // Drafted, What it started lists it as a draft to send; there is no more to invoice.
    answer(fetchMock, { [`GET ${QUOTE}`]: decided({ started: { ...begun, invoices: [deposit, rest] } }) });
    await router.push("/quotes/QUO-2026-0090");
    await flushPromises();
    expect(started()[2]).toEqual({
      icon: "bi-receipt",
      text: "Invoice | $6,854.21, a draft to send when the work is done | Draft",
      href: "/invoices/drafts/13",
      badge: undefined,
    });
    expect(wrapper!.find('[data-test="invoice-rest"]').exists()).toBe(false);
  });

  it("invoices the one-time part when there is no deposit to take off, and says why it was not", async () => {
    const begun = {
      made: false,
      waiting: null,
      invoices: [],
      invites: [],
      billed_from: { monthly: "", once: "" },
      moves: [],
    };
    const later = decided({ one_time_as: "later", deposit_percent: 0, deposit: 0, started: begun });
    const router = await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: later,
      [`POST ${QUOTE}/rest`]: () =>
        json(
          { error: "Harbor & Pine Dental is archived: bring them back to invoice the rest.", code: "conflict" },
          409,
        ),
    });
    expect(summaryButtons()).toEqual(["Invoice the one-time part"]);
    await wrapper!.get('[data-test="invoice-rest"]').trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe(
      "Harbor & Pine Dental is archived: bring them back to invoice the rest.",
    );

    // Tried again, it is drafted, and the draft opens.
    const drafted: StartedInvoice = {
      id: 14,
      number: "",
      part: "one_time",
      status: "draft",
      total: 913_895,
      balance: 913_895,
      issued_on: "2026-12-08",
      due_on: "2027-01-07",
      scheduled: false,
    };
    const withDraft = decided({ ...later, started: { ...begun, invoices: [drafted] } });
    answer(fetchMock, { [`GET ${QUOTE}`]: withDraft, [`POST ${QUOTE}/rest`]: withDraft });
    await wrapper!.get('[data-test="invoice-rest"]').trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["The one-time part is drafted. Send it when the work is done."]);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/14");
    await router.push("/quotes/QUO-2026-0090");
    await flushPromises();
    expect(started().at(-1)!.text).toBe("Invoice | $9,138.95, a draft to send when the work is done | Draft");

    // A role that writes no invoices has nothing to invoice it with; nor has a quote that bills it otherwise.
    for (const [quote, me] of [
      [later, viewer],
      [decided({ one_time_as: "subscription", started: begun }), biller],
      [decided({ one_time_as: "later", total: 0, started: begun }), biller],
    ] as const) {
      wrapper!.unmount();
      document.body.innerHTML = "";
      await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: quote }, me);
      expect(wrapper!.find('[data-test="invoice-rest"]').exists()).toBe(false);
    }
  });

  // One whose send was called off is a draft like any other.
  it("lists a deposit invoice that nothing is about to send as a draft", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        started: {
          made: false,
          waiting: null,
          billed_from: { monthly: "", once: "" },
          moves: [],
          invoices: [
            {
              id: 41,
              number: "",
              part: "deposit",
              status: "draft",
              total: 228_474,
              balance: 0,
              issued_on: "2026-12-08",
              due_on: "2026-12-08",
              scheduled: false,
            },
          ],
          invites: [],
        },
      }),
    });
    expect(started()[1]).toEqual({
      icon: "bi-receipt",
      text: "Deposit invoice | $2,284.74, a draft | Draft",
      href: "/invoices/drafts/41",
      badge: undefined,
    });
  });

  it("moves its start from More, for a role that approves quotes, while no run has billed it, and says so", async () => {
    const sub: Joins = { ...managed, id: 9, name: "Managed IT", status: "scheduled", starts_on: "2027-01-01" };
    const begun = {
      made: true,
      waiting: null,
      invoices: [],
      invites: [],
      billed_from: { monthly: "2027-01-01", once: "" },
      moves: ["2027-02-01", "2027-03-01"],
    };
    const movedTo = decided({
      subscription: { ...sub, starts_on: "2027-03-01" },
      started: { ...begun, billed_from: { monthly: "2027-03-01", once: "" }, moves: ["2027-04-01"] },
    });
    await open(
      "/quotes/QUO-2026-0090",
      { [`GET ${QUOTE}`]: decided({ subscription: sub, started: begun }), [`POST ${QUOTE}/start`]: movedTo },
      approver,
    );
    expect(wrapper!.findAll(".bc-head .dropdown-item").map((i) => i.text())).toEqual([
      "Copy into a new quote",
      "Move the start",
    ]);
    const shown = once("shown.bs.modal");
    await wrapper!.get('[data-test="move-start"]').trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Move the start of QUO-2026-0090");
    await win().get("select").setValue("2027-03-01");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(toasts()).toEqual(["QUO-2026-0090 now starts with the run on Mar 1, 2027."]);
    expect(started()[0]!.text).toBe("Subscription: Managed IT | $390.00 a month from March 1, 2027 | Scheduled");

    // A role that approves but writes no quotes has More for the move alone; one that does not approve, none.
    wrapper!.unmount();
    document.body.innerHTML = "";
    const quote = { [`GET ${QUOTE}`]: decided({ subscription: sub, started: begun }) };
    await open("/quotes/QUO-2026-0090", quote, {
      ...sam,
      role: "billing",
      permissions: ["customers.read", "invoices.send"],
    });
    expect(wrapper!.findAll(".bc-head .dropdown-item").map((i) => i.text())).toEqual(["Move the start"]);
    wrapper!.unmount();
    document.body.innerHTML = "";
    await open("/quotes/QUO-2026-0090", quote, biller);
    expect(wrapper!.find('[data-test="move-start"]').exists()).toBe(false);

    // Once a run has billed it, there is nothing to move.
    wrapper!.unmount();
    document.body.innerHTML = "";
    await open(
      "/quotes/QUO-2026-0090",
      { [`GET ${QUOTE}`]: decided({ subscription: sub, started: { ...begun, moves: [] } }) },
      approver,
    );
    expect(wrapper!.find('[data-test="move-start"]').exists()).toBe(false);
  });

  it("says nothing of what it started when it started nothing, and keeps where it stands without a record", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        subscription: { ...managed, status: "" },
        started: {
          made: false,
          invoices: [],
          invites: [],
          waiting: null,
          billed_from: { monthly: "", once: "" },
          moves: [],
        },
      }),
    });
    // A subscription whose standing is not known is listed without a badge.
    expect(started()).toEqual([
      {
        icon: "bi-arrow-repeat",
        text: "Subscription: Managed IT & website care | $390.00 a month added to it",
        href: "/subscriptions/4",
        badge: undefined,
      },
    ]);
    wrapper!.unmount();
    wrapper = null;

    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        subscription: null,
        started: {
          made: false,
          invoices: [],
          invites: [],
          waiting: null,
          billed_from: { monthly: "", once: "" },
          moves: [],
        },
      }),
    });
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Approved by Dana Whitfield on December 7, 2026, by phone, recorded by Sam Ortiz.",
    );
    expect(headings()).toEqual(["The approval"]);
    wrapper!.unmount();
    wrapper = null;

    // A quote approved before approvals were kept has no record to show, nor anything it started: where it stands is
    // all there is.
    await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: sentQuote({ status: "approved" }) });
    expect(wrapper!.find(".alert-success").exists()).toBe(false);
    expect(headings()).toEqual(["Where it stands"]);
    expect(wrapper!.get(".bc-sheet-notes").text()).not.toContain("Approved");
  });

  it("says a yes given online came from the emailed link, signed with a typed name, from where, as drawn", async () => {
    const online = decided().decision!;
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        decision: {
          ...online,
          by: "Hannah Lee",
          through: "link",
          given_as: "",
          given_on: "2026-12-03",
          decided_at: new Date(2026, 11, 3, 10, 4).toISOString(),
          recorded_by: "",
          typed_name: "Hannah Lee",
          ip_address: "203.0.113.48",
          browser: "Safari",
          system: "iphone",
          device: "phone",
        },
      }),
    });
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Approved by Hannah Lee on December 3, 2026, from the emailed link. It started what is listed on the right.",
    );
    expect(approval()).toEqual([
      "Approved by: Hannah Lee",
      "Typed name: “Hannah Lee”",
      "When: Dec 3, 2026, 10:04 AM",
      "From: The emailed link",
      "IP address: 203.0.113.48",
      "Device: Safari on an iPhone",
      "Agreed to: Fjord Works's terms, as shown with the quote",
    ]);
    expect(wrapper!.get('[data-test="approval"] .font-monospace').text()).toBe("203.0.113.48");
    expect(wrapper!.get('[data-test="approval"] .bc-sub').text()).toBe(
      "Kept with the quote, and printed on the signed copy",
    );
    // Its PDF is the signed copy, which the summary opens, as drawn.
    const copy = summary().get('[data-test="signed-copy"]');
    expect(copy.text()).toBe("Signed copy");
    expect(copy.attributes("href")).toBe("/api/v1/admin/quotes/QUO-2026-0090/pdf");
    expect(copy.find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(summary().get("p").classes()).toContain("mb-3");
    expect(summaryButtons()).toEqual(["Invoice the rest", "Signed copy"]);
    wrapper!.unmount();
    wrapper = null;
    // It is there alone for a role that writes no invoices.
    await open(
      "/quotes/QUO-2026-0090",
      { [`GET ${QUOTE}`]: decided({ decision: { ...online, through: "link" } }) },
      viewer,
    );
    expect(summaryButtons()).toEqual(["Signed copy"]);
    wrapper!.unmount();
    wrapper = null;

    // One given from the link staff copied says so, as it was emailed to nobody.
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        decision: { ...online, through: "link", staff_link: true, recorded_by: "", typed_name: "Dana Whitfield" },
      }),
    });
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Approved by Dana Whitfield on December 7, 2026, from the link staff copied. It started what is listed on the right.",
    );
    expect(approval()).toContain("From: The link staff copied");
    wrapper!.unmount();
    wrapper = null;

    // One given in the portal says so; an address and a device that were not known are left out.
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: decided({
        decision: { ...online, through: "portal", recorded_by: "", typed_name: "Dana Whitfield" },
      }),
    });
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Approved by Dana Whitfield on December 7, 2026, in the portal. It started what is listed on the right.",
    );
    expect(approval()).toEqual([
      "Approved by: Dana Whitfield",
      "Typed name: “Dana Whitfield”",
      "When: Dec 8, 2026, 3:04 PM",
      "From: The portal",
      "Agreed to: Fjord Works's terms, as shown with the quote",
    ]);
    wrapper!.unmount();
    wrapper = null;

    // One sent before the business had a name agreed to the terms all the same.
    const q = decided({ decision: { ...online, through: "portal", recorded_by: "", typed_name: "Dana Whitfield" } });
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: { ...q, sent_as: { ...q.sent_as!, business: { ...q.sent_as!.business, name: "" } } },
    });
    expect(approval().at(-1)).toBe("Agreed to: The terms, as shown with the quote");
  });
});

describe("a quote declined", () => {
  // Hilltop Animal Hospital's office network refresh, as the drawing's: declined in the portal by Dr. Ian Murray on
  // November 19, saying why.
  const refused = (more: Partial<NonNullable<Quote["decision"]>> = {}): Quote =>
    sentQuote({
      status: "declined",
      monthly_total: 0,
      decision: {
        answer: "declined",
        version: 1,
        by: "Dr. Ian Murray",
        through: "portal",
        staff_link: false,
        given_as: "",
        given_on: "2026-11-19",
        decided_at: new Date(2026, 10, 19, 15, 12).toISOString(),
        recorded_by: "",
        typed_name: "",
        reason: "Going with our current vendor for the firewall this year.",
        ip_address: "198.51.100.40",
        browser: "Chrome",
        system: "windows",
        device: "computer",
        proof: null,
        ...more,
      },
      started: null,
    });
  const declineRows = () =>
    wrapper!
      .get('[data-test="decline"]')
      .findAll("dt")
      .map((dt) => `${dt.text()}: ${(dt.element.nextElementSibling as HTMLElement).textContent}`);

  it("says who declined it, when and why, as drawn, with The decline in place of where it stands", async () => {
    await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: refused() });
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0090Declined");
    expect(actions()).toEqual(["PDF", "More"]);
    const alert = wrapper!.get(".alert-secondary");
    expect(alert.text()).toBe(
      "Declined by Dr. Ian Murray on November 19, 2026: “Going with our current vendor for the firewall this year.”",
    );
    expect(alert.get("b").text()).toBe("Declined by Dr. Ian Murray");
    expect(alert.find(".bi-info-circle").exists()).toBe(true);
    expect(wrapper!.find(".alert-success").exists()).toBe(false);
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toEqual(["The decline"]);
    expect(declineRows()).toEqual([
      "Declined by: Dr. Ian Murray",
      "When: Nov 19, 2026, 3:12 PM",
      "From: The portal",
      "Their reason: “Going with our current vendor for the firewall this year.”",
    ]);
    expect(summaryButtons()).toEqual(["Copy into a new quote"]);
    expect(summary().get(".d-grid a").attributes("href")).toBe("/quotes/new?from=QUO-2026-0090");
    expect(summary().get("p").classes()).toContain("mb-3");
  });

  it("leaves out a reason they did not give, and Copy for a role that does not write quotes", async () => {
    await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: refused({ reason: "", through: "link" }) }, viewer);
    expect(wrapper!.get(".alert-secondary").text()).toBe("Declined by Dr. Ian Murray on November 19, 2026.");
    expect(declineRows()).toEqual([
      "Declined by: Dr. Ian Murray",
      "When: Nov 19, 2026, 3:12 PM",
      "From: The emailed link",
    ]);
    expect(summary().find(".d-grid").exists()).toBe(false);
    expect(summary().get("p").classes()).toContain("mb-0");
    wrapper!.unmount();
    wrapper = null;

    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: refused({ reason: "", through: "link", staff_link: true }),
    });
    expect(declineRows()).toContain("From: The link staff copied");
  });
});

describe("the quote's address", () => {
  it("opens a draft in the editor", async () => {
    const router = await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: sentQuote({ status: "draft" }) });
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0090/edit");
    expect(wrapper!.text()).toBe("editor");
  });

  it("takes nobody to a draft's editor who has gone on to another quote before it was read", async () => {
    const router = await open("/quotes/QUO-2026-0086");
    wrapper!.unmount();
    wrapper = mount(PageView, { global: { plugins: [router] }, attachTo: document.body });
    let release: (r: Response) => void = () => {};
    const held = () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response;
    answer(fetchMock, { [`GET ${QUOTE}`]: held, "GET /admin/quotes/QUO-2026-0086": ranOut });
    await router.push("/quotes/QUO-2026-0090");
    await router.push("/quotes/QUO-2026-0086");
    release(json(sentQuote({ status: "draft" })));
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0086");
    expect(wrapper.get("h1").text()).toContain("QUO-2026-0086");
  });

  it("is the not-found page for a quote nobody has, and says what else went wrong", async () => {
    const router = await open("/quotes/QUO-2026-0999", {
      "GET /admin/quotes/QUO-2026-0999": () =>
        json({ error: "There is no quote QUO-2026-0999.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0999");
    wrapper!.unmount();
    wrapper = null;

    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong.");
    expect(wrapper!.find(".bc-head").exists()).toBe(false);
  });
});

// noted is what the search box lists as opened lately.
const noted = (): unknown => JSON.parse(localStorage.getItem(`${app.openedKey}-${sam.id}`) ?? "[]");
