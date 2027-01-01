// SPDX-License-Identifier: Apache-2.0
// The taxes a country charges at its standard rate, which Add a country fills in to be checked: a country by its code,
// and a Canadian province by its country's and its own. They only start the form. A place listed keeps the rates it was
// given, which change from a day when staff say so, so a rate that changes here changes no invoice.
//
// A country that is not here starts with nothing filled in, and so does a US state, as each sets its own rate.

export interface StandardTax {
  name: string;
  rate: string;
}

// The day the rates were last checked against what each country publishes, which the form says beside them.
export const CHECKED_ON = "2026-12-28";

const TAXES: Record<string, StandardTax[]> = {
  AE: [{ name: "VAT", rate: "5" }],
  AR: [{ name: "IVA", rate: "21" }],
  AU: [{ name: "GST", rate: "10" }],
  BH: [{ name: "VAT", rate: "10" }],
  CA: [{ name: "GST", rate: "5" }],
  "CA-BC": [
    { name: "GST", rate: "5" },
    { name: "PST", rate: "7" },
  ],
  "CA-MB": [
    { name: "GST", rate: "5" },
    { name: "PST", rate: "7" },
  ],
  "CA-NB": [{ name: "HST", rate: "15" }],
  "CA-NL": [{ name: "HST", rate: "15" }],
  "CA-NS": [{ name: "HST", rate: "14" }],
  "CA-ON": [{ name: "HST", rate: "13" }],
  "CA-PE": [{ name: "HST", rate: "15" }],
  "CA-QC": [
    { name: "GST", rate: "5" },
    { name: "QST", rate: "9.975" },
  ],
  "CA-SK": [
    { name: "GST", rate: "5" },
    { name: "PST", rate: "6" },
  ],
  CH: [{ name: "VAT", rate: "8.1" }],
  CL: [{ name: "IVA", rate: "19" }],
  CO: [{ name: "IVA", rate: "19" }],
  EG: [{ name: "VAT", rate: "14" }],
  GB: [{ name: "VAT", rate: "20" }],
  GE: [{ name: "VAT", rate: "18" }],
  IL: [{ name: "VAT", rate: "18" }],
  IM: [{ name: "VAT", rate: "20" }],
  IN: [{ name: "GST", rate: "18" }],
  IS: [{ name: "VAT", rate: "24" }],
  JE: [{ name: "GST", rate: "5" }],
  JP: [{ name: "Consumption tax", rate: "10" }],
  KE: [{ name: "VAT", rate: "16" }],
  KR: [{ name: "VAT", rate: "10" }],
  KZ: [{ name: "VAT", rate: "16" }],
  LI: [{ name: "VAT", rate: "8.1" }],
  MA: [{ name: "VAT", rate: "20" }],
  MX: [{ name: "IVA", rate: "16" }],
  NG: [{ name: "VAT", rate: "7.5" }],
  NO: [{ name: "VAT", rate: "25" }],
  NZ: [{ name: "GST", rate: "15" }],
  OM: [{ name: "VAT", rate: "5" }],
  PE: [{ name: "IGV", rate: "18" }],
  PH: [{ name: "VAT", rate: "12" }],
  RS: [{ name: "VAT", rate: "20" }],
  SA: [{ name: "VAT", rate: "15" }],
  SG: [{ name: "GST", rate: "9" }],
  TH: [{ name: "VAT", rate: "7" }],
  TR: [{ name: "VAT", rate: "20" }],
  TW: [{ name: "VAT", rate: "5" }],
  UA: [{ name: "VAT", rate: "20" }],
  UY: [{ name: "IVA", rate: "22" }],
  VN: [{ name: "VAT", rate: "10" }],
  ZA: [{ name: "VAT", rate: "15" }],
};

// standardTaxes are the taxes charged in a region of a country, or in the whole of it (region ""). A region with none
// of its own pays its country's: Alberta, the GST.
export const standardTaxes = (country: string, region: string): StandardTax[] =>
  TAXES[`${country}-${region}`] ?? TAXES[country] ?? [];
