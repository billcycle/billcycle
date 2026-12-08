// SPDX-License-Identifier: Apache-2.0
import { readdirSync, readFileSync } from "node:fs";
import { join, posix } from "node:path";

// The interface's own files, tests and words aside, for a test of what they say.
//
// The source is read from the disk, not imported as text (?raw). V8 names a file imported so by the file itself, and
// the measure of what the tests reach would take one that no other test loads for a file with nothing in it to reach.
const src = join(import.meta.dirname, "..");
export const sources = readdirSync(src, { recursive: true, encoding: "utf8" })
  .filter((file) => /\.(ts|vue)$/.test(file) && !/(^|\/)__tests__\/|^content\/locales\//.test(file))
  .map((file) => ({ file, text: readFileSync(join(src, file), "utf8") }));

// reachedFrom is the files a page carries, those it loads as they are visited among them: entry, and all it imports,
// and they, as scripts/check-structure.mjs follows them.
export function reachedFrom(entry: string): typeof sources {
  const known = new Map(sources.map((source) => [source.file, source]));
  const reached = new Set([entry]);
  for (const file of reached) {
    for (const [, name] of known.get(file)!.text.matchAll(/\b(?:from|import)\s*\(?\s*["']([^"']+)["']/g)) {
      const base = name!.startsWith("@/") ? name!.slice(2) : posix.join(posix.dirname(file), name!);
      const found = [base, `${base}.ts`, `${base}.vue`, `${base}/index.ts`].find((path) => known.has(path));
      if (found && /^[@.]/.test(name!)) {
        reached.add(found);
      }
    }
  }
  return sources.filter(({ file }) => reached.has(file));
}

// said is each text of a file of words by its key, as t takes it: { a: { b: "…" } } is "a.b".
export function said(words: object, before = ""): Map<string, string> {
  return new Map(
    Object.entries(words).flatMap(([name, text]: [string, unknown]) =>
      typeof text === "object" && text !== null
        ? [...said(text, `${before}${name}.`)]
        : [[`${before}${name}`, text as string] as const],
    ),
  );
}

// The keys a text writes whole, wherever that is, and the shape of each it puts together: `payments.methods.${m}` is
// any key of payments.methods.
export function keysIn(text: string): { whole: string[]; built: RegExp[]; endings: string[] } {
  const hole = String.raw`\$\{(?:[^{}\`]|\`[^\`]*\`|\{[^{}]*\})*\}`;
  const built: RegExp[] = [];
  const endings: string[] = [];
  for (const [, key] of text.matchAll(new RegExp(`\`((?:[\\w.]|${hole})+)\``, "g"))) {
    const [first, ...rest] = key!.split(new RegExp(hole));
    if (first!.includes(".") && rest.length > 0) {
      built.push(new RegExp(`^${[first!, ...rest].map((part) => part.replaceAll(".", "\\.")).join("[\\w.-]*")}$`));
    } else if (first === "" && rest.length === 1 && rest[0]) {
      endings.push(rest[0]);
    }
  }
  return { whole: [...text.matchAll(/["'`]([A-Za-z]\w*(?:\.\w+)+)["'`]/g)].map((match) => match[1]!), built, endings };
}
