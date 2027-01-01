// SPDX-License-Identifier: Apache-2.0
// A document's PDF's file name as the server names it (services/documents, FileName), so that Settings › Invoices &
// quotes can show what a form being typed gives before it is saved.

// fileName is a document's file name in form: its number and its customer's name put in their places, with whatever
// a file name cannot hold on one system or another taken out of the customer's name, and the spaces that leaves run
// together, the extension kept as it is. An empty form is "{number}.pdf". The number goes in first, so that a customer
// whose name holds "{number}" keeps it, as the server's one pass does.
export function fileName(form: string, number: string, customer: string): string {
  const safe = customer.replace(/[/\\:*?"<>|\p{Cc}]/gu, " ");
  const name = (form || "{number}.pdf").replaceAll("{number}", number).replaceAll("{customer}", safe);
  const dot = name.lastIndexOf(".");
  const [stem, ext] = dot < 0 ? [name, ""] : [name.slice(0, dot), name.slice(dot)];
  return stem.split(/\s+/).filter(Boolean).join(" ") + ext;
}
