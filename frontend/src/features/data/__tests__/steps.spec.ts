// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import type { ImportStatus } from "@/features/data/api";
import { about, inOrder, leaving, left, percent, spoken, stageOf, stepOf, type Stage } from "@/features/data/steps";

import { anImport, found } from "./imports";

describe("the step an import is at", () => {
  // Each status, and the step it is shown at: a file never read stops at What was found, one read at the dry run.
  const cases: { status: ImportStatus; read?: boolean; key?: string; stage: Stage; step: number }[] = [
    { status: "counting", read: false, stage: "reading", step: 1 },
    { status: "counted", stage: "counted", step: 1 },
    { status: "problems", read: false, stage: "readProblems", step: 1 },
    { status: "failed", read: false, stage: "readFailed", step: 1 },
    { status: "waiting", stage: "waitingDry", step: 2 },
    { status: "dry_running", stage: "dryRunning", step: 2 },
    { status: "ready", key: "k1", stage: "ready", step: 2 },
    { status: "problems", stage: "problems", step: 2 },
    { status: "failed", stage: "failed", step: 2 },
    { status: "waiting", key: "k1", stage: "waitingImport", step: 3 },
    { status: "importing", key: "k1", stage: "importing", step: 3 },
    { status: "imported", stage: "imported", step: 4 },
    { status: "undoing", stage: "undoing", step: 4 },
    { status: "undone", stage: "upload", step: 0 },
    { status: "cancelled", stage: "upload", step: 0 },
  ];
  for (const c of cases) {
    it(`shows ${c.status}${c.read === false ? ", never read," : ""}${c.key ? " with a dry run's key" : ""} as ${c.stage}`, () => {
      const imp = anImport({
        status: c.status,
        written_at: c.read === false ? null : "2026-12-04T15:15:00Z",
        dry_run_key: c.key ?? "",
      });
      expect(stageOf(imp)).toBe(c.stage);
      expect(stepOf(stageOf(imp))).toBe(c.step);
    });
  }

  it("shows the upload when there is no import", () => {
    expect(stageOf(null)).toBe("upload");
    expect(stepOf("upload")).toBe(0);
  });

  // A CSV file has no manifest: it was read once its columns were, and stops at the matching until then.
  const csv: { status: ImportStatus; read: boolean; stage: Stage }[] = [
    { status: "counting", read: false, stage: "reading" },
    { status: "problems", read: false, stage: "readProblems" },
    { status: "failed", read: false, stage: "readFailed" },
    { status: "counted", read: true, stage: "counted" },
    { status: "problems", read: true, stage: "problems" },
    { status: "failed", read: true, stage: "failed" },
  ];
  for (const c of csv) {
    it(`shows a CSV file ${c.status}${c.read ? "" : ", its columns never read,"} as ${c.stage}`, () => {
      const imp = anImport({
        source: "csv",
        holds: "customers",
        status: c.status,
        written_at: null,
        columns: c.read ? [{ name: "Email", first: "office@harborpine.example", to: "email" }] : [],
      });
      expect(stageOf(imp)).toBe(c.stage);
    });
  }
});

describe("leaving kinds out", () => {
  const cases: { name: string; left: string[]; kind: string; bring: boolean; want: string[] }[] = [
    { name: "a kind nothing needs", left: [], kind: "products", bring: false, want: ["products"] },
    {
      name: "customers, and what needs them",
      left: [],
      kind: "customers",
      bring: false,
      want: ["customers", "invoices", "payments"],
    },
    { name: "invoices, and the payments", left: [], kind: "invoices", bring: false, want: ["invoices", "payments"] },
    {
      name: "tax rates, and the invoices",
      left: [],
      kind: "tax_rates",
      bring: false,
      want: ["invoices", "payments", "tax_rates"],
    },
    {
      name: "payments back, with what they need",
      left: ["customers", "invoices", "payments", "products"],
      kind: "payments",
      bring: true,
      want: ["products"],
    },
    {
      name: "invoices back, leaving the payments out",
      left: ["invoices", "payments"],
      kind: "invoices",
      bring: true,
      want: ["payments"],
    },
    { name: "a kind already left out", left: ["products"], kind: "products", bring: false, want: ["products"] },
    { name: "a kind already brought", left: [], kind: "customers", bring: true, want: [] },
  ];
  for (const c of cases) {
    it(`leaves out ${c.name}`, () => {
      expect(leaving(found, c.left, c.kind, c.bring)).toEqual(c.want);
    });
  }
});

describe("lengths of time", () => {
  it("says what was brought in the page's order", () => {
    const brought = inOrder([
      { kind: "tax_rates", count: 3 },
      { kind: "later", count: 1 },
      { kind: "custom_fields", count: 8 },
      { kind: "projects", count: 5 },
      { kind: "time_entries", count: 35 },
      { kind: "refunds", count: 2 },
      { kind: "credit_notes", count: 3 },
      { kind: "products", count: 6 },
      { kind: "quotes", count: 5 },
      { kind: "payments", count: 12 },
      { kind: "subscriptions", count: 9 },
      { kind: "customers", count: 8 },
    ]);
    expect(brought.map((b) => b.kind)).toEqual([
      "customers",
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
      "later",
    ]);
  });

  const spokenCases: { ms: number; want: { minutes: number; seconds: number } }[] = [
    { ms: 0, want: { minutes: 0, seconds: 0 } },
    { ms: 400, want: { minutes: 0, seconds: 0 } },
    { ms: 1_600, want: { minutes: 0, seconds: 2 } },
    { ms: 72_000, want: { minutes: 1, seconds: 12 } },
    { ms: 120_200, want: { minutes: 2, seconds: 0 } },
  ];
  for (const c of spokenCases) {
    it(`says ${c.ms} ms to the second`, () => {
      expect(spoken(c.ms)).toEqual(c.want);
    });
  }

  const aboutCases: { ms: number; want: ReturnType<typeof about> }[] = [
    { ms: 300, want: null },
    { ms: 3_200, want: { unit: "seconds", n: 4 } },
    { ms: 59_500, want: { unit: "seconds", n: 60 } },
    { ms: 72_000, want: { unit: "minutes", n: 1 } },
    { ms: 150_000, want: { unit: "minutes", n: 3 } },
  ];
  for (const c of aboutCases) {
    it(`says ${c.ms} ms roughly`, () => {
      expect(about(c.ms)).toEqual(c.want);
    });
  }

  const leftCases: {
    name: string;
    since: { at: number; done: number };
    done: number;
    now: number;
    want: ReturnType<typeof left>;
  }[] = [
    { name: "nothing yet", since: { at: 0, done: 10 }, done: 10, now: 5_000, want: null },
    { name: "too soon to tell", since: { at: 0, done: 0 }, done: 10, now: 500, want: null },
    { name: "seconds, in fives", since: { at: 0, done: 0 }, done: 64, now: 32_000, want: { unit: "seconds", n: 20 } },
    { name: "a few seconds", since: { at: 0, done: 0 }, done: 99, now: 10_000, want: { unit: "seconds", n: 5 } },
    { name: "minutes", since: { at: 0, done: 0 }, done: 10, now: 20_000, want: { unit: "minutes", n: 3 } },
    { name: "nothing, once done", since: { at: 0, done: 0 }, done: 100, now: 10_000, want: null },
  ];
  for (const c of leftCases) {
    it(`says how long is left: ${c.name}`, () => {
      expect(left(c.since, c.done, 100, c.now)).toEqual(c.want);
    });
  }

  it("says how far a run has come", () => {
    expect(percent(0, 0)).toBe(0);
    expect(percent(64, 100)).toBe(64);
    expect(percent(2, 3)).toBe(66);
    expect(percent(5, 4)).toBe(100);
  });
});
