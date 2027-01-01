// SPDX-License-Identifier: Apache-2.0
// The words of admin's pages, given to the translator beside the customers' (i18n/index.ts): imported by admin's page
// for what it does, and by nothing a customer's page loads, so that theirs does not carry them.
import { admin } from "@/content/locales/en/admin";
import { addWords } from "@/i18n";

addWords(admin, import.meta.glob<Record<string, unknown>>("@/content/locales/*/admin.json", { import: "default" }));
