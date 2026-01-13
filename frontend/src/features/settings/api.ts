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
  value: Value;
  default: Value;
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

// Settings are every section, in the order admin shows them (settingsResponse).
export interface Settings {
  sections: Section[];
}

// Saved is what a save changed, by the settings' own names, and every setting as it now stands (savedResponse).
export interface Saved {
  changed: string[];
  settings: Settings;
}

// The sections a page saves, by the names the API gives them.
export type SectionName = "general";

export function getSettings(signal?: AbortSignal): Promise<Settings> {
  return call<Settings>("GET", "/admin/settings", undefined, signal);
}

// saveSection saves the settings given, by their own names; a setting left out stays as it is.
export function saveSection(section: SectionName, values: Record<string, Value>): Promise<Saved> {
  return call<Saved>("PATCH", `/admin/settings/${section}`, values);
}
