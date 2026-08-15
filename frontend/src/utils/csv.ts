// SPDX-License-Identifier: Apache-2.0
// A table given to a person as a CSV file, which a spreadsheet opens.

// csv is rows as a CSV file's text, as RFC 4180 has it: every field in quotes, a quote in one doubled, and each line
// ended with CR LF. It starts with the byte order mark, by which a spreadsheet knows the file is UTF-8 and shows
// "Sam’s" rather than what its bytes would be in another encoding.
//
// A field that starts with =, +, -, @, a tab or a carriage return is started with an apostrophe, so that a spreadsheet
// shows it as the words it is rather than working it out as a formula: what is exported was typed by somebody, a
// customer's name or a note, and a formula in it could reach out of the sheet when it is opened. A field that is only a
// number, as an amount taken back is ("-40.63"), is left as it is: it is no formula, and with the apostrophe a
// spreadsheet would take it for words and leave it out of a sum.
export function csv(rows: string[][]): string {
  const formula = (value: string): boolean => /^[=+\-@\t\r]/.test(value) && !/^-\d+(\.\d+)?$/.test(value);
  const field = (value: string): string => `"${(formula(value) ? `'${value}` : value).replace(/"/g, '""')}"`;
  return `\uFEFF${rows.map((row) => row.map(field).join(",")).join("\r\n")}\r\n`;
}

// download gives the person text as a file with the name given, which the browser saves as it saves any download. The
// link is let go once the click has been handled rather than in the same moment, which some browsers take as the
// download called off.
export function download(name: string, text: string, type = "text/csv;charset=utf-8"): void {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
