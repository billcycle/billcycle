// SPDX-License-Identifier: Apache-2.0
// The calls the settings pages make, with what they answer (api/v1/admin/settings).

import { call } from "@/api/http";

// What a setting is, as the API names its type. A duration is written as text, such as "10m".
export type Kind = "text" | "integer" | "number" | "boolean" | "duration";

// A setting's value, as the API sends it and takes it back.
export type Value = string | number | boolean;

// Setting is one setting (settingResponse).
export interface Setting {
  name: string;
  kind: Kind;
  // Null for a secret, which is never sent.
  value: Value | null;
  default: Value | null;
  // A secret is sealed on the server, such as the mail server's password; set is whether it holds one.
  secret: boolean;
  set: boolean;
  // Changed only with the password typed in the last fifteen minutes.
  recent: boolean;
  // What a setting that takes one of a fixed few may be; null for any other.
  choices: string[] | null;
  // Changed but never emptied: typed in at first start, it has no default to go back to.
  required: boolean;
  // The variable in the server's environment that decides it, or "".
  pinned: string;
  // Who changed it from its default, and when; null while it is at its default, or pinned.
  changed: { at: string; by: string } | null;
}

// Section is one section's settings, in the order the server declares them.
export interface Section {
  name: string;
  settings: Setting[];
}

// How a section that connects to something stands, for the dot beside it in the side nav.
export type Health = "ok" | "warn";

// Settings are every section, in the order admin shows them (settingsResponse), and how the connected ones stand.
export interface Settings {
  sections: Section[];
  health: Record<string, Health>;
}

// Saved is what a save changed, by the settings' own names, the secrets removed because the server they were typed for
// changed, and every setting as it now stands (savedResponse).
export interface Saved {
  changed: string[];
  cleared: string[];
  settings: Settings;
}

// The sections a page saves, by the names the API gives them.
export type SectionName = "general" | "mail";

// What a page sends of a section: a setting's new value, or, for a secret, null to keep it and "" to remove it.
export type Changes = Record<string, Value | null>;

// MailTest is what came of a test of Sending mail (mailTestResponse): sent or not, an answer.
export interface MailTest {
  sent: boolean;
  // The server and port it went through; "" when it was written to the server's log (log).
  server: string;
  log: boolean;
  // What the server answered when it took it.
  reply: string;
  // Why it was not sent, and the setting to look at for it: "to" is the address it went to, "" none in particular.
  problem: string;
  setting: string;
  took_ms: number;
}

export function getSettings(signal?: AbortSignal): Promise<Settings> {
  return call<Settings>("GET", "/admin/settings", undefined, signal);
}

// saveSection saves the settings given, by their own names; a setting left out stays as it is.
export function saveSection(section: SectionName, values: Changes): Promise<Saved> {
  return call<Saved>("PATCH", `/admin/settings/${section}`, values);
}

// testMail sends a test through Sending mail as typed, before it is saved: settings are the section's changes, as a save
// would send them.
export function testMail(to: string, settings: Changes): Promise<MailTest> {
  return call<MailTest>("POST", "/admin/settings/mail/tests", { to, settings });
}
