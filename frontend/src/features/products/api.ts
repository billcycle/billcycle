// SPDX-License-Identifier: Apache-2.0
// The calls Products makes, with what they answer (api/v1/admin/products).

import { call } from "@/api/http";

// kinds are the kinds of product, in the order the page offers them (services/products).
export const kinds = ["recurring", "time", "product", "service"] as const;
export type Kind = (typeof kinds)[number];

// Product is a product as admin shows it (productResponse). A product is addressed by its slug, made from its SKU or,
// without one, its name, which never changes once given.
export interface Product {
  slug: string;
  name: string;
  // "" for a product without one.
  sku: string;
  kind: Kind;
  // What is printed after the quantity: "1 month".
  unit: string;
  // What one unit costs, in minor units of currency: cents for the dollar. The currency is the business's when the
  // product was added, and stays the product's.
  price: number;
  currency: string;
  taxable: boolean;
  description: string;
  // When it was taken off the price list; null while it is on it.
  archived_at: string | null;
  created_at: string;
  updated_at: string;
}

// Opened is a product as its window opens on it (openedResponse), with how many subscriptions bill it at its price:
// those the window asks whether to change with a new one.
export interface Opened extends Product {
  subscriptions: number;
}

// ProductForm is the product form as it is sent: every field, each time; anything left out is emptied.
export interface ProductForm {
  name: string;
  sku: string;
  kind: Kind;
  unit: string;
  price: number;
  taxable: boolean;
  description: string;
  // The window's question, asked of a new price: whether the subscriptions that bill the product at the price it had
  // change with it, each from its next run, its customer emailed first. A new product has none.
  subscriptions: boolean;
}

// Counts are how many products are on the price list, and how many are archived, whatever the filters.
export interface Counts {
  all: number;
  archived: number;
}

// TaxBy is how tax is charged (Settings › Taxes): by where each customer is, or at one rate.
export type TaxBy = "location" | "one_rate";

// ProductPage is a page of products (productsResponse), with the counts, and what the form needs beside them: the
// currency a new product is priced in, the business's, and how tax is charged, which says where a taxable product's
// rate comes from.
export interface ProductPage {
  items: Product[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  currency: string;
  tax_by: TaxBy;
}

// Filter is which products to list: words found in the name or the SKU, one kind, and whether the archived come too.
// limit and offset are the page.
export interface Filter {
  q?: string;
  kind?: Kind;
  archived?: boolean;
  limit?: number;
  offset?: number;
}

const path = (slug: string): string => `/admin/products/${encodeURIComponent(slug)}`;

export function getProducts(filter: Filter = {}, signal?: AbortSignal): Promise<ProductPage> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "" && value !== false) {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<ProductPage>("GET", `/admin/products${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getProduct(slug: string, signal?: AbortSignal): Promise<Opened> {
  return call<Opened>("GET", path(slug), undefined, signal);
}

export function addProduct(form: ProductForm): Promise<Product> {
  return call<Product>("POST", "/admin/products", form);
}

export function saveProduct(slug: string, form: ProductForm): Promise<Product> {
  return call<Product>("PUT", path(slug), form);
}

export function archiveProduct(slug: string): Promise<Product> {
  return call<Product>("PUT", `${path(slug)}/archive`);
}

export function restoreProduct(slug: string): Promise<Product> {
  return call<Product>("DELETE", `${path(slug)}/archive`);
}
