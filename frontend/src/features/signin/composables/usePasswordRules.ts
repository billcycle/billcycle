// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type Ref } from "vue";
import { useI18n } from "vue-i18n";

import { app } from "@/content/app";

// A rule is met (1), not known yet (0), or broken (-1).
export type RuleState = 1 | 0 | -1;

export interface PasswordRules {
  // The rules, in the order the page lists them, each in words and with its state.
  rules: ComputedRef<{ words: string; state: RuleState }[]>;
  // The meter: how far along (0 to 100), its tone, and its word.
  meter: ComputedRef<{ value: number; tone: string; word: string }>;
  // met is whether every rule is met, which saving waits for.
  met: ComputedRef<boolean>;
}

// PasswordCheck is what the server says of a password being chosen, on the rules only it can check: whether it is a
// common one, and, in place of a temporary password, whether it is that one.
export interface PasswordCheck {
  is_common: boolean;
  is_temporary?: boolean;
}

// usePasswordRules ticks off the rules a new password must meet as it is typed. Its length is counted here, as the
// server counts it, in characters. Whether it is common, and whether it is the temporary password it replaces
// (temporary, for a password chosen in place of one), only the server can say (check): until it has, those are neither
// met nor broken. A password that signs in with an email address (email) must not be that address, which is checked
// here as the server checks it, ignoring case and the spaces around it.
export function usePasswordRules(
  password: Ref<string>,
  check: Ref<PasswordCheck | null>,
  { temporary = false, email = "" }: { temporary?: boolean; email?: string } = {},
): PasswordRules {
  const { t } = useI18n();
  const n = app.minPasswordLength;
  const count = computed(() => [...password.value].length);

  const rules = computed(() => {
    const long = count.value >= n;
    const answer = long ? check.value : null;
    const list: { words: string; state: RuleState }[] = [
      count.value === 0
        ? { words: t("firstPassword.ruleLength", { n }), state: 0 }
        : long
          ? { words: t("firstPassword.ruleLength", { n }), state: 1 }
          : { words: t("firstPassword.ruleLengthSoFar", { n, count: count.value }), state: -1 },
    ];
    if (temporary) {
      list.push({ words: t("firstPassword.ruleTemporary"), state: answer ? (answer.is_temporary ? -1 : 1) : 0 });
    }
    list.push({ words: t("firstPassword.ruleCommon"), state: answer ? (answer.is_common ? -1 : 1) : 0 });
    if (email) {
      const same = password.value.trim().toLowerCase() === email.trim().toLowerCase();
      list.push({ words: t("firstPassword.ruleEmail"), state: count.value === 0 ? 0 : same ? -1 : 1 });
    }
    return list;
  });

  const meter = computed(() => {
    const states = rules.value.map((rule) => rule.state);
    if (count.value === 0) {
      return { value: 0, tone: "secondary", word: "" };
    }
    if (count.value < n) {
      return { value: 25, tone: "danger", word: t("firstPassword.tooShort") };
    }
    if (states.includes(-1)) {
      return { value: 50, tone: "warning", word: t("firstPassword.notAllowed") };
    }
    if (states.includes(0)) {
      return { value: 75, tone: "secondary", word: t("firstPassword.checking") };
    }
    return { value: 100, tone: "success", word: t("firstPassword.strong") };
  });

  const met = computed(() => rules.value.every((rule) => rule.state === 1));
  return { rules, meter, met };
}
