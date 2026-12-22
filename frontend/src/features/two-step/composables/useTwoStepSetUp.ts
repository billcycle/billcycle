// SPDX-License-Identifier: Apache-2.0
import { ref, type MaybeRefOrGetter, type Ref } from "vue";

import { errorMessage, refusedField } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import { beginTwoStep, type SetUp } from "@/features/two-step/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { typedPlain } from "@/utils/numbers";

export interface TwoStepSetUp {
  // The key and the backup codes begun, null until they are.
  begun: Ref<SetUp | null>;
  // The code typed, and what the server said was wrong with it.
  code: Ref<string>;
  error: Ref<string>;
  // What else went wrong, and whether it was the set-up ending, which a new key begins again.
  failed: Ref<string>;
  ended: Ref<boolean>;
  busy: Ref<boolean>;
  begin: () => Promise<void>;
  // finish answers who is signed in once it is set up, or null when it is not.
  finish: () => Promise<Staff | null>;
}

// useTwoStepSetUp is setting two-step sign-in up, on the page at sign-in and in the profile's window alike: a new key
// and backup codes begun (begin), and the code the app shows for that key typed back (finish), which keeps them. Both
// ask for the password typed lately, as the server does (useRecent), so that a set-up begun and left for a while asks
// for it again rather than failing.
//
// What the server refuses of the code is said under it (error). Anything else is said above the steps (failed): a
// set-up that has ended, begun over an hour ago or in another browser, among it (ended), for which a new key begins
// again. seen is whether the steps are on show, as the profile's window's open is: why it was not finished is said in a
// notice once they are not (useWhyNot), or somebody would put their old phone away with only that one set up.
export function useTwoStepSetUp(seen: MaybeRefOrGetter<boolean> = true): TwoStepSetUp {
  const session = useAdminSessionStore();
  const { withRecent } = useRecent();
  const whyNot = useWhyNot(seen);
  const begun = ref<SetUp | null>(null);
  const code = ref("");
  const error = ref("");
  const failed = ref("");
  const ended = ref(false);
  const busy = ref(false);

  async function begin(): Promise<void> {
    busy.value = true;
    code.value = "";
    error.value = "";
    failed.value = "";
    ended.value = false;
    try {
      begun.value = await withRecent(beginTwoStep);
    } catch (e) {
      failed.value = errorMessage(e);
    } finally {
      busy.value = false;
    }
  }

  async function finish(): Promise<Staff | null> {
    const setUp = begun.value?.set_up;
    if (!setUp || busy.value) {
      return null;
    }
    busy.value = true;
    error.value = "";
    failed.value = "";
    try {
      return await withRecent(() => session.finishTwoStep(setUp, typedPlain(code.value).trim()));
    } catch (e) {
      const [field, message] = [refusedField(e), whyNot(e)];
      if (field === "code") {
        error.value = message;
      } else {
        failed.value = message;
        ended.value = field === "set_up";
      }
      return null;
    } finally {
      busy.value = false;
    }
  }

  return { begun, code, error, failed, ended, busy, begin, finish };
}
