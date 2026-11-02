// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, h, ref } from "vue";

import LinesEditor from "@/features/invoices/components/LinesEditor.vue";
import { blankRow, discountRow, type Row } from "@/features/invoices/lines";

let wrapper: VueWrapper | null = null;
// jsdom's own offsetParent, which a test that lays the page out for itself puts back.
const offsetParent = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "offsetParent")!;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  Object.defineProperty(HTMLElement.prototype, "offsetParent", offsetParent);
});

const item = (more: Partial<Row>): Row => ({ ...blankRow("en-US"), ...more });
const cabling = item({ description: "Cabling", details: "Two floors", quantity: "2", price: "150.00", taxable: true });
const survey = item({ description: "Survey", price: "300" });
const loyalty: Row = { ...discountRow("Loyalty"), off: "10" };

// The editor in a page that holds its rows, with what the server worked out and what it refused.
function open(
  start: Row[],
  amounts: (number | null)[] = [],
  refused: Record<string, string> = {},
  currency = "USD",
  billed = false,
  project = "",
): { rows: () => Row[]; editor: () => InstanceType<typeof LinesEditor> } {
  const rows = ref<Row[]>(start.map((r) => ({ ...r })));
  const editor = ref<InstanceType<typeof LinesEditor> | null>(null);
  const Host = defineComponent({
    setup() {
      return () =>
        h(LinesEditor, {
          ref: editor,
          rows: rows.value,
          "onUpdate:rows": (next: Row[]) => (rows.value = next),
          amounts,
          currency,
          errorOf: (key: number, part: string) => refused[`${key}.${part}`] ?? "",
          billed,
          project,
        });
    },
  });
  wrapper = mount(Host, { attachTo: document.body });
  return { rows: () => rows.value, editor: () => editor.value! };
}

const table = () => wrapper!.get("table");
const tableRows = () => table().findAll("tbody tr");
const phone = () => wrapper!.get("ul.list-group");

describe("the lines of a draft being written", () => {
  it("has each item's fields and what it comes to, and a discount's, in the table", () => {
    open([cabling, loyalty, survey], [30_000, -3000, null]);
    expect(
      table()
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Move", "Item", "Qty", "Rate", "Tax", "Amount", "Remove"]);
    const [first, second, third] = tableRows();
    expect((first!.get('[data-part="description"]').element as HTMLInputElement).value).toBe("Cabling");
    expect((first!.get("textarea").element as HTMLTextAreaElement).value).toBe("Two floors");
    expect(first!.get(".input-group-text").text()).toBe("$");
    expect((first!.get('input[aria-label="Quantity"]').element as HTMLInputElement).value).toBe("2");
    expect((first!.get('input[aria-label="Rate"]').element as HTMLInputElement).value).toBe("150.00");
    expect((first!.get('select[aria-label="Tax"]').element as HTMLSelectElement).value).toBe("true");
    expect(first!.get(".bc-money").text()).toBe("$300.00");
    expect(first!.get(".bc-handle button").attributes("aria-label")).toBe(
      "Move line 1: drag it, or press the up or down arrow",
    );
    // A discount: what it is for and what it takes off, untaxed, below zero.
    expect(second!.find("textarea").exists()).toBe(false);
    expect((second!.get('[data-part="off"]').element as HTMLInputElement).value).toBe("10");
    // Its two fields are named apart, so that a screen reader does not hear "Discount" twice.
    expect(second!.get('[data-part="description"]').attributes("aria-label")).toBe("Discount");
    expect(second!.get('[data-part="off"]').attributes("aria-label")).toBe("How much is taken off");
    expect(
      second!
        .get('select[aria-label="Taken off as"]')
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["%", "$"]);
    expect(second!.findAll("td")[4]!.text()).toBe("—");
    expect(second!.get(".bc-money").text()).toBe("−$30.00");
    // Not worked out yet.
    expect(third!.get(".bc-money").text()).toBe("—");
    expect(third!.get(".bc-money").classes()).toContain("text-body-secondary");
  });

  it("has the same on a phone, a line at a time, without a handle", () => {
    open([cabling, loyalty], [30_000, null], {}, "EUR");
    const lines = phone().findAll("li");
    expect(lines).toHaveLength(2);
    expect(lines[0]!.find(".bc-handle").exists()).toBe(false);
    expect(lines[0]!.get(".input-group-text").text()).toBe("€");
    expect(lines[0]!.get(".bc-money").text()).toBe("€300.00");
    expect(
      lines[1]!
        .get('select[aria-label="Taken off as"]')
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["%", "€"]);
    expect(lines[1]!.get(".bc-money").text()).toBe("—");
  });

  it.each([
    ["in the table", () => tableRows()],
    ["on a phone", () => phone().findAll("li")],
  ])("changes a line as it is typed %s", async (_where, lines) => {
    const { rows } = open([cabling, loyalty]);
    const [line, discount] = lines();
    await line!.get('[data-part="description"]').setValue("Cabling, upstairs");
    await line!.get("textarea").setValue("Three floors");
    await line!.get('input[aria-label="Quantity"]').setValue("3");
    await line!.get('input[aria-label="Rate"]').setValue("175.00");
    await line!.get('select[aria-label="Tax"]').setValue("false");
    await discount!.get('[data-part="description"]').setValue("New customer");
    await discount!.get('[data-part="off"]').setValue("25");
    await discount!.get('select[aria-label="Taken off as"]').setValue("amount");
    expect(rows()[0]).toMatchObject({
      description: "Cabling, upstairs",
      details: "Three floors",
      quantity: "3",
      price: "175.00",
      taxable: false,
    });
    expect(rows()[1]).toMatchObject({ description: "New customer", off: "25", by: "amount" });
  });

  it("says the hours a line bills of the project's time, in the table and on a phone", () => {
    const timed: Row = { ...survey, timeRef: "a".repeat(32), minutes: 555 };
    const milestone: Row = { ...survey, timeRef: "milestone-3", minutes: 0 };
    open([timed, milestone, survey], [], {}, "USD", false, "Office move, network and phones");
    expect(
      table()
        .findAll("[data-test=time-chip]")
        .map((c) => c.text()),
    ).toEqual(["9.25 h from Office move, network and phones"]);
    expect(table().find("[data-test=time-chip] .badge").classes()).toContain("bg-primary-subtle");
    expect(phone().findAll("[data-test=time-chip]")).toHaveLength(1);
  });

  it("gives the details the rows they need, up to three", () => {
    open([
      item({ details: "x".repeat(120) }),
      item({ details: "one\ntwo" }),
      item({ details: "x".repeat(400) }),
      item({ details: "" }),
    ]);
    expect(
      table()
        .findAll("textarea")
        .map((ta) => ta.attributes("rows")),
    ).toEqual(["3", "2", "3", "1"]);
    expect(
      phone()
        .findAll("textarea")
        .map((ta) => ta.attributes("rows")),
    ).toEqual(["3", "2", "3", "1"]);
  });

  it("says at once what was typed so that it cannot be read, under the field it was typed in", () => {
    open([
      item({ description: "Call", quantity: "two", price: "lots" }),
      { ...discountRow("Loyalty"), off: "half" },
      { ...discountRow("Loyalty"), by: "amount", off: "a little" },
    ]);
    const [first, second, third] = tableRows();
    expect(first!.get('input[aria-label="Quantity"]').classes()).toContain("is-invalid");
    expect(first!.findAll(".invalid-feedback").map((d) => d.text())).toEqual([
      "Type a quantity, such as 1 or 2.5.",
      "Type the rate as a number, such as 125.00.",
    ]);
    expect(second!.get(".invalid-feedback").text()).toBe("Type a percent, such as 10 or 12.5.");
    expect(third!.get(".invalid-feedback").text()).toBe("Type the amount as a number, such as 125.00.");
    expect(phone().findAll("li")[2]!.get(".invalid-feedback").text()).toBe(
      "Type the amount as a number, such as 125.00.",
    );
  });

  it("says what the server refused under the field it names, the line's product and kind under what it is", () => {
    const rows = [cabling, survey, loyalty, item({ description: "Plan" })].map((r, i) => ({ ...r, key: 900 + i }));
    open(rows, [], {
      "900.details": "Details are 2,000 characters at most.",
      "900.quantity": "A quantity is above nothing.",
      "900.unit_price": "A rate is 10,000,000.00 at most.",
      "901.product": "There is no product web-care.",
      "902.discount": "A discount takes off 100% at most.",
      "903.kind": "A line is an item or a discount.",
    });
    const [first, second, third, fourth] = tableRows();
    expect(first!.findAll(".invalid-feedback").map((d) => d.text())).toEqual([
      "Details are 2,000 characters at most.",
      "A quantity is above nothing.",
      "A rate is 10,000,000.00 at most.",
    ]);
    expect(first!.get(".input-group").classes()).toContain("has-validation");
    expect(second!.get(".invalid-feedback").text()).toBe("There is no product web-care.");
    expect(second!.get('[data-part="description"]').classes()).toContain("is-invalid");
    expect(third!.get(".invalid-feedback").text()).toBe("A discount takes off 100% at most.");
    expect(fourth!.get(".invalid-feedback").text()).toBe("A line is an item or a discount.");
    expect(phone().findAll("li")[0]!.findAll(".invalid-feedback")).toHaveLength(3);
  });

  it("takes a line away, from the table or on a phone", async () => {
    const { rows } = open([cabling, survey, loyalty]);
    await tableRows()[1]!.get('button[aria-label="Remove the line"]').trigger("click");
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Loyalty"]);
    await phone().findAll("li")[0]!.get('button[aria-label="Remove the line"]').trigger("click");
    expect(rows().map((r) => r.description)).toEqual(["Loyalty"]);
  });

  it("moves a line with the arrows on its handle, keeps the focus on it, and says where it went", async () => {
    const { rows } = open([cabling, survey, loyalty]);
    await tableRows()[0]!.get(".bc-handle button").trigger("keydown", { key: "ArrowDown" });
    await flushPromises();
    expect(rows().map((r) => r.description)).toEqual(["Survey", "Cabling", "Loyalty"]);
    expect(wrapper!.get('[aria-live="polite"]').text()).toBe("Line 2 of 3.");
    expect(document.activeElement).toBe(tableRows()[1]!.get(".bc-handle button").element);
    await tableRows()[1]!.get(".bc-handle button").trigger("keydown", { key: "ArrowUp" });
    await flushPromises();
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Survey", "Loyalty"]);
    expect(wrapper!.get('[aria-live="polite"]').text()).toBe("Line 1 of 3.");
    // Nothing is above the first, or below the last.
    await tableRows()[0]!.get(".bc-handle button").trigger("keydown", { key: "ArrowUp" });
    await tableRows()[2]!.get(".bc-handle button").trigger("keydown", { key: "ArrowDown" });
    await flushPromises();
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Survey", "Loyalty"]);
  });

  it("is dragged by its handle alone, ruled where it would go, and dropped there", async () => {
    const { rows } = open([cabling, survey, loyalty]);
    const handle = () => tableRows()[0]!.get(".bc-handle button");
    expect(tableRows()[0]!.attributes("draggable")).toBe("false");
    await handle().trigger("mousedown");
    expect(tableRows()[0]!.attributes("draggable")).toBe("true");
    await handle().trigger("mouseup");
    expect(tableRows()[0]!.attributes("draggable")).toBe("false");

    // Over a row before anything is dragged, nothing is ruled.
    await tableRows()[1]!.trigger("dragover", { clientY: 5 });
    expect(tableRows()[1]!.classes()).not.toContain("bc-drop-below");

    await handle().trigger("mousedown");
    const carried: Record<string, string> = {};
    const dataTransfer = { setData: (type: string, value: string) => (carried[type] = value), effectAllowed: "" };
    await tableRows()[0]!.trigger("dragstart", { dataTransfer });
    expect(carried["text/plain"]).toBe(String(rows()[0]!.key));
    expect(dataTransfer.effectAllowed).toBe("move");
    expect(tableRows()[0]!.classes()).toContain("bc-dragging");
    await tableRows()[2]!.trigger("dragover", { clientY: 0 });
    expect(tableRows()[2]!.classes()).toContain("bc-drop-above");
    await tableRows()[2]!.trigger("dragover", { clientY: 5 });
    expect(tableRows()[2]!.classes()).toContain("bc-drop-below");
    // The row being dragged is never ruled.
    await tableRows()[0]!.trigger("dragover", { clientY: 5 });
    expect(tableRows()[0]!.classes()).not.toContain("bc-drop-below");
    await tableRows()[2]!.trigger("dragover", { clientY: 5 });
    await tableRows()[2]!.trigger("drop");
    expect(rows().map((r) => r.description)).toEqual(["Survey", "Loyalty", "Cabling"]);
    expect(wrapper!.get('[aria-live="polite"]').text()).toBe("Line 3 of 3.");
    expect(tableRows().some((tr) => tr.classes().some((c) => c.startsWith("bc-drop")))).toBe(false);
    expect(tableRows()[2]!.attributes("draggable")).toBe("false");

    // Up, above a row; and a drag that ends anywhere else moves nothing.
    await tableRows()[2]!.trigger("dragstart");
    await tableRows()[0]!.trigger("dragover", { clientY: 0 });
    await tableRows()[0]!.trigger("drop");
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Survey", "Loyalty"]);
    await tableRows()[1]!.trigger("dragstart");
    await tableRows()[0]!.trigger("dragover", { clientY: 5 });
    await tableRows()[1]!.trigger("dragend");
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Survey", "Loyalty"]);
    await tableRows()[0]!.trigger("drop");
    expect(rows().map((r) => r.description)).toEqual(["Cabling", "Survey", "Loyalty"]);
  });

  it("puts the focus in a line's field as the line is drawn at this width", async () => {
    const { rows, editor } = open([cabling, loyalty]);
    // jsdom lays nothing out, so the table is taken to be the one on the screen.
    Object.defineProperty(HTMLElement.prototype, "offsetParent", {
      configurable: true,
      get(this: HTMLElement) {
        return this.closest("table") ? document.body : null;
      },
    });
    await editor().focus(rows()[0]!.key, "description");
    expect(document.activeElement).toBe(tableRows()[0]!.get('[data-part="description"]').element);
    await editor().focus(rows()[1]!.key, "off");
    expect(document.activeElement).toBe(tableRows()[1]!.get('[data-part="off"]').element);
    await editor().focus(12345, "off");
    expect(document.activeElement).toBe(tableRows()[1]!.get('[data-part="off"]').element);
  });
});

describe("the lines of a quote being written", () => {
  const hosting = item({ description: "Hosting", price: "150.00", monthly: true });

  it("says of each line whether it is billed once or every month, after the item, and a month's for one every month", async () => {
    const { rows } = open([cabling, hosting, loyalty], [30_000, 15_000, -3000], {}, "USD", true);
    expect(
      table()
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Move", "Item", "Billed", "Qty", "Rate", "Tax", "Amount", "Remove"]);
    const [first, second, third] = tableRows();
    const billed = (tr: typeof first) => tr!.get('select[aria-label="Billed"]');
    expect(
      billed(first)
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["One-time", "Every month"]);
    expect((billed(first).element as HTMLSelectElement).value).toBe("false");
    expect((billed(second).element as HTMLSelectElement).value).toBe("true");
    expect(first!.get(".bc-money").text()).toBe("$300.00");
    expect(second!.get(".bc-money").text()).toBe("$150.00/mo");
    // A discount comes off what is billed once, which its row says in place of the choice.
    expect(third!.find('select[aria-label="Billed"]').exists()).toBe(false);
    expect(third!.findAll("td")[2]!.text()).toBe("One-time");
    expect(third!.get(".bc-money").text()).toBe("−$30.00");

    await billed(first).setValue("true");
    expect(rows()[0]!.monthly).toBe(true);
    expect(tableRows()[0]!.get(".bc-money").text()).toBe("$300.00/mo");
  });

  it("has the choice on a phone above the quantity, and none for a discount", async () => {
    const { rows } = open([hosting, loyalty], [15_000, null], {}, "USD", true);
    const [first, second] = phone().findAll("li");
    const select = first!.get('select[aria-label="Billed"]');
    expect(select.element.closest(".col-12")).not.toBeNull();
    expect(first!.get(".bc-money").text()).toBe("$150.00/mo");
    expect(second!.find('select[aria-label="Billed"]').exists()).toBe(false);
    await select.setValue("false");
    expect(rows()[0]!.monthly).toBe(false);
    expect(phone().findAll("li")[0]!.get(".bc-money").text()).toBe("$150.00");
  });

  it("asks nothing of an invoice's lines, which are billed once", () => {
    open([{ ...cabling, monthly: true }], [30_000]);
    expect(wrapper!.find('select[aria-label="Billed"]').exists()).toBe(false);
    expect(tableRows()[0]!.get(".bc-money").text()).toBe("$300.00");
  });
});
