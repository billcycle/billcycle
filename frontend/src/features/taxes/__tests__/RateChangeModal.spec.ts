// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { json } from "@/__tests__/staff";
import type { EUCountry, Region, TaxPage } from "@/features/taxes/api";
import RateChangeModal from "@/features/taxes/components/RateChangeModal.vue";

import { button, europe, field, footer, maine, once, page, quebec, submit, under, vermont, win } from "./taxes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // The day a change starts is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const answered: TaxPage = page({ today: "2026-12-09" });
const CHANGE = "POST /admin/taxes/regions/1/rates";

async function open(region: Region | null = vermont, answers: Answers = { [CHANGE]: () => json(answered, 201) }) {
  answer(fetchMock, answers);
  wrapper = mount(RateChangeModal, { props: { open: false, region, today: "2026-12-08" }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

// changing is Vermont with a change of its rate set already.
const changing: Region = {
  ...vermont,
  taxes: [{ ...vermont.taxes[0]!, next: { rate: "6.5", from: "2027-07-01" } }],
};

const list = () =>
  win()
    .findAll("li")
    .map((li) => li.text());

describe("Change of a state's sales tax", () => {
  it("starts at New Year's Day, and changes the rate from the day chosen", async () => {
    const w = await open();
    expect(win().get(".modal-title").text()).toBe("Change Vermont sales tax");
    const rate = field("New rate");
    expect(rate.element.value).toBe("");
    expect(document.activeElement).toBe(rate.element);
    expect(win().get(".form-text").text()).toBe("Now 6%");
    const from = field("From");
    expect(from.element.value).toBe("2027-01-01");
    expect(from.attributes("min")).toBe("2026-12-08");
    expect(under("From")).toBe("Invoices issued before keep 6%");
    expect(list()).toEqual([
      "Drafts, and invoices from subscriptions, issued from then on use the new rate, for the 5 customers in Vermont.",
      "The towns’ 1% local tax stays as it is.",
      "Invoices already sent keep the rate they were sent with.",
    ]);
    expect(footer()).toEqual(["Cancel", "Change from Jan 1, 2027"]);

    await rate.setValue(" 6.5% ");
    await submit();
    expect(sent(fetchMock, CHANGE)).toEqual({ rate: "6.5", from: "2027-01-01" });
    expect(w.emitted("saved")).toEqual([[answered, "Vermont sales tax changes to 6.5% on Jan 1, 2027.", ""]]);
  });

  it.each([
    ["6,25 %", "6.25", "6,25\u00a0%"],
    ["9.975", "9.975", "9,975\u00a0%"],
  ])("takes %j in German as %j, and says it as German writes it", async (typed, rate, said) => {
    readIn("de");
    const w = await open(changing);
    expect(field("New rate").element.value).toBe("6,5");
    expect(field("New rate").attributes("placeholder")).toBe("0,000");
    await field("New rate").setValue(typed);
    await submit();
    expect(sent(fetchMock, CHANGE)).toEqual({ rate, from: "2027-07-01" });
    expect(w.emitted("saved")![0]![1]).toContain(` to ${said} on `);
  });

  it("tells of a change saved after the window was closed while it was being saved", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(vermont, {
      [CHANGE]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await field("New rate").setValue("6.5");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("saved")).toBeUndefined();
    release(json(answered, 201));
    await flushPromises();
    expect(w.emitted("saved")).toEqual([[answered, "Vermont sales tax changes to 6.5% on Jan 1, 2027.", ""]]);
  });

  it("says a change from today as starting today, and a day this year without its year", async () => {
    const w = await open();
    await field("New rate").setValue("6.25");
    await field("From").setValue("2026-12-20");
    expect(footer()[1]).toBe("Change from Dec 20");
    await field("From").setValue("2026-12-08");
    expect(footer()[1]).toBe("Change from Dec 8");
    await submit();
    expect(w.emitted("saved")).toEqual([[answered, "Vermont sales tax is 6.25% from today.", ""]]);
  });

  it("starts from the change set, and takes it back when the state's own rate is typed for its day", async () => {
    const w = await open(changing);
    expect(field("New rate").element.value).toBe("6.5");
    expect(field("From").element.value).toBe("2027-07-01");
    await field("New rate").setValue("6");
    await submit();
    expect(sent(fetchMock, CHANGE)).toEqual({ rate: "6", from: "2027-07-01" });
    expect(w.emitted("saved")).toEqual([
      [answered, "Vermont sales tax stays 6%.", "The change set for Jul 1, 2027 is taken back."],
    ]);
  });

  it("moves a change set to another day as a change", async () => {
    const w = await open(changing);
    await field("From").setValue("2027-04-01");
    await submit();
    expect(w.emitted("saved")).toEqual([[answered, "Vermont sales tax changes to 6.5% on Apr 1, 2027.", ""]]);
  });

  it("says who it reaches, one customer or none, and towns at several rates", async () => {
    await open({
      ...vermont,
      customers: 1,
      locals: [
        { town: "Burlington", rate: "1" },
        { town: "Killington", rate: "2" },
      ],
    });
    expect(list()).toEqual([
      "Drafts, and invoices from subscriptions, issued from then on use the new rate, for the one customer in Vermont.",
      "The towns’ local rates stay as they are.",
      "Invoices already sent keep the rate they were sent with.",
    ]);
    wrapper!.unmount();
    await open({ ...maine, customers: 0 });
    expect(list()).toEqual([
      "Drafts, and invoices from subscriptions, issued from then on use the new rate; no customer is in Maine yet.",
      "Invoices already sent keep the rate they were sent with.",
    ]);
  });

  it("names the open quotes the rate taxes with their customers, three at most", async () => {
    const customers = ["Harbor & Pine Dental", "Kestrel Law", "Osprey Marine", "Quarry Hill Farm"];
    const quoted = (n: number) => ({
      ...maine,
      customers: 0,
      quotes: customers.slice(0, n).map((customer, i) => ({ number: `QUO-2026-009${i}`, customer })),
    });
    await open(quoted(1));
    expect(list().at(-1)).toBe(
      "Open quote QUO-2026-0090 (Harbor & Pine Dental) shows the rate it was sent with until it is sent again.",
    );
    wrapper!.unmount();
    await open(quoted(3));
    expect(list().at(-1)).toBe(
      "Open quotes QUO-2026-0090 (Harbor & Pine Dental), QUO-2026-0091 (Kestrel Law), and QUO-2026-0092 (Osprey Marine) show the rate they were sent with until they are sent again.",
    );
    wrapper!.unmount();
    await open(quoted(4));
    expect(list().at(-1)).toBe(
      "Open quotes QUO-2026-0090 (Harbor & Pine Dental), QUO-2026-0091 (Kestrel Law), and 2 more show the rate they were sent with until they are sent again.",
    );
  });

  it("asks which of a place's taxes, each starting from its own rate and the change set for it", async () => {
    const w = await open(quebec, { "POST /admin/taxes/regions/5/rates": () => json(answered, 201) });
    expect(win().get(".modal-title").text()).toBe("Change Quebec GST");
    const which = field("Tax");
    expect(which.findAll("option").map((o) => o.text())).toEqual(["GST", "QST"]);
    expect([field("New rate").element.value, field("From").element.value]).toEqual(["", "2027-01-01"]);
    expect(win().get(".form-text").text()).toBe("Now 5%");

    await which.setValue("5");
    expect(win().get(".modal-title").text()).toBe("Change Quebec QST");
    expect([field("New rate").element.value, field("From").element.value]).toEqual(["10", "2027-01-01"]);
    expect(win().get(".form-text").text()).toBe("Now 9.975%");
    expect(list()).toEqual([
      "Drafts, and invoices from subscriptions, issued from then on use the new rate, for the 3 customers in Quebec.",
      "Invoices already sent keep the rate they were sent with.",
    ]);
    await field("New rate").setValue("9.975");
    await submit();
    expect(sent(fetchMock, "POST /admin/taxes/regions/5/rates")).toEqual({ rate: "9.975", from: "2027-01-01" });
    expect(w.emitted("saved")).toEqual([
      [answered, "Quebec QST stays 9.975%.", "The change set for Jan 1, 2027 is taken back."],
    ]);
  });

  it("waits for a day before it can be sent", async () => {
    await open();
    await field("From").setValue("");
    expect(footer()).toEqual(["Cancel", "Change"]);
    expect(button("Change").attributes("disabled")).toBe("");
  });

  it("does nothing with no state to change", async () => {
    const w = await open(null);
    expect(win().find("input").exists()).toBe(false);
    await submit(false);
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.emitted("saved")).toBeUndefined();
  });
});

describe("Change of the VAT of a country in the European Union", () => {
  const RATES = "/admin/taxes/eu/DE/rates";
  const germany = (more: Partial<EUCountry> = {}): EUCountry =>
    europe({ DE: { customers: 2, ...more } }).countries.find((c) => c.country === "DE")!;
  async function change(eu: EUCountry, answers: Answers) {
    const w = await open(null, answers);
    await w.setProps({ open: false });
    await once(win().element, "hidden.bs.modal");
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true, eu });
    await shown;
    return w;
  }

  it("sets a rate in place of the standard one from the day chosen", async () => {
    const w = await change(germany(), { [`POST ${RATES}`]: () => json(answered, 201) });
    expect(win().get(".modal-title").text()).toBe("Change Germany VAT");
    expect(under("New rate")).toBe("Now 19%");
    expect(win().text()).not.toContain("Use the standard");
    expect(list()[0]).toBe(
      "Drafts, and invoices from subscriptions, issued from then on use the new rate, for the 2 customers in Germany.",
    );
    await field("New rate").setValue("21");
    await submit();
    expect(sent(fetchMock, `POST ${RATES}`)).toEqual({ rate: "21", from: "2027-01-01" });
    expect(w.emitted("saved")).toEqual([[answered, "Germany VAT changes to 21% on Jan 1, 2027.", ""]]);
  });

  it("goes back to the standard rate", async () => {
    const quotes = [{ number: "QUO-2026-0090", customer: "Werk Drei" }];
    const w = await change(germany({ rate: "7", own: true, quotes }), { [`DELETE ${RATES}`]: answered });
    expect(list()).toContain(
      "Open quote QUO-2026-0090 (Werk Drei) shows the rate it was sent with until it is sent again.",
    );
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Use the standard 19%").trigger("click");
    await hidden;
    expect(w.emitted("saved")).toEqual([[answered, "Germany VAT is back at its standard rate, 19%.", ""]]);
  });
});

describe("a refusal of a change", () => {
  const refused = (field: string, error: string) => () =>
    json({ error, code: "invalid", details: field ? { field } : {} }, 422);

  it("is said under the field it names, or over the window", async () => {
    const w = await open(vermont, { [CHANGE]: refused("from", "A rate changes from today at the earliest.") });
    await field("New rate").setValue("7");
    await submit(false);
    expect(field("From").classes()).toContain("is-invalid");
    expect(under("From")).toBe("A rate changes from today at the earliest.");
    expect(w.emitted("saved")).toBeUndefined();

    answer(fetchMock, { [CHANGE]: refused("rate", "That is not a rate.") });
    await submit(false);
    expect(win().get(".input-group .invalid-feedback").text()).toBe("That is not a rate.");
    expect(under("From")).toBe("Invoices issued before keep 6%");

    answer(fetchMock, { [CHANGE]: refused("", "Vermont is not listed.") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Vermont is not listed.");
  });
});
