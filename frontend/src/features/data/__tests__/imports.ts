// SPDX-License-Identifier: Apache-2.0
// Imports for the tests of Settings › Import & export, as the API sends them: BillCycle's sample file, read, dry run,
// imported and undone, and a CSV file of customers in the drawing's columns.

import type { Column, Field, Found, Import, Result, Standing } from "@/features/data/api";

// found is what the sample holds, in the order the page lists it.
export const found: Found[] = [
  { kind: "customers", count: 8, needs: [], first: "", last: "", linked: 0, logins: 0 },
  {
    kind: "invoices",
    count: 18,
    needs: ["customers", "tax_rates"],
    first: "INV-2025-0418",
    last: "INV-2026-0015",
    linked: 0,
    logins: 0,
  },
  { kind: "payments", count: 12, needs: ["customers", "invoices"], first: "", last: "", linked: 0, logins: 0 },
  { kind: "products", count: 6, needs: [], first: "", last: "", linked: 0, logins: 0 },
  { kind: "tax_rates", count: 3, needs: [], first: "", last: "", linked: 0, logins: 0 },
];

// ready is what the sample's dry run comes to: no problems, $5,791.65 open in four invoices, and what is worth knowing.
export const ready: Result = {
  problems: [],
  more_problems: 0,
  warnings: [
    { code: "opt_outs", count: 2, values: {}, examples: [], more: 0 },
    { code: "languages", count: 8, values: {}, examples: [], more: 0 },
    { code: "taxes_kept", count: 18, values: { by: "location" }, examples: [], more: 0 },
    {
      code: "next_number",
      count: 17,
      values: { kind: "invoice", last: "INV-2026-0015", next: "INV-2026-0016", misfits: "0" },
      examples: [],
      more: 0,
    },
  ],
  open: [{ currency: "USD", outstanding: 579_165, count: 4 }],
  brought: [
    { kind: "customers", count: 8 },
    { kind: "products", count: 6 },
    { kind: "tax_rates", count: 3 },
    { kind: "invoices", count: 18 },
    { kind: "payments", count: 12 },
  ],
  invited: 0,
  not_invited: 0,
  updated: 0,
  unchanged: 0,
  skipped: 0,
};

// anImport is the sample uploaded by Sam Ortiz on Dec 8, read and counted, with more as given.
export function anImport(more: Partial<Import> = {}): Import {
  return {
    id: 7,
    source: "file",
    holds: "",
    status: "counted",
    progress: { phase: "", done: 0, total: 0 },
    file_name: "billcycle-import.zip",
    byte_count: 24_576,
    written_by: "BillCycle's sample",
    written_at: "2026-12-04T15:15:00Z",
    found,
    leave: [],
    leave_links: false,
    invite: false,
    columns: [],
    fields: [],
    targets: [],
    matched: [],
    existing: "",
    result: null,
    dry_run_key: "",
    dry_run_at: null,
    dry_run_by: "",
    dry_run_ms: 0,
    started_by: "Sam Ortiz",
    created_at: "2026-12-08T14:00:00Z",
    imported_at: null,
    imported_by: "",
    took_ms: 0,
    undone_at: null,
    undone_by: "",
    problem: "",
    refusal: "",
    bound: "",
    ...more,
  };
}

// dryRun is the sample once its dry run is done, by Sam Ortiz on Dec 8, which took 3.2 seconds.
export const dryRun = (more: Partial<Import> = {}): Import =>
  anImport({
    status: "ready",
    result: ready,
    dry_run_key: "k1",
    dry_run_at: "2026-12-08T14:05:00Z",
    dry_run_by: "Sam Ortiz",
    dry_run_ms: 3200,
    ...more,
  });

// imported is the sample imported by Sam Ortiz on Dec 8, in 1 minute 12 seconds.
export const imported = (more: Partial<Import> = {}): Import =>
  dryRun({
    status: "imported",
    imported_at: "2026-12-08T14:10:00Z",
    imported_by: "Sam Ortiz",
    took_ms: 72_000,
    ...more,
  });

// standing is where importing stands, with nothing at all by default.
export const standing = (more: Partial<Standing> = {}): Standing => ({
  current: null,
  dry_run: null,
  last: null,
  ...more,
});

// customerColumns are the drawing's CSV file of customers: each column, its first row, and where its name matched it.
export const customerColumns: Column[] = [
  { name: "Company", first: "Harbor & Pine Dental", to: "name" },
  { name: "Contact", first: "Dana Whitlock", to: "contact" },
  { name: "Email", first: "office@harborpine.example", to: "email" },
  { name: "City", first: "Portland", to: "city" },
  { name: "State", first: "ME", to: "region" },
  { name: "Terms", first: "Net 30", to: "terms" },
  { name: "Currency", first: "USD", to: "currency" },
  { name: "Language", first: "en", to: "language" },
  { name: "Client since", first: "2023-04-11", to: "since" },
  { name: "Account manager", first: "Alex Rivera", to: "field:2" },
  { name: "Fax", first: "", to: "" },
];

// customerTargets are BillCycle's fields a column of customers can go to, in the order the server offers them.
export const customerTargets = [
  "name",
  "contact",
  "email",
  "send_to",
  "phone",
  "street",
  "street2",
  "city",
  "region",
  "postcode",
  "country",
  "terms",
  "currency",
  "language",
  "since",
  "tax_exempt",
  "tax_id",
];

// customerFields are the custom fields on customers.
export const customerFields: Field[] = [
  { key: "field:2", name: "Account manager" },
  { key: "field:5", name: "Preferred contact" },
];

// csvImport is customers.csv uploaded by Sam Ortiz on Dec 8, read and matched, with more as given.
export const csvImport = (more: Partial<Import> = {}): Import =>
  anImport({
    source: "csv",
    holds: "customers",
    file_name: "customers.csv",
    byte_count: 3_410,
    written_by: "",
    written_at: null,
    found: [{ kind: "customers", count: 40, needs: [], first: "", last: "", linked: 0, logins: 0 }],
    columns: customerColumns,
    fields: customerFields,
    targets: customerTargets,
    ...more,
  });

// csvReady is what customers.csv's dry run comes to beside the sample's customers, with each matched one updated.
export const csvReady: Result = {
  problems: [],
  more_problems: 0,
  warnings: [{ code: "languages", count: 32, values: {}, examples: [], more: 0 }],
  open: [],
  brought: [{ kind: "customers", count: 32 }],
  invited: 0,
  not_invited: 0,
  updated: 8,
  unchanged: 0,
  skipped: 0,
};
