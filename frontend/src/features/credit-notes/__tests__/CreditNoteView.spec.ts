// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import type { CreditNote, HistoryEntry } from "@/features/credit-notes/api";
import RefundNoteModal from "@/features/credit-notes/components/RefundNoteModal.vue";
import VoidNoteModal from "@/features/credit-notes/components/VoidNoteModal.vue";
import CreditNoteView from "@/features/credit-notes/CreditNoteView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { check, creditNote, mastercard, refunded, used, vermont, woodstock } from "./creditNotes";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today.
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

// The roles, by what they may do with a credit note: Billing sends it again and applies credit, and a viewer reads it.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "invoices.void", "invoices.send", "payments.record"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
// An admin may refund too, as the drawing's does.
const admin: Staff = { ...biller, role: "admin", permissions: [...biller.permissions, "payments.refund"] };

// at is a moment of 2026 in the tests' own time zone, as the API writes one, so that the page says it as written.
const at = (month: number, day: number, hour: number, minute: number): string =>
  new Date(2026, month - 1, day, hour, minute).toISOString();

// kept is the drawing's CN-2026-0007, issued by Sam Ortiz at 2:29 PM and emailed a minute later.
const kept = (over: Partial<CreditNote> = {}): CreditNote => {
  const n = creditNote(over);
  return {
    ...n,
    history: over.history ?? [
      { ...n.history[0]!, occurred_at: at(12, 2, 14, 30) },
      { ...n.history[1]!, occurred_at: at(12, 2, 14, 29) },
    ],
  };
};

// applied is the drawing's CN-2026-0001, issued and emailed on Feb 10, and applied in full to INV-2026-0068 as that
// invoice was sent, on March 1 at 6:00 AM.
const applied = (over: Partial<CreditNote> = {}): CreditNote =>
  creditNote({
    ...used,
    next: null,
    use_on: null,
    history: [
      entry("credit_notes.applied", "system", "BillCycle", at(3, 1, 6, 0), {
        invoice: "INV-2026-0068",
        amount: 22_100,
        how: "sent",
      }),
      entry("credit_notes.emailed", "system", "BillCycle", at(2, 10, 10, 12), {
        to: "office@brightwaterortho.example",
      }),
      entry("credit_notes.issued", "staff", "Sam Ortiz", at(2, 10, 10, 11), { amount: 22_100, currency: "USD" }),
    ],
    ...over,
  });

// refundedNote is the drawing's CN-2026-0006, issued on October 12 and all of it refunded to Willow Creek Vineyard's
// Mastercard on November 27, which Stripe confirmed three minutes later.
const refundedNote = (over: Partial<CreditNote> = {}): CreditNote =>
  creditNote({
    ...refunded,
    next: null,
    use_on: null,
    history: [
      entry("credit_notes.confirmed", "system", "stripe", at(11, 27, 12, 44), {
        provider: "stripe",
        type: "charge.refunded",
      }),
      entry("credit_notes.refunded", "staff", "Sam Ortiz", at(11, 27, 12, 41), {
        amount: 21_000,
        payment: "PAY-2026-0301",
        method: "card",
        card: "mastercard",
        last4: "8812",
        online: true,
      }),
      entry("credit_notes.issued", "staff", "Sam Ortiz", at(10, 12, 9, 5), { amount: 21_000, currency: "USD" }),
    ],
    ...over,
  });

// voided is the drawing's CN-2026-0007 voided on December 8 with all $150.00 of it left.
const voided = (over: Partial<CreditNote> = {}): CreditNote =>
  kept({
    status: "void",
    unused: 0,
    taken_back: 15_000,
    voided_on: "2026-12-08",
    voided_at: at(12, 8, 11, 0),
    voided_by: "Sam Ortiz",
    next: null,
    use_on: null,
    history: [
      entry("credit_notes.voided", "staff", "Sam Ortiz", at(12, 8, 11, 0), { amount: 15_000 }),
      { ...kept().history[0]!, occurred_at: at(12, 2, 14, 30) },
      { ...kept().history[1]!, occurred_at: at(12, 2, 14, 29) },
    ],
    ...over,
  });

function entry(
  action: string,
  kind: HistoryEntry["actor_kind"],
  name: string,
  when: string,
  details: Record<string, unknown>,
): HistoryEntry {
  return { occurred_at: when, actor_kind: kind, actor_name: name, action, details };
}

const Blank = { template: "<p>page</p>" };
async function open(note: CreditNote | (() => Response), me: Staff = biller, answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  const number = typeof note === "function" ? "CN-2026-0099" : note.number;
  answer(fetchMock, { [`GET /admin/credit-notes/${number}`]: note, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/credit-notes/:number", name: "admin-credit-note", component: CreditNoteView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(`/credit-notes/${number}`);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const notice = () => wrapper!.find(".alert");
// said is what the notice says, without its button.
const said = () => notice().get(".flex-grow-1").text();
const lines = () =>
  wrapper!.findAll("[data-test=lines] .bc-row-line").map((l) =>
    l
      .findAll(":scope > span")
      .map((s) => s.text())
      .join(" | "),
  );
const side = () => wrapper!.get("[data-test=side]");
const history = () =>
  wrapper!
    .findAll(".bc-tl li")
    .map((li) => `${li.text().replace(li.get(".when").text(), "")} | ${li.get(".when").text()}`);

describe("A credit note", () => {
  it("shows one kept as credit as drawn: where its credit goes on its own, Apply, the document and its history", async () => {
    await open(kept());
    expect(asked(fetchMock)).toEqual(["GET /admin/credit-notes/CN-2026-0007"]);
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0007 Open");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("accent");
    expect(wrapper!.get(".bc-sub").text()).toBe("Summit Peak HOA · Community website down Nov 12–14");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/summit-peak-hoa");
    const acts = wrapper!.findAll(".bc-acts .btn");
    expect(acts.map((b) => b.text())).toEqual(["Send", "PDF"]);
    expect(acts[1]!.attributes("href")).toBe("/api/v1/admin/credit-notes/CN-2026-0007/pdf");
    expect(acts[1]!.attributes("target")).toBe("_blank");

    expect(notice().classes()).toContain("alert-info");
    expect(said()).toBe(
      "Kept as account credit. $150.00 comes off Summit Peak HOA's next invoice on its own, on Jan 1, 2027, or apply it " +
        "now to INV-2026-0432.",
    );
    expect(notice().get("a").text()).toBe("Apply to INV-2026-0432");
    expect(notice().get("a").attributes("href")).toBe("/invoices/INV-2026-0432?apply=credit");

    const document = wrapper!.get(".col-xl-8 .card");
    expect(document.get("h2").text()).toBe("The credit note");
    expect(document.get(".fw-semibold").text()).toBe("Summit Peak HOA");
    expect(document.get(".small").text()).toBe("Gerald Fitch · board@summitpeak.example");
    expect(document.findAll(".bc-dl dt, .bc-dl dd").map((x) => x.text())).toEqual([
      "Credit note",
      "CN-2026-0007",
      "Issued",
      "Dec 2, 2026",
    ]);
    expect(document.get(".bc-note").text()).toBe("Community website down Nov 12–14");
    expect(lines()).toEqual(["Credit | $150.00", "Left to use | $150.00"]);

    expect(side().get(".bc-label").text()).toBe("Credit left");
    expect(side().get(".bc-figure").text()).toBe("$150.00");
    expect(side().get("p").text()).toBe("of $150.00, kept for Summit Peak HOA");
    expect(side().get(".btn-primary").text()).toBe("Apply to INV-2026-0432");
    expect(side().get(".btn-primary").attributes("href")).toBe("/invoices/INV-2026-0432?apply=credit");

    expect(history()).toEqual([
      "Emailed to board@summitpeak.example | Dec 2, 2:30 PM",
      "Sam Ortiz issued it, $150.00 kept as credit | Dec 2, 2:29 PM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes().filter((c) => c !== "when"))).toEqual([
      ["accent"],
      [],
    ]);
  });

  it("says when kept credit comes off and where it can go now, whichever of the two there is", async () => {
    const cases: [Partial<CreditNote>, string][] = [
      [
        { next: { on: "2027-01-01", amount: 12_000 }, use_on: null },
        "Kept as account credit. $150.00 comes off Summit Peak HOA's next invoice on its own, on Jan 1, 2027.",
      ],
      [
        { next: null, use_on: "INV-2026-0432" },
        "Kept as account credit. $150.00 comes off Summit Peak HOA's next invoice on its own, or apply it now to " +
          "INV-2026-0432.",
      ],
      [
        { next: null, use_on: null },
        "Kept as account credit. $150.00 comes off Summit Peak HOA's next invoice on its own.",
      ],
    ];
    for (const [over, says] of cases) {
      await open(kept(over));
      expect(said()).toBe(says);
      expect(notice().find("a").exists()).toBe(over.use_on !== null);
      expect(side().find(".btn-primary").exists()).toBe(over.use_on !== null);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("offers a viewer the PDF to save in place of Apply, and no Send", async () => {
    await open(kept(), viewer);
    expect(wrapper!.findAll(".bc-acts .btn").map((b) => b.text())).toEqual(["PDF"]);
    expect(notice().find("a").exists()).toBe(false);
    expect(notice().classes()).not.toContain("bc-alert-acts");
    expect(side().get(".btn").text()).toBe("Download PDF");
    expect(side().get(".btn").attributes("href")).toBe("/api/v1/admin/credit-notes/CN-2026-0007/pdf?download=1");
  });

  it("has no Send while the customer's invoices go nowhere", async () => {
    await open(kept({ customer: { ...kept().customer, send_to: [] } }));
    expect(wrapper!.findAll(".bc-acts .btn").map((b) => b.text())).toEqual(["PDF"]);
  });

  it("shows one applied in full as an invoice was sent as drawn: where it went, each share, and that it was used", async () => {
    await open(applied());
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0001 Applied");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBeUndefined();
    expect(notice().classes()).toContain("alert-success");
    expect(notice().text()).toBe(
      "Applied in full to INV-2026-0068 on March 1, 2026, the next invoice after it was issued.",
    );
    expect(notice().get("b").text()).toBe("Applied in full");
    expect(lines()).toEqual(["Credit | $221.00", "Applied to INV-2026-0068, Mar 1 | −$221.00", "Left to use | $0.00"]);
    expect(wrapper!.get("[data-test=lines] a").attributes("href")).toBe("/invoices/INV-2026-0068");
    expect(side().get(".bc-label").text()).toBe("Used");
    expect(side().get(".bc-figure").text()).toBe("$221.00");
    expect(side().get("p").text()).toBe("all $221.00");
    expect(side().get(".btn").text()).toBe("Download PDF");
    expect(history()).toEqual([
      "Applied to INV-2026-0068 on its own | Mar 1, 6:00 AM",
      "Emailed to office@brightwaterortho.example | Feb 10, 10:12 AM",
      "Sam Ortiz issued it | Feb 10, 10:11 AM",
    ]);
  });

  it("says how all of it went: as it was issued, by staff on a day, or to several invoices", async () => {
    const share = (invoice: string, on: string, how: CreditNote["applied"][number]["how"], amount = 22_100) => ({
      invoice,
      on,
      at: `${on}T15:00:00Z`,
      amount,
      by: "Sam Ortiz",
      how,
    });
    const cases: [CreditNote["applied"], string][] = [
      [[share("INV-2026-0070", "2026-02-10", "issued")], "Applied in full to INV-2026-0070 as it was issued."],
      [[share("INV-2026-0070", "2026-02-12", "staff")], "Applied in full to INV-2026-0070 on February 12, 2026."],
      [
        [share("INV-2026-0070", "2026-02-12", "staff", 10_000), share("INV-2026-0071", "2026-03-01", "sent", 12_100)],
        "Applied in full to INV-2026-0070 and INV-2026-0071, the last of them on March 1, 2026.",
      ],
    ];
    for (const [shares, says] of cases) {
      await open(applied({ applied: shares }));
      expect(notice().text()).toBe(says);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("lists the tax a taxable one takes off, each rate on its own line", async () => {
    await open(
      kept({
        taxable: true,
        tax_total: 700,
        total: 10_700,
        amount: 10_000,
        unused: 10_700,
        taxes: [
          { ...vermont, amount: 600 },
          { ...woodstock, amount: 100 },
        ],
      }),
    );
    expect(lines()).toEqual([
      "Credit | $100.00",
      "Vermont sales tax 6% | $6.00",
      "Woodstock local tax 1% | $1.00",
      "Left to use | $107.00",
    ]);
  });

  it("says each thing that happened to it later: emailed again, and each share taken, by whom and how", async () => {
    const issued = { amount: 15_000, currency: "USD", applied: true, invoice: "INV-2026-0432" };
    await open(
      kept({
        unused: 5_000,
        history: [
          entry("credit_notes.applied", "customer", "Gerald Fitch", at(12, 7, 9, 0), {
            invoice: "INV-2026-0440",
            amount: 2_000,
            how: "customer",
          }),
          entry("credit_notes.applied", "staff", "Lee Chen", at(12, 6, 9, 0), {
            invoice: "INV-2026-0439",
            amount: 2_000,
            how: "staff",
          }),
          entry("credit_notes.applied", "system", "BillCycle", at(12, 5, 6, 0), {
            invoice: "INV-2026-0438",
            amount: 1_000,
            how: "sent",
          }),
          entry("credit_notes.applied", "staff", "Sam Ortiz", at(12, 4, 9, 0), {
            invoice: "INV-2026-0437",
            amount: 1_000,
            how: "issued",
          }),
          entry("credit_notes.sent", "staff", "Sam Ortiz", at(12, 3, 9, 0), { to: ["board@summitpeak.example"] }),
          entry("credit_notes.issued", "staff", "Sam Ortiz", at(12, 2, 14, 29), issued),
        ],
      }),
    );
    expect(history()).toEqual([
      "Gerald Fitch applied $20.00 to INV-2026-0440 in the portal | Yesterday, 9:00 AM",
      "Lee Chen applied $20.00 to INV-2026-0439 | Dec 6, 9:00 AM",
      "$10.00 applied to INV-2026-0438 on its own | Dec 5, 6:00 AM",
      "$10.00 applied to INV-2026-0437 | Dec 4, 9:00 AM",
      "Sam Ortiz emailed it again | Dec 3, 9:00 AM",
      "Sam Ortiz issued it, applied to INV-2026-0432 | Dec 2, 2:29 PM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes().filter((c) => c !== "when"))).toEqual([
      ["ok"],
      ["ok"],
      ["ok"],
      ["ok"],
      [],
      [],
    ]);
  });

  it("sends it again to the customer's invoice addresses, and says so, or why it could not", async () => {
    await open(
      kept({ customer: { ...kept().customer, send_to: ["board@summitpeak.example", "gerald@example.com"] } }),
      biller,
      {
        "POST /admin/credit-notes/CN-2026-0007/send": kept({
          history: [
            entry("credit_notes.sent", "staff", "Sam Ortiz", at(12, 8, 11, 0), { to: ["board@summitpeak.example"] }),
            ...kept().history,
          ],
        }),
      },
    );
    const toasts = useToastsStore();
    await wrapper!.get(".bc-acts button").trigger("click");
    expect(wrapper!.get(".bc-acts button").text()).toBe("Sending…");
    expect(wrapper!.get(".bc-acts button").attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/credit-notes/CN-2026-0007/send");
    expect(toasts.items.map((x) => x.message)).toEqual([
      "CN-2026-0007 is on its way to board@summitpeak.example and gerald@example.com.",
    ]);
    expect(history()[0]).toBe("Sam Ortiz emailed it again | Today, 11:00 AM");

    fetchMock.mockImplementation(() =>
      Promise.resolve(json({ error: "Summit Peak HOA's invoices go to no address.", code: "conflict" }, 409)),
    );
    await wrapper!.get(".bc-acts button").trigger("click");
    await flushPromises();
    expect(toasts.items.at(-1)).toMatchObject({
      kind: "danger",
      message: "Summit Peak HOA's invoices go to no address.",
    });
    expect(wrapper!.get(".bc-acts button").text()).toBe("Send");
  });

  it("sends nothing while a send is on its way", async () => {
    await open(kept(), biller, {
      "POST /admin/credit-notes/CN-2026-0007/send": () => json(kept()),
    });
    const button = wrapper!.get(".bc-acts button");
    await button.trigger("click");
    await button.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toHaveLength(1);
  });

  it("says which one could not be emailed again once the page has been left", async () => {
    const late = held();
    const router = await open(kept(), biller, { "POST /admin/credit-notes/CN-2026-0007/send": late.answer });
    await wrapper!.get(".bc-acts button").trigger("click");
    await router.push("/nowhere");
    await late.give(json({ error: "internal error", code: "internal_error" }, 500));
    expect(notices()).toEqual(["CN-2026-0007 Something went wrong on the server. Try again in a moment."]);
  });

  it("shows one refunded as drawn: where it went and when, the refund on it, and the provider's word", async () => {
    await open(refundedNote(), admin);
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0006 Refunded");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBeUndefined();
    expect(wrapper!.findAll(".bc-acts .btn").map((b) => b.text())).toEqual(["Send", "PDF"]);
    expect(notice().classes()).toContain("alert-secondary");
    expect(notice().get("i").classes()).toContain("bi-info-circle");
    expect(said()).toBe("Refunded to Mastercard ••8812 on November 27, 2026. Nothing is left to use.");
    expect(notice().get("b").text()).toBe("Refunded");
    expect(lines()).toEqual([
      "Credit | $210.00",
      "Refunded to Mastercard ••8812, Nov 27 | −$210.00",
      "Left to use | $0.00",
    ]);
    expect(side().get(".bc-label").text()).toBe("Refunded");
    expect(side().get(".bc-figure").text()).toBe("$210.00");
    expect(side().get("p").text()).toBe("all $210.00");
    expect(
      side()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDF"]);
    expect(history()).toEqual([
      "Stripe confirmed the refund: charge.refunded | Nov 27, 12:44 PM",
      "Sam Ortiz refunded it to Mastercard ••8812 | Nov 27, 12:41 PM",
      "Sam Ortiz issued it | Oct 12, 9:05 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["ok"], [], []]);
  });

  it("says a refund by hand, and how much of it each refund gave back when it was not all of it", async () => {
    const back = refunded.refunds[0]!;
    await open(
      refundedNote({
        refunds: [
          { ...back, amount: 10_000 },
          { ...back, amount: 11_000, payment: check },
        ],
        history: [
          entry("credit_notes.refunded", "staff", "Sam Ortiz", at(11, 28, 9, 0), {
            amount: 11_000,
            payment: "PAY-2026-0412",
            method: "check",
            reference: "3134",
            online: false,
          }),
          entry("credit_notes.refunded", "staff", "Sam Ortiz", at(11, 27, 12, 41), {
            amount: 10_000,
            method: "card",
            card: "mastercard",
            last4: "8812",
            online: true,
          }),
        ],
      }),
    );
    expect(said()).toBe("Refunded by hand on November 27, 2026. Nothing is left to use.");
    expect(lines()).toEqual([
      "Credit | $210.00",
      "Refunded to Mastercard ••8812, Nov 27 | −$100.00",
      "Refunded by hand, Nov 27 | −$110.00",
      "Left to use | $0.00",
    ]);
    expect(history()).toEqual([
      "Sam Ortiz refunded $110.00 of it by hand | Nov 28, 9:00 AM",
      "Sam Ortiz refunded $100.00 of it to Mastercard ••8812 | Nov 27, 12:41 PM",
    ]);

    // Partly applied first, what went back was not all of it.
    wrapper!.unmount();
    wrapper = null;
    await open(
      refundedNote({
        applied: [{ invoice: "INV-2026-0410", on: "2026-11-02", at: "", amount: 5_000, by: "Sam Ortiz", how: "staff" }],
        refunds: [{ ...back, amount: 16_000 }],
      }),
    );
    expect(side().get(".bc-figure").text()).toBe("$160.00");
    expect(side().get("p").text()).toBe("of $210.00");
    wrapper!.unmount();

    // All of it by hand.
    await open(
      refundedNote({
        history: [
          entry("credit_notes.refunded", "staff", "Sam Ortiz", at(11, 27, 12, 41), {
            amount: 21_000,
            method: "check",
            reference: "3134",
            online: false,
          }),
        ],
      }),
    );
    expect(history()).toEqual(["Sam Ortiz refunded it by hand | Nov 27, 12:41 PM"]);
  });

  it("shows one void: who voided it and what that took back, with no Send", async () => {
    await open(voided(), admin);
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0007 Void");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBeUndefined();
    expect(wrapper!.findAll(".bc-acts .btn").map((b) => b.text())).toEqual(["PDF"]);
    expect(notice().classes()).toContain("alert-secondary");
    expect(said()).toBe(
      "Void. Sam Ortiz voided it on December 8, 2026, taking back the $150.00 left of it. The number CN-2026-0007 " +
        "stays used.",
    );
    expect(lines()).toEqual(["Credit | $150.00", "Voided, Dec 8 | −$150.00", "Left to use | $0.00"]);
    expect(side().get(".bc-label").text()).toBe("Taken back");
    expect(side().get(".bc-figure").text()).toBe("$150.00");
    expect(side().get("p").text()).toBe("of $150.00");
    expect(
      side()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDF"]);
    expect(history()[0]).toBe("Sam Ortiz voided it | Today, 11:00 AM");
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["danger"]);
  });

  it("says each invoice voided that gave its share back, to it or, void, taken back too", async () => {
    const gave = (isVoid: boolean) =>
      entry("credit_notes.given_back", "staff", "Sam Ortiz", at(12, 7, 10, 0), {
        invoice: "INV-2026-0432",
        amount: 5_000,
        void: isVoid,
      });
    await open(kept({ history: [gave(true), gave(false)] }));
    expect(history()).toEqual([
      "Sam Ortiz voided INV-2026-0432, and the $50.00 it gave back was taken back too | Yesterday, 10:00 AM",
      "Sam Ortiz voided INV-2026-0432, which gave $50.00 back to it | Yesterday, 10:00 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["warn"], ["warn"]]);
  });

  it("offers Apply, Refund it and Void while some is left, as drawn, each to the role that may", async () => {
    const back = { payment: mastercard, amount: 21_000 };
    await open(kept({ back }), admin);
    expect(
      side()
        .findAll(".btn")
        .map((b) => [b.text(), b.classes().includes("btn-primary"), b.classes()]),
    ).toEqual([
      ["Apply to INV-2026-0432", true, expect.arrayContaining(["btn-primary"])],
      ["Refund it", false, expect.arrayContaining(["btn-outline-secondary"])],
      ["Void", false, expect.arrayContaining(["btn-outline-danger"])],
    ]);
    expect(side().findAll(".btn")[1]!.get("i").classes()).toContain("bi-arrow-counterclockwise");
    wrapper!.unmount();

    // Billing may void but not refund; nor may anyone refund while no payment can take it.
    await open(kept({ back }), biller);
    expect(
      side()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Apply to INV-2026-0432", "Void"]);
    wrapper!.unmount();
    await open(kept(), admin);
    expect(
      side()
        .findAll(".btn")
        .map((b) => b.text()),
    ).toEqual(["Apply to INV-2026-0432", "Void"]);
    wrapper!.unmount();
    wrapper = null;
  });

  it("refunds it in its window, and says so with the page as it now is", async () => {
    const back = { payment: mastercard, amount: 21_000 };
    await open(kept({ back }), admin);
    const modal = wrapper!.findComponent(RefundNoteModal);
    expect(modal.props()).toMatchObject({ open: false, number: "CN-2026-0007", currency: "USD", unused: 15_000, back });
    await side().findAll(".btn")[1]!.trigger("click");
    expect(modal.props("open")).toBe(true);
    modal.vm.$emit(
      "refunded",
      kept({
        status: "refunded",
        unused: 0,
        back: null,
        next: null,
        use_on: null,
        refunds: [{ amount: 15_000, on: "2026-12-08", at: at(12, 8, 11, 0), by: "Sam Ortiz", payment: mastercard }],
      }),
    );
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0007 Refunded");
    expect(said()).toBe("Refunded to Mastercard ••8812 on December 8, 2026. Nothing is left to use.");
    expect(useToastsStore().items.map((x) => x.message)).toEqual(["$150.00 of CN-2026-0007 refunded."]);
    expect(wrapper!.findComponent(RefundNoteModal).exists()).toBe(false);
  });

  it("voids it in its window, and says so with the page as it now is", async () => {
    await open(kept(), biller);
    const modal = wrapper!.findComponent(VoidNoteModal);
    expect(modal.props()).toMatchObject({ open: false, number: "CN-2026-0007", left: "$150.00" });
    await side().findAll(".btn")[1]!.trigger("click");
    expect(modal.props("open")).toBe(true);
    modal.vm.$emit("voided", voided());
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("CN-2026-0007 Void");
    expect(useToastsStore().items.map((x) => x.message)).toEqual(["CN-2026-0007 is void."]);
    expect(wrapper!.findComponent(VoidNoteModal).exists()).toBe(false);
  });

  it("is the not-found page for a number nobody has, at the address asked for", async () => {
    const router = await open(() => json({ error: "There is no credit note CN-2026-0099.", code: "not_found" }, 404));
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes/CN-2026-0099");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says why it could not be read otherwise", async () => {
    await open(() => json({ error: "The database is not answering.", code: "internal" }, 500));
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });
});
