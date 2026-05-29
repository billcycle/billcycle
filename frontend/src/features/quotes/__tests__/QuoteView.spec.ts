// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import { visaKept } from "@/features/payments/__tests__/payments";
import type { Joins, QuoteEmail } from "@/features/quotes/api";
import QuoteView from "@/features/quotes/QuoteView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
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
    expect(summary().findAll("p")[2]!.text()).toBe("Opens this quote only, without signing in. Safe to forward.");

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

  it("says when it bills nothing monthly, and leaves the link out while none opens it", async () => {
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ monthly_total: 0, link: "", title: "" }),
    });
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

  it("says what approving sets going when nothing is invoiced yet, and a subscription emailed to pay", async () => {
    const emailed = { ...managed, charges: { ...managed.charges!, status: "paused" as const } };
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ one_time_as: "later", monthly_as: "add", subscription: emailed }),
    });
    expect(approves()).toEqual([
      "bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month.",
      "bi-hourglass-split The one-time part, $9,138.95, waits for you to invoice it.",
    ]);
    // A bank account pays the same way, named by its bank.
    wrapper!.unmount();
    const bank = {
      ...managed,
      charges: {
        ...managed.charges!,
        method: { method: "bank_account" as const, brand: "", bank: "Ledyard Bank", last4: "3307" },
      },
    };
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({ monthly_total: 0, monthly_as: "add", subscription: bank }),
    });
    expect(approves()).toEqual(["bi-receipt An invoice for all $9,138.95 is sent at once."]);
    wrapper!.unmount();
    await open("/quotes/QUO-2026-0090", {
      [`GET ${QUOTE}`]: sentQuote({
        subtotal: 0,
        total: 0,
        one_time_as: "invoice",
        monthly_as: "add",
        subscription: bank,
      }),
    });
    expect(approves()).toEqual([
      "bi-arrow-repeat $390.00 a month is added to Managed IT & website care, which becomes $1,340.00 a month, charged to Ledyard Bank ••3307 by autopay.",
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
});

describe("the quote's address", () => {
  it("opens a draft in the editor", async () => {
    const router = await open("/quotes/QUO-2026-0090", { [`GET ${QUOTE}`]: sentQuote({ status: "draft" }) });
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0090/edit");
    expect(wrapper!.text()).toBe("editor");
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

  it("reads the quote again when the address names another", async () => {
    const router = await open();
    await router.push("/quotes/QUO-2026-0086");
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0086Expired");
  });
});

// noted is what the search box lists as opened lately.
const noted = (): unknown => JSON.parse(localStorage.getItem(`${app.openedKey}-${sam.id}`) ?? "[]");
