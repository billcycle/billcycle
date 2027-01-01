// SPDX-License-Identifier: Apache-2.0
import { afterEach, describe, expect, it, vi } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { Applied, Tax } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { i18n } from "@/i18n";
import { setBusinessZone } from "@/utils/dates";

afterEach(() => {
  vi.useRealTimers();
});

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useTaxWords> {
  let got: ReturnType<typeof useTaxWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useTaxWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

const state = (region: string, rate: string): Applied => ({ kind: "state", region, town: "", name: "", rate });
const local = (town: string, rate: string): Applied => ({ kind: "local", region: "VT", town, name: "", rate });
const tax = (more: Partial<Tax>): Tax => ({ by: "location", rates: [], none: "", bad_number: false, ...more });

describe("sales tax in words", () => {
  it("names a state, a country and a place, and says a code it has no name for as it is", () => {
    const w = words();
    expect(w.state("VT")).toBe("Vermont");
    expect(w.state("DC")).toBe("District of Columbia");
    expect(w.state("ZZ")).toBe("ZZ");
    expect(w.country("CA")).toBe("Canada");
    expect(w.country("")).toBe("");
    expect(w.place("US", "NH")).toBe("New Hampshire");
    expect(w.place("CA", "ON")).toBe("Ontario");
    expect(w.place("CA", "")).toBe("Canada");
    expect(w.province("ZZ")).toBe("ZZ");
    expect(w.place("CA", "ZZ")).toBe("Canada");
    expect(w.place("ES", "Las Palmas")).toBe("Spain");
  });

  it("names a listed place, its taxes at their rates, and one of them by where it is charged", () => {
    const w = words();
    expect(w.listed("US", "VT")).toBe("Vermont");
    expect(w.listed("CA", "QC")).toBe("Quebec");
    expect(w.listed("ES", "Canary Islands")).toBe("Canary Islands");
    expect(w.listed("NO", "")).toBe("Norway");
    expect(w.taxOf("US", "VT", "")).toBe("Vermont sales tax");
    expect(w.taxOf("CA", "QC", "QST")).toBe("Quebec QST");
    const gst = { name: "GST", rate: "5" };
    expect(w.charged([{ name: "", rate: "6" }])).toBe("6%");
    expect(w.charged([gst, { name: "QST", rate: "9.975" }])).toBe("GST 5% and QST 9.975%");
    const inPlace = (region: string, name: string) => w.inPlace({ kind: "place", region, name });
    expect(inPlace("CA-QC", "QST")).toBe("Quebec QST");
    expect(inPlace("ES-Castilla-La Mancha", "IVA")).toBe("Castilla-La Mancha IVA");
    expect(inPlace("NO", "VAT")).toBe("Norway VAT");
    expect(w.inPlace({ kind: "rate", region: "", name: "Reduced" })).toBe("Reduced");
  });

  it("calls tax sales tax in the United States and where nobody has said, and tax anywhere else", () => {
    const w = words();
    expect([w.label("US"), w.label(""), w.label("NZ")]).toEqual(["Sales tax", "Sales tax", "Tax"]);
  });

  it("reads a state or a province typed as its name, its code or with a dot, and nobody else's region", () => {
    const w = words();
    expect(w.regionCode("US", "vermont")).toBe("VT");
    expect(w.regionCode("US", " Vt. ")).toBe("VT");
    expect(w.regionCode("US", "me")).toBe("ME");
    expect(w.regionCode("US", "New hampshire")).toBe("NH");
    expect(w.regionCode("US", "Vermontt")).toBe("Vermontt");
    expect(w.regionCode("CA", " ontario ")).toBe("ON");
    expect(w.regionCode("CA", "Québec")).toBe("QC");
    expect(w.regionCode("AU", " Victoria ")).toBe("Victoria");
  });

  it("names up to six places, and how many more past that", () => {
    const w = words();
    expect(w.few([])).toBe("");
    expect(w.few(["Burlington"])).toBe("Burlington");
    expect(w.few(["Burlington", "Stowe"])).toBe("Burlington and Stowe");
    expect(w.few(["A", "B", "C", "D", "E", "F"])).toBe("A, B, C, D, E, and F");
    expect(w.few(["A", "B", "C", "D", "E", "F", "G"])).toBe("A, B, C, D, E, and 2 more");
  });

  it("writes a rate as a percentage, to the three decimals it can have", () => {
    const w = words();
    expect(w.percent("6")).toBe("6%");
    expect(w.percent("6.5")).toBe("6.5%");
    expect(w.percent("6.875")).toBe("6.875%");
    expect(w.percent("0")).toBe("0%");
  });

  it("names each rate as documents print it, and joins what a customer pays", () => {
    const w = words();
    expect(w.name(state("VT", "6"))).toBe("Vermont sales tax");
    expect(w.name(local("Burlington", "1"))).toBe("Burlington local tax");
    expect(w.name({ kind: "rate", region: "", town: "", name: "Sales tax", rate: "6" })).toBe("Sales tax");
    expect(w.applied({ kind: "place", region: "CA-QC", town: "", name: "QST", rate: "9.975" })).toBe("QST 9.975%");
    expect(w.applied(state("ME", "5.5"))).toBe("Maine sales tax 5.5%");
    const where = { country: "US", region: "VT" };
    expect(w.words(tax({ rates: [state("VT", "6"), local("Burlington", "1")] }), where)).toBe(
      "Vermont sales tax 6% + Burlington local tax 1%",
    );
  });

  it("says a tax the customer accounts for themselves without a rate, and which of a document's they do", () => {
    const w = words();
    const vat: Applied = { kind: "reverse", region: "FR", town: "", name: "VAT", rate: "0" };
    expect(w.applied(vat)).toBe("VAT reverse charge");
    expect(w.words(tax({ rates: [vat] }), { country: "FR", region: "" })).toBe("VAT reverse charge");
    expect(w.inPlace(vat)).toBe("France VAT");
    expect(w.reversed([vat])).toBe("VAT");
    expect(w.reversed([{ ...vat, name: "GST" }, state("VT", "6"), { ...vat, name: "PST" }])).toBe("GST and PST");
    expect(w.reversed([state("VT", "6")])).toBe("");
  });

  it("says why a customer pays none, naming their place where the reason needs it", () => {
    const w = words();
    const nh = { country: "US", region: "NH" };
    expect(w.words(tax({ none: "exempt" }), nh)).toBe("Exempt");
    expect(w.words(tax({ none: "no_place" }), nh)).toBe("None until the address says where they are");
    expect(w.words(tax({ none: "not_registered" }), { country: "US", region: "NY" })).toBe(
      "None: not registered in New York",
    );
    expect(w.words(tax({ none: "not_registered" }), { country: "CA", region: "ON" })).toBe(
      "None: not registered in Ontario",
    );
    expect(w.words(tax({ none: "no_tax" }), nh)).toBe("None in New Hampshire");
    expect(w.words(tax({ by: "one_rate", none: "no_rate" }), nh)).toBe("None: no rate is set");
    expect(w.words(tax({}), nh)).toBe("");
  });

  it("says what is on file of a certificate, against the business's day", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    const w = words();
    expect(w.certificate("", "", "2026-12-08")).toBe("No certificate on file");
    expect(w.certificate("", "2027-06-30", "2026-12-08")).toBe("No certificate on file");
    expect(w.certificate("E-1", "", "2026-12-08")).toBe("Certificate E-1");
    expect(w.certificate("E-1", "2026-12-08", "2026-12-08")).toBe("Certificate E-1, until Dec 8");
    expect(w.certificate("E-1", "2026-12-07", "2026-12-08")).toBe("Certificate E-1, expired Dec 7");
    expect(w.certificate("E-1", "2027-06-30", "2027-07-01")).toBe("Certificate E-1, expired Jun 30");
    expect(w.certificate("E-1", "2027-06-30")).toBe("Certificate E-1, until Jun 30, 2027");
    expect(w.certificate("E-1", "2026-12-07")).toBe("Certificate E-1, expired Dec 7");
  });

  it("holds a certificate through its last day where the business is", () => {
    // Half past ten at night on the 7th in New York, and nine in the morning of the 8th in Kolkata.
    vi.useFakeTimers({ now: new Date("2026-12-08T03:30:00Z"), toFake: ["Date"] });
    const w = words();
    setBusinessZone("America/New_York");
    expect(w.certificate("E-1", "2026-12-07")).toBe("Certificate E-1, until Dec 7");
    expect(w.certificate("E-1", "2026-12-06")).toBe("Certificate E-1, expired Dec 6");
    setBusinessZone("Asia/Kolkata");
    expect(w.certificate("E-1", "2026-12-07")).toBe("Certificate E-1, expired Dec 7");
    expect(w.certificate("E-1", "2026-12-08")).toBe("Certificate E-1, until Dec 8");
  });
});
