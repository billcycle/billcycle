// SPDX-License-Identifier: Apache-2.0
// Products for the tests of the Products page, as the API sends them.

import type { Product, ProductPage } from "@/features/products/api";

// care is a recurring product, not taxed, with a description.
export const care: Product = {
  slug: "web-care",
  name: "Website care",
  sku: "WEB-CARE",
  kind: "recurring",
  unit: "month",
  price: 7900,
  currency: "USD",
  taxable: false,
  description: "Updates, backups and security patches, and an hour of changes each month.",
  archived_at: null,
  created_at: "2026-12-08T15:00:00Z",
  updated_at: "2026-12-08T15:00:00Z",
};

// workstation is a taxable product sold each, with no description.
export const workstation: Product = {
  ...care,
  slug: "hw-7020",
  name: "Desktop workstation 7020",
  sku: "HW-7020",
  kind: "product",
  unit: "each",
  price: 62000,
  taxable: true,
  description: "",
};

// renewal is an archived product without a SKU or a unit.
export const renewal: Product = {
  ...care,
  slug: "domain-renewal",
  name: "Domain renewal",
  sku: "",
  unit: "",
  price: 2400,
  description: "",
  archived_at: "2026-12-08T16:00:00Z",
};

// page is a page of the price list, as a business billing in dollars and charging tax by location has it.
export const page = (more: Partial<ProductPage> = {}): ProductPage => ({
  items: [workstation, care],
  total: 2,
  limit: 50,
  offset: 0,
  counts: { all: 2, archived: 1 },
  currency: "USD",
  tax_by: "location",
  ...more,
});
