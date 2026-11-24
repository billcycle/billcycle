// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { ComingMessage, Message } from "@/features/emails/api";
import EmailMessageView from "@/features/emails/EmailMessageView.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["requestAnimationFrame", "cancelAnimationFrame"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// The invoice Harbor & Pine Dental were sent on Nov 18, as BillCycle writes it again: its button leads nowhere.
const HTML =
  '<!DOCTYPE html><html><body><h1>New invoice from Fjord Works</h1><a href="#">View invoice</a>' +
  '<a href="https://fjord.example">fjord.example</a></body></html>';
const invoice: Message = {
  id: 8,
  template: "invoice",
  status: "sent",
  subject: "New invoice: Website redesign",
  from_name: "Fjord Works",
  from_address: "billing@fjord.example",
  to_name: "Dana Fields",
  to_address: "dana@harborpine.example",
  sent_at: new Date(2026, 10, 18, 10, 24).toISOString(),
  created_at: new Date(2026, 10, 18, 10, 23).toISOString(),
  invoice: { number: "INV-2026-0042", status: "due" },
  credit_note: null,
  quote: null,
  statement: null,
  hidden: true,
  html: HTML,
};

async function open(answers: Record<string, unknown>, path = "/emails/8") {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails/:id(\\d+)", name: "admin-email-message", component: EmailMessageView },
      {
        path: "/emails/coming-up/reminders/:number/:day",
        name: "admin-email-coming-reminder",
        component: EmailMessageView,
      },
      { path: "/emails/coming-up/invoices/:id(\\d+)", name: "admin-email-coming-invoice", component: EmailMessageView },
      { path: "/invoices/:number", name: "admin-invoice", component: { template: "<p>invoice</p>" } },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: { template: "<p>note</p>" } },
      {
        path: "/emails/coming-up/runs/:id(\\d+)/:day",
        name: "admin-email-coming-run",
        component: EmailMessageView,
      },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: { template: "<p>draft</p>" } },
      { path: "/subscriptions/:id", name: "admin-subscription", component: { template: "<p>subscription</p>" } },
      { path: "/emails/coming-up/quotes/:number", name: "admin-email-coming-quote", component: EmailMessageView },
      { path: "/quotes/:number", name: "admin-quote", component: { template: "<p>quote</p>" } },
    ],
  });
  await router.push(path);
  wrapper = mount(EmailMessageView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// head is the mail app's head as it reads, as pairs of what is said and what it says.
const head = (w: VueWrapper) =>
  w
    .findAll(".bc-mail-head dt")
    .map((dt) => [dt.text(), (dt.element.nextElementSibling as HTMLElement).textContent!.trim()]);
const frame = (w: VueWrapper) => w.get<HTMLIFrameElement>("iframe");

// load writes into the frame what the browser would from srcdoc, which jsdom does not, measures it as tall, and says
// it has loaded.
async function load(w: VueWrapper, tall: number): Promise<HTMLIFrameElement> {
  const el = frame(w).element;
  const doc = el.contentDocument!;
  doc.open();
  doc.write(el.srcdoc);
  doc.close();
  vi.spyOn(doc.documentElement, "getBoundingClientRect").mockReturnValue({ height: tall } as DOMRect);
  await frame(w).trigger("load");
  return el;
}

describe("See the message", () => {
  it("heads the message as a mail app does, over the email as it was sent", async () => {
    const w = await open({ "GET /admin/emails/8/message": invoice });
    expect(asked(fetchMock)).toEqual(["GET /admin/emails/8/message"]);
    expect(head(w)).toEqual([
      ["From", "Fjord Works <billing@fjord.example>"],
      ["To", "Dana Fields <dana@harborpine.example>"],
      ["Subject", "New invoice: Website redesign"],
      ["Date", "Wed, Nov 18, 2026, 10:24 AM"],
      ["Link", "Not kept, so its button leads nowhere here. Open INV-2026-0042"],
    ]);
    expect(w.get(".bc-mail-head .subj").text()).toBe("New invoice: Website redesign");
    expect(w.find(".bc-mail-head .bc-badge").exists()).toBe(false);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/invoices/INV-2026-0042");
    expect(useTitleStore().own).toBe("New invoice: Website redesign");

    // Always light, and nothing in it runs.
    expect(w.get(".bc-mail-body").attributes("data-bs-theme")).toBe("light");
    expect(frame(w).attributes("sandbox")).toBe("allow-same-origin allow-popups allow-popups-to-escape-sandbox");
    expect(frame(w).attributes("title")).toBe("New invoice: Website redesign");
    expect(frame(w).element.srcdoc).toBe(HTML);
  });

  it("takes out the links that lead nowhere once the frame has loaded, and fits the frame to the message", async () => {
    const w = await open({ "GET /admin/emails/8/message": invoice });
    expect(frame(w).attributes("style")).toBeUndefined();
    const el = await load(w, 812.4);
    const links = [...el.contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["View invoice", null],
      ["fjord.example", "https://fjord.example"],
    ]);
    expect(frame(w).attributes("style")).toBe("height: 813px;");

    // A narrower window makes it longer, and the frame is measured again once the window has settled.
    vi.spyOn(el.contentDocument!.documentElement, "getBoundingClientRect").mockReturnValue({ height: 1040 } as DOMRect);
    window.dispatchEvent(new Event("resize"));
    window.dispatchEvent(new Event("resize"));
    await flushPromises();
    expect(frame(w).attributes("style")).toBe("height: 813px;");
    vi.advanceTimersToNextFrame();
    await flushPromises();
    expect(frame(w).attributes("style")).toBe("height: 1040px;");
  });

  it("points the file the email carried at its invoice's PDF, in a tab of its own", async () => {
    const carried =
      '<!DOCTYPE html><html><body><a href="#">View invoice</a><p><a href="#" data-attachment>INV-2026-0042.pdf</a>' +
      " · PDF, 1 page</p></body></html>";
    let w = await open({ "GET /admin/emails/8/message": { ...invoice, html: carried } });
    let links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(
      links.map((a) => [a.textContent, a.getAttribute("href"), a.getAttribute("target"), a.getAttribute("rel")]),
    ).toEqual([
      ["View invoice", null, null, null],
      ["INV-2026-0042.pdf", "/api/v1/admin/invoices/INV-2026-0042/pdf", "_blank", "noopener"],
    ]);
    w.unmount();

    // Without its invoice, the file's link leads nowhere, as the rest.
    w = await open({ "GET /admin/emails/8/message": { ...invoice, invoice: null, html: carried } });
    links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => a.getAttribute("href"))).toEqual([null, null]);
  });

  it("leads a credit note's email to the credit note, and points the file it carried at the note's PDF", async () => {
    const carried =
      '<!DOCTYPE html><html><body><a href="#">View credit note</a><p><a href="#" data-attachment>CN-2026-0007.pdf</a>' +
      " · PDF, 1 page</p></body></html>";
    const note: Message = {
      ...invoice,
      template: "credit_note",
      subject: "Credit note CN-2026-0007",
      invoice: null,
      credit_note: { number: "CN-2026-0007" },
      html: carried,
    };
    const w = await open({ "GET /admin/emails/8/message": note });
    expect(head(w).at(-1)).toEqual(["Link", "Not kept, so its button leads nowhere here. Open CN-2026-0007"]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/credit-notes/CN-2026-0007");
    const links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href"), a.getAttribute("target")])).toEqual([
      ["View credit note", null, null],
      ["CN-2026-0007.pdf", "/api/v1/admin/credit-notes/CN-2026-0007/pdf", "_blank"],
    ]);
  });

  it("points the statement an email carried at its PDF as it was sent", async () => {
    const carried =
      '<!DOCTYPE html><html><body><h1>Your statement from Fjord Works</h1><p><a href="#" data-attachment>' +
      "Statement-HP-2026-12.pdf</a> · PDF, 1 page</p></body></html>";
    const statement: Message = {
      ...invoice,
      template: "statement",
      subject: "Your statement, December 8, 2026",
      invoice: null,
      statement: { id: 7, customer: "harbor-pine-dental" },
      hidden: false,
      html: carried,
    };
    const w = await open({ "GET /admin/emails/8/message": statement });
    expect(head(w).at(-1)).toEqual(["Date", "Wed, Nov 18, 2026, 10:24 AM"]);
    const links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href"), a.getAttribute("target")])).toEqual([
      ["Statement-HP-2026-12.pdf", "/api/v1/admin/customers/harbor-pine-dental/statements/7", "_blank"],
    ]);
  });

  it("leads a quote's email to the quote, and points the file it carried at the quote's PDF", async () => {
    const carried =
      '<!DOCTYPE html><html><body><a href="#">Review quote</a><p><a href="#" data-attachment>QUO-2026-0090.pdf</a>' +
      " · PDF, 2 pages</p></body></html>";
    const quote: Message = {
      ...invoice,
      template: "quote",
      subject: "Quote QUO-2026-0090 from Fjord Works",
      invoice: null,
      quote: { number: "QUO-2026-0090" },
      html: carried,
    };
    const w = await open({ "GET /admin/emails/8/message": quote });
    expect(head(w).at(-1)).toEqual(["Link", "Not kept, so its button leads nowhere here. Open QUO-2026-0090"]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/quotes/QUO-2026-0090");
    const links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href"), a.getAttribute("target")])).toEqual([
      ["Review quote", null, null],
      ["QUO-2026-0090.pdf", "/api/v1/admin/quotes/QUO-2026-0090/pdf", "_blank"],
    ]);
  });

  it("is from whoever and to wherever by the address alone, dated when it was queued until it is sent", async () => {
    const queued: Message = {
      ...invoice,
      status: "queued",
      from_name: "",
      to_name: "",
      sent_at: null,
      created_at: new Date(2027, 0, 4, 17, 5).toISOString(),
    };
    const w = await open({ "GET /admin/emails/8/message": queued });
    expect(head(w).slice(0, 4)).toEqual([
      ["From", "billing@fjord.example"],
      ["To", "dana@harborpine.example"],
      ["Subject", "New invoice: Website redesign"],
      ["Date", "Mon, Jan 4, 2027, 5:05 PM"],
    ]);
  });

  it("says nothing of links for an email that had none, and no invoice for one that carried none", async () => {
    const w = await open({
      "GET /admin/emails/8/message": { ...invoice, template: "test", hidden: false, invoice: null },
    });
    expect(head(w).map(([said]) => said)).toEqual(["From", "To", "Subject", "Date"]);
    wrapper!.unmount();

    const reset = await open({
      "GET /admin/emails/8/message": { ...invoice, template: "password_reset", invoice: null },
    });
    expect(head(reset).at(-1)).toEqual(["Link", "Not kept, so its button leads nowhere here."]);
    expect(reset.find(".bc-mail-head a").exists()).toBe(false);
  });

  it("says when the message cannot be shown", async () => {
    const w = await open({
      "GET /admin/emails/8/message": () =>
        json(
          {
            error: "What email 8 said was not kept: it was sent before BillCycle kept what emails say.",
            code: "not_found",
          },
          404,
        ),
    });
    expect(w.get(".alert-danger").text()).toBe(
      "What email 8 said was not kept: it was sent before BillCycle kept what emails say.",
    );
    expect(w.find(".bc-mail-head").exists()).toBe(false);
    expect(w.find("iframe").exists()).toBe(false);
    expect(useTitleStore().own).toBe("");
  });

  it("stops measuring once it is left", async () => {
    const w = await open({ "GET /admin/emails/8/message": invoice });
    const el = await load(w, 600);
    const measure = vi.spyOn(el.contentDocument!.documentElement, "getBoundingClientRect");
    measure.mockClear();
    window.dispatchEvent(new Event("resize"));
    w.unmount();
    wrapper = null;
    vi.advanceTimersToNextFrame();
    window.dispatchEvent(new Event("resize"));
    vi.advanceTimersToNextFrame();
    expect(measure).not.toHaveBeenCalled();
  });
});

describe("A reminder coming, opened", () => {
  // The reminder the daily reminders will send on Saturday, three days before INV-2026-0042 is due, at 7:00 AM where the
  // business is, to the first of the two addresses its invoices go to.
  const reminder: ComingMessage = {
    template: "reminder",
    subject: "Payment reminder: due in 3 days",
    from_name: "Fjord Works",
    from_address: "billing@fjord.example",
    to_name: "Dana Fields",
    to_address: "dana@harborpine.example",
    addresses: 2,
    send_at: "2026-12-12T12:00:00Z",
    local: "2026-12-12T07:00",
    invoice: { number: "INV-2026-0042", status: "due" },
    draft: null,
    run: null,
    quote: null,
    html: '<!DOCTYPE html><html><body><h1>Payment reminder</h1><a href="#">View invoice</a></body></html>',
  };
  const SATURDAY = "GET /admin/emails/coming-up/reminders/INV-2026-0042/2026-12-12";

  it("heads it as it will be sent, dated and badged as it goes where the business is, its link made then", async () => {
    const w = await open({ [SATURDAY]: reminder }, "/emails/coming-up/reminders/INV-2026-0042/2026-12-12");
    expect(asked(fetchMock)).toEqual([SATURDAY]);
    expect(head(w)).toEqual([
      ["From", "Fjord Works <billing@fjord.example>"],
      ["To", "Dana Fields <dana@harborpine.example>"],
      ["Subject", "Payment reminder: due in 3 days"],
      ["Date", "Sat, Dec 12, 2026, 7:00 AM Scheduled"],
      [
        "Link",
        "Made when it goes, one for each of the 2 addresses it goes to, so its button leads nowhere here. Open " +
          "INV-2026-0042",
      ],
    ]);
    expect(w.get(".bc-mail-head .bc-badge").attributes("data-tone")).toBe("accent");
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/invoices/INV-2026-0042");
    expect(useTitleStore().own).toBe("Payment reminder: due in 3 days");
    expect(frame(w).element.srcdoc).toBe(reminder.html);
    const links = [...(await load(w, 640)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([["View invoice", null]]);
  });

  it("points the file an overdue email will carry at the invoice's PDF", async () => {
    const overdue: ComingMessage = {
      ...reminder,
      template: "overdue",
      subject: "Overdue: INV-2026-0042",
      addresses: 1,
      send_at: "2027-01-05T12:00:00Z",
      local: "2027-01-05T07:00",
      html:
        '<!DOCTYPE html><html><body><a href="#">View invoice</a><p><a href="#" data-attachment>INV-2026-0042.pdf</a>' +
        " · PDF, 1 page</p></body></html>",
    };
    const w = await open(
      { "GET /admin/emails/coming-up/reminders/INV-2026-0042/2027-01-05": overdue },
      "/emails/coming-up/reminders/INV-2026-0042/2027-01-05",
    );
    expect(head(w).slice(3)).toEqual([
      ["Date", "Tue, Jan 5, 2027, 7:00 AM Scheduled"],
      ["Link", "Made when it goes, so its button leads nowhere here. Open INV-2026-0042"],
    ]);
    const links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["View invoice", null],
      ["INV-2026-0042.pdf", "/api/v1/admin/invoices/INV-2026-0042/pdf"],
    ]);
  });

  it("says when the reminder is no longer coming", async () => {
    const w = await open(
      {
        [SATURDAY]: () =>
          json({ error: "No reminder of INV-2026-0042 goes out on December 12, 2026.", code: "not_found" }, 404),
      },
      "/emails/coming-up/reminders/INV-2026-0042/2026-12-12",
    );
    expect(w.get(".alert-danger").text()).toBe("No reminder of INV-2026-0042 goes out on December 12, 2026.");
    expect(w.find(".bc-mail-head").exists()).toBe(false);
    expect(w.find("iframe").exists()).toBe(false);
  });
});

describe("A scheduled invoice coming, opened", () => {
  // The redesign for Kestrel Law, scheduled to go on Thursday at 8:00 AM where the business is, to the firm's own
  // address, with its PDF: it would take INV-2026-0043 if it went now, and its email says so.
  const scheduled: ComingMessage = {
    template: "invoice",
    subject: "Invoice INV-2026-0043 from Fjord Works",
    from_name: "Fjord Works",
    from_address: "billing@fjord.example",
    to_name: "Dr. Nora Fields",
    to_address: "kestrel-law@example.com",
    addresses: 1,
    send_at: "2026-12-10T13:00:00Z",
    local: "2026-12-10T08:00",
    invoice: null,
    draft: { id: 7, number: "INV-2026-0043" },
    run: null,
    quote: null,
    html:
      '<!DOCTYPE html><html><body><a href="#">View invoice</a><p><a href="#" data-attachment>' +
      "INV-2026-0043 Kestrel Law.pdf</a> · PDF, 1 page</p></body></html>",
  };
  const THURSDAY = { "GET /admin/emails/coming-up/invoices/7": scheduled };

  it("says the number it would take, and leads to its draft for a role that may change it", async () => {
    useAdminSessionStore().me = { ...sam, permissions: [...sam.permissions, "records.read", "documents.write"] };
    const w = await open(THURSDAY, "/emails/coming-up/invoices/7");
    expect(asked(fetchMock)).toEqual(["GET /admin/emails/coming-up/invoices/7"]);
    expect(head(w)).toEqual([
      ["From", "Fjord Works <billing@fjord.example>"],
      ["To", "Dr. Nora Fields <kestrel-law@example.com>"],
      ["Subject", "Invoice INV-2026-0043 from Fjord Works"],
      ["Date", "Thu, Dec 10, 2026, 8:00 AM Scheduled"],
      ["Number", "It takes the next number when it goes: INV-2026-0043, unless another invoice is sent first."],
      ["Link", "Made when it goes, so its button leads nowhere here. Open the draft"],
    ]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/invoices/drafts/7");
    expect(useTitleStore().own).toBe("Invoice INV-2026-0043 from Fjord Works");

    // Its PDF is drawn only when it goes, so the file leads nowhere either.
    const links = [...(await load(w, 600)).contentDocument!.querySelectorAll("a")];
    expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual([
      ["View invoice", null],
      ["INV-2026-0043 Kestrel Law.pdf", null],
    ]);
  });

  it("leads nowhere for a role that may not change a draft", async () => {
    useAdminSessionStore().me = { ...sam, permissions: [...sam.permissions, "records.read"] };
    const w = await open(THURSDAY, "/emails/coming-up/invoices/7");
    expect(head(w).at(-1)).toEqual(["Link", "Made when it goes, so its button leads nowhere here."]);
    expect(w.find(".bc-mail-head a").exists()).toBe(false);
  });
});

describe("A subscription's run coming, opened", () => {
  // Managed IT for Kestrel Law, whose run on Tuesday at 6:00 AM where the business is emails its invoice: it would take
  // INV-2026-0044 if it went now, and its email says so.
  const run: ComingMessage = {
    template: "invoice",
    subject: "Your December invoice",
    from_name: "Fjord Works",
    from_address: "billing@fjord.example",
    to_name: "Dr. Nora Fields",
    to_address: "kestrel-law@example.com",
    addresses: 2,
    send_at: "2026-12-15T11:00:00Z",
    local: "2026-12-15T06:00",
    invoice: null,
    draft: null,
    run: { id: 5, name: "Managed IT", number: "INV-2026-0044" },
    quote: null,
    html: '<!DOCTYPE html><html><body><a href="#">View invoice</a></body></html>',
  };
  const TUESDAY = { "GET /admin/emails/coming-up/runs/5/2026-12-15": run };

  it("says the number its invoice would take, and leads to its subscription for a role that may read it", async () => {
    useAdminSessionStore().me = { ...sam, permissions: [...sam.permissions, "records.read", "customers.read"] };
    const w = await open(TUESDAY, "/emails/coming-up/runs/5/2026-12-15");
    expect(asked(fetchMock)).toEqual(["GET /admin/emails/coming-up/runs/5/2026-12-15"]);
    expect(head(w)).toEqual([
      ["From", "Fjord Works <billing@fjord.example>"],
      ["To", "Dr. Nora Fields <kestrel-law@example.com>"],
      ["Subject", "Your December invoice"],
      ["Date", "Tue, Dec 15, 2026, 6:00 AM Scheduled"],
      ["Number", "It takes the next number when it goes: INV-2026-0044, unless another invoice is sent first."],
      [
        "Link",
        "Made when it goes, one for each of the 2 addresses it goes to, so its button leads nowhere here. " +
          "Open the subscription",
      ],
    ]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/subscriptions/5");
  });

  it("leads nowhere for a role that may not read subscriptions", async () => {
    useAdminSessionStore().me = { ...sam, permissions: ["records.read"] };
    const w = await open(TUESDAY, "/emails/coming-up/runs/5/2026-12-15");
    expect(w.find(".bc-mail-head a").exists()).toBe(false);
  });
});

describe("A quote's reminder coming, opened", () => {
  // The reminder the morning's pass will send on December 23, a week before QUO-2026-0090 runs out, at 7:00 AM where the
  // business is, to the first of the three addresses the quote was sent to.
  const reminder: ComingMessage = {
    template: "quote_reminder",
    subject: "A reminder: quote QUO-2026-0090 is valid until Dec 30",
    from_name: "Fjord Works",
    from_address: "billing@fjord.example",
    to_name: "Dana Whitlock",
    to_address: "office@harborpine.example",
    addresses: 3,
    send_at: "2026-12-23T12:00:00Z",
    local: "2026-12-23T07:00",
    invoice: null,
    draft: null,
    run: null,
    quote: { number: "QUO-2026-0090" },
    html: '<!DOCTYPE html><html><body><h1>A reminder</h1><a href="#">Review quote</a></body></html>',
  };
  const COMING = "GET /admin/emails/coming-up/quotes/QUO-2026-0090";

  it("heads it as it will be sent, badged Scheduled, and leads to its quote", async () => {
    const w = await open({ [COMING]: reminder }, "/emails/coming-up/quotes/QUO-2026-0090");
    expect(asked(fetchMock)).toEqual([COMING]);
    expect(head(w).slice(3)).toEqual([
      ["Date", "Wed, Dec 23, 2026, 7:00 AM Scheduled"],
      [
        "Link",
        "Made when it goes, one for each of the 3 addresses it goes to, so its button leads nowhere here. Open " +
          "QUO-2026-0090",
      ],
    ]);
    expect(w.get(".bc-mail-head a").attributes("href")).toBe("/quotes/QUO-2026-0090");
  });
});
