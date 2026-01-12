// SPDX-License-Identifier: Apache-2.0
import { computed, type ComputedRef, type Ref } from "vue";
import { useI18n } from "vue-i18n";

import { app } from "@/content/app";
import type { FirstPasswordCheck } from "@/features/signin/api";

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

// usePasswordRules ticks off the rules a new password must meet as it is typed. Its length is counted here, as the
// server counts it, in characters. Whether it is the temporary password, and whether it is common, only the server can
// say (check): until it has, those two are neither met nor broken.
export function usePasswordRules(password: Ref<string>, check: Ref<FirstPasswordCheck | null>): PasswordRules {
  const { t } = useI18n();
  const n = app.minPasswordLength;
  const count = computed(() => [...password.value].length);

  const rules = computed<{ words: string; state: RuleState }[]>(() => {
    const long = count.value >= n;
    const answer = long ? check.value : null;
    return [
      count.value === 0
        ? { words: t("firstPassword.ruleLength", { n }), state: 0 }
        : long
          ? { words: t("firstPassword.ruleLength", { n }), state: 1 }
          : { words: t("firstPassword.ruleLengthSoFar", { n, count: count.value }), state: -1 },
      { words: t("firstPassword.ruleTemporary"), state: answer ? (answer.is_temporary ? -1 : 1) : 0 },
      { words: t("firstPassword.ruleCommon"), state: answer ? (answer.is_common ? -1 : 1) : 0 },
    ];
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
