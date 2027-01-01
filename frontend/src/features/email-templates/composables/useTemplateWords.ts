// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

import type { Edited } from "@/features/email-templates/api";
import { languageName } from "@/i18n/languages";
import { shortDay } from "@/utils/dates";

export interface TemplateWords {
  // name is a kind of email's name: "Overdue reminder".
  name: (kind: string) => string;
  // when is when it goes, as the list says it: "As set under Late fees".
  when: (kind: string) => string;
  // next is what a template saved for it goes out with next: "the next overdue reminder".
  next: (kind: string) => string;
  // language is a language by its own name: "Deutsch".
  language: (code: string) => string;
  // editedBy is who changed a language's template, and when: "English edited by Sam Ortiz, Nov 19".
  editedBy: (e: Edited) => string;
}

// useTemplateWords says what Settings › Email templates says of a kind of email and of the templates saved for it. A
// kind these words do not know is named by itself, and said to go at no time in particular, rather than by its key.
export function useTemplateWords(): TemplateWords {
  const { t, te } = useI18n();
  const known = (key: string, otherwise: string): string => (te(key) ? t(key) : otherwise);
  const language = languageName;
  return {
    name: (kind) => known(`emailTemplates.kinds.${kind}.name`, kind),
    when: (kind) => known(`emailTemplates.kinds.${kind}.when`, ""),
    next: (kind) => known(`emailTemplates.kinds.${kind}.next`, kind),
    language,
    editedBy: (e) => t("emailTemplates.editedBy", { language: language(e.language), who: e.by, when: shortDay(e.at) }),
  };
}
