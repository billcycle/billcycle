// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, held, sent as body, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { StatementOffered, StatementsOffered } from "@/features/customers/api";
import SendStatementsModal from "@/features/customers/components/SendStatementsModal.vue";

const OFFERED = "GET /admin/customers/statements/outgoing?currency=usd";
const SEND = "POST /admin/customers/statements";

const owes = (slug: string, name: string, more: Partial<StatementOffered> = {}): StatementOffered => ({
  slug,
  name,
  total: 120_000,
  overdue: 0,
  to: [`billing@${slug}.example`],
  archived: false,
  sent_today: false,
  ...more,
});
// Who owes on Tuesday, December 8: Osprey, archived since; Kestrel Law, at two addresses; Harbor & Pine Dental, sent
// one this morning; and Willow Creek.
const offered: StatementsOffered = {
  currency: "USD",
  from: "2026-11-01",
  today: "2026-12-08",
  customers: [
    owes("osprey", "Osprey Charter Services", { total: 101_950, overdue: 101_950, archived: true }),
    owes("kestrel", "Kestrel Law", {
      total: 264_000,
      overdue: 44_000,
      to: ["billing@kestrel.example", "books@kestrel.example"],
    }),
    owes("harbor", "Harbor & Pine Dental", { sent_today: true }),
    owes("willow", "Willow Creek"),
  ],
};
const unavailable = (error: string) => () => json({ error, code: "unavailable" }, 503);

const fetchMock = vi.fn<typeof fetch>();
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

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => win().element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const day = () => win().get<HTMLInputElement>('input[type="date"]');
const everybody = () => win().get<HTMLInputElement>("thead input");
const ticks = () => win().findAll<HTMLInputElement>("tbody input");
const ticked = () => ticks().map((c) => c.element.checked);
const rows = () =>
  win()
    .findAll("tbody tr")
    .map((r) => r.findAll("td").map((c) => c.text().replace(/\s+/g, " ")));
const button = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');

async function show(): Promise<void> {
  const shown = once("shown.bs.modal");
  await wrapper!.setProps({ open: true });
  await shown;
}
async function open(more: Answers = {}): Promise<VueWrapper> {
  answer(fetchMock, { [OFFERED]: offered, [SEND]: { sent: 2, today: 0 }, ...more });
  wrapper = mount(SendStatementsModal, { props: { open: false, currency: "USD" }, attachTo: document.body });
  await show();
  return wrapper;
}
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once("hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

describe("the window several statements are sent from", () => {
  it("lists everybody who owes, all chosen but the archived and whoever was sent one today", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Send statements");
    expect(day().element.value).toBe("2026-11-01");
    expect(day().attributes("max")).toBe("2026-12-08");
    expect(win().get(".form-text").text()).toBe("Each runs to today, Dec 8.");
    expect(rows()).toEqual([
      ["", "Osprey Charter Services Archivedbilling@osprey.example", "$1,019.50", "$1,019.50", ""],
      ["", "Kestrel Lawbilling@kestrel.example, books@kestrel.example", "$440.00", "$2,640.00", ""],
      ["", "Harbor & Pine Dental Sent one todaybilling@harbor.example", "—", "$1,200.00", ""],
      ["", "Willow Creekbilling@willow.example", "—", "$1,200.00", ""],
    ]);
    expect(ticks().map((c) => c.attributes("aria-label"))).toEqual([
      "Choose Osprey Charter Services",
      "Choose Kestrel Law",
      "Choose Harbor & Pine Dental",
      "Choose Willow Creek",
    ]);
    expect(ticked()).toEqual([false, true, false, true]);
    expect(ticks().map((c) => c.element.disabled)).toEqual([false, false, true, false]);
    expect(button().text()).toBe("Send 2 statements");
  });

  it("opens each statement as it would go, from the day chosen", async () => {
    await open();
    await day().setValue("2026-10-01");
    const see = win().findAll("tbody a")[1]!;
    expect(see.attributes("href")).toBe("/api/v1/admin/customers/kestrel/statement?from=2026-10-01");
    expect(see.attributes("aria-label")).toBe("See Kestrel Law’s statement");
    expect(see.attributes("target")).toBe("_blank");
  });

  it("chooses everybody who may be sent one, nobody, or some, and sends nothing to nobody", async () => {
    await open();
    expect([everybody().element.checked, everybody().element.indeterminate]).toEqual([false, true]);
    await everybody().setValue(true);
    expect(ticked()).toEqual([true, true, false, true]);
    expect(button().text()).toBe("Send 3 statements");
    expect([everybody().element.checked, everybody().element.indeterminate]).toEqual([true, false]);
    await everybody().setValue(false);
    expect(ticked()).toEqual([false, false, false, false]);
    expect(button().element.disabled).toBe(true);
    await submit(false);
    expect(asked(fetchMock)).toEqual([OFFERED]);
    await ticks()[0]!.setValue(true);
    expect(button().text()).toBe("Send 1 statement");
    await ticks()[1]!.setValue(true);
    await ticks()[0]!.setValue(false);
    expect(ticked()).toEqual([false, true, false, false]);
  });

  it("sends those chosen theirs, once however often it is asked, and says so once the window has closed", async () => {
    const answered = held();
    const w = await open({ [SEND]: answered.answer });
    await day().setValue("2026-10-01");
    await submit(false);
    expect(button().element.disabled).toBe(true);
    await submit(false);
    const hidden = once("hidden.bs.modal");
    await answered.give({ sent: 1, today: 1 });
    expect(w.emitted("sent")).toBeUndefined();
    await hidden;
    expect(w.emitted("sent")).toEqual([[{ sent: 1, today: 1 }]]);
    expect(asked(fetchMock).filter((a) => a === SEND)).toHaveLength(1);
    expect(body(fetchMock, SEND)).toEqual({ customers: ["kestrel", "willow"], from: "2026-10-01" });
  });

  it("sends a long list fifty at a time, and adds up what each came to", async () => {
    const many = Array.from({ length: 120 }, (_, i) => owes(`c${i}`, `Customer ${i}`));
    let part = 0;
    const w = await open({
      [OFFERED]: { ...offered, customers: many },
      [SEND]: () =>
        json(
          [
            { sent: 50, today: 0 },
            { sent: 48, today: 2 },
            { sent: 20, today: 0 },
          ][part++],
        ),
    });
    expect(button().text()).toBe("Send 120 statements");
    await submit();
    const sizes = fetchMock.mock.calls
      .filter(([, init]) => init?.method === "POST")
      .map(([, init]) => (JSON.parse(String(init!.body)) as { customers: string[] }).customers.length);
    expect(sizes).toEqual([50, 50, 20]);
    expect(w.emitted("sent")).toEqual([[{ sent: 118, today: 2 }]]);
  });

  it("says under the day why it is refused, until another is chosen", async () => {
    await open({
      [SEND]: () =>
        json(
          {
            error: "A statement cannot start after today.",
            code: "validation_failed",
            details: { field: "from" },
          },
          422,
        ),
    });
    await submit(false);
    expect(win().get(".invalid-feedback").text()).toBe("A statement cannot start after today.");
    expect(day().classes()).toContain("is-invalid");
    expect(win().find(".alert-danger").exists()).toBe(false);
    await day().setValue("2026-12-01");
    expect(win().find(".invalid-feedback").exists()).toBe(false);
    expect(day().classes()).not.toContain("is-invalid");
  });

  it("says what stopped it halfway, and who has theirs by then, so that the rest can be sent", async () => {
    const answers: Answers = { [SEND]: unavailable("The database did not answer.") };
    const w = await open(answers);
    answer(fetchMock, {
      ...answers,
      [OFFERED]: {
        ...offered,
        customers: offered.customers.map((c) => (c.slug === "kestrel" ? { ...c, sent_today: true } : c)),
      },
    });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The database did not answer.");
    expect(ticked()).toEqual([false, false, false, true]);
    expect(button().text()).toBe("Send 1 statement");
    answer(fetchMock, { [SEND]: { sent: 1, today: 0 } });
    await submit();
    expect(body(fetchMock, SEND)).toEqual({ customers: ["willow"], from: "2026-11-01" });
    expect(w.emitted("sent")).toEqual([[{ sent: 1, today: 0 }]]);
  });

  it("keeps the list as it was when it cannot be read again after trouble", async () => {
    await open();
    answer(fetchMock, { [SEND]: unavailable("Later."), [OFFERED]: unavailable("Too late.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Later.");
    expect(ticked()).toEqual([false, true, false, true]);
  });

  it("says why nobody can be listed, or that nobody owes anything", async () => {
    await open({ [OFFERED]: unavailable("The database did not answer.") });
    expect(win().get(".alert-danger").text()).toBe("The database did not answer.");
    expect(button().element.disabled).toBe(true);
    const hidden = once("hidden.bs.modal");
    await wrapper!.setProps({ open: false });
    await hidden;
    answer(fetchMock, { [OFFERED]: { ...offered, customers: [] } });
    await show();
    expect(win().find("table").exists()).toBe(false);
    expect(win().text()).toContain("Nobody owes anything.");
    expect(button().element.disabled).toBe(true);
  });

  it.each([
    ["is read", () => offered],
    ["cannot be read", unavailable("Too late.")],
  ])("starts again each time it opens, whatever an opening before it hears once its list %s", async (_, late) => {
    const first = held();
    const w = await open({ [OFFERED]: first.answer });
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    answer(fetchMock, { [OFFERED]: { ...offered, customers: [owes("abbey", "Abbey Books")] } });
    await show();
    await first.give(late());
    expect(rows().map((r) => r[1])).toEqual(["Abbey Booksbilling@abbey.example"]);
    expect(win().text()).not.toContain("Too late.");
  });

  it("leaves a window opened again alone when what was sent before it closed comes to trouble", async () => {
    const answered = held();
    const w = await open({ [SEND]: answered.answer });
    await submit(false);
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    answer(fetchMock, { [OFFERED]: { ...offered, customers: [owes("abbey", "Abbey Books")] } });
    await show();
    answer(fetchMock, { [OFFERED]: offered });
    await answered.give(unavailable("Later.")());
    expect(rows()).toHaveLength(1);
  });
});
