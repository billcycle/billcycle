// SPDX-License-Identifier: Apache-2.0
// The calls Settings › Import & export makes, with what they answer (api/v1/admin/imports and api/v1/admin/exports).

import { apiURL, call, upload } from "@/api/http";

// The states an import goes through (models.Import's): reading its file, read, waiting for another run, its dry run,
// ready to import, stopped by problems, importing, imported; failed when a run stopped, cancelled when given up, and
// undoing and undone once taken back out.
export type ImportStatus =
  | "counting"
  | "counted"
  | "waiting"
  | "dry_running"
  | "ready"
  | "problems"
  | "importing"
  | "imported"
  | "failed"
  | "cancelled"
  | "undoing"
  | "undone";

// The states in which a run goes on in the background, which the page follows by asking again each second.
export const runningStates: ImportStatus[] = ["counting", "waiting", "dry_running", "importing", "undoing"];

// Progress is how far a run has come: its phase (reading, checking, writing, undoing), and in the writing how many of
// the records it writes are written, of how many (progressResponse).
export interface Progress {
  phase: "" | "reading" | "checking" | "writing" | "undoing";
  done: number;
  total: number;
}

// Found is one kind of record the file holds (foundResponse): how many, the kinds it cannot come without, for the
// invoices the first and last numbers, for the invoices and quotes how many carry earlier links, and for the customers
// how many of their people had a login.
export interface Found {
  kind: string;
  count: number;
  needs: string[];
  first: string;
  last: string;
  linked: number;
  logins: number;
}

// Problem is one thing that stops the import (problemResponse): where in the file, as far as it is known, and what.
export interface Problem {
  file: string;
  line: number;
  id: string;
  text: string;
}

// Warning is one thing worth knowing before importing (warningResponse), by its code, with what it is about.
export interface Warning {
  code: string;
  count: number;
  values: Record<string, string>;
  examples: Record<string, string>[];
  more: number;
}

// Open is what the open invoices come to in one currency, once imported (openResponse).
export interface Open {
  currency: string;
  outstanding: number;
  count: number;
}

// Brought is how many records of a kind the import brings (broughtResponse).
export interface Brought {
  kind: string;
  count: number;
}

// Result is what the last dry run, or the import, came to (resultResponse).
export interface Result {
  problems: Problem[];
  more_problems: number;
  warnings: Warning[];
  open: Open[];
  brought: Brought[];
  // The people who had a login the import invited to the portal as it ended, and those whose invitations failed.
  invited: number;
  not_invited: number;
  // The rows of a CSV file whose records BillCycle holds already: those the row changes, those that hold what the row
  // says already, and those left as they are.
  updated: number;
  unchanged: number;
  skipped: number;
}

// Column is a CSV file's column, as the matching table shows it (columnResponse): its name, what its first row holds,
// "" when nothing, and the field its name matched, by its key, "" for none.
export interface Column {
  name: string;
  first: string;
  to: string;
}

// Field is a custom field a CSV file's column can go to besides BillCycle's own (fieldResponse): by its key, and its
// name.
export interface Field {
  key: string;
  name: string;
}

// Import is an import as the page shows it (importResponse).
export interface Import {
  id: number;
  // What it reads its records from, file or csv, and for a CSV file the kind of record it holds; "" for an import file.
  source: string;
  holds: string;
  status: ImportStatus;
  progress: Progress;
  file_name: string;
  byte_count: number;
  // Who wrote the file and when, as its manifest says; "" and null until it is read.
  written_by: string;
  written_at: string | null;
  found: Found[];
  // The kinds the last dry run left out, whether it left the earlier links out, and whether it invites the people who
  // had a login.
  leave: string[];
  leave_links: boolean;
  invite: boolean;
  // A CSV file's columns, once it is read, and the custom fields a column can go to besides BillCycle's own fields,
  // which targets names by their keys in the order they are offered; where its last dry run sent each column, and
  // whether a row whose record BillCycle holds updated it ("update") or was skipped (""). All empty for an import file.
  columns: Column[];
  fields: Field[];
  targets: string[];
  matched: string[];
  existing: string;
  result: Result | null;
  // What Import now must name: the last clean dry run's key, "" until there is one.
  dry_run_key: string;
  dry_run_at: string | null;
  dry_run_by: string;
  dry_run_ms: number;
  started_by: string;
  created_at: string;
  imported_at: string | null;
  imported_by: string;
  took_ms: number;
  undone_at: string | null;
  undone_by: string;
  // Why a run failed, in words; "" when none did.
  problem: string;
  // Why an import can no longer be undone, as the end of a sentence; "" while it can.
  refusal: string;
  // Why it cannot be imported from the page on SQLite, as its dry run's write took too long; "" when it can.
  bound: string;
}

// Standing is where importing stands (standingResponse): the import under way, the last dry run kept, and the last
// import, while it is imported or once undone; each null when there is none.
export interface Standing {
  current: Import | null;
  dry_run: Import | null;
  last: Import | null;
}

// sampleName is the name of the sample import file the page offers.
export const sampleName = "billcycle-import.zip";

// The kinds of record a CSV file may hold, one kind to a file, in the order the page offers them: customers first, as
// invoices name a customer, and payments an invoice (CSVKinds). Each has a sample, named for it, as customers.csv.
export const csvKinds = ["customers", "invoices", "payments", "products"] as const;
export type CsvKind = (typeof csvKinds)[number];

// ExistingUpdate is the choice that updates a record BillCycle holds already from the row that matches it; without it
// the record is left as it is, and the row skipped.
export const existingUpdate = "update";

// getStanding reads where importing stands, for the overview and the steps: of import files, or of CSV files, which
// their page follows apart.
export function getStanding(source: "file" | "csv" = "file"): Promise<Standing> {
  return call<Standing>("GET", source === "csv" ? "/admin/imports?source=csv" : "/admin/imports");
}

// getImport reads one import, as the steps follow it.
export function getImport(id: number): Promise<Import> {
  return call<Import>("GET", `/admin/imports/${id}`);
}

// uploadImport uploads an import file, read as source says, and for a CSV file holding the kind of record holds names:
// the server keeps it and reads it in the background.
export function uploadImport(file: Blob, name: string, source: string, holds = ""): Promise<Import> {
  return upload<Import>("/admin/imports", file, name, holds ? { source, holds } : { source });
}

// DryRunChoices are what a dry run is asked for with (dryRunRequest). For an import file: the kinds left out, whether
// the earlier links are left out, and whether the people who had a login are invited. For a CSV file: where each of its
// columns goes, by a field's key, "" for nowhere, and whether a row whose record BillCycle holds updates it ("update")
// or is skipped ("").
export type DryRunChoices =
  { leave: string[]; leave_links: boolean; invite: boolean } | { columns: string[]; existing: string };

// dryRun asks for the dry run of an import, of the choices given.
export function dryRun(id: number, choices: DryRunChoices): Promise<Import> {
  return call<Import>("POST", `/admin/imports/${id}/dry-runs`, choices);
}

// importNow asks for the import itself, after the clean dry run whose key it names.
export function importNow(id: number, key: string): Promise<Import> {
  return call<Import>("POST", `/admin/imports/${id}/runs`, { key });
}

// undoImport asks for an import to be taken back out.
export function undoImport(id: number): Promise<Import> {
  return call<Import>("POST", `/admin/imports/${id}/reversals`);
}

// cancelImport gives up an import not yet imported, deleting its file.
export function cancelImport(id: number): Promise<void> {
  return call<void>("DELETE", `/admin/imports/${id}`);
}

// sampleURL is where a sample file is downloaded from: the sample import file, or a sample CSV file, as customers.csv.
export function sampleURL(name: string = sampleName): string {
  return apiURL(`/admin/import-samples/${name}`);
}

// What an export is of: everything BillCycle holds, or a period's figures for the accountant.
export type ExportKind = "everything" | "accountant";

// The states an export goes through (models.Export's): being made in the background, made and kept for a day, failed,
// and expired once its day is over, when its file is deleted and the export stays listed.
export type ExportStatus = "making" | "made" | "failed" | "expired";

// Export is an export as the page lists it and follows it (exportResponse).
export interface Export {
  id: number;
  kind: ExportKind;
  // The first and last days of an export for the accountant, both included; "" for everything.
  from_on: string;
  until_on: string;
  status: ExportStatus;
  // How far its making has come: done of total things to do, total 0 until the server has counted them.
  progress: { done: number; total: number };
  // The name its file downloads as, and its size, once it is made.
  file_name: string;
  byte_count: number;
  started_by: string;
  created_at: string;
  made_at: string | null;
  // When its file is deleted; null until it is made.
  expires_at: string | null;
  downloads: number;
  // Why it could not be made, in words that say to start it again; "" when it was.
  problem: string;
}

// Exports are the exports, the latest first, with the day it is where the business is (exportsResponse).
export interface Exports {
  items: Export[];
  today: string;
}

// getExports lists the exports: those being made, and the earlier ones.
export function getExports(): Promise<Exports> {
  return call<Exports>("GET", "/admin/exports");
}

// exportEverything asks for an export of everything, made in the background.
export function exportEverything(): Promise<Export> {
  return call<Export>("POST", "/admin/exports/everything");
}

// exportPeriod asks for an export for the accountant of the period from the day from to the day until, both included.
export function exportPeriod(from: string, until: string): Promise<Export> {
  return call<Export>("POST", "/admin/exports/accountant", { from, until });
}

// exportFileURL is where an export's file is downloaded from, while it is kept.
export function exportFileURL(id: number): string {
  return apiURL(`/admin/exports/${id}/file`);
}
