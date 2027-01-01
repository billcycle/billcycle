// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked } from "@/__tests__/answer";
import { dana, jamie, nora, offered, owing, paid } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("where the signed-in customer stands", () => {
  it("keeps what the server said, and what the customer can pay online", async () => {
    answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": offered });
    const account = usePortalAccountStore();
    expect(account.overview).toBeNull();
    expect(account.offer).toBeNull();
    expect(account.payable).toBe(false);
    await account.load();
    expect(asked(fetchMock)).toEqual(["GET /portal/overview", "GET /portal/pay"]);
    expect(account.overview).toEqual(owing);
    expect(account.offer).toEqual(offered);
    expect(account.problem).toBe("");
    expect(account.payable).toBe(true);
    expect(account.payableInvoice("INV-2026-0406")).toBe(true);
    expect(account.payableInvoice("INV-2026-0388")).toBe(false);
  });

  it("offers no Pay until the provider takes payments, by a way offered, for something owed", async () => {
    const account = usePortalAccountStore();
    for (const offer of [
      { ...offered, ready: false },
      { ...offered, methods: [] },
      { ...offered, owed: 0, invoices: [] },
    ]) {
      answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": offer });
      await account.load();
      expect(account.offer).toEqual(offer);
      expect(account.ways).toEqual(offer.ready ? offer.methods : []);
      expect(account.payable).toBe(false);
      expect(account.payableInvoice("INV-2026-0406")).toBe(false);
    }
  });

  it("offers Pay by PayPal while PayPal takes payments, whatever the card provider does", async () => {
    const account = usePortalAccountStore();
    const cases: [string, typeof offered, string[]][] = [
      ["both ready", { ...offered, methods: ["card", "paypal", "bank_account"] }, ["card", "paypal", "bank_account"]],
      ["PayPal alone ready", { ...offered, ready: false, methods: ["card", "paypal"] }, ["paypal"]],
      ["PayPal alone offered", { ...offered, ready: false, methods: ["paypal"] }, ["paypal"]],
    ];
    for (const [name, offer, ways] of cases) {
      answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": offer });
      await account.load();
      expect(account.ways, name).toEqual(ways);
      expect(account.payable, name).toBe(true);
      expect(account.payableInvoice("INV-2026-0406"), name).toBe(true);
    }
    // Nothing owed that can be paid online, there is nothing to pay with it.
    answer(fetchMock, {
      "GET /portal/overview": owing,
      "GET /portal/pay": { ...offered, methods: ["paypal"], invoices: [] },
    });
    await account.load();
    expect(account.payable).toBe(false);
  });

  it("offers each invoice by the ways it takes that take payments now, and in part only while it may be", async () => {
    const account = usePortalAccountStore();
    const [first, second] = offered.invoices;
    const offer = {
      ...offered,
      methods: ["card", "paypal"],
      least: 5000,
      invoices: [
        { ...first!, methods: ["paypal"], parts: false },
        { ...second!, methods: ["card"] },
      ],
    };
    answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": offer });
    await account.load();
    expect(account.toPay.map((i) => i.number)).toEqual(["INV-2026-0406", "INV-2026-0435"]);
    expect(account.owed).toBe(429480);
    expect(account.waysFor("INV-2026-0406")).toEqual(["paypal"]);
    expect(account.waysFor("INV-2026-0435")).toEqual(["card"]);
    expect(account.waysFor("INV-2026-0388")).toEqual([]);
    expect(account.leastFor("INV-2026-0406")).toBe(0);
    expect(account.leastFor("INV-2026-0435")).toBe(5000);
    expect(account.leastFor("INV-2026-0388")).toBe(0);
    // While the card provider takes no payments, the one paid by card alone is not to pay online, nor in the sum.
    answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": { ...offer, ready: false } });
    await account.load();
    expect(account.toPay.map((i) => i.number)).toEqual(["INV-2026-0406"]);
    expect(account.owed).toBe(233730);
    expect(account.payable).toBe(true);
    expect(account.payableInvoice("INV-2026-0435")).toBe(false);
  });

  it("offers no Pay when the server cannot say what can be paid online, though it says where the customer stands", async () => {
    const account = usePortalAccountStore();
    answer(fetchMock, { "GET /portal/overview": owing, "GET /portal/pay": offered });
    await account.load();
    answer(fetchMock, {
      "GET /portal/overview": paid,
      "GET /portal/pay": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await account.load();
    expect(account.overview).toEqual(paid);
    expect(account.problem).toBe("");
    expect(account.offer).toBeNull();
    expect(account.payable).toBe(false);
  });

  it("says why the server did not answer, keeping what it said before, until it answers again", async () => {
    const account = usePortalAccountStore();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    answer(fetchMock, {
      "GET /portal/overview": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await account.load();
    expect(account.problem).toBe("Something went wrong on the server. Try again in a moment.");
    expect(account.overview).toEqual(owing);
    answer(fetchMock, { "GET /portal/overview": paid });
    await account.load();
    expect(account.problem).toBe("");
    expect(account.overview).toEqual(paid);
  });

  it("keeps the newest answer when an older one comes late, and its problem too", async () => {
    const account = usePortalAccountStore();
    let late: (r: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const first = account.load();
    answer(fetchMock, { "GET /portal/overview": paid });
    await account.load();
    late(json(owing));
    await first;
    expect(account.overview).toEqual(paid);

    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const failing = account.load();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    late(json({ error: "internal error", code: "internal_error" }, 500));
    await failing;
    expect(account.problem).toBe("");
  });

  it("forgets what was said on signing out, and an answer still coming with it", async () => {
    const account = usePortalAccountStore();
    answer(fetchMock, { "GET /portal/overview": owing });
    await account.load();
    let late: (r: Response) => void = () => undefined;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (late = resolve)));
    const coming = account.load();
    account.forget();
    late(json(paid));
    await coming;
    expect(account.overview).toBeNull();
    expect(account.offer).toBeNull();
    expect(account.problem).toBe("");
  });

  it("reads autopay and the subscriptions it pays apart, keeping the newest answer, and forgets them", async () => {
    const autopay = { status: "on", method: null, charge_on: "issued", card_fee: { percent: 3, fixed: 0 } };
    const billing = { subscriptions: [], today: "2026-12-13" };
    answer(fetchMock, { "GET /portal/autopay": autopay, "GET /portal/subscriptions": billing });
    const account = usePortalAccountStore();
    expect([account.autopay, account.billing]).toEqual([null, null]);
    await account.loadAutopay();
    expect(asked(fetchMock)).toEqual(["GET /portal/autopay", "GET /portal/subscriptions"]);
    expect([account.autopay, account.billing]).toEqual([autopay, billing]);

    // An answer that cannot be had says nothing; one overtaken by a newer question is dropped.
    answer(fetchMock, { "GET /portal/subscriptions": billing });
    await account.loadAutopay();
    expect([account.autopay, account.billing]).toEqual([null, billing]);
    answer(fetchMock, { "GET /portal/autopay": autopay, "GET /portal/subscriptions": billing });
    const older = account.loadAutopay();
    account.forget();
    await older;
    expect([account.autopay, account.billing]).toEqual([null, null]);
  });

  it("names the subscription whose next invoice comes first, of those not cancelled", async () => {
    const sub = (id: number, on: string | null, cancelled = false) => ({
      id,
      next: on ? { on, due_on: on, total: 95000 } : null,
      cancelled: cancelled ? { ends_on: "2026-12-31" } : null,
    });
    const coming = async (...subscriptions: ReturnType<typeof sub>[]): Promise<number | undefined> => {
      answer(fetchMock, { "GET /portal/subscriptions": { subscriptions, today: "2026-12-13" } });
      const account = usePortalAccountStore();
      await account.loadAutopay();
      return account.coming?.id;
    };
    expect(await coming(sub(1, "2027-01-01"), sub(2, "2026-12-20"), sub(3, "2027-02-01"))).toBe(2);
    expect(await coming(sub(1, "2026-12-15", true), sub(2, null), sub(3, "2027-02-01"))).toBe(3);
    expect(await coming(sub(1, null))).toBeUndefined();
  });

  it("asks only what the role of the person signed in sees, as the server refuses the rest", async () => {
    const autopay = { status: "on", method: null, charge_on: "issued", card_fee: { percent: 3, fixed: 0 } };
    const billing = { subscriptions: [], today: "2026-12-13" };
    const answers = {
      "GET /portal/overview": owing,
      "GET /portal/pay": offered,
      "GET /portal/autopay": autopay,
      "GET /portal/subscriptions": billing,
    };
    const cases = [
      {
        me: dana,
        want: ["GET /portal/overview", "GET /portal/pay", "GET /portal/autopay", "GET /portal/subscriptions"],
      },
      {
        me: jamie,
        want: ["GET /portal/overview", "GET /portal/pay", "GET /portal/autopay", "GET /portal/subscriptions"],
      },
      { me: nora, want: ["GET /portal/overview"] },
    ];
    for (const c of cases) {
      fetchMock.mockReset();
      answer(fetchMock, answers);
      usePortalSessionStore().me = c.me;
      const account = usePortalAccountStore();
      account.forget();
      await account.load();
      await account.loadAutopay();
      expect(asked(fetchMock)).toEqual(c.want);
      expect(account.overview).toEqual(owing);
      const sees = c.me !== nora;
      expect([account.offer, account.autopay, account.billing]).toEqual(
        sees ? [offered, autopay, billing] : [null, null, null],
      );
    }
  });
});
