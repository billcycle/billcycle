// SPDX-License-Identifier: Apache-2.0
// The calls Settings › Taxes makes past its settings, and the customer form's question of what an address pays, with
// what they answer (api/v1/admin/taxes). Every rate goes both ways as the percentage written out, "6.5", never as a
// number with a fraction a float could get wrong.

import { call } from "@/api/http";

// Local is a town's rate on top of its state's (localResponse).
export interface Local {
  town: string;
  rate: string;
}

// RegionTax is a tax of a listed place (regionTaxResponse): its name, "" for a US state's sales tax; the number the
// business is registered under for it; its rate today; and the next change set for it.
export interface RegionTax {
  id: number;
  name: string;
  registration: string;
  rate: string;
  next: { rate: string; from: string } | null;
}

// Region is a place the business collects tax in (regionResponse): a US state, a region of another country, or a whole
// country; its taxes, a state's one sales tax or as many as another place charges, by the first of which it is edited
// and taken off; a state's towns' rates; whether a customer there with a Tax ID accounts for the taxes themselves; how
// many customers are there and in those towns; and the open quotes its taxes are on, each by its number and the name of
// the customer it is to.
export interface Region {
  id: number;
  country: string;
  // A US state or a Canadian province by its postal code, such as VT; another country's region as it was typed; or ""
  // for the whole country.
  region: string;
  taxes: RegionTax[];
  locals: Local[];
  reverse_charge: boolean;
  customers: number;
  in_towns: number;
  quotes: { number: string; customer: string }[];
}

// EUCountry is a country of the European Union (euCountryResponse): its rate of VAT today and the next change to it; its
// standard rate today, and whether the rate, or the change, was set in place of that; how many customers are there; and
// the open quotes its VAT is on.
export interface EUCountry {
  country: string;
  rate: string;
  next: { rate: string; from: string } | null;
  standard: string;
  own: boolean;
  customers: number;
  quotes: { number: string; customer: string }[];
}

// Place is how many customers are in a place not listed (countResponse): a US state or a Canadian province, by its
// country and its code, or another country, by its code with region "".
export interface Place {
  country: string;
  region: string;
  customers: number;
}

// Elsewhere are the customers in no listed place (elsewhereResponse): how many, where, and how many have an address
// that says neither a country nor, in the United States, a state.
export interface Elsewhere {
  customers: number;
  places: Place[];
  no_place: number;
}

// Rate is a named rate of the one-rate way (rateResponse); the default is the one every customer pays. invoices is how
// many of this year's invoices were taxed at it, by its name, as Reports › Tax collected counts them.
export interface Rate {
  id: number;
  name: string;
  rate: string;
  default: boolean;
  invoices: number;
}

// Exempt is a customer who pays no tax (exemptResponse), with their certificate as far as it was given.
export interface Exempt {
  slug: string;
  name: string;
  certificate: string;
  // The last day it holds, such as 2027-06-30, or "".
  expires: string;
}

// Collected is the tax collected this year in one currency, in its minor units (collectedResponse).
export interface Collected {
  currency: string;
  amount: number;
}

// TaxPage is Settings › Taxes as it stands (pageResponse). today is the day where the business is, the earliest a
// rate can change from, and countries the codes of the countries a place can be listed in. eu is the European Union, with
// how many customers are in it, whether they are charged its VAT or not (the taxes.tax_eu_vat setting). collected is the
// tax collected this year in each currency there is anything to report in, the business's own first, and exempt_invoices
// how many invoices the exempt customers were sent this year, both as Reports › Tax collected says them; counts is when
// an invoice's tax counted in them (the taxes.tax_counts setting).
export interface TaxPage {
  today: string;
  countries: string[];
  regions: Region[];
  eu: { customers: number; countries: EUCountry[] };
  elsewhere: Elsewhere;
  rates: Rate[];
  exempt: Exempt[];
  counts: "paid" | "issued";
  collected: Collected[];
  exempt_invoices: number;
}

// How tax is charged: by where each customer is, or one rate for everyone (the taxes.tax_by setting).
export type TaxBy = "location" | "one_rate";

// Why a customer pays no tax, when they pay none, as the server says it (services/taxes).
export type NoTax = "" | "exempt" | "no_place" | "not_registered" | "no_tax" | "no_rate";

// Applied is one rate a customer pays (appliedResponse): a state's, with its code; a town's, with its state's code and
// the town; a tax of another country, with its name and the place's code (GB, CA-QC); the same as the customer accounts
// for it themselves, by the reverse charge, at nothing; or the one-rate way's, with its name.
export interface Applied {
  kind: "state" | "local" | "place" | "rate" | "reverse";
  region: string;
  town: string;
  name: string;
  rate: string;
}

// Tax is what a customer, or an address, pays today (taxResponse): the rates their taxable lines take, the state's
// before its town's, or why there are none. bad_number is a customer in the European Union who is charged its VAT as
// their Tax ID is not a VAT number of their country.
export interface Tax {
  by: TaxBy;
  rates: Applied[];
  none: NoTax;
  bad_number: boolean;
}

// TaxForm is a tax of a place as it is sent: a listed tax by its id, whose rate is left to Change, or a new one with no
// id, at its rate from today.
export interface TaxForm {
  id?: number;
  name: string;
  rate: string;
  registration: string;
}

// RegionForm is Add a state or region, or a country, as it is sent: where it is, region "" being the whole country, its
// taxes and, for a US state, its towns' rates; for any other, whether its taxes are left to a customer with a Tax ID.
// RegionEdit is Edit of a listed place: a tax left out is taken off.
export interface RegionForm {
  country: string;
  region: string;
  taxes: TaxForm[];
  locals: Local[];
  reverse_charge: boolean;
}

export interface RegionEdit {
  taxes: TaxForm[];
  locals: Local[];
  reverse_charge: boolean;
}

// RateForm is a named rate as it is sent; default makes it the one every customer pays.
export interface RateForm {
  name: string;
  rate: string;
  default: boolean;
}

export function getTaxes(signal?: AbortSignal): Promise<TaxPage> {
  return call<TaxPage>("GET", "/admin/taxes", undefined, signal);
}

// getPlace is what an address would pay today, with the Tax ID given, for the customer form to say as they are typed.
export function getPlace(
  place: { country: string; region: string; city: string; tax_id: string },
  signal?: AbortSignal,
): Promise<Tax> {
  const query = new URLSearchParams(place).toString();
  return call<Tax>("GET", `/admin/taxes/place?${query}`, undefined, signal);
}

// Every change answers with the page as it left it.
export function addRegion(form: RegionForm): Promise<TaxPage> {
  return call<TaxPage>("POST", "/admin/taxes/regions", form);
}

export function editRegion(id: number, form: RegionEdit): Promise<TaxPage> {
  return call<TaxPage>("PUT", `/admin/taxes/regions/${id}`, form);
}

export function removeRegion(id: number): Promise<TaxPage> {
  return call<TaxPage>("DELETE", `/admin/taxes/regions/${id}`);
}

// changeRate sets the rate of a listed tax, by its id, from a day, as 2006-01-02, today or later.
export function changeRate(id: number, change: { rate: string; from: string }): Promise<TaxPage> {
  return call<TaxPage>("POST", `/admin/taxes/regions/${id}/rates`, change);
}

// changeEURate sets the rate of VAT in a country of the European Union, by its code, from a day likewise, in place of its
// standard rate; resetEURate takes back every rate set there.
export function changeEURate(country: string, change: { rate: string; from: string }): Promise<TaxPage> {
  return call<TaxPage>("POST", `/admin/taxes/eu/${country}/rates`, change);
}

export function resetEURate(country: string): Promise<TaxPage> {
  return call<TaxPage>("DELETE", `/admin/taxes/eu/${country}/rates`);
}

export function addRate(form: RateForm): Promise<TaxPage> {
  return call<TaxPage>("POST", "/admin/taxes/rates", form);
}

export function editRate(id: number, form: RateForm): Promise<TaxPage> {
  return call<TaxPage>("PUT", `/admin/taxes/rates/${id}`, form);
}

export function removeRate(id: number): Promise<TaxPage> {
  return call<TaxPage>("DELETE", `/admin/taxes/rates/${id}`);
}
