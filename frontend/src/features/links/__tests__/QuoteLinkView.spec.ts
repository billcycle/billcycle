// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { OpenedQuote } from "@/features/links/api";
import QuoteLinkView from "@/features/links/QuoteLinkView.vue";
import { sentQuote } from "@/features/quotes/__tests__/quotes";
import { useBusinessStore } from "@/stores/business";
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
    ...more,
  };
}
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
  useBusinessStore().facts = { name: "Fjord Works", email: "billing@fjord.example", phone: "", version: "1.0.0" };
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>front</p>" } },
      { path: "/sign-in", name: "portal-signin", component: { template: "<p>Sign in</p>" } },
      { path: "/q/:token", name: "quote-link", component: QuoteLinkView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const box = () => wrapper!.get(".col-lg-4 .card");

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
    expect(box().find(".btn-primary").exists()).toBe(false);
  });

  it("says when it bills nothing monthly, and to reply when the business has no phone", async () => {
    const q = opened({ monthly_total: 0 });
    await open({
      [`GET ${LINK}`]: { ...q, sent_as: { ...q.sent_as, business: { ...q.sent_as.business, phone: "" } } },
    });
    expect(box().findAll("p")[0]!.text()).toBe("Nothing monthly");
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
});
