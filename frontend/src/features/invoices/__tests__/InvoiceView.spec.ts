// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import type { Email, Sent } from "@/features/invoices/api";
import InvoiceView from "@/features/invoices/InvoiceView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { sentInvoice } from "./invoices";

// Opening the portal is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the invoice's today is.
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

// The roles, by what they may do with an invoice sent.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "documents.write", "invoices.send", "invoices.void"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const INVOICE = "/admin/invoices/INV-2026-0004";
const due = sentInvoice();
const email: Email = {
  to: ["billing@harborpine.example", "dana@harborpine.example"],
  subject: "New invoice: Website care, December",
  message: "Hi Dana,\n\nHere is invoice INV-2026-0004, for Website care, December.",
  number: "INV-2026-0004",
  attach_pdf: true,
};
const voided: Sent = sentInvoice({
  status: "void",
  voided_at: "2026-12-08T17:00:00Z",
  voided_by: "Sam Ortiz",
  void_reason: "Billed to the wrong customer.",
  history: [
    {
      occurred_at: "2026-12-08T17:00:00Z",
      actor_kind: "staff",
      actor_name: "Sam Ortiz",
      action: "invoices.voided",
      details: { reason: "Billed to the wrong customer." },
    },
    ...due.history,
  ],
});

const Blank = { template: "<p>page</p>" };
async function open(at = "/invoices/INV-2026-0004", more: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { [`GET ${INVOICE}`]: due, "GET /admin/invoices/overdue": { count: 0 }, ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices/:number", name: "admin-invoice", component: InvoiceView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal", at = 0): Promise<void> {
  const el = document.body.querySelectorAll(".modal")[at]!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const windows = () => [...document.body.querySelectorAll<HTMLElement>(".modal")].map((m) => new DOMWrapper(m));
const actions = () =>
  wrapper!
    .findAll(".bc-head .bc-acts > button, .bc-head .bc-acts > a, .bc-head .bc-acts > .dropdown > button")
    .map((b) => b.text() || b.attributes("aria-label"));
const pdf = () => wrapper!.get(".bc-head .bc-acts > a");
const summary = () => new DOMWrapper(wrapper!.findAll(".card")[0]!.element);
// The summary card's buttons by what they do: Send a reminder, under what is owed, and Make a new link, under the link.
const remindButton = () => summary().find(".d-grid > button");
const linkButton = () => summary().get("hr ~ button");
const history = () =>
  wrapper!
    .findAll(".bc-tl li")
    .map((li) => li.text().replace(li.get(".when").text(), "") + " | " + li.get(".when").text());
const toasts = () => useToastsStore().items.map((t) => t.message);

describe("an invoice sent", () => {
  it("is the sheet the customer sees, with what is owed, the link and what has happened, as the drawing has it", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`]);
    expect(useTitleStore().own).toBe("INV-2026-0004");
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Due");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("due");
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · Website care, December");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(actions()).toEqual(["Send", "PDF", "More"]);
    // PDF opens the invoice as its PDF prints, in a tab of its own.
    expect(pdf().attributes()).toMatchObject({
      href: "/api/v1/admin/invoices/INV-2026-0004/pdf",
      target: "_blank",
      rel: "noopener",
    });
    expect(pdf().find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(wrapper!.find(".alert").exists()).toBe(false);
    // The sheet, as it was sent, stamped.
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Due");
    expect(wrapper!.get(".bc-sheet-party").text()).toContain("Dana Whitfield");
    // What is owed and when.
    expect(summary().get(".bc-label").text()).toBe("Balance due");
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
    expect(summary().get("p").text()).toBe("Due Dec 22 · in 2 weeks");
    expect(summary().get("p").classes()).toContain("text-body-secondary");
    // The link, without its scheme, free to break after the site's address.
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/i/4-Hq2Lk7");
    expect(summary().get(".bc-code span").html()).toContain("billing.fjordworks.example/<wbr>i/4-Hq2Lk7");
    expect(summary().get(".bc-code + p").text()).toBe("Opens this invoice only, without signing in. Safe to forward.");
    // jsdom has no clipboard, as a page served over plain HTTP has none: the link is there to select.
    expect(summary().find(".bc-code button").exists()).toBe(false);
    // What has happened, the latest first, without the changes made to the draft.
    expect(history()).toEqual([
      "Viewed by Dana Whitfield | Today, 10:24 AM",
      "Sent to billing@harborpine.example and 1 other | Yesterday, 12:00 PM",
      "Created by Sam Ortiz | Yesterday, 11:00 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes().join(" "))).toEqual(["", "accent", ""]);
    // The search box lists it among what was opened lately, by its ID.
    expect(localStorage.getItem(`${app.openedKey}-${sam.id}`)).toBe('["invoice:4"]');
  });

  it("says in red how late an overdue invoice is", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" }),
    });
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("overdue");
    expect(summary().get("p").text()).toBe("Due Nov 19 · 19 days late");
    expect(summary().get("p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
  });

  it("says over everything that a void invoice is void and why, owes nothing, and is sent no more", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided });
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Void");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBeUndefined();
    expect(actions()).toEqual(["PDF"]);
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "Void. Billed to the wrong customer. The number INV-2026-0004 stays used, and the customer’s link shows the " +
        "invoice as void.",
    );
    expect(wrapper!.get(".alert-secondary b").text()).toBe("Void.");
    expect(summary().get(".bc-label").text()).toBe("Nothing owed");
    expect(summary().get(".bc-figure").text()).toBe("$0.00");
    expect(summary().get("p").text()).toBe("Voided Dec 8 by Sam Ortiz");
    expect(history()[0]).toBe("Voided by Sam Ortiz: Billed to the wrong customer. | Today, 12:00 PM");
    expect(wrapper!.findAll(".bc-tl li")[0]!.classes()).toContain("danger");
    expect(windows()).toHaveLength(1);
  });

  it("says a void invoice without the day it was voided as plainly as it can", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: { ...voided, voided_at: null } });
    expect(summary().get("p").text()).toBe("Voided  by Sam Ortiz");
  });

  it("names its customer alone when it is for nothing in particular", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: sentInvoice({ title: "" }) });
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental");
  });

  it("offers the PDF alone to a role that may only look", async () => {
    await open("/invoices/INV-2026-0004", {}, viewer);
    expect(actions()).toEqual(["PDF"]);
    expect(windows()).toHaveLength(0);
  });

  it("offers Send and the PDF to a role that may send but not void, and More to one that may void", async () => {
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.send"] });
    expect(actions()).toEqual(["Send", "PDF"]);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.void"] });
    expect(actions()).toEqual(["PDF", "More"]);
  });

  it("is viewed in the customer's portal, at the invoice, for a role that may, unless it is void", async () => {
    const may: Staff = { ...biller, permissions: [...biller.permissions, "customers.view_as"] };
    await open(
      "/invoices/INV-2026-0004",
      {
        "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-08T18:00:00Z" }, 201),
      },
      may,
    );
    expect(actions()).toEqual(["Send", "PDF", "View as customer", "More"]);
    const view = wrapper!.findAll(".bc-head .bc-acts > button").find((b) => b.text() === "View as customer")!;
    expect(view.find(".bi-eye").exists()).toBe(true);
    await view.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/customers/harbor-pine-dental/views");
    expect(leaveFor).toHaveBeenCalledWith("/invoices/INV-2026-0004");
    wrapper!.unmount();

    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided }, may);
    expect(actions()).toEqual(["PDF"]);
  });

  it("copies the whole link, and says so on the button for a moment", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await open();
    const button = summary().get(".bc-code button");
    expect(button.attributes("aria-label")).toBe("Copy link");
    expect(button.find(".bi-copy").exists()).toBe(true);
    vi.useFakeTimers();
    await button.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("https://billing.fjordworks.example/i/4-Hq2Lk7");
    expect(button.text()).toBe("Copied");
    expect(button.find(".bi-check-lg").exists()).toBe(true);
    await vi.advanceTimersByTimeAsync(2000);
    expect(button.text()).toBe("");
    expect(button.find(".bi-copy").exists()).toBe(true);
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

  it("makes a new link once every link has run out, for a role that may send it", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }),
      [`POST ${INVOICE}/link`]: due,
    });
    expect(summary().find(".bc-code").exists()).toBe(false);
    expect(summary().get("p.mb-2").text()).toBe("Its links work for 90 days, and every one has run out.");
    await linkButton().trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${INVOICE}/link`);
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/i/4-Hq2Lk7");
    expect(toasts()).toEqual(["A new link is ready to copy."]);
  });

  it("says when a new link could not be made, and has no way to make one for a role that may not send", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }),
      [`POST ${INVOICE}/link`]: () => json({ error: "INV-2026-0004 is void.", code: "conflict" }, 409),
    });
    await linkButton().trigger("click");
    await flushPromises();
    expect(summary().get("[role=alert]").text()).toBe("INV-2026-0004 is void.");
    expect(toasts()).toEqual([]);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }) }, viewer);
    expect(summary().get("p.mb-0").text()).toBe("Its links work for 90 days, and every one has run out.");
    expect(summary().find("button").exists()).toBe(false);
  });

  it("sends a reminder from under what is owed, says to whom, and puts who sent it first in History", async () => {
    const reminded = sentInvoice({
      history: [
        {
          occurred_at: "2026-12-08T17:00:00Z",
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "invoices.reminded",
          details: { step: "before", days: 14, to: ["billing@harborpine.example", "dana@harborpine.example"] },
        },
        ...due.history,
      ],
    });
    await open("/invoices/INV-2026-0004", { [`POST ${INVOICE}/reminders`]: reminded });
    // As the drawing has it: across the card, under the line saying when it is due, before the link.
    const button = remindButton();
    expect(button.text()).toBe("Send a reminder");
    expect(button.classes()).toEqual(expect.arrayContaining(["btn-outline-secondary", "d-inline-flex"]));
    expect(button.find(".bi-envelope").exists()).toBe(true);
    expect(summary().get(".d-grid").element.previousElementSibling!.textContent!.trim()).toBe(
      "Due Dec 22 · in 2 weeks",
    );
    expect(summary().get(".d-grid").element.nextElementSibling!.tagName).toBe("HR");
    await button.trigger("click");
    expect(button.attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${INVOICE}/reminders`);
    expect(toasts()).toEqual([
      "Sent a reminder for INV-2026-0004 to billing@harborpine.example and dana@harborpine.example.",
    ]);
    expect(history()[0]).toBe("Reminder sent by Sam Ortiz: due in 14 days | Today, 12:00 PM");
    expect(button.attributes("disabled")).toBeUndefined();
  });

  it("says when a reminder could not be sent", async () => {
    await open("/invoices/INV-2026-0004", {
      [`POST ${INVOICE}/reminders`]: () =>
        json({ error: "INV-2026-0004 is void, so it is sent no reminder.", code: "conflict" }, 409),
    });
    await remindButton().trigger("click");
    await flushPromises();
    expect(summary().get(".d-grid [role=alert]").text()).toBe("INV-2026-0004 is void, so it is sent no reminder.");
    expect(toasts()).toEqual([]);
  });

  it("offers a reminder for an overdue invoice too, but none for a void one, nor to a role that may not send", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" }),
    });
    expect(remindButton().text()).toBe("Send a reminder");
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided });
    expect(remindButton().exists()).toBe(false);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.void"] });
    expect(remindButton().exists()).toBe(false);
  });

  it("is sent again from Send, and says to whom", async () => {
    const again = sentInvoice({
      history: [
        {
          occurred_at: "2026-12-08T17:00:00Z",
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "invoices.sent_again",
          details: { to: ["dana@harborpine.example"] },
        },
        ...due.history,
      ],
      send_to: ["dana@harborpine.example"],
    });
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}/email`]: email,
      [`POST ${INVOICE}/send`]: again,
    });
    const shown = once("shown.bs.modal");
    await wrapper!.findAll(".bc-head .bc-acts > button")[0]!.trigger("click");
    await shown;
    const send = windows()[0]!;
    expect(send.get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(send.get(".alert-info").text()).toContain("Each address gets a link of its own.");
    await send.get('button[aria-label="Take off billing@harborpine.example"]').trigger("click");
    const hidden = once("hidden.bs.modal");
    await send.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, `POST ${INVOICE}/send`)).toEqual({
      to: ["dana@harborpine.example"],
      subject: email.subject,
      message: email.message,
      attach_pdf: true,
    });
    await hidden;
    expect(toasts()).toEqual(["Sent INV-2026-0004 to dana@harborpine.example."]);
    expect(history()[0]).toBe("Sent again to dana@harborpine.example | Today, 12:00 PM");
  });

  it("is voided from More, and the rail's count is asked for again", async () => {
    await open("/invoices/INV-2026-0004", {
      [`PUT ${INVOICE}/void`]: voided,
      "GET /admin/invoices/overdue": { count: 0 },
    });
    const shown = once("shown.bs.modal", 1);
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    const voiding = windows()[1]!;
    expect(voiding.get(".modal-title").text()).toBe("Void INV-2026-0004?");
    await voiding.get("textarea").setValue("Billed to the wrong customer.");
    await voiding.get("input").setValue("INV-2026-0004");
    const hidden = once("hidden.bs.modal", 1);
    await voiding.get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(toasts()).toEqual(["INV-2026-0004 is void."]);
    expect(asked(fetchMock)).toContain("GET /admin/invoices/overdue");
    expect(wrapper!.get(".alert-secondary").text()).toContain("Billed to the wrong customer.");
    expect(actions()).toEqual(["PDF"]);
  });

  it("is the not-found page, at the address asked for, for an invoice nobody has", async () => {
    const router = await open("/invoices/INV-2026-0999?from=list", {
      "GET /admin/invoices/INV-2026-0999": () =>
        json({ error: "There is no invoice INV-2026-0999.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0999?from=list");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when it could not be read", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });

  it("reads the invoice the address names when it names another, written as it is", async () => {
    const router = await open("/invoices/INV-2026-0004", {
      "GET /admin/invoices/INV%202026%2F5": sentInvoice({ number: "INV 2026/5" }),
    });
    await router.push({ name: "admin-invoice", params: { number: "INV 2026/5" } });
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/invoices/INV%202026%2F5");
    expect(wrapper!.get("h1").text()).toBe("INV 2026/5Due");
  });
});
