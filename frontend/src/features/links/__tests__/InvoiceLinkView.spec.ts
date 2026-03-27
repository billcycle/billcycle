// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { openedInvoice } from "@/features/invoices/__tests__/invoices";
import InvoiceLinkView from "@/features/links/InvoiceLinkView.vue";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const LINK = "/links/4-Hq2Lk7";
// What a link that has run out says of itself, as the server refuses it.
const expired = (sentTo: string) => () =>
  json(
    {
      error: "This link has expired.",
      code: "link_expired",
      details: { number: "INV-2026-0004", stopped_at: "2026-11-30T17:00:00Z", sent_to: sentTo },
    },
    410,
  );

async function open(answers: Answers, at = "/i/4-Hq2Lk7"): Promise<Router> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>front</p>" } },
      { path: "/sign-in", name: "portal-signin", component: { template: "<p>Sign in</p>" } },
      { path: "/i/:token", name: "invoice-link", component: InvoiceLinkView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const box = () => wrapper!.get(".col-lg-4 .card");

describe("an invoice opened from its email", () => {
  it("is the invoice as it was sent, under the bar, with what is owed and by when, and that the link is safe to pass on", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice() });
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`]);
    expect(useTitleStore().own).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get("header.bc-ptop .small").text()).toBe("Opened from your email link");
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Due");
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure").text()).toBe("$1,038.69");
    expect(box().get("p").text()).toBe("Due December 22, 2026");
    expect(box().get("p").classes()).toContain("text-body-secondary");
    // Download PDF saves the invoice as its PDF prints, under its name.
    const pdf = box().get(".d-grid a.btn");
    expect(pdf.text()).toBe("Download PDF");
    expect(pdf.attributes("href")).toBe("/api/v1/links/4-Hq2Lk7/pdf?download=1");
    expect(pdf.find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(box().get("p.mb-0").text()).toBe(
      "This link opens this invoice only, so it is safe to forward to whoever pays. To see your account, sign in.",
    );
    // Signing in, from the box or the bar, leads to the customer's account.
    expect(box().get("p.mb-0 a").text()).toBe("sign in");
    expect(box().get("p.mb-0 a").attributes("href")).toBe("/sign-in");
    expect(wrapper!.get("header.bc-ptop a.btn").attributes("href")).toBe("/sign-in");
  });

  it("says in red how long ago an overdue invoice was due", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice({ status: "overdue", due_on: "2026-11-19" }) });
    expect(box().get(".bc-label").text()).toBe("Overdue");
    expect(box().get("p").text()).toBe("Was due November 19, 2026, 19 days ago.");
    expect(box().get("p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Overdue");
  });

  it("says a day late in the singular, on the day after it was due", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice({ status: "overdue", due_on: "2026-12-08" }) });
    expect(box().get("p").text()).toBe("Was due December 8, 2026, 1 day ago.");
  });

  it("says a void invoice owes nothing", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice({ status: "void", balance: 0 }) });
    expect(box().get(".bc-label").text()).toBe("Nothing owed");
    expect(box().get(".bc-figure").text()).toBe("$0.00");
    expect(box().get("p").text()).toBe("This invoice was voided, so nothing is owed on it.");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Void");
    expect(box().get(".d-grid a.btn").text()).toBe("Download PDF");
  });

  it("says on its sheet how it could be paid online when it was sent", async () => {
    const sent = openedInvoice();
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "bank_account"],
      fee_percent: 0,
      fee_fixed: 0,
    };
    await open({ [`GET ${LINK}`]: openedInvoice({ sent_as: { ...sent.sent_as, paying } }) });
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card or bank account. " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("says a part-paid invoice owes what payments have left of it, as its sheet does", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice({ amount_paid: 50000, balance: 53869 }) });
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure").text()).toBe("$538.69");
    expect(box().get("p").text()).toBe("Due December 22, 2026");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Part paid");
    expect(wrapper!.findAll(".bc-totals dd").at(-1)!.text()).toBe("$538.69");
    // Something is still owed, so the link is still safe to forward to whoever pays.
    expect(box().get("p.mb-0").text()).toContain("safe to forward to whoever pays");
  });

  it("has the paid box in place of what is owed once it is paid in full: stamped, with thanks, and the invoice to keep", async () => {
    await open({
      [`GET ${LINK}`]: openedInvoice({ status: "paid", amount_paid: 103869, balance: 0, paid_on: "2026-12-08" }),
    });
    const stamp = box().get(".bc-stamp");
    expect(stamp.text()).toBe("Paid");
    expect(stamp.attributes("data-status")).toBe("paid");
    expect(box().get("h2").text()).toBe("Paid. Thank you.");
    expect(box().get("p").text()).toBe("$1,038.69, paid in full on December 8, 2026.");
    // Download invoice saves it as its PDF prints, under its name.
    const pdf = box().get(".d-grid a.btn");
    expect(pdf.text()).toBe("Download invoice");
    expect(pdf.attributes("href")).toBe("/api/v1/links/4-Hq2Lk7/pdf?download=1");
    expect(pdf.find(".bi-file-earmark-pdf").exists()).toBe(true);
    // Nothing is left to pay, so the box says nothing of forwarding it to whoever pays; the bar still signs in.
    expect(box().find(".bc-label").exists()).toBe(false);
    expect(box().find(".bc-figure").exists()).toBe(false);
    expect(box().find("hr").exists()).toBe(false);
    expect(box().text()).not.toContain("safe to forward");
    expect(wrapper!.get("header.bc-ptop a.btn").attributes("href")).toBe("/sign-in");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Paid");
  });

  it("says what a paid invoice came to as plainly as it can without the day it was paid", async () => {
    await open({ [`GET ${LINK}`]: openedInvoice({ status: "paid", amount_paid: 103869, balance: 0 }) });
    expect(box().get("p").text()).toBe("$1,038.69, paid in full on .");
  });

  it("says when a link has run out and emails a fresh one to the address it was sent to, once asked", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: { sent_to: "d•••a@harborpine.example" },
    });
    expect(useTitleStore().own).toBe("This link has expired");
    expect(wrapper!.find("header.bc-ptop").exists()).toBe(false);
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-warning-subtle");
    const said = wrapper!.findAll(".card-body > p").map((p) => p.text());
    expect(said[0]).toMatch(
      /^The link to invoice INV-2026-0004 stopped working on (November 30|December 1), 2026\. Links in emails work for 90 days\.$/,
    );
    expect(wrapper!.get(".card-body > p b").text()).toBe("INV-2026-0004");
    expect(said[1]).toBe(
      "The invoice is still there. We can email a fresh link to d•••a@harborpine.example, the address it was sent to.",
    );
    // Signing in shows every invoice instead.
    const signIn = wrapper!.get(".card .d-grid a.btn");
    expect(signIn.text()).toBe("Sign in to see all your invoices");
    expect(signIn.attributes("href")).toBe("/sign-in");
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${LINK}/renewals`);
    expect(wrapper!.get("h1").text()).toBe("Check your email");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-primary-subtle");
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "A fresh link to invoice INV-2026-0004 is on its way to d•••a@harborpine.example. It works for 90 days.",
    );
  });

  it("says when a fresh link could not be sent, and lets it be asked for again", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: () =>
        json({ error: "Too many fresh links asked for. Try again later.", code: "rate_limited" }, 429),
    });
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("Too many fresh links asked for. Try again later.");
    expect(wrapper!.get(".card button").attributes("disabled")).toBeUndefined();
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
  });

  it("says to ask for a fresh link when the one that ran out was sent to nobody", async () => {
    await open({ [`GET ${LINK}`]: expired("") });
    expect(wrapper!.findAll(".card-body > p").at(-1)!.text()).toBe(
      "The invoice is still there. Ask whoever gave you this link for a fresh one.",
    );
    expect(wrapper!.find(".card button").exists()).toBe(false);
    expect(wrapper!.get(".card .d-grid a.btn").text()).toBe("Sign in to see all your invoices");
  });

  it("reads a refusal that does not say what it should as plainly as it can", async () => {
    await open({
      [`GET ${LINK}`]: () =>
        json({ error: "This link has expired.", code: "link_expired", details: { number: 4 } }, 410),
    });
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "The link to invoice  stopped working on . Links in emails work for 90 days.",
    );
    expect(wrapper!.find(".card button").exists()).toBe(false);
  });

  it("is the not-found page, at the address asked for, for a link that opens nothing", async () => {
    const router = await open(
      { "GET /links/nope": () => json({ error: "There is no such link.", code: "not_found" }, 404) },
      "/i/nope?utm=mail#token=x",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/i/nope?utm=mail#token=x");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when the invoice could not be read", async () => {
    await open({
      [`GET ${LINK}`]: () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(useTitleStore().own).toBe("");
  });

  it("opens the invoice another link names, and leaves an answer for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /links/5-Zx9": openedInvoice({ number: "INV-2026-0005" }),
    });
    await router.push("/i/5-Zx9");
    await flushPromises();
    first(json(openedInvoice()));
    await flushPromises();
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0005");
  });

  it("leaves a refusal for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /links/5-Zx9": openedInvoice({ number: "INV-2026-0005" }),
    });
    await router.push("/i/5-Zx9");
    await flushPromises();
    first(expired("d•••a@harborpine.example")());
    await flushPromises();
    expect(wrapper!.find(".bc-entry-icon").exists()).toBe(false);
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0005");
  });
});
