// SPDX-License-Identifier: Apache-2.0
// The calls Settings › Import & export makes, with what they answer (api/v1/admin/imports).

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
}

// Import is an import as the page shows it (importResponse).
export interface Import {
  id: number;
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

// getStanding reads where importing stands, for the overview and the steps.
export function getStanding(): Promise<Standing> {
  return call<Standing>("GET", "/admin/imports");
}

// getImport reads one import, as the steps follow it.
export function getImport(id: number): Promise<Import> {
  return call<Import>("GET", `/admin/imports/${id}`);
}

// uploadImport uploads an import file, read as source says: the server keeps it and reads it in the background.
export function uploadImport(file: Blob, name: string, source: string): Promise<Import> {
  return upload<Import>("/admin/imports", file, name, { source });
}

// dryRun asks for the dry run of an import, leaving out the kinds named, and the earlier links when leaveLinks says so,
// inviting the people who had a login when invite does.
export function dryRun(id: number, leave: string[], leaveLinks: boolean, invite: boolean): Promise<Import> {
  return call<Import>("POST", `/admin/imports/${id}/dry-runs`, { leave, leave_links: leaveLinks, invite });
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

// sampleURL is where the sample import file is downloaded from.
export function sampleURL(): string {
  return apiURL(`/admin/import-samples/${sampleName}`);
}
