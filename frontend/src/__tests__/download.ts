// SPDX-License-Identifier: Apache-2.0
// The file a page gives the person to save, for the tests of an export: the browser's download stood in for, so that a
// test reads the file the page made by its name and its lines.

import { vi } from "vitest";

// Saved is a file the page gave: its name, and its lines, read as its bytes are, as a Blob's text() would take the byte
// order mark away.
export interface Saved {
  name: string;
  lines: () => Promise<string[]>;
}

// catchDownloads stands in for the browser's download from here until the mocks are restored, and answers the last
// file the page gave, or null while it has given none.
export function catchDownloads(): () => Saved | null {
  let blob: Blob | null = null;
  let saved: Saved | null = null;
  vi.spyOn(URL, "createObjectURL").mockImplementation((b) => {
    blob = b as Blob;
    return "blob:export";
  });
  vi.spyOn(URL, "revokeObjectURL").mockImplementation(() => {});
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
    const bytes = blob!.arrayBuffer();
    saved = {
      name: this.download,
      lines: async () => new TextDecoder("utf-8", { ignoreBOM: true }).decode(await bytes).split("\r\n"),
    };
  });
  return () => saved;
}
