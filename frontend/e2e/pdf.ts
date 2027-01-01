// SPDX-License-Identifier: Apache-2.0
import { inflateSync } from "node:zlib";

// The words on a PDF the server drew, as a test reads them: every piece of text in the order it was drawn. Pieces drawn
// on one line, which the server draws apart wherever the font changes, as for a hyphen, are run together; each line is
// joined to the one before by a space, so that a sentence wrapped over several lines reads whole. Only as much of PDF is
// read as the server's own PDFs need: gopdf writes each page's text compressed, each piece where it starts (x y TD) and
// as the numbers of glyphs in a font, and beside each font a ToUnicode map saying which character each number is. A
// font is that map, by the name the page gives it (/F1).

// objects are the PDF's objects by number, each the text from "N 0 obj" to its "endobj", read byte for byte.
function objects(raw: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of raw.matchAll(/(\d+) 0 obj\b/g)) {
    const end = raw.indexOf("endobj", m.index);
    out.set(m[1]!, raw.slice(m.index, end < 0 ? undefined : end));
  }
  return out;
}

// streamOf is what an object holds after its dictionary, inflated when the dictionary says it was compressed; "" for an
// object with no stream. The dictionary's /Length says how many bytes that is, and is read rather than the stream taken
// up to endstream: a compressed stream's last byte is as likely as any other to be a carriage return, which would be
// taken for the start of the line break gopdf writes before endstream, and the stream would lose it.
function streamOf(obj: string): string {
  const start = obj.search(/stream\r?\n/);
  const end = obj.lastIndexOf("endstream");
  if (start < 0 || end < 0) {
    return "";
  }
  const dictionary = obj.slice(0, start);
  const from = obj.indexOf("\n", start) + 1;
  const length = /\/Length (\d+)\b/.exec(dictionary);
  const body = length ? obj.slice(from, from + Number(length[1])) : obj.slice(from, end).replace(/\r?\n$/, "");
  return dictionary.includes("/FlateDecode") ? inflateSync(Buffer.from(body, "latin1")).toString("latin1") : body;
}

// glyphs is a ToUnicode map read: each glyph's number, as four hex digits, and the character it draws.
function glyphs(cmap: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const [, from, to, chars] of cmap.matchAll(/<([0-9A-F]{4})><([0-9A-F]{4})><([0-9A-F]+)>/g)) {
    const units = chars!.match(/.{4}/g)!.map((u) => parseInt(u, 16));
    for (let n = parseInt(from!, 16); n <= parseInt(to!, 16); n++) {
      out.set(n.toString(16).toUpperCase().padStart(4, "0"), String.fromCharCode(...units));
    }
  }
  return out;
}

// pdfText is every piece of text on pdf, in the order it was drawn: those on one line run together, and the lines
// joined by single spaces.
export function pdfText(pdf: Buffer): string {
  const all = objects(pdf.toString("latin1"));
  const fonts = new Map<string, Map<string, string>>();
  for (const obj of all.values()) {
    for (const [, name, ref] of obj.matchAll(/\/(F\d+) (\d+) 0 R/g)) {
      const map = /\/ToUnicode (\d+) 0 R/.exec(all.get(ref!) ?? "");
      if (map) {
        fonts.set(name!, glyphs(streamOf(all.get(map[1]!) ?? "")));
      }
    }
  }
  let said = "";
  for (const obj of all.values()) {
    const content = streamOf(obj);
    if (!content.includes(" TJ")) {
      continue;
    }
    let font = new Map<string, string>();
    let y = "";
    for (const [, at, name, drawn] of content.matchAll(/[\d.-]+ ([\d.-]+) TD|\/(F\d+) [\d.]+ Tf|\[([^\]]*)\] TJ/g)) {
      if (at !== undefined) {
        said += at === y ? "" : " ";
        y = at;
      } else if (name) {
        font = fonts.get(name) ?? new Map();
      } else {
        const codes = [...drawn!.matchAll(/<([0-9A-F]*)>/g)].flatMap(([, hex]) => hex!.match(/.{4}/g) ?? []);
        said += codes.map((code) => font.get(code) ?? "").join("");
      }
    }
  }
  return said.replace(/\s+/g, " ").trim();
}
