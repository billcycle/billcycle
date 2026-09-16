// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";

import { csv, download } from "@/utils/csv";

// The cases the server's CSV files are held to (services/exports/csv_internal_test.go), so that a file an export makes
// and the file a list's Export gives are written alike, byte for byte.
const shared = JSON.parse(
  readFileSync(join(import.meta.dirname, "../../../../services/exports/testdata/csv.json"), "utf8"),
) as { cases: { name: string; rows: string[][]; text: string }[] };

describe("csv", () => {
  it("quotes every field, doubles a quote, and ends each line with CR LF after the byte order mark", () => {
    expect(
      csv([
        ["Who", "What"],
        ["Sam Ortiz", 'wrote "call first"'],
        ["", "two\nlines, and a comma"],
      ]),
    ).toBe('\uFEFF"Who","What"\r\n"Sam Ortiz","wrote ""call first"""\r\n"","two\nlines, and a comma"\r\n');
  });

  it("is just the byte order mark and a line end for no rows", () => {
    expect(csv([])).toBe("\uFEFF\r\n");
  });

  // Each of these, first in a field, makes a spreadsheet work the field out as a formula.
  it.each([
    ["=HYPERLINK(1)", `"'=HYPERLINK(1)"`],
    ["+1 802 555 0188", `"'+1 802 555 0188"`],
    ["-2+3", `"'-2+3"`],
    ["-40.63+A1", `"'-40.63+A1"`],
    ["-1.", `"'-1."`],
    ["@SUM(A1)", `"'@SUM(A1)"`],
    ["\t=1", `"'\t=1"`],
    ["\r=1", `"'\r=1"`],
    ['="quoted"', `"'=""quoted"""`],
  ])("starts %j with an apostrophe", (value, want) => {
    expect(csv([[value]])).toBe(`\uFEFF${want}\r\n`);
  });

  it.each([["a=b"], ["Net 30"], ["2026-12-07"], ["Harbor & Pine Dental"], ["’quoted’"], ["-40.63"], ["-7"]])(
    "leaves %j as it is",
    (value) => {
      expect(csv([[value]])).toBe(`\uFEFF"${value}"\r\n`);
    },
  );

  it.each(shared.cases)("$name, as the server writes it", ({ rows, text }) => {
    expect(csv(rows)).toBe(text);
  });
});

describe("download", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
  });

  it("saves the text under the name given, and lets the link go once the click is handled", async () => {
    vi.useFakeTimers();
    let made: Blob | null = null;
    const create = vi.spyOn(URL, "createObjectURL").mockImplementation((blob) => {
      made = blob as Blob;
      return "blob:saved";
    });
    const revoke = vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    const clicked: { href: string; name: string; inPage: boolean }[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      clicked.push({ href: this.href, name: this.download, inPage: document.body.contains(this) });
    });

    download("activity-2026-12-07.csv", '\uFEFF"Who"\r\n');

    expect(create).toHaveBeenCalledTimes(1);
    expect(made!.type).toBe("text/csv;charset=utf-8");
    expect(new TextDecoder("utf-8", { ignoreBOM: true }).decode(await made!.arrayBuffer())).toBe('\uFEFF"Who"\r\n');
    expect(clicked).toEqual([{ href: "blob:saved", name: "activity-2026-12-07.csv", inPage: true }]);
    expect(document.querySelector("a[download]")).toBeNull();
    expect(revoke).not.toHaveBeenCalled();
    vi.runAllTimers();
    expect(revoke).toHaveBeenCalledWith("blob:saved");
  });

  it("gives the file the type asked for", () => {
    let made: Blob | null = null;
    vi.spyOn(URL, "createObjectURL").mockImplementation((blob) => {
      made = blob as Blob;
      return "blob:saved";
    });
    vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
    download("notes.txt", "words", "text/plain");
    expect(made!.type).toBe("text/plain");
  });
});
