// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, toValue, watchEffect, type MaybeRefOrGetter } from "vue";

import { useTitleStore } from "@/stores/title";

// usePageCrumb gives admin's bar the words to end with, for a page whose bar says something other than its tab, and
// follows them as they change; the page's heading, mostly, as the drawings' bar does unless told otherwise. They are
// taken away when the page goes, so that the next page's bar ends with its own title.
export function usePageCrumb(words: MaybeRefOrGetter<string>): void {
  const titles = useTitleStore();
  watchEffect(() => titles.setCrumb(toValue(words)));
  onBeforeUnmount(() => titles.setCrumb(""));
}
