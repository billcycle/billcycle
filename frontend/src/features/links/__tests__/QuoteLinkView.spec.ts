// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { OpenedQuote } from "@/features/links/api";
import QuoteLinkView from "@/features/links/QuoteLinkView.vue";
import { sentQuote } from "@/features/quotes/__tests__/quotes";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the quote's today is.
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

const LINK = "/quote-links/0090-Lk4d";

// opened is Harbor & Pine Dental's quote as its link opens it on December 8.
function opened(more: Partial<OpenedQuote> = {}): OpenedQuote {
  const q = sentQuote();
  return {
    number: q.number,
    status: "pending",
    today: q.today,
    title: q.title,
    issued_on: q.issued_on,
    valid_until: q.valid_until,
    currency: q.currency,
    note: q.note,
    lines: q.lines,
    taxes: q.taxes,
    subtotal: q.subtotal,
    tax_total: q.tax_total,
    total: q.total,
    monthly_total: q.monthly_total,
    deposit_percent: q.deposit_percent,
    deposit: q.deposit,
    sent_on: q.sent_on,
    sent_as: { ...q.sent_as!, business: { ...q.sent_as!.business, phone: "(802) 555-0142" } },
    version: 1,
    one_time_as: q.one_time_as,
    monthly_as: q.monthly_as,
    subscription: null,
    terms: TERMS,
    signer: "Dana Whitlock",
    billed_in: "USD",
    decision: null,
    started: [],
    billed_from: { monthly: "", once: "" },
    answers: true,
    ...more,
  };
}

// The business's terms, two paragraphs of them.
const TERMS = "Work starts within ten business days.\nEquipment stays Fjord Works's until it is paid for.";

// asking is the quote asking for a deposit and adding to a subscription autopay pays, as the drawing's does.
const asking = (more: Partial<OpenedQuote> = {}): OpenedQuote =>
  opened({
    one_time_as: "deposit",
    deposit_percent: 25,
    deposit: 228_474,
    monthly_as: "add",
    subscription: {
      name: "Managed IT & website care",
      status: "active",
      monthly: 95_000,
      starts_on: "2024-03-01",
      made: false,
      method: { method: "card", brand: "visa", bank: "", last4: "4242" },
    },
    ...more,
  });

// approvedBy is what asking is once Dana approved it on December 6 at 10:14 AM, where the browser is.
const approvedBy = (): OpenedQuote =>
  asking({
    status: "approved",
    terms: "",
    subscription: { ...asking().subscription!, monthly: 134_000 },
    decision: {
      answer: "approved",
      by: "Dana Whitlock",
      typed_name: "Dana Whitlock",
      through: "link",
      given_as: "",
      given_on: "2026-12-06",
      decided_at: new Date(2026, 11, 6, 10, 14).toISOString(),
      reason: "",
    },
    started: [{ part: "deposit", number: "INV-2026-0042", total: 228_474, to: "office@harborpine.example", others: 2 }],
  });
const expired = (sentTo: string) => () =>
  json(
    {
      error: "This link has expired.",
      code: "link_expired",
      details: { number: "QUO-2026-0090", stopped_at: "2026-11-30T17:00:00Z", sent_to: sentTo },
    },
    410,
  );

async function open(answers: Answers, at = "/q/0090-Lk4d"): Promise<Router> {
  useBusinessStore().facts = {
    name: "Fjord Works",
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>front</p>" } },
      { path: "/sign-in", name: "portal-signin", component: { template: "<p>Sign in</p>" } },
      { path: "/quotes/:number", name: "portal-quote", component: { template: "<p>Quote</p>" } },
      { path: "/q/:token", name: "quote-link", component: QuoteLinkView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

const box = () => wrapper!.get(".col-lg-4 .card");
const button = (words: string) => wrapper!.findAll("button").find((b) => b.text() === words)!;

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const dialog = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);

describe("a quote opened from its email", () => {
  it("is the quote as it was sent, beside what it comes to, how long it is valid, and whom to ask, as drawn", async () => {
    await open({ [`GET ${LINK}`]: opened() });
    expect(useTitleStore().own).toBe("Quote QUO-2026-0090");
    expect(wrapper!.text()).toContain("Opened from your email link");
    expect(wrapper!.get(".bc-sheet").attributes("aria-label")).toBe("Quote QUO-2026-0090");
    expect(wrapper!.get(".col-lg-8").classes()).toEqual(["col-lg-8", "order-2", "order-lg-1"]);
    expect(box().get(".bc-label").text()).toBe("One-time total");
    expect(box().get(".bc-figure").text()).toBe("$9,138.95");
    expect(box().findAll("p")[0]!.text()).toBe("then $390.00 a month");
    expect(
      box()
        .findAll(".bc-row-line span")
        .map((s) => s.text()),
    ).toEqual(["Valid until", "Dec 30 · in 3 weeks"]);
    const pdf = box().get(".d-grid a");
    expect([pdf.text(), pdf.attributes("href")]).toEqual([
      "Download PDF",
      "/api/v1/quote-links/0090-Lk4d/pdf?download=1",
    ]);
    expect(box().findAll("p")[1]!.text()).toBe("Questions? Reply to the quote email, or call (802) 555-0142.");
    expect(box().findAll("p")[2]!.text()).toBe("This link opens this quote only. To see your account, sign in.");
    expect(box().get("p a").attributes("href")).toBe("/sign-in");
    expect(
      box()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Approve", "Decline", "Download PDF"]);
    expect(box().get(".btn-primary").text()).toBe("Approve");
  });

  it.each([
    ["links may not answer but the portal may", true, false],
    ["this link only opens the quote to read", false, true],
  ])("offers Sign in to approve in place of Approve and Decline while %s", async (_, answers, fromLink) => {
    await open({ [`GET ${LINK}`]: opened({ answers }) });
    useBusinessStore().facts = {
      ...useBusinessStore().facts!,
      portal: { ...firstStart, approve_from_link: fromLink },
    };
    await flushPromises();
    expect(
      box()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Sign in to approve", "Download PDF"]);
    expect(box().get(".d-grid a.btn-primary").attributes("href")).toBe("/sign-in?next=/quotes/QUO-2026-0090");
    expect(box().find("[data-test=turned-off]").exists()).toBe(false);
  });

  it.each([
    ["neither a link nor the portal may", true, false],
    ["this link only opens it to read and the portal may not", false, true],
  ])("says to write to the business to answer while %s", async (_, answers, fromLink) => {
    await open({ [`GET ${LINK}`]: opened({ answers }) });
    useBusinessStore().facts = {
      ...useBusinessStore().facts!,
      portal: { ...firstStart, approve_from_link: fromLink, approve: false },
      notice: "",
    };
    await flushPromises();
    expect(
      box()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDF"]);
    expect(box().get("[data-test=turned-off]").text()).toBe(
      "To approve or decline, write to billing@fjord.example: Fjord Works records your answer for you.",
    );
  });

  it("says the total is one payment when it bills nothing monthly, and to reply when the business has no phone", async () => {
    const q = opened({ monthly_total: 0 });
    await open({
      [`GET ${LINK}`]: { ...q, sent_as: { ...q.sent_as, business: { ...q.sent_as.business, phone: "" } } },
    });
    expect(box().findAll("p")[0]!.text()).toBe("one payment");
    expect(box().findAll("p")[1]!.text()).toBe("Questions? Reply to the quote email.");
  });

  it("says a quote ran out, and asks the business for a new one by email", async () => {
    await open({ [`GET ${LINK}`]: opened({ status: "expired", valid_until: "2026-12-03" }) });
    expect(box().get(".bc-label").text()).toBe("Expired");
    expect(box().get(".bc-figure").text()).toBe("$9,138.95");
    const [ran, why] = box().findAll("p");
    expect(ran!.text()).toBe("It was valid until December 3, 2026, 5 days ago.");
    expect(ran!.classes()).toEqual(["small", "text-danger", "fw-semibold", "mt-1"]);
    expect(why!.text()).toBe(
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one, and Fjord Works will send it.",
    );
    const ask = box().get(".d-grid a.btn-primary");
    expect(ask.text()).toBe("Ask for a new quote");
    expect(ask.attributes("href")).toBe(
      "mailto:billing@fjordworks.example?subject=A%20new%20quote%20in%20place%20of%20QUO-2026-0090",
    );
    expect(
      box()
        .findAll(".d-grid a")
        .map((a) => a.text()),
    ).toEqual(["Ask for a new quote", "Download PDF"]);
  });

  it("asks for no new quote when the business has no address to ask at", async () => {
    const q = opened({ status: "expired", valid_until: "2026-12-03" });
    await open({
      [`GET ${LINK}`]: { ...q, sent_as: { ...q.sent_as, business: { ...q.sent_as.business, email: "" } } },
    });
    expect(
      box()
        .findAll(".d-grid a")
        .map((a) => a.text()),
    ).toEqual(["Download PDF"]);
  });

  it("says when a link has run out and emails a fresh one to the address it was sent to, once asked", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: { sent_to: "d•••a@harborpine.example" },
    });
    expect(useTitleStore().own).toBe("This link has expired");
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
    const said = wrapper!.findAll(".card-body > p").map((p) => p.text());
    expect(said[0]).toMatch(
      /^The link to quote QUO-2026-0090 stopped working on (November 30|December 1), 2026\. Links in emails work for 90 days\.$/,
    );
    expect(said[1]).toBe(
      "The quote is still there. We can email a fresh link to d•••a@harborpine.example, the address it was sent to.",
    );
    expect(wrapper!.get(".card .d-grid a.btn").text()).toBe("Sign in to see all your quotes");
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${LINK}/renewals`);
    expect(wrapper!.get("h1").text()).toBe("Check your email");
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "A fresh link to quote QUO-2026-0090 is on its way to d•••a@harborpine.example. It works for 90 days.",
    );
  });

  it("says when a fresh link could not be sent, and to ask for one when the link was sent to nobody", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: () =>
        json({ error: "Too many fresh links asked for. Try again later.", code: "rate_limited" }, 429),
    });
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("Too many fresh links asked for. Try again later.");
    wrapper!.unmount();
    wrapper = null;

    await open({
      [`GET ${LINK}`]: () =>
        json({ error: "This link has expired.", code: "link_expired", details: { number: 4 } }, 410),
    });
    expect(wrapper!.findAll(".card-body > p").map((p) => p.text())).toEqual([
      "The link to quote  stopped working on . Links in emails work for 90 days.",
      "The quote is still there. Ask whoever gave you this link for a fresh one.",
    ]);
    expect(wrapper!.find(".card button").exists()).toBe(false);
  });

  it("is the not-found page for a link that opens nothing, and says what else went wrong", async () => {
    const router = await open(
      { "GET /quote-links/nope": () => json({ error: "There is no such link.", code: "not_found" }, 404) },
      "/q/nope?utm=mail",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/q/nope?utm=mail");
    wrapper!.unmount();
    wrapper = null;

    await open({ [`GET ${LINK}`]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(useTitleStore().own).toBe("");
  });

  it("approves it signed with the name typed and the terms ticked, as drawn, and says what it started", async () => {
    await open({ [`GET ${LINK}`]: asking(), [`POST ${LINK}/approve`]: approvedBy() });
    expect(
      box()
        .findAll(".bc-row-line span.text-body-secondary")
        .map((s) => s.text()),
    ).toEqual(["Deposit on approval, 25%", "Valid until"]);
    expect(box().get(".bc-money").text()).toBe("$2,284.74");
    await button("Approve").trigger("click");
    const form = box().get("form[data-test=approving]");
    expect(form.get(".bc-label").text()).toBe("Approving QUO-2026-0090");
    expect(form.findAll(".bc-row-line").map((r) => r.text())).toEqual([
      "One-time total$9,138.95",
      "Then every month$390.00",
      "Deposit now, 25%$2,284.74",
    ]);
    expect(form.findAll("h3").map((h) => h.text())).toEqual(["What approving starts", "Terms"]);
    expect(form.findAll("li").map((li) => li.text())).toEqual([
      "A deposit invoice for $2,284.74, 25% of the one-time total, due on receipt.",
      "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month. Autopay pays it with Visa ••4242.",
      "The rest, $6,854.21, invoiced when the work is done.",
    ]);
    expect(form.findAll("li i").map((i) => i.classes()[1])).toEqual([
      "bi-receipt",
      "bi-arrow-repeat",
      "bi-check2-square",
    ]);
    expect(form.findAll("[data-test=terms] p").map((p) => [p.text(), p.classes()])).toEqual([
      ["Work starts within ten business days.", ["mb-2"]],
      ["Equipment stays Fjord Works's until it is paid for.", ["mb-0"]],
    ]);
    expect(form.get("label.form-label").text()).toBe("Type your full name to sign");
    expect((form.get("input[type=text]").element as HTMLInputElement).value).toBe("Dana Whitlock");
    expect(form.get(".form-text").text()).toBe("Your name, the time and your IP address are kept with the quote.");
    expect(form.get(".form-check-label").text()).toBe("I approve this quote and accept the terms");
    expect(form.findAll(".d-grid button").map((b) => [b.text(), b.classes()[1]])).toEqual([
      ["Approve quote", "btn-primary"],
      ["Cancel", "btn-link"],
    ]);

    await form.get("input[type=checkbox]").setValue(true);
    await form.trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, `POST ${LINK}/approve`)).toEqual({
      version: 1,
      name: "Dana Whitlock",
      agreed: true,
      terms: TERMS,
    });
    expect(box().get(".bc-stamp").text()).toBe("Approved");
    expect(box().get("h2").text()).toBe("Approved. Thank you.");
    expect(box().get(".text-center p").text()).toBe(
      "Dana Whitlock approved it on December 6, 2026 at 10:14 AM. Fjord Works has been told.",
    );
    expect(box().get(".bc-label").text()).toBe("What it started");
    expect(
      box()
        .findAll("li")
        .map((li) => li.text()),
    ).toEqual([
      "A deposit invoice for $2,284.74, 25% of the one-time total, is on its way to office@harborpine.example and 2 others.",
      "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month. Autopay pays it with Visa ••4242.",
      "The rest, $6,854.21, invoiced when the work is done.",
    ]);
    expect(box().get(".d-grid a").text()).toBe("Download the approved quote");
    expect(box().findAll("p").at(-1)!.text()).toBe("This link opens this quote only. To see your account, sign in.");
  });

  it("says under each part what was refused, shows terms that changed, and reads a quote changed again", async () => {
    const refusal = (field: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { field } }, 422);
    await open({
      [`GET ${LINK}`]: asking(),
      [`POST ${LINK}/approve`]: refusal("name", "Type your full name to sign."),
    });
    await button("Approve").trigger("click");
    const form = () => box().get("form");
    await form().get("input[type=text]").setValue("  ");
    await form().trigger("submit");
    await flushPromises();
    expect(form().get("input[type=text]").classes()).toContain("is-invalid");
    expect(form().get(".invalid-feedback").text()).toBe("Type your full name to sign.");
    expect(sent(fetchMock, `POST ${LINK}/approve`)).toMatchObject({ name: "", agreed: false });

    answer(fetchMock, {
      [`POST ${LINK}/approve`]: refusal("agreed", "Tick the box to say you approve the quote and accept the terms."),
    });
    await form().trigger("submit");
    await flushPromises();
    expect(form().get("input[type=checkbox]").classes()).toContain("is-invalid");
    expect(form().get(".form-check .invalid-feedback").text()).toBe(
      "Tick the box to say you approve the quote and accept the terms.",
    );

    answer(fetchMock, {
      [`POST ${LINK}/approve`]: () =>
        json(
          {
            error: "The terms have changed. Read them again before you approve the quote.",
            code: "words_changed",
            details: { words: "Pay the deposit first." },
          },
          409,
        ),
    });
    await form().get("input[type=checkbox]").setValue(true);
    await form().trigger("submit");
    await flushPromises();
    expect(form().get(".alert-danger").text()).toBe(
      "The terms have changed. Read them again before you approve the quote.",
    );
    expect(form().get("[data-test=terms]").text()).toBe("Pay the deposit first.");
    expect((form().get("input[type=checkbox]").element as HTMLInputElement).checked).toBe(false);

    answer(fetchMock, {
      [`GET ${LINK}`]: asking({ version: 2 }),
      [`POST ${LINK}/approve`]: () =>
        json(
          {
            error:
              "QUO-2026-0090 was changed and sent again since this page was opened: read it again before you answer it.",
            code: "conflict",
          },
          409,
        ),
    });
    await form().get("input[type=checkbox]").setValue(true);
    await form().trigger("submit");
    await flushPromises();
    expect(box().find("form").exists()).toBe(false);
    expect(box().get(".alert-warning").text()).toBe(
      "QUO-2026-0090 was changed and sent again since this page was opened: read it again before you answer it.",
    );
    expect(asked(fetchMock).filter((a) => a === `GET ${LINK}`)).toHaveLength(2);
    await button("Approve").trigger("click");
    expect(box().find(".alert-warning").exists()).toBe(false);
    await button("Cancel").trigger("click");
    expect(box().find("form").exists()).toBe(false);
  });

  it("says so when the quote could not be read again, until it can be", async () => {
    const changed = () =>
      json(
        {
          error:
            "QUO-2026-0090 was changed and sent again since this page was opened: read it again before you answer it.",
          code: "conflict",
        },
        409,
      );
    await open({ [`GET ${LINK}`]: asking(), [`POST ${LINK}/approve`]: changed });
    const refused = async () => {
      await button("Approve").trigger("click");
      await box().get("form").trigger("submit");
      await flushPromises();
    };
    answer(fetchMock, {
      [`GET ${LINK}`]: () => json({ error: "The database did not answer.", code: "unavailable" }, 503),
      [`POST ${LINK}/approve`]: changed,
    });
    await refused();
    // The quote on the page is the one read before, which the refusal alone would pass off as the one changed.
    expect(wrapper!.get(".alert-danger").text()).toBe("The database did not answer.");
    expect(box().get(".alert-warning").text()).toContain("was changed and sent again");
    expect(box().get(".bc-figure").text()).toBe("$9,138.95");

    answer(fetchMock, {
      [`GET ${LINK}`]: asking({ version: 2, total: 905_000 }),
      [`POST ${LINK}/approve`]: changed,
    });
    await refused();
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(box().get(".bc-figure").text()).toBe("$9,050.00");
  });

  it("declines it in the portal's window, saying why, and then says it was declined, with the reason", async () => {
    const declined = asking({
      status: "declined",
      terms: "",
      decision: {
        answer: "declined",
        by: "Dana Whitlock",
        typed_name: "",
        through: "link",
        given_as: "",
        given_on: "2026-12-08",
        decided_at: new Date(2026, 11, 8, 9, 30).toISOString(),
        reason: "Going with our current vendor.",
      },
    });
    await open({ [`GET ${LINK}`]: asking(), [`POST ${LINK}/decline`]: declined });
    const shown = once("shown.bs.modal");
    await button("Decline").trigger("click");
    await shown;
    expect(dialog().get(".modal-title").text()).toBe("Decline QUO-2026-0090?");
    expect(dialog().get(".modal-body p").text()).toBe(
      "Fjord Works is told, and the quote stays here, marked declined.",
    );
    expect(dialog().get("label").text()).toBe("Why are you declining it? (optional)");
    expect(dialog().get("textarea").attributes("placeholder")).toBe("The price, the timing, or something else");
    expect(dialog().get(".form-text").text()).toBe("It helps Fjord Works send a better quote.");
    expect(
      dialog()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Decline quote"]);
    await dialog().get("textarea").setValue("  Going with our current vendor. ");
    const hidden = once("hidden.bs.modal");
    await dialog().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, `POST ${LINK}/decline`)).toEqual({ version: 1, reason: "Going with our current vendor." });
    expect(box().get(".bc-stamp").text()).toBe("Declined");
    expect(box().get("h2").text()).toBe("This quote was declined");
    expect(box().get(".text-center p").text()).toBe(
      "Dana Whitlock declined it on December 8, 2026, and Fjord Works was told.",
    );
    expect(box().get("[data-test=reason]").text()).toBe("The reason given“Going with our current vendor.”");
    expect(box().findAll("p").at(-1)!.text()).toBe(
      "Changed your mind, or need something different? Ask for a new quote, or call (802) 555-0142.",
    );
    expect(
      box()
        .findAll(".d-grid a")
        .map((a) => a.text()),
    ).toEqual(["Ask for a new quote", "Download PDF"]);
  });

  it("offers only to ask for a new quote once declined, to a business with no phone", async () => {
    const q = asking({
      status: "declined",
      terms: "",
      decision: { ...approvedBy().decision!, answer: "declined", typed_name: "", reason: "" },
    });
    q.sent_as = { ...q.sent_as, business: { ...q.sent_as.business, phone: "" } };
    await open({ [`GET ${LINK}`]: q });
    expect(box().findAll("p").at(-1)!.text()).toBe(
      "Changed your mind, or need something different? Ask for a new quote.",
    );
    expect(box().find("[data-test=reason]").exists()).toBe(false);
  });

  it("says a decline refused in its window, and reads the quote again when it was answered meanwhile", async () => {
    await open({
      [`GET ${LINK}`]: asking(),
      [`POST ${LINK}/decline`]: () => json({ error: "QUO-2026-0090 was approved already.", code: "conflict" }, 409),
    });
    const shown = once("shown.bs.modal");
    await button("Decline").trigger("click");
    await shown;
    answer(fetchMock, {
      [`GET ${LINK}`]: approvedBy(),
      [`POST ${LINK}/decline`]: () => json({ error: "QUO-2026-0090 was approved already.", code: "conflict" }, 409),
    });
    await dialog().get("form").trigger("submit");
    await flushPromises();
    expect(dialog().get(".alert-danger").text()).toBe("QUO-2026-0090 was approved already.");
    expect(box().get("h2").text()).toBe("Approved. Thank you.");
  });

  it("says the one-time part is billed with the first invoice of a new subscription, or the next of theirs", async () => {
    const starts = async (): Promise<string[]> => {
      await button("Approve").trigger("click");
      return box()
        .get("form[data-test=approving]")
        .findAll("li")
        .map((li) => li.text());
    };
    await open({ [`GET ${LINK}`]: opened({ one_time_as: "subscription" }) });
    expect(await starts()).toEqual([
      "$390.00 a month as a new subscription, from January 1, 2027.",
      "The one-time total, $9,138.95, billed with its first invoice.",
    ]);
    wrapper!.unmount();
    wrapper = null;

    await open({ [`GET ${LINK}`]: asking({ one_time_as: "subscription", deposit_percent: 0, deposit: 0 }) });
    expect((await starts()).slice(-1)).toEqual(["The one-time total, $9,138.95, billed with its next invoice."]);
  });

  it("says under each line of a quote approved when the subscription bills it", async () => {
    await open({
      [`GET ${LINK}`]: {
        ...approvedBy(),
        one_time_as: "subscription",
        billed_from: { monthly: "2027-02-01", once: "2027-02-01" },
      },
    });
    expect(wrapper!.findAll(".bc-lines td .desc").map((d) => d.text())).toEqual([
      "Billed with the next invoice, Feb 1",
      "Monthly, from Feb 1, 2027",
    ]);
  });

  it("says a quote approved for them by staff, how it was given, and one in another currency cannot be approved", async () => {
    await open({
      [`GET ${LINK}`]: {
        ...approvedBy(),
        decision: { ...approvedBy().decision!, through: "staff", given_as: "phone", given_on: "2026-12-05" },
        started: [],
        one_time_as: "later",
        subscription: null,
        monthly_total: 0,
      },
    });
    expect(box().get(".text-center p").text()).toBe("Dana Whitlock approved it on December 5, 2026, by phone.");
    expect(
      box()
        .findAll("li")
        .map((li) => li.text()),
    ).toEqual(["The one-time total, $9,138.95, invoiced when the work is done."]);
    wrapper!.unmount();
    wrapper = null;

    await open({ [`GET ${LINK}`]: opened({ billed_in: "CAD" }) });
    expect(box().get("[data-test=other-currency]").text()).toBe(
      "This quote is in USD, and you are billed in CAD now. Ask Fjord Works to send it again in CAD.",
    );
    expect(
      box()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Decline", "Download PDF"]);
  });

  it("says staff are told, and asks for a new quote plainly, when it was sent before the business had a name", async () => {
    const unnamed = (q: OpenedQuote): OpenedQuote => ({
      ...q,
      sent_as: { ...q.sent_as, business: { ...q.sent_as.business, name: "" } },
    });
    const again = async (q: OpenedQuote): Promise<void> => {
      wrapper?.unmount();
      wrapper = null;
      await open({ [`GET ${LINK}`]: unnamed(q) });
    };

    await again(approvedBy());
    expect(box().get(".text-center p").text()).toBe(
      "Dana Whitlock approved it on December 6, 2026 at 10:14 AM. Staff have been told.",
    );
    await again({
      ...approvedBy(),
      status: "declined",
      decision: {
        ...approvedBy().decision!,
        answer: "declined",
        decided_at: new Date(2026, 11, 8, 9, 30).toISOString(),
      },
      started: [],
    });
    expect(box().get(".text-center p").text()).toBe(
      "Dana Whitlock declined it on December 8, 2026, and staff were told.",
    );
    await again(opened({ status: "expired", valid_until: "2026-12-03" }));
    expect(box().findAll("p")[1]!.text()).toBe(
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one.",
    );
    await again(opened({ billed_in: "CAD" }));
    expect(box().get("[data-test=other-currency]").text()).toBe(
      "This quote is in USD, and you are billed in CAD now. Ask for it to be sent again in CAD.",
    );

    await again(asking());
    const shown = once("shown.bs.modal");
    await button("Decline").trigger("click");
    await shown;
    expect(dialog().get(".modal-body p").text()).toBe("Staff are told, and the quote stays here, marked declined.");
    expect(dialog().find(".form-text").exists()).toBe(false);
    expect(dialog().get("textarea").attributes("aria-describedby")).toBeUndefined();
  });

  it("reads the quote again when the address names another link, and leaves a late answer alone", async () => {
    let late: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (late = resolve)) as unknown as Response,
      "GET /quote-links/other": opened({ number: "QUO-2026-0091" }),
    });
    await router.push("/q/other");
    await flushPromises();
    late(json(opened()));
    await flushPromises();
    expect(useTitleStore().own).toBe("Quote QUO-2026-0091");
  });

  it("leaves a late refusal of the link before alone", async () => {
    let late: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (late = resolve)) as unknown as Response,
      "GET /quote-links/other": opened({ number: "QUO-2026-0091" }),
    });
    await router.push("/q/other");
    await flushPromises();
    late(expired("d•••a@harborpine.example")());
    await flushPromises();
    expect(wrapper!.find(".bc-entry-icon").exists()).toBe(false);
    expect(useTitleStore().own).toBe("Quote QUO-2026-0091");
  });
});
