// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { PortalMessage } from "@/features/portal-emails/api";
import PortalEmailView from "@/features/portal-emails/PortalEmailView.vue";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  usePortalSessionStore().me = dana;
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// The invoice Harbor & Pine Dental were sent on Dec 3, as BillCycle writes it again: its button leads nowhere, and the
// PDF it carried ends it.
const HTML =
  '<!DOCTYPE html><html><body><h1>New invoice from Fjord Works</h1><a href="#">View invoice</a>' +
  '<a href="#" data-attachment>INV-2026-0435 Harbor &amp; Pine Dental.pdf</a></body></html>';
const invoice: PortalMessage = {
  id: 37,
  template: "invoice",
  subject: "New invoice: Patient portal integration, November",
  from_name: "Fjord Works",
  from_address: "billing@fjord.example",
  to_name: "Dana Whitlock",
  to_address: "office@harborpine.example",
  sent_at: new Date(2026, 11, 3, 15, 22).toISOString(),
  created_at: new Date(2026, 11, 3, 15, 21).toISOString(),
  hidden: true,
  html: HTML,
  invoice: { number: "INV-2026-0435" },
  quote: null,
  statement: null,
};

// The quote Harbor & Pine Dental were sent on Nov 30, with its PDF.
const QUOTE_HTML =
  '<!DOCTYPE html><html><body><h1>Quote from Fjord Works</h1><a href="#">Review quote</a>' +
  '<a href="#" data-attachment>QUO-2026-0090 Harbor &amp; Pine Dental.pdf</a></body></html>';
const quote: PortalMessage = {
  ...invoice,
  id: 38,
  template: "quote",
  subject: "Quote: Second office: network, phones and website",
  html: QUOTE_HTML,
  invoice: null,
  quote: { number: "QUO-2026-0090" },
  statement: null,
};

async function open(answers: Record<string, unknown>, path = "/emails/37") {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails/:id(\\d+)", name: "portal-email", component: PortalEmailView },
      { path: "/invoices/:number", name: "portal-invoice", component: { template: "<p>invoice</p>" } },
      { path: "/quotes/:number", name: "portal-quote", component: { template: "<p>quote</p>" } },
    ],
  });
  await router.push(path);
  wrapper = mount(PortalEmailView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// head is the mail app's head as it reads, as pairs of what is said and what it says.
const head = (w: VueWrapper) =>
  w
    .findAll(".bc-mail-head dt")
    .map((dt) => [dt.text(), (dt.element.nextElementSibling as HTMLElement).textContent!.trim()]);
const frame = (w: VueWrapper) => w.get<HTMLIFrameElement>("iframe");

// load writes into the frame what the browser would from srcdoc, which jsdom does not, and says it has loaded.
async function load(w: VueWrapper): Promise<HTMLIFrameElement> {
  const el = frame(w).element;
  const doc = el.contentDocument!;
  doc.open();
  doc.write(el.srcdoc);
  doc.close();
  await frame(w).trigger("load");
  return el;
}

describe("an email as it landed, in the portal", () => {
  it("heads it as a mail app does, says why its button leads nowhere, and leads to its invoice", async () => {
    const w = await open({ "GET /portal/emails/37": invoice });
    expect(asked(fetchMock)).toEqual(["GET /portal/emails/37"]);
    expect(head(w)).toEqual([
      ["From", "Fjord Works <billing@fjord.example>"],
      ["To", "Dana Whitlock <office@harborpine.example>"],
      ["Subject", "New invoice: Patient portal integration, November"],
      ["Date", "Thu, Dec 3, 2026, 3:22 PM"],
      ["Link", "Its button works from the email itself, not here. Open INV-2026-0435"],
    ]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/invoices/INV-2026-0435");
    expect(useTitleStore().own).toBe("New invoice: Patient portal integration, November");
    expect(frame(w).attributes("title")).toBe("New invoice: Patient portal integration, November");
    expect(frame(w).element.srcdoc).toBe(HTML);
    expect(w.get(".bc-mail-body").attributes("data-bs-theme")).toBe("light");
  });

  it("opens the PDF the email carried in the browser's viewer, and takes out the button that leads nowhere", async () => {
    const w = await open({ "GET /portal/emails/37": invoice });
    const [button, pdf] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(button!.hasAttribute("href")).toBe(false);
    expect(pdf!.getAttribute("href")).toBe("/api/v1/portal/invoices/INV-2026-0435/pdf");
    expect(pdf!.getAttribute("target")).toBe("_blank");
  });

  it("opens a link the email kept, its foot's Email settings, in a tab of its own", async () => {
    const kept = '<a href="https://billing.example/emails">Email settings</a>';
    const w = await open({ "GET /portal/emails/37": { ...invoice, html: HTML.replace("</body>", `${kept}</body>`) } });
    const [button, , settings] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(button!.hasAttribute("href")).toBe(false);
    expect([settings!.getAttribute("href"), settings!.getAttribute("target"), settings!.getAttribute("rel")]).toEqual([
      "https://billing.example/emails",
      "_blank",
      "noopener",
    ]);
  });

  it("opens the PDF of the statement an email carried, as it was sent, in the browser's viewer", async () => {
    const statement: PortalMessage = {
      ...quote,
      template: "statement",
      subject: "Your statement, December 8, 2026",
      hidden: false,
      quote: null,
      statement: { id: 7 },
    };
    const w = await open({ "GET /portal/emails/38": statement }, "/emails/38");
    expect(head(w).map(([what]) => what)).toEqual(["From", "To", "Subject", "Date"]);
    const [, pdf] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(pdf!.getAttribute("href")).toBe("/api/v1/portal/statements/7");
  });

  it("leads to the quote an email carried, and opens its PDF in the browser's viewer", async () => {
    const w = await open({ "GET /portal/emails/38": quote }, "/emails/38");
    expect(head(w)[4]).toEqual(["Link", "Its button works from the email itself, not here. Open QUO-2026-0090"]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/quotes/QUO-2026-0090");
    const [button, pdf] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(button!.hasAttribute("href")).toBe(false);
    expect(pdf!.getAttribute("href")).toBe("/api/v1/portal/quotes/QUO-2026-0090/pdf");
  });

  it("leads to neither the quote nor its PDF for a person whose role does not see quotes", async () => {
    usePortalSessionStore().me = jamie;
    const w = await open({ "GET /portal/emails/38": quote }, "/emails/38");
    expect(head(w)[4]).toEqual(["Link", "Its button works from the email itself, not here."]);
    expect(w.find(".bc-mail-head a").exists()).toBe(false);
    const [, pdf] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(pdf!.hasAttribute("href")).toBe(false);
  });

  it("leads nowhere from an email whose invoice is void, and dates an email not sent yet when it was written", async () => {
    const w = await open({
      "GET /portal/emails/37": { ...invoice, invoice: null, sent_at: null },
    });
    expect(head(w).slice(3)).toEqual([
      ["Date", "Thu, Dec 3, 2026, 3:21 PM"],
      ["Link", "Its button works from the email itself, not here."],
    ]);
    expect(w.find(".bc-mail-head a").exists()).toBe(false);
    const [, pdf] = [...(await load(w)).contentDocument!.querySelectorAll("a")];
    expect(pdf!.hasAttribute("href")).toBe(false);
  });

  it("says nothing of a link for an email that kept all it said, and names an address alone", async () => {
    const w = await open({ "GET /portal/emails/37": { ...invoice, hidden: false, from_name: "" } });
    expect(head(w).map(([said]) => said)).toEqual(["From", "To", "Subject", "Date"]);
    expect(head(w)[0]).toEqual(["From", "billing@fjord.example"]);
  });

  it("says why an email cannot be shown", async () => {
    const w = await open({
      "GET /portal/emails/37": () => json({ error: "There is no email 37.", code: "not_found" }, 404),
    });
    expect(w.get(".alert-danger").text()).toBe("There is no email 37.");
    expect(w.find("iframe").exists()).toBe(false);
  });
});
