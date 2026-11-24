// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount, ref, watch, type Ref } from "vue";
import { useRouter } from "vue-router";

// SETTLED is how long after the last key the words typed are searched for.
const SETTLED = 250;

// useSearchWords is what a list's search box holds, for a list that keeps what it is searched for in its address and
// follows the address. The words typed go into the address (search) a moment after typing stops, rather than at every
// key; and an address with other words in it (searched), as Clear and the browser's Back come to, puts them in the box.
//
// Somebody who types and at once follows a link goes where the link leads. The page it leads to may still be on its way
// when the words are due, and of two changes of the address the later takes the place of the one under way, which would
// keep them on the list. So the words wait while the address is changing: a moment more on a page that is still there
// afterwards, and for good on one that has been left.
export function useSearchWords(searched: Readonly<Ref<string>>, search: (words: string) => void): Ref<string> {
  const words = ref(searched.value);
  // Set for as long as there are words still to be searched for.
  let due: ReturnType<typeof setTimeout> | undefined;

  function wait(): void {
    clearTimeout(due);
    due = setTimeout(() => {
      due = undefined;
      search(words.value.trim());
    }, SETTLED);
  }
  watch(words, wait);
  watch(searched, (now) => {
    if (now !== words.value.trim()) {
      words.value = now;
    }
  });

  const router = useRouter();
  const unhook = [
    router.beforeEach(() => clearTimeout(due)),
    router.afterEach(() => {
      if (due !== undefined) {
        wait();
      }
    }),
  ];
  onBeforeUnmount(() => {
    unhook.forEach((off) => off());
    clearTimeout(due);
  });
  return words;
}
