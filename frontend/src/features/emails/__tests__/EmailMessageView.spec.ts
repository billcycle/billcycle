// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Message } from "@/features/emails/api";
import EmailMessageView from "@/features/emails/EmailMessageView.vue";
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
  hidden: true,
  html: HTML,
};

async function open(answers: Record<string, unknown>, path = "/emails/8") {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails/:id(\\d+)", name: "admin-email-message", component: EmailMessageView },
      { path: "/invoices/:number", name: "admin-invoice", component: { template: "<p>invoice</p>" } },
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
