// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";

// useEmailWords says what Emails shows of an email in words: its kind, by the template it was written from. A kind
// with no words of its own yet is shown by its template's name, rather than as a key.
export function useEmailWords(): { kind: (template: string) => string } {
  const { t, te } = useI18n();
  return {
    kind: (template) => (te(`emails.kinds.${template}`) ? t(`emails.kinds.${template}`) : template),
  };
}
