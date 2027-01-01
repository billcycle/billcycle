// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { dana, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { OtherPerson, PortalEmails, Sending } from "@/features/portal-emails/api";
import PortalEmailsView from "@/features/portal-emails/PortalEmailsView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

// The page says when each email went as a person does, on a clock the tests keep: today is the drawing's, December 9,
// 2026, at 10:20 AM.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 9, 10, 20));
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const at = (month: number, day: number, hour: number, minute: number) =>
  new Date(2026, month, day, hour, minute).toISOString();

// What Harbor & Pine Dental were sent, as the drawing lists it: the sign-in link Dana asked for this morning, and an
// invoice that went to three addresses, one of which would not take it.
const signIn: Sending = {
  id: 41,
  template: "signin_link",
  subject: "Your sign-in link",
  at: at(11, 9, 9, 1),
  to: ["office@harborpine.example"],
  status: "sent",
};
const invoice: Sending = {
  id: 37,
  template: "invoice",
  subject: "New invoice: Patient portal integration, November",
  at: at(11, 3, 15, 22),
  to: ["office@harborpine.example", "jamie@colebooks.example", "frontdesk@harborpine.example"],
  status: "failed",
};
const reminder: Sending = {
  id: 52,
  template: "reminder",
  subject: "A reminder: INV-2026-0406 is due Dec 18",
  at: at(11, 9, 10, 19),
  to: ["office@harborpine.example", "jamie@colebooks.example"],
  status: "queued",
};

// everyoneElse is Harbor & Pine Dental's other people as the drawing has them, for Dana, its account owner: Dr. Nora
// Fields, who gets quotes; Jamie Cole, who gets invoices, receipts and reminders; and the front desk, which gets
// invoices.
const everyoneElse: OtherPerson[] = [
  {
    name: "Dr. Nora Fields",
    email: "nora@harborpine.example",
    invoices: false,
    receipts: false,
    quotes: true,
    reminders: false,
  },
  {
    name: "Jamie Cole",
    email: "jamie.cole@bookkeeping.example",
    invoices: true,
    receipts: true,
    quotes: false,
    reminders: true,
  },
  {
    name: "Front desk",
    email: "frontdesk@harborpine.example",
    invoices: true,
    receipts: false,
    quotes: false,
    reminders: false,
  },
];

// onlyOffice is Dana's address the only one invoices go to, so their switch stays on, with autopay emailing her three
// days before each charge and when one fails, as the drawing's Settings has it.
const onlyOffice: PortalEmails = {
  email: "office@harborpine.example",
  invoices: true,
  only: true,
  quotes: true,
  receipts: true,
  reminders: true,
  autopay_before: 3,
  autopay_failed: true,
  code_minutes: 30,
  sent: [signIn, invoice],
  others: everyoneElse,
};
const withOthers: PortalEmails = { ...onlyOffice, only: false };

const Page = { template: "<p>page</p>" };

// open shows Emails, for Dana, the server answering as answers say and the page read as page is.
async function open(
  page: PortalEmails = onlyOffice,
  answers: Answers = {},
): Promise<{ w: VueWrapper; router: Router }> {
  usePortalSessionStore().me = dana;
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
  answer(fetchMock, { "GET /portal/emails": page, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/emails", name: "portal-emails", component: PortalEmailsView },
      { path: "/emails/:id(\\d+)", name: "portal-email", component: Page },
      { path: "/people", name: "portal-people", component: Page },
    ],
  });
  await router.push("/emails");
  wrapper = mount(PortalEmailsView, { global: { plugins: [router] } });
  await flushPromises();
  return { w: wrapper, router };
}

// kinds is What you get as it reads: each kind's title and what it says, whether it is on, and whether it can be turned.
const kinds = (w: VueWrapper) =>
  w.findAll(".col-lg-7 .list-group-item").map((li) => {
    const box = li.get<HTMLInputElement>("input[role=switch]");
    return [li.get(".fw-semibold").text(), li.get(".small").text(), box.element.checked, !box.element.disabled];
  });
const rows = (w: VueWrapper) => w.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);
const box = (w: VueWrapper, key: string) => w.get<HTMLInputElement>(`[data-testid=${key}] input`);

describe("Emails", () => {
  it("shows what Dana gets, invoices kept on while hers is the only address, and what was sent, the newest first", async () => {
    const { w } = await open();
    expect(w.get("h1").text()).toBe("Emails");
    expect(w.get(".bc-head .bc-sub").text()).toBe("What you get by email, and what has been sent.");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "What you get",
      "Everyone else",
      "Sent to Harbor & Pine Dental",
    ]);
    expect(w.findAll(".card-header .bc-sub").map((p) => p.text())).toEqual([
      "Sent to office@harborpine.example.",
      "The last 10. Open one to see it as it was sent.",
    ]);
    expect(w.find(".row.g-4 > .col-lg-7 .card").exists()).toBe(true);
    expect(kinds(w)).toEqual([
      [
        "Invoices",
        "Each new invoice, with a link to view it. Always sent while no other address gets them.",
        true,
        false,
      ],
      ["Receipts", "When a payment goes through, or a bank payment clears.", true, true],
      ["Quotes", "Each new quote, with a link to review it.", true, true],
      ["Reminders", "A few days before an invoice is due, and when it is overdue.", true, true],
      [
        "Autopay",
        "Three days before each charge, and if a charge fails. Always sent to the account owner.",
        true,
        false,
      ],
      [
        "Support codes",
        "When you ask Fjord Works to turn on autopay for you: a 6-digit code to read back, good for 30 minutes. " +
          "Always sent to the account owner.",
        true,
        false,
      ],
      ["Sign-in links", "When you ask for one. Always sent.", true, false],
    ]);
    expect(w.findAll("input[role=switch]").map((i) => i.attributes("aria-label"))).toEqual([
      "Invoices",
      "Receipts",
      "Quotes",
      "Reminders",
      "Autopay",
      "Support codes",
      "Sign-in links",
    ]);

    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["Sent", "Email", "To", "Status"]);
    expect(rows(w)).toEqual([
      ["Today, 9:01 AM", "Your sign-in link", "office@harborpine.example", "Sent"],
      [
        "Dec 3, 3:22 PM",
        "New invoice: Patient portal integration, November",
        "office@harborpine.example and 2 others",
        "Not delivered",
      ],
    ]);
    expect(w.findAll("tbody a").map((a) => a.attributes("href"))).toEqual(["/emails/41", "/emails/37"]);
    expect(w.findAll("tbody .bc-badge").map((b) => b.attributes("data-tone"))).toEqual(["ok", "danger"]);
    // On a phone, only when and what are left.
    expect(w.findAll("thead th").map((th) => th.classes().includes("d-none"))).toEqual([false, false, true, true]);
  });

  it("names one other address in the singular, and an email still going as Sending", async () => {
    const { w } = await open({ ...onlyOffice, sent: [reminder] });
    expect(rows(w)).toEqual([
      [
        "Today, 10:19 AM",
        "A reminder: INV-2026-0406 is due Dec 18",
        "office@harborpine.example and 1 other",
        "Sending",
      ],
    ]);
    expect(w.get("tbody .bc-badge").attributes("data-tone")).toBe("accent");
  });

  it("says when nothing has been sent yet", async () => {
    const { w } = await open({ ...onlyOffice, sent: [] });
    expect(rows(w)).toEqual([["Nothing has been sent to Harbor & Pine Dental yet."]]);
  });

  it("opens an email from anywhere on its row, and leaves a click on its link to the link", async () => {
    const { w, router } = await open();
    await w.findAll("tbody tr")[1]!.get("td").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/emails/37");
    await router.push("/emails");
    const push = vi.spyOn(router, "push");
    await w.get("tbody a").trigger("click");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("turns reminders off and on, showing the page the server answers with", async () => {
    const { w } = await open(onlyOffice, {
      "PUT /portal/emails/reminders": { ...onlyOffice, reminders: false },
    });
    await box(w, "reminders").setValue(false);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/reminders")).toEqual({ on: false });
    expect(box(w, "reminders").element.checked).toBe(false);
    expect(toasts()).toEqual([]);

    answer(fetchMock, { "PUT /portal/emails/reminders": onlyOffice });
    await box(w, "reminders").setValue(true);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/reminders")).toEqual({ on: true });
    expect(box(w, "reminders").element.checked).toBe(true);
  });

  it("stops new quotes coming to Dana, and starts them again", async () => {
    const { w } = await open(onlyOffice, {
      "PUT /portal/emails/quotes": { ...onlyOffice, quotes: false },
    });
    await box(w, "quotes").setValue(false);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/quotes")).toEqual({ on: false });
    expect(box(w, "quotes").element.checked).toBe(false);

    answer(fetchMock, { "PUT /portal/emails/quotes": onlyOffice });
    await box(w, "quotes").setValue(true);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/quotes")).toEqual({ on: true });
    expect(box(w, "quotes").element.checked).toBe(true);
  });

  it("stops receipts coming to Dana, and starts them again", async () => {
    const { w } = await open(onlyOffice, {
      "PUT /portal/emails/receipts": { ...onlyOffice, receipts: false },
    });
    await box(w, "receipts").setValue(false);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/receipts")).toEqual({ on: false });
    expect(box(w, "receipts").element.checked).toBe(false);

    answer(fetchMock, { "PUT /portal/emails/receipts": onlyOffice });
    await box(w, "receipts").setValue(true);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/receipts")).toEqual({ on: true });
    expect(box(w, "receipts").element.checked).toBe(true);
  });

  it.each([
    [1, true, "A day before each charge, and if a charge fails."],
    [7, false, "A week before each charge."],
    [5, false, "5 days before each charge."],
    [0, true, "If a charge fails."],
    [0, false, "When it is turned on or changed."],
  ])(
    "says autopay emails %i days before a charge, and when one fails %s, as Settings has it",
    async (n, failed, said) => {
      const { w } = await open({ ...onlyOffice, autopay_before: n, autopay_failed: failed });
      expect(w.get("[data-testid=autopay] .small").text()).toBe(`${said} Always sent to the account owner.`);
    },
  );

  it("says who a support code is asked of before the business has a name", async () => {
    const { w } = await open({ ...onlyOffice, code_minutes: 15 });
    useBusinessStore().facts = null;
    await flushPromises();
    expect(w.get("[data-testid=codes] .small").text()).toBe(
      "When you ask for autopay to be turned on for you: a 6-digit code to read back, good for 15 minutes. " +
        "Always sent to the account owner.",
    );
  });

  it("stops invoices coming to Dana once another address gets them, and starts them again", async () => {
    const { w } = await open(withOthers, {
      "PUT /portal/emails/invoices": { ...withOthers, invoices: false },
    });
    expect(kinds(w)[0]).toEqual(["Invoices", "Each new invoice, with a link to view it.", true, true]);
    await box(w, "invoices").setValue(false);
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/emails/invoices")).toEqual({ on: false });
    expect(kinds(w)[0]).toEqual(["Invoices", "Each new invoice, with a link to view it.", false, true]);
  });

  it("says each invoice's link pays it while invoices can be paid online", async () => {
    const opening = open(withOthers);
    useBusinessStore().facts!.can_pay = true;
    const { w } = await opening;
    expect(kinds(w)[0]).toEqual(["Invoices", "Each new invoice, with a link to view and pay it.", true, true]);
  });

  it("holds every switch while one is being turned", async () => {
    let finish: (r: Response) => void = () => {};
    const { w } = await open(withOthers, {
      "PUT /portal/emails/reminders": () => new Promise<Response>((resolve) => (finish = resolve)) as never,
    });
    await box(w, "reminders").setValue(false);
    expect(w.findAll<HTMLInputElement>("input[role=switch]").map((i) => i.element.disabled)).toEqual([
      true,
      true,
      true,
      true,
      true,
      true,
      true,
    ]);
    finish(json({ ...withOthers, reminders: false }));
    await flushPromises();
    expect(w.findAll<HTMLInputElement>("input[role=switch]").map((i) => i.element.disabled)).toEqual([
      false,
      false,
      false,
      false,
      true,
      true,
      true,
    ]);
  });

  it("puts a switch back that could not be turned, says why, and reads the page again", async () => {
    const { w } = await open(withOthers, {
      "PUT /portal/emails/invoices": () =>
        json({ error: "Invoices can go to 20 addresses at most.", code: "validation_failed", details: {} }, 422),
    });
    fetchMock.mockClear();
    await box(w, "invoices").setValue(false);
    await flushPromises();
    expect(box(w, "invoices").element.checked).toBe(true);
    expect(toasts()).toEqual([["danger", "Invoices can go to 20 addresses at most."]]);
    expect(asked(fetchMock)).toEqual(["PUT /portal/emails/invoices", "GET /portal/emails"]);
  });

  it("says when the page cannot be read, and reads it again on asking", async () => {
    const { w } = await open(onlyOffice, {
      "GET /portal/emails": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(w.get(".alert-danger").text()).toContain("Something went wrong on the server. Try again in a moment.");
    expect(w.find(".card").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/emails": onlyOffice });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(kinds(w)).toHaveLength(7);
  });

  it("lists what everyone else gets beside it, for an account owner, with Change opening People", async () => {
    const { w, router } = await open();
    const card = w.get("[data-testid=everyone]");
    expect(card.element.parentElement!.className).toBe("col-lg-5");
    expect(
      card
        .findAll(".list-group-item")
        .map((li) => [li.get(".bc-av").text(), li.get(".fw-semibold").text(), li.get(".small").text()]),
    ).toEqual([
      ["NF", "Dr. Nora Fields", "Quotes"],
      ["JC", "Jamie Cole", "Invoices, receipts and reminders"],
      ["FD", "Front desk", "Invoices"],
    ]);
    const change = card.get(".card-header a");
    expect(change.text()).toBe("Change");
    expect(change.classes()).toEqual(expect.arrayContaining(["btn", "btn-outline-secondary", "btn-sm"]));
    await change.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("portal-people");
  });

  it("names somebody known only by their address by it, and says when they get nothing", async () => {
    const { w } = await open({
      ...onlyOffice,
      others: [
        { name: "", email: "ap@harborpine.example", invoices: false, receipts: false, quotes: false, reminders: false },
      ],
    });
    const li = w.get("[data-testid=everyone] .list-group-item");
    expect([li.get(".fw-semibold").text(), li.get(".small").text()]).toEqual(["ap@harborpine.example", "Nothing"]);
  });

  it("says when nobody else gets emails, still with Change", async () => {
    const { w } = await open({ ...onlyOffice, others: [] });
    const card = w.get("[data-testid=everyone]");
    expect(card.find(".list-group").exists()).toBe(false);
    expect(card.get(".card-body").text()).toBe("Nobody else at Harbor & Pine Dental gets emails yet.");
    expect(card.get(".card-header a").text()).toBe("Change");
  });

  it("leaves Everyone else out for somebody who does not manage the account", async () => {
    const { w } = await open({ ...onlyOffice, others: null });
    expect(w.find("[data-testid=everyone]").exists()).toBe(false);
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual(["What you get", "Sent to Harbor & Pine Dental"]);
    expect(w.find(".row.g-4 > .col-lg-7 .card").exists()).toBe(true);
  });

  it("keeps the switches off for staff viewing the portal as the contact sees it, and the emails to open", async () => {
    const { w } = await open();
    expect(w.get("fieldset").attributes("disabled")).toBeUndefined();
    usePortalSessionStore().me = viewed;
    await flushPromises();
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(w.get("fieldset").findAll("input[role=switch]")).toHaveLength(kinds(w).length);
    expect(w.find("fieldset table").exists()).toBe(false);
    expect(w.findAll("tbody tr").length).toBeGreaterThan(0);
  });
});
