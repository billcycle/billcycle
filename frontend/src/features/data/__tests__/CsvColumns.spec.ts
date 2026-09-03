// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import type { Column, Field } from "@/features/data/api";
import CsvColumns from "@/features/data/components/CsvColumns.vue";

import { customerColumns, customerFields, customerTargets } from "./imports";

type Props = { holds: string; columns: Column[]; targets: string[]; fields: Field[]; to: string[]; disabled?: boolean };
function show(props: Partial<Props> = {}) {
  return mount(CsvColumns, {
    props: {
      holds: "customers",
      columns: customerColumns,
      targets: customerTargets,
      fields: customerFields,
      to: customerColumns.map((c) => c.to),
      ...props,
    },
  });
}

describe("the matching table", () => {
  it("lists each column with its first row, and where it goes", () => {
    const w = show();
    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["In the file", "Goes to"]);
    expect(
      w
        .findAll("tbody tr")
        .map((tr) => [
          tr.get(".fw-semibold").text(),
          tr.get(".bc-set-csv-first").text(),
          tr.get("select").attributes("aria-label"),
          (tr.get("select").element as HTMLSelectElement).selectedOptions[0]!.text,
        ]),
    ).toEqual([
      ["Company", "Harbor & Pine Dental", "Where Company goes", "Name"],
      ["Contact", "Dana Whitlock", "Where Contact goes", "Contact name"],
      ["Email", "office@harborpine.example", "Where Email goes", "Email"],
      ["City", "Portland", "Where City goes", "Town or city"],
      ["State", "ME", "Where State goes", "State or region"],
      ["Terms", "Net 30", "Where Terms goes", "Payment terms"],
      ["Currency", "USD", "Where Currency goes", "Currency"],
      ["Language", "en", "Where Language goes", "Language"],
      ["Client since", "2023-04-11", "Where Client since goes", "Customer since"],
      ["Account manager", "Alex Rivera", "Where Account manager goes", "Custom field: Account manager"],
      ["Fax", "Empty in the first row", "Where Fax goes", "Don't bring"],
    ]);
  });

  it("offers Don't bring, then BillCycle's fields in the server's order, then each custom field", () => {
    const options = show()
      .get("select")
      .findAll("option")
      .map((o) => [o.attributes("value"), o.text()]);
    expect(options).toEqual([
      ["", "Don't bring"],
      ["name", "Name"],
      ["contact", "Contact name"],
      ["email", "Email"],
      ["send_to", "More emails for invoices"],
      ["phone", "Phone"],
      ["street", "Street"],
      ["street2", "Street, second line"],
      ["city", "Town or city"],
      ["region", "State or region"],
      ["postcode", "Postcode"],
      ["country", "Country"],
      ["terms", "Payment terms"],
      ["currency", "Currency"],
      ["language", "Language"],
      ["since", "Customer since"],
      ["tax_exempt", "Tax exempt"],
      ["tax_id", "VAT number"],
      ["field:2", "Custom field: Account manager"],
      ["field:5", "Custom field: Preferred contact"],
    ]);
  });

  // Each kind words its own fields, and a field the words do not know yet is shown by its key.
  const kinds: { holds: string; targets: string[]; want: string[] }[] = [
    {
      holds: "invoices",
      targets: ["number", "customer", "status", "issued_on", "due_on", "description", "price", "total"],
      want: ["Number", "Customer", "Status", "Issued on", "Due on", "Item", "Unit price", "Total"],
    },
    {
      holds: "payments",
      targets: ["invoices", "customer", "amount", "received_on", "method", "reference"],
      want: ["Invoices", "Customer", "Amount", "Received on", "Method", "Reference"],
    },
    {
      holds: "products",
      targets: ["name", "sku", "kind", "description", "unit", "price", "currency", "taxable"],
      want: ["Name", "SKU", "Kind", "Description", "Unit", "Price", "Currency", "Taxable"],
    },
    { holds: "products", targets: ["colour"], want: ["colour"] },
  ];
  for (const k of kinds) {
    it(`words the fields of ${k.holds}: ${k.want.join(", ")}`, () => {
      const options = show({
        holds: k.holds,
        columns: [{ name: "One", first: "1", to: "" }],
        targets: k.targets,
        fields: [],
        to: [""],
      })
        .get("select")
        .findAll("option")
        .map((o) => o.text());
      expect(options).toEqual(["Don't bring", ...k.want]);
    });
  }

  it("says where a column goes once it is chosen, and changes nothing itself", async () => {
    const to = customerColumns.map((c) => c.to);
    const w = show({ to });
    await w.findAll("select")[10]!.setValue("phone");
    await w.findAll("select")[0]!.setValue("");
    expect(w.emitted("update:to")).toEqual([[[...to.slice(0, 10), "phone"]], [["", ...to.slice(1)]]]);
    expect(to[10]).toBe("");
    // A column the page has said nothing of yet is shown as not brought.
    const short = show({ to: [] });
    expect((short.findAll("select")[0]!.element as HTMLSelectElement).value).toBe("");
  });

  it("can be left alone while a step is asked for", () => {
    expect(show({ disabled: true }).findAll("select:disabled")).toHaveLength(customerColumns.length);
    expect(show().findAll("select:disabled")).toHaveLength(0);
  });
});
