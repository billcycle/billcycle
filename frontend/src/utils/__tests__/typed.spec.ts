// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { reactive, ref, toRefs } from "vue";

import { keepTyped } from "@/utils/typed";

describe("keepTyped", () => {
  it("takes what the answer says of each field, but for what was changed since it was asked for", () => {
    const form = reactive({ name: "Ada ", phone: "", city: "Columbus", terms: 30, taxed: true });
    const take = keepTyped(form);
    form.phone = "614-555-0142";
    form.terms = 45;
    expect(take({ name: "Ada", phone: "", terms: 30, taxed: false })).toEqual(["phone", "terms"]);
    expect(form).toEqual({ name: "Ada", phone: "614-555-0142", city: "Columbus", terms: 45, taxed: false });
  });

  it("takes what the answer says of a field changed and put back", () => {
    const form = { name: "Ada " };
    const take = keepTyped(form);
    form.name = "Ada L";
    form.name = "Ada ";
    expect(take({ name: "Ada" })).toEqual([]);
    expect(form.name).toBe("Ada");
  });

  it("takes a list as one field, changed when anything in it is", () => {
    const form = reactive({ sent: [{ to: "ap@example.com" }], lines: [{ text: "Hosting" }] });
    const take = keepTyped(form);
    form.lines[0]!.text = "Hosting, May";
    form.lines.push({ text: "Support" });
    expect(take({ sent: [], lines: [{ text: "Hosting" }] })).toEqual(["lines"]);
    expect(form).toEqual({ sent: [], lines: [{ text: "Hosting, May" }, { text: "Support" }] });
  });

  it("takes each field of a record of fields by itself", () => {
    const values = ref<Record<string, string | string[]>>({ po_number: "PO 7 ", regions: ["Ohio"], notes: "" });
    const form = reactive({ ...toRefs(reactive({ name: "Ada" })), values });
    const take = keepTyped(form, "values");
    values.value.notes = "Call first";
    form.name = "Ada L";
    const answer = { po_number: "PO 7", notes: "", regions: ["Ohio", "Texas"], since: "2020" };
    expect(take({ name: "Ada", values: answer })).toEqual(["name", "values.notes"]);
    expect(values.value).toEqual({ po_number: "PO 7", regions: ["Ohio", "Texas"], notes: "Call first", since: "2020" });
    expect(take({ name: "Ada" })).toEqual(["name"]);
  });

  it("takes any other record whole, where there was one and where there was none", () => {
    const form = {
      copy: { id: 3, name: "certificate.pdf" } as { id: number; name: string } | null,
      logo: null as { id: number } | null,
      icon: { id: 5 } as { id: number } | null,
    };
    const take = keepTyped(form);
    form.copy = { id: 4, name: "certificate.pdf" };
    expect(take({ copy: { id: 3, name: "Certificate.pdf" }, logo: { id: 9 }, icon: null })).toEqual(["copy"]);
    expect(form).toEqual({ copy: { id: 4, name: "certificate.pdf" }, logo: { id: 9 }, icon: null });
  });

  it("takes one answer after another, each but for what was typed since the last", () => {
    const form = reactive({ name: "Ada", lines: [{ text: "Hosting" }] });
    const take = keepTyped(form);
    const lines = [{ text: "Support" }];
    expect(take({ name: "Ada L", lines })).toEqual([]);
    form.lines[0]!.text = "Support, May";
    expect(take({ name: "Ada Lovelace", lines: [] })).toEqual(["lines"]);
    expect(take({ name: "Ada", lines: [] })).toEqual(["lines"]);
    expect(form).toEqual({ name: "Ada", lines: [{ text: "Support, May" }] });
  });

  it("starts from a form that holds nothing yet", () => {
    const form: Record<string, string> = {};
    const take = keepTyped(form);
    form.host = "mail.example.com";
    expect(take({ host: "smtp.example.com", port: "587" })).toEqual(["host"]);
    expect(form).toEqual({ host: "mail.example.com", port: "587" });
  });
});
