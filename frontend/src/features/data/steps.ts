// SPDX-License-Identifier: Apache-2.0
// Where an import stands, as the four steps of Settings › Import & export show it, worked out from what the server says
// of it; the kinds a file holds, ticked and unticked with the kinds they need; and how long a run took or will take.

import type { Brought, Import } from "@/features/data/api";

// The four steps, in order, by the words' keys. The steps are drawn one after another, and an import imported has done
// all four, which is the step after the last.
export const STEPS = ["upload", "found", "dryRun", "done"] as const;

// A CSV file's four steps, as its page draws them: choosing the file, matching its columns, then the import's own dry
// run and Done. Each stage is shown at the same step as the import file's (stepOf).
export const CSV_STEPS = ["choose", "match", "dryRun", "done"] as const;

// Stage is what the steps show of an import: one of the server's statuses, told apart where the page shows it apart.
// The file is read (reading) and read (counted), or stopped by problems in it (readProblems) or by the server
// (readFailed) before anything was counted; the dry run waits its turn (waitingDry) and runs (dryRunning), and is ready
// (ready), stopped by problems (problems) or by the server (failed); the import waits (waitingImport) and runs
// (importing), and is imported (imported) and being undone (undoing). There is none to show (upload) before a file is
// uploaded, and once the last was given up or undone.
export type Stage =
  | "upload"
  | "reading"
  | "readProblems"
  | "readFailed"
  | "counted"
  | "waitingDry"
  | "dryRunning"
  | "ready"
  | "problems"
  | "failed"
  | "waitingImport"
  | "importing"
  | "imported"
  | "undoing";

// stageOf is what the steps show of imp. A file whose manifest was never read (written_at), or a CSV file whose columns
// never were, stopped before it was counted, so its problems and its failure are the reading's; once it was, they are
// the dry run's or the import's. A run that waits is a dry run until the import has a clean dry run to name
// (dry_run_key), which only Import now asks with.
export function stageOf(imp: Import | null): Stage {
  if (!imp) {
    return "upload";
  }
  const read = imp.written_at !== null || imp.columns.length > 0;
  switch (imp.status) {
    case "counting":
      return "reading";
    case "counted":
      return "counted";
    case "problems":
      return read ? "problems" : "readProblems";
    case "failed":
      return read ? "failed" : "readFailed";
    case "waiting":
      return imp.dry_run_key ? "waitingImport" : "waitingDry";
    case "dry_running":
      return "dryRunning";
    case "ready":
      return "ready";
    case "importing":
      return "importing";
    case "imported":
      return "imported";
    case "undoing":
      return "undoing";
    default:
      return "upload";
  }
}

// stepOf is the step a stage is shown at, an index of STEPS, and their number once all four are done.
export function stepOf(stage: Stage): number {
  switch (stage) {
    case "upload":
      return 0;
    case "reading":
    case "readProblems":
    case "readFailed":
    case "counted":
      return 1;
    case "waitingDry":
    case "dryRunning":
    case "ready":
    case "problems":
    case "failed":
      return 2;
    case "waitingImport":
    case "importing":
      return 3;
    default:
      return STEPS.length;
  }
}

// The kinds as the page lists them, the order the server counts them in: a kind it does not know yet goes last.
export const KINDS = [
  "customers",
  "invoices",
  "payments",
  "quotes",
  "subscriptions",
  "products",
  "tax_rates",
  "projects",
  "custom_fields",
  "credit_notes",
  "refunds",
  "time_entries",
];

// inOrder is what a run brings, in the order the page lists the kinds in.
export function inOrder(brought: Brought[]): Brought[] {
  const at = (kind: string): number => (KINDS.includes(kind) ? KINDS.indexOf(kind) : KINDS.length);
  return [...brought].sort((a, b) => at(a.kind) - at(b.kind));
}

// leaving is which kinds are left out once kind is ticked (bring) or unticked, of those listed with what each needs.
// A kind left out takes with it every kind that needs it, as an invoice cannot come without its customer; a kind
// brought brings every kind it needs. left is the kinds left out before.
export function leaving(
  listed: { kind: string; needs: string[] }[],
  left: string[],
  kind: string,
  bring: boolean,
): string[] {
  const out = new Set(left);
  const needs = (k: string): string[] => listed.find((f) => f.kind === k)?.needs ?? [];
  const mark = (k: string): void => {
    if (bring ? !out.has(k) : out.has(k)) {
      return;
    }
    if (bring) {
      out.delete(k);
      needs(k).forEach(mark);
    } else {
      out.add(k);
      listed.filter((f) => f.needs.includes(k)).forEach((f) => mark(f.kind));
    }
  };
  mark(kind);
  return listed.map((f) => f.kind).filter((k) => out.has(k));
}

// Spoken is a length of time as a sentence says it, to the second, in whole minutes and seconds: none of either is
// less than a second.
export interface Spoken {
  minutes: number;
  seconds: number;
}

// spoken is ms to the second, as the server says how long an import took.
export function spoken(ms: number): Spoken {
  const total = Math.round(ms / 1000);
  return { minutes: Math.floor(total / 60), seconds: total % 60 };
}

// About is a length of time as "about" says it, roughly: in minutes from a minute on, in seconds below, or less than a
// second (none of either).
export type About = { unit: "minutes" | "seconds"; n: number } | null;

// about is ms as "about" says it: in whole minutes, rounded, from a minute on; below, in whole seconds, rounded up, as a
// wait is better said long than short. Under half a second it is less than a second (null).
export function about(ms: number): About {
  if (ms < 500) {
    return null;
  }
  if (ms >= 60_000) {
    return { unit: "minutes", n: Math.max(1, Math.round(ms / 60_000)) };
  }
  return { unit: "seconds", n: Math.ceil(ms / 1000) };
}

// left is how long a run has to go, from how far it has come (done of total) and how long the part measured took: from
// when it was first seen (from, at done since) to now. It is null while too little has been done to tell, and once it
// is done: the length said in five seconds' steps under a minute, as it changes each second.
export function left(since: { at: number; done: number }, done: number, total: number, now: number): About {
  const went = done - since.done;
  const took = now - since.at;
  if (went <= 0 || took < 1000 || done >= total) {
    return null;
  }
  const ms = ((total - done) * took) / went;
  if (ms >= 60_000) {
    return { unit: "minutes", n: Math.max(1, Math.round(ms / 60_000)) };
  }
  return { unit: "seconds", n: Math.max(5, Math.ceil(ms / 5000) * 5) };
}

// percent is done of total, as a whole number from 0 to 100; 0 while nothing is known.
export function percent(done: number, total: number): number {
  return total > 0 ? Math.min(100, Math.floor((done * 100) / total)) : 0;
}
