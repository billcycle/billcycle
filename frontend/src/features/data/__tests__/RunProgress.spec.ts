// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Import, ImportStatus, Progress } from "@/features/data/api";
import RunProgress from "@/features/data/components/RunProgress.vue";

import { anImport } from "./imports";

beforeEach(() => {
  vi.useFakeTimers({ now: new Date(2026, 11, 8, 14), toFake: ["Date"] });
});
afterEach(() => {
  vi.useRealTimers();
});

const running = (status: ImportStatus, progress: Progress = { phase: "", done: 0, total: 0 }, key = ""): Import =>
  anImport({ status, progress, dry_run_key: key });
const writing = (done: number): Progress => ({ phase: "writing", done, total: 100 });

describe("a run as it goes on", () => {
  // Each run, and what its line says before it writes and as it does.
  const cases: {
    name: string;
    imp: Import;
    line: string;
    label: string;
    value: string | undefined;
    moving: boolean;
  }[] = [
    {
      name: "reading",
      imp: running("counting", { phase: "reading", done: 0, total: 0 }),
      line: "Reading the file…",
      label: "Reading the file",
      value: undefined,
      moving: true,
    },
    {
      name: "waiting",
      imp: running("waiting"),
      line: "Waits for the import that is running.",
      label: "Waiting",
      value: "0",
      moving: false,
    },
    {
      name: "a dry run reading",
      imp: running("dry_running", { phase: "reading", done: 0, total: 0 }),
      line: "Doing the dry run…",
      label: "Doing the dry run",
      value: undefined,
      moving: true,
    },
    {
      name: "a dry run writing",
      imp: running("dry_running", writing(64)),
      line: "Doing the dry run: 64%.",
      label: "Doing the dry run",
      value: "64",
      moving: false,
    },
    {
      name: "an import checking",
      imp: running("importing", { phase: "checking", done: 0, total: 0 }, "k1"),
      line: "Importing… Nothing is written until it ends.",
      label: "Importing",
      value: undefined,
      moving: true,
    },
    {
      name: "an import writing",
      imp: running("importing", writing(12), "k1"),
      line: "Importing: 12%. Nothing is written until it ends.",
      label: "Importing",
      value: "12",
      moving: false,
    },
    {
      name: "an undo",
      imp: running("undoing", { phase: "undoing", done: 0, total: 0 }),
      line: "Undoing the import…",
      label: "Undoing the import",
      value: undefined,
      moving: true,
    },
    {
      name: "an undo counting",
      imp: running("undoing", { phase: "undoing", done: 30, total: 40 }),
      line: "Undoing the import: 75%.",
      label: "Undoing the import",
      value: "75",
      moving: false,
    },
  ];
  for (const c of cases) {
    it(`says how far ${c.name} has come`, () => {
      const w = mount(RunProgress, { props: { imp: c.imp } });
      expect(w.get("[data-test=run-line]").text()).toBe(c.line);
      const bar = w.get("[role=progressbar]");
      expect(bar.attributes("aria-label")).toBe(c.label);
      expect(bar.attributes("aria-valuenow")).toBe(c.value);
      expect(bar.get(".progress-bar").classes().includes("progress-bar-animated")).toBe(c.moving);
    });
  }

  it("says how long is left once the writing has gone on a while", async () => {
    const w = mount(RunProgress, { props: { imp: running("dry_running", writing(10)) } });
    expect(w.get("[data-test=run-line]").text()).toBe("Doing the dry run: 10%.");
    vi.setSystemTime(new Date(2026, 11, 8, 14, 0, 4));
    await w.setProps({ imp: running("dry_running", writing(30)) });
    expect(w.get("[data-test=run-line]").text()).toBe("Doing the dry run: 30%, about 15 seconds left.");
    vi.setSystemTime(new Date(2026, 11, 8, 14, 0, 6));
    await w.setProps({ imp: running("importing", writing(1), "k1") });
    expect(w.get("[data-test=run-line]").text()).toBe("Importing: 1%. Nothing is written until it ends.");
    vi.setSystemTime(new Date(2026, 11, 8, 14, 0, 16));
    await w.setProps({ imp: running("importing", writing(6), "k1") });
    expect(w.get("[data-test=run-line]").text()).toBe(
      "Importing: 6%, about 3 minutes left. Nothing is written until it ends.",
    );
    vi.setSystemTime(new Date(2026, 11, 8, 14, 0, 26));
    await w.setProps({ imp: running("undoing", { phase: "undoing", done: 20, total: 40 }) });
    vi.setSystemTime(new Date(2026, 11, 8, 14, 0, 28));
    await w.setProps({ imp: running("undoing", { phase: "undoing", done: 39, total: 40 }) });
    expect(w.get("[data-test=run-line]").text()).toBe("Undoing the import: 97%, about 5 seconds left.");
    vi.setSystemTime(new Date(2026, 11, 8, 14, 1, 0));
    await w.setProps({ imp: running("undoing", { phase: "undoing", done: 39, total: 39 }) });
    expect(w.get("[data-test=run-line]").text()).toBe("Undoing the import: 100%.");
  });
});
