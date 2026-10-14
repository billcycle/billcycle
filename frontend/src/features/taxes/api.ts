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

// Region is a state the business collects sales tax in (regionResponse): its rate today, the next change set for it,
// its towns' rates, how many customers are there and in those towns, and the open quotes its rate taxes, each by its
// number and the name of the customer it is to.
export interface Region {
  id: number;
  country: string;
  // The state's postal code, such as VT.
  region: string;
  registration: string;
  rate: string;
  next: { rate: string; from: string } | null;
  locals: Local[];
  customers: number;
  in_towns: number;
  quotes: { number: string; customer: string }[];
}

// Place is how many customers are in a place no state listed covers (countResponse): a US state, by its country and
// its code, or another country, by its code with region "".
export interface Place {
  country: string;
  region: string;
  customers: number;
}

// Elsewhere are the customers in no listed state (elsewhereResponse): how many, where, and how many have an address
// that says neither a country nor, in the United States, a state.
export interface Elsewhere {
  customers: number;
  places: Place[];
  no_place: number;
}

// Rate is a named rate of the one-rate way (rateResponse); the default is the one every customer pays. invoices is how
// many of the invoices paid this year were taxed at it, by its name, as Reports › Tax collected counts them.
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
// rate can change from. collected is the tax collected this year in each currency there is anything to report in, the
// business's own first, and exempt_invoices how many invoices the exempt customers were sent this year, both as
// Reports › Tax collected says them.
export interface TaxPage {
  today: string;
  regions: Region[];
  elsewhere: Elsewhere;
  rates: Rate[];
  exempt: Exempt[];
  collected: Collected[];
  exempt_invoices: number;
}

// How tax is charged: by where each customer is, or one rate for everyone (the taxes.tax_by setting).
export type TaxBy = "location" | "one_rate";

// Why a customer pays no tax, when they pay none, as the server says it (services/taxes).
export type NoTax = "" | "exempt" | "no_place" | "not_registered" | "no_tax" | "no_rate";

// Applied is one rate a customer pays (appliedResponse): a state's, with its code; a town's, with its state's code and
// the town; or the one-rate way's, with its name.
export interface Applied {
  kind: "state" | "local" | "rate";
  region: string;
  town: string;
  name: string;
  rate: string;
}

// Tax is what a customer, or an address, pays today (taxResponse): the rates their taxable lines take, the state's
// before its town's, or why there are none.
export interface Tax {
  by: TaxBy;
  rates: Applied[];
  none: NoTax;
}

// RegionForm is Add a state or region as it is sent: the state by its code, its rate from today, its registration
// number, and its towns' rates. RegionEdit is Edit of a listed state, which leaves its rate to Change.
export interface RegionForm {
  country: string;
  region: string;
  rate: string;
  registration: string;
  locals: Local[];
}

export interface RegionEdit {
  registration: string;
  locals: Local[];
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

// getPlace is what an address would pay today, for the customer form to say as the address is typed.
export function getPlace(place: { country: string; region: string; city: string }, signal?: AbortSignal): Promise<Tax> {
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

// changeRate sets a state's rate from a day, as 2006-01-02, today or later.
export function changeRate(id: number, change: { rate: string; from: string }): Promise<TaxPage> {
  return call<TaxPage>("POST", `/admin/taxes/regions/${id}/rates`, change);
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
