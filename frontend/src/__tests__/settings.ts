// SPDX-License-Identifier: Apache-2.0
// The settings' sections for the tests of a page among them: the list beside every section leads to each of the
// others, so a section is opened with an address for every one.

import type { RouteRecordRaw } from "vue-router";

const Blank = { template: "<p>page</p>" };
const sections = [
  "general",
  "branding",
  "invoicing",
  "taxes",
  "payments",
  "autopay",
  "late-fees",
  "custom-fields",
  "portal",
  "templates",
  "mail",
  "signin",
  "team",
  "roles",
  "server",
  "data",
];

export const settingsRoutes = (): RouteRecordRaw[] =>
  sections.map((s) => ({ path: `/settings/${s}`, name: `admin-settings-${s}`, component: Blank }));
