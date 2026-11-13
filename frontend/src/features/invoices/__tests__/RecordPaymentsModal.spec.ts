// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import RecordPaymentsModal, { type Chosen } from "@/features/invoices/components/RecordPaymentsModal.vue";
import type { Open, OpenInvoice } from "@/features/payments/api";
import { choices, harborRef, kestrelRef, payment } from "@/features/payments/__tests__/payments";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const CHOICES = "GET /admin/payments/choices";
const HARBOR = "GET /admin/payments/open/harbor-pine-dental";
const KESTREL = "GET /admin/payments/open/kestrel-law";
const RECORD = "POST /admin/payments";

// The open invoices: Harbor & Pine Dental's October invoice, overdue, and their November one, of which $300.00 is
// left to pay now that a bank payment clears the rest, with their December one, which nobody chose; Kestrel Law's one.
const invoice = (number: string, balance: number, more: Partial<OpenInvoice> = {}): OpenInvoice => ({
  number,
  title: "",
  due_on: "2026-11-19",
  currency: "USD",
  total: balance,
  balance,
  late_fees: 0,
  fees_total: 0,
  ...more,
});
const october = invoice("INV-2026-0002", 50000);
const november = invoice("INV-2026-0005", 30000);
const december = invoice("INV-2026-0009", 90000);
const contract = invoice("INV-2026-0001", 62000);
const openOf = (more: Partial<Open>): Open => ({
  customer: harborRef,
  currency: "USD",
  invoices: [],
  next: "PAY-2026-0415",
  today: "2026-12-08",
  send_to: [],
  payment_fields: [],
  next_invoice: "",
  portal: false,
  ...more,
});
const harborOpen = openOf({
  invoices: [october, november, december],
  send_to: ["office@harborpine.example", "dana@harborpine.example"],
});
const kestrelOpen = openOf({ customer: kestrelRef, invoices: [contract], send_to: ["billing@kestrel.example"] });

// Two customers' invoices chosen on the list, one beside them passed over.
const two: Chosen[] = [
  { customer: harborRef, currency: "USD", numbers: ["INV-2026-0002", "INV-2026-0005"] },
  { customer: kestrelRef, currency: "USD", numbers: ["INV-2026-0001"] },
];
const harborPaid = payment({ number: "PAY-2026-0415", customer: harborRef, amount: 80000 });
const kestrelPaid = payment({ number: "PAY-2026-0416", customer: kestrelRef, amount: 62000 });
const reading: Answers = { [CHOICES]: choices, [HARBOR]: harborOpen, [KESTREL]: kestrelOpen };

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const payments = () => win().findAll("fieldset");
// A field by the words of its label, within what holds it.
function field<T extends Element>(label: string, within: DOMWrapper<Element> = win()) {
  const named = within.findAll("label").find((l) => l.text().startsWith(label))!;
  return within.get<T>(`[id="${named.attributes("for")}"]`);
}
const recordButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());
// posted are the bodies of the payments recorded, in turn.
const posted = () =>
  fetchMock.mock.calls
    .filter(([input, init]) => init?.method === "POST" && String(input).endsWith("/admin/payments"))
    .map(([, init]) => JSON.parse(String(init!.body)));

async function open(
  answers: Answers = reading,
  chosen: Chosen[] = two,
  passedOver: string[] = ["1 draft"],
  onDone?: () => void,
) {
  answer(fetchMock, answers);
  wrapper = mount(RecordPaymentsModal, {
    props: { open: false, payments: chosen, passedOver, onDone },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  await flushPromises();
  return wrapper;
}
async function reopen(w: VueWrapper): Promise<void> {
  const hidden = once(win().element, "hidden.bs.modal");
  await w.setProps({ open: false });
  await hidden;
  const shown = once(win().element, "shown.bs.modal");
  await w.setProps({ open: true });
  await shown;
}

// hold keeps back the first answer to each of keys until the test lets it go, for what comes of an answer that arrives
// after the window has moved on.
function hold(keys: string[]): Map<string, () => void> {
  const base = fetchMock.getMockImplementation()!;
  const kept = new Map<string, () => void>();
  fetchMock.mockImplementation((input, init) => {
    const key = `${init?.method ?? "GET"} ${String(input).replace(/^\/api\/v1/, "")}`;
    if (keys.includes(key) && !kept.has(key)) {
      // The answer is the one to this request, kept back.
      const answered = base(input, init);
      return new Promise<Response>((resolve) => kept.set(key, () => resolve(answered)));
    }
    return base(input, init);
  });
  return kept;
}

describe("the window recording payments from several customers", () => {
  it("lists each customer's payment and its invoices, asking once for the day and how, as read afresh", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Record payments");
    expect(win().get(".modal-dialog").classes()).toContain("modal-lg");
    expect(asked(fetchMock).sort()).toEqual([CHOICES, HARBOR, KESTREL]);
    expect(win().get(".modal-body > p").text()).toBe(
      "One payment from each customer, for exactly what the invoices chosen of theirs owe.",
    );
    const paidOn = field<HTMLInputElement>("Paid on");
    expect(paidOn.element.value).toBe("2026-12-08");
    // A payment is never paid on a day to come.
    expect(paidOn.attributes("max")).toBe("2026-12-08");
    const how = field<HTMLSelectElement>("How");
    expect(how.findAll("option").map((o) => o.text())).toEqual(["Check", "Bank transfer", "Cash", "Other"]);
    expect(how.element.value).toBe("check");
    // Each customer with what their payment comes to, and what each invoice chosen of theirs owes now, the one nobody
    // chose left out.
    expect(payments().map((p) => p.attributes("data-customer"))).toEqual(["harbor-pine-dental", "kestrel-law"]);
    expect(payments().map((p) => p.get("legend").text())).toEqual([
      "Harbor & Pine Dental$800.00",
      "Kestrel Law$620.00",
    ]);
    expect(
      payments()[0]!
        .findAll(".small > div")
        .map((d) => d.text()),
    ).toEqual(["To INV-2026-0002$500.00", "To INV-2026-0005$300.00"]);
    expect(
      payments()[0]!
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Reference (optional)", "Email a receipt to office@harborpine.example and 1 other"]);
    const reference = field<HTMLInputElement>("Reference", payments()[1]!);
    expect(reference.element.value).toBe("");
    expect(reference.attributes("placeholder")).toBe("Check number or note");
    expect(reference.attributes("maxlength")).toBe("200");
    expect(field<HTMLInputElement>("Email a receipt to billing@kestrel.example", payments()[1]!).element.checked).toBe(
      true,
    );
    // Each customer's fields have ids of their own.
    expect(
      new Set(
        win()
          .findAll("input[id]")
          .map((i) => i.attributes("id")),
      ).size,
    ).toBe(win().findAll("input[id]").length);
    expect(win().get(".modal-body > p.small").text()).toBe("Passed over: 1 draft.");
    expect(footer()).toEqual(["Cancel", "Record 2 payments"]);
    expect(recordButton().element.disabled).toBe(false);
  });

  it("offers only the ways Settings › Payments offers, starting with the first", async () => {
    await open({ ...reading, [CHOICES]: { ...choices, methods: ["transfer", "other"] } });
    const how = field<HTMLSelectElement>("How");
    expect(how.findAll("option").map((o) => o.text())).toEqual(["Bank transfer", "Other"]);
    expect(how.element.value).toBe("transfer");
    wrapper!.unmount();
    // Offered none, which Settings › Payments never does, it would say a check.
    await open({ ...reading, [CHOICES]: { ...choices, methods: [] } });
    expect(field<HTMLSelectElement>("How").findAll("option")).toHaveLength(0);
  });

  it("passes over what is no longer open, a customer with none of theirs open left out", async () => {
    await open(
      { ...reading, [HARBOR]: { ...harborOpen, invoices: [october] }, [KESTREL]: { ...kestrelOpen, invoices: [] } },
      two,
      [],
    );
    expect(payments().map((p) => p.get("legend").text())).toEqual(["Harbor & Pine Dental$500.00"]);
    expect(win().get(".modal-body > p.small").text()).toBe("Passed over: 2 no longer open.");
    expect(footer()).toEqual(["Cancel", "Record 1 payment"]);
    wrapper!.unmount();
    // With nothing open of any, nothing is recorded.
    await open({ ...reading, [HARBOR]: { ...harborOpen, invoices: [] }, [KESTREL]: { ...kestrelOpen, invoices: [] } });
    expect(payments()).toHaveLength(0);
    expect(win().find(".list-group").exists()).toBe(false);
    expect(win().get(".modal-body > p.small").text()).toBe("Passed over: 1 draft and 3 no longer open.");
    expect(footer()).toEqual(["Cancel", "Record payments"]);
    expect(recordButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(posted()).toEqual([]);
  });

  it("makes a payment of each customer's invoices in each currency, said with nothing passed over", async () => {
    const usd = invoice("INV-2026-0011", 12000);
    const cad = invoice("INV-2026-0012", 34000, { currency: "CAD" });
    await open({ ...reading, [HARBOR]: { ...harborOpen, invoices: [usd, cad] } }, [
      { customer: harborRef, currency: "USD", numbers: ["INV-2026-0011"] },
      { customer: harborRef, currency: "CAD", numbers: ["INV-2026-0012"] },
    ]);
    expect(asked(fetchMock).sort()).toEqual([CHOICES, HARBOR]);
    expect(payments().map((p) => p.get("legend").text())).toEqual([
      "Harbor & Pine Dental$120.00",
      "Harbor & Pine DentalCA$340.00",
    ]);
    expect(win().get(".modal-body > p.small").text()).toBe("Passed over: 1 draft.");
    wrapper!.unmount();
    await open(reading, two, []);
    expect(win().find(".modal-body > p.small").exists()).toBe(false);
  });

  it("records one payment for each customer, each for exactly what its invoices owe, then says what came of each", async () => {
    const answers = [
      () => json(harborPaid, 201),
      () =>
        json(
          {
            error: "INV-2026-0001 is not one of Kestrel Law's open invoices.",
            code: "validation_failed",
            details: { field: "invoices" },
          },
          422,
        ),
    ];
    const w = await open({ ...reading, [RECORD]: () => answers.shift()!() });
    await field<HTMLInputElement>("Paid on").setValue("2026-12-07");
    await field<HTMLSelectElement>("How").setValue("transfer");
    await field<HTMLInputElement>("Reference", payments()[0]!).setValue("Check 10482");
    await field<HTMLInputElement>("Email a receipt", payments()[1]!).setValue(false);
    await win().get("form").trigger("submit");
    expect(recordButton().element.disabled).toBe(true);
    // Enter again while it records sends nothing more.
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(posted()).toEqual([
      {
        customer: "harbor-pine-dental",
        amount: 80000,
        received_on: "2026-12-07",
        method: "transfer",
        reference: "Check 10482",
        invoices: [
          { number: "INV-2026-0002", amount: 50000 },
          { number: "INV-2026-0005", amount: 30000 },
        ],
        left_over: "",
        email_receipt: true,
        fields: {},
      },
      {
        customer: "kestrel-law",
        amount: 62000,
        received_on: "2026-12-07",
        method: "transfer",
        reference: "",
        invoices: [{ number: "INV-2026-0001", amount: 62000 }],
        left_over: "",
        email_receipt: false,
        fields: {},
      },
    ]);
    const said = win().findAll('[data-test="record-said"] li');
    expect(said.map((li) => li.text())).toEqual([
      "PAY-2026-0415 recorded: $800.00 from Harbor & Pine Dental.",
      "Nothing recorded from Kestrel Law. INV-2026-0001 is not one of Kestrel Law's open invoices.",
    ]);
    expect(said.map((li) => li.get("i").classes())).toEqual([
      expect.arrayContaining(["bi-check-circle-fill", "text-success"]),
      expect.arrayContaining(["bi-exclamation-triangle-fill", "text-danger"]),
    ]);
    expect(win().find("fieldset").exists()).toBe(false);
    expect(footer()).toEqual(["Close"]);
    expect(w.emitted("done")).toHaveLength(1);
    // Enter once it has said so records nothing again.
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(posted()).toHaveLength(2);
    expect(useToastsStore().items).toEqual([]);
  });

  it("emails no receipt for a customer whose invoices go nowhere, offering no switch", async () => {
    await open({ ...reading, [KESTREL]: { ...kestrelOpen, send_to: [] }, [RECORD]: () => json(kestrelPaid, 201) });
    expect(
      payments()[1]!
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Reference (optional)"]);
    await field<HTMLInputElement>("Email a receipt", payments()[0]!).setValue(false);
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(posted().map((p) => p.email_receipt)).toEqual([false, false]);
  });

  it("asks for the fields a payment from each customer must hold, and waits until each holds something", async () => {
    const batch = {
      var: "cheque_batch",
      name: "Cheque batch",
      kind: "text" as const,
      choices: [],
      required: true,
      required_when: "",
    };
    const banked = {
      var: "banked_at",
      name: "Banked at",
      kind: "several_of" as const,
      choices: ["Main", "Branch"],
      required: true,
      required_when: "",
    };
    await open({
      ...reading,
      [HARBOR]: { ...harborOpen, payment_fields: [batch] },
      [KESTREL]: { ...kestrelOpen, payment_fields: [banked] },
      [RECORD]: () => json(harborPaid, 201),
    });
    const harbor = payments()[0]!;
    expect(harbor.get('[data-field="cheque_batch"]').text()).toContain(
      "A custom field, set in Settings › Custom fields.",
    );
    expect(payments()[1]!.find('[data-field="banked_at"]').exists()).toBe(true);
    expect(recordButton().element.disabled).toBe(true);
    await field<HTMLInputElement>("Cheque batch", harbor).setValue("  ");
    expect(recordButton().element.disabled).toBe(true);
    await field<HTMLInputElement>("Cheque batch", harbor).setValue("B-7");
    expect(recordButton().element.disabled).toBe(true);
    await payments()[1]!.get('[data-field="banked_at"] input[type="checkbox"]').setValue(true);
    expect(recordButton().element.disabled).toBe(false);
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(posted().map((p) => p.fields)).toEqual([{ cheque_batch: "B-7" }, { banked_at: ["Main"] }]);
  });

  it("waits for the day it was paid", async () => {
    await open();
    await field<HTMLInputElement>("Paid on").setValue("");
    expect(recordButton().element.disabled).toBe(true);
  });

  it("says why what is open could not be read, and records nothing", async () => {
    await open({ ...reading, [KESTREL]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(win().get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(payments()).toHaveLength(0);
    expect(recordButton().element.disabled).toBe(true);
  });

  it("starts afresh each time it opens, from the invoices it is given then", async () => {
    const w = await open({ ...reading, [RECORD]: () => json(harborPaid, 201) });
    await field<HTMLInputElement>("Reference", payments()[0]!).setValue("Check 10482");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(footer()).toEqual(["Close"]);
    await w.setProps({ payments: [two[1]!], passedOver: [] });
    await reopen(w);
    await flushPromises();
    expect(payments().map((p) => p.get("legend").text())).toEqual(["Kestrel Law$620.00"]);
    expect(field<HTMLInputElement>("Reference", payments()[0]!).element.value).toBe("");
    expect(win().find(".modal-body > p.small").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Record 1 payment"]);
  });

  it("is closed from its own Cancel", async () => {
    const w = await open();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(posted()).toEqual([]);
  });

  it("keeps what is typed when what was read for it as it was opened before comes late", async () => {
    answer(fetchMock, reading);
    const kept = hold([CHOICES]);
    wrapper = mount(RecordPaymentsModal, {
      props: { open: false, payments: two, passedOver: [] },
      attachTo: document.body,
    });
    const shown = once(win().element, "shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
    await reopen(wrapper);
    await flushPromises();
    await field<HTMLInputElement>("Reference", payments()[0]!).setValue("Check 10482");
    kept.get(CHOICES)!();
    await flushPromises();
    expect(payments()).toHaveLength(2);
    expect(field<HTMLInputElement>("Reference", payments()[0]!).element.value).toBe("Check 10482");
  });

  it("pays no heed to what was read for it as it was opened before", async () => {
    let tries = 0;
    const failingFirst = () =>
      ++tries === 1 ? json({ error: "internal error", code: "internal_error" }, 500) : json(kestrelOpen);
    // Read as it was first opened, one answer comes once it has been opened again.
    answer(fetchMock, { ...reading, [KESTREL]: failingFirst });
    const kept = hold([CHOICES]);
    wrapper = mount(RecordPaymentsModal, {
      props: { open: false, payments: two, passedOver: [] },
      attachTo: document.body,
    });
    let shown = once(win().element, "shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
    await reopen(wrapper);
    await flushPromises();
    expect(payments()).toHaveLength(2);
    kept.get(CHOICES)!();
    await flushPromises();
    expect(payments()).toHaveLength(2);
    expect(win().find(".alert-danger").exists()).toBe(false);

    // One that could not be read, once it was opened again, says nothing either.
    wrapper.unmount();
    fetchMock.mockReset();
    tries = 0;
    answer(fetchMock, { ...reading, [KESTREL]: failingFirst });
    const failing = hold([KESTREL]);
    wrapper = mount(RecordPaymentsModal, {
      props: { open: false, payments: two, passedOver: [] },
      attachTo: document.body,
    });
    shown = once(win().element, "shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
    await reopen(wrapper);
    await flushPromises();
    failing.get(KESTREL)!();
    await flushPromises();
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(payments()).toHaveLength(2);
    expect(recordButton().element.disabled).toBe(false);
  });

  it.each([
    [
      "closed",
      async (w: VueWrapper) => {
        const hidden = once(win().element, "hidden.bs.modal");
        await w.setProps({ open: false });
        await hidden;
      },
    ],
    ["gone with its page", async (w: VueWrapper) => w.unmount()],
  ])("%s while it records, says what came of each in notices", async (_, away) => {
    const answers = [
      () => json(harborPaid, 201),
      () => json({ error: "Kestrel Law has no such invoice.", code: "validation_failed" }, 422),
    ];
    const done = vi.fn();
    const w = await open({ ...reading, [RECORD]: () => answers.shift()!() }, two, ["1 draft"], done);
    const kept = hold([RECORD]);
    await win().get("form").trigger("submit");
    await flushPromises();
    await away(w);
    kept.get(RECORD)!();
    await flushPromises();
    expect(done).toHaveBeenCalledTimes(1);
    expect(useToastsStore().items.map((t) => [t.kind, t.message])).toEqual([
      ["success", "PAY-2026-0415 recorded: $800.00 from Harbor & Pine Dental."],
      ["danger", "Nothing recorded from Kestrel Law. Kestrel Law has no such invoice."],
    ]);
  });
});
