// SPDX-License-Identifier: Apache-2.0
// The calls Settings › Email templates makes, with what they answer (api/v1/admin/emailtemplates): every kind of email
// BillCycle sends, the template staff wrote for one in a language, and the editor's preview and test of a template as
// it is typed, before it is saved.

import { call } from "@/api/http";
import type { Permission } from "@/stores/adminSession";

// Edited is a template staff saved (editedResponse): its language, who saved it last and when, and why it no longer
// works, "" while it does. One that no longer works is passed over, and BillCycle's own is sent until it is fixed.
export interface Edited {
  language: string;
  by: string;
  at: string;
  broken: string;
}

// Listed is a kind of email as the list shows it (listedResponse): whether it goes to a customer or to staff, when one
// last went, null for never, and the templates staff saved for it, by language.
export interface Listed {
  kind: string;
  customer: boolean;
  last_sent: string | null;
  edited: Edited[];
}

// Templates are every kind of email, the customers' first, in the order the page lists them, and the languages
// BillCycle writes them in (listResponse).
export interface Templates {
  items: Listed[];
  languages: string[];
}

// Variable is a variable a template can write (variableResponse): its name, what it holds, and whether it is a list,
// which a section repeats once for each of its items.
export interface Variable {
  name: string;
  about: string;
  list: boolean;
}

// Template is a kind's template in one language as the editor opens it (templateResponse): the permission it takes to
// save, reset or test it; the one staff saved (edited), or BillCycle's own (edited null); the variables it must write,
// which a save is refused without; and every variable it can write, the custom fields with In emails ticked among them.
export interface Template {
  kind: string;
  customer: boolean;
  permission: Permission;
  language: string;
  subject: string;
  html: string;
  edited: Edited | null;
  required: string[];
  variables: Variable[];
}

// Draft is the editor's template as it stands.
export interface Draft {
  subject: string;
  html: string;
}

// Sample is a sending of the kind that Preview with offers (sampleResponse): its first email's id, when it went, every
// address it went to, and the customer and the number it was about, "" for none.
export interface Sample {
  id: number;
  at: string;
  to: string[];
  customer: string;
  number: string;
}

// Preview is the template as the preview shows it, written from a sample (previewResponse).
export interface Preview {
  subject: string;
  html: string;
}

// Tried is what came of a test (testResponse): the address it went to, whether the mail server took it, and why not
// when it did not.
export interface Tried {
  to: string;
  sent: boolean;
  problem: string;
}

const path = (kind: string): string => `/admin/email-templates/${encodeURIComponent(kind)}`;

export function getEmailTemplates(signal?: AbortSignal): Promise<Templates> {
  return call<Templates>("GET", "/admin/email-templates", undefined, signal);
}

export function getEmailTemplate(kind: string, language: string, signal?: AbortSignal): Promise<Template> {
  return call<Template>("GET", `${path(kind)}?language=${encodeURIComponent(language)}`, undefined, signal);
}

// The kind's last ten sendings, the newest first.
export async function getSamples(kind: string, signal?: AbortSignal): Promise<Sample[]> {
  return (await call<{ items: Sample[] }>("GET", `${path(kind)}/samples`, undefined, signal)).items;
}

// A preview writes the draft from the sending whose email is sample, or with each variable by its name for 0, and is
// refused as a save would be, naming the part and the line.
export function previewTemplate(kind: string, language: string, draft: Draft, sample: number): Promise<Preview> {
  return call<Preview>("POST", `${path(kind)}/previews`, { language, ...draft, sample });
}

// A save, and a reset, answer with the template as the editor opens it again. Changing the password reset's, or testing
// it, needs the password typed lately (useRecent).
export function saveTemplate(kind: string, language: string, draft: Draft): Promise<Template> {
  return call<Template>("PUT", `${path(kind)}/${encodeURIComponent(language)}`, draft);
}

export function resetTemplate(kind: string, language: string): Promise<Template> {
  return call<Template>("DELETE", `${path(kind)}/${encodeURIComponent(language)}`);
}

// A test goes to the address of whoever sends it, written as the preview is.
export function testTemplate(kind: string, language: string, draft: Draft, sample: number): Promise<Tried> {
  return call<Tried>("POST", `${path(kind)}/tests`, { language, ...draft, sample });
}
