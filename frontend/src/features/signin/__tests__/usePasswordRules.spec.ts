// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { defineComponent, ref, type Ref } from "vue";

import {
  usePasswordRules,
  type PasswordCheck,
  type PasswordRules,
} from "@/features/signin/composables/usePasswordRules";

// The rules, as a page has them, for a password and what the server said of it: in place of a temporary password
// unless the page says otherwise.
function rulesFor(password: string, check: PasswordCheck | null, temporary = true): PasswordRules {
  let rules!: PasswordRules;
  mount(
    defineComponent({
      setup() {
        rules = usePasswordRules(ref(password) as Ref<string>, ref(check) as Ref<PasswordCheck | null>, { temporary });
        return () => null;
      },
    }),
  );
  return rules;
}

const fine = { is_temporary: false, is_common: false };

describe("a new password's rules", () => {
  it.each([
    ["nothing typed", "", null, [0, 0, 0], "", false],
    ["too short", "harbor26", null, [-1, 0, 0], "Too short", false],
    ["long enough, not yet checked", "quiet-ledger-maple-77", null, [1, 0, 0], "Checking", false],
    [
      "the temporary password",
      "maple-orbit-73-lantern",
      { is_temporary: true, is_common: false },
      [1, -1, 1],
      "Not allowed",
      false,
    ],
    ["a common password", "qwertyuiop12", { is_temporary: false, is_common: true }, [1, 1, -1], "Not allowed", false],
    ["its own, and not common", "quiet-ledger-maple-77", fine, [1, 1, 1], "Strong", true],
  ])("for %s", (_, password, check, states, word, met) => {
    const rules = rulesFor(password, check);
    expect(rules.rules.value.map((r) => r.state)).toEqual(states);
    expect(rules.meter.value.word).toBe(word);
    expect(rules.met.value).toBe(met);
  });

  it("counts what is typed, in characters, while it is too short", () => {
    expect(rulesFor("harbor26", null).rules.value[0]!.words).toBe("At least 12 characters: 8 so far");
    expect(rulesFor("ħärbör-ñïght", null).rules.value[0]!.words).toBe("At least 12 characters");
  });

  it("does not take the server's word for a password too short to be chosen", () => {
    expect(rulesFor("harbor26", fine).rules.value.map((r) => r.state)).toEqual([-1, 0, 0]);
  });

  it("has no temporary password to rule out where none is replaced", () => {
    const words = (r: PasswordRules) => r.rules.value.map((rule) => rule.words);
    expect(words(rulesFor("", null, false))).toEqual(["At least 12 characters", "Not a common password"]);
    const chosen = rulesFor("quiet-ledger-maple-77", { is_common: false }, false);
    expect([chosen.rules.value.map((r) => r.state), chosen.meter.value.word, chosen.met.value]).toEqual([
      [1, 1],
      "Strong",
      true,
    ]);
    expect(rulesFor("qwertyuiop12", { is_common: true }, false).met.value).toBe(false);
  });
});
