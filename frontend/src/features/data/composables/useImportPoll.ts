// SPDX-License-Identifier: Apache-2.0
import { onBeforeUnmount } from "vue";

// How often the page asks again while a run goes on: the server keeps its progress to the second.
export const POLL_EVERY = 1000;

export interface ImportPoll {
  // follow asks again a moment from now, and again after each answer, while a run goes on.
  follow: () => void;
  // stop asks no more, until follow is called again.
  stop: () => void;
}

// useImportPoll follows a run of an import as the server goes on with it in the background: reading the file, the dry
// run, the import and undoing it. ask is the page's own call, which keeps what it reads and says what went wrong; going
// says whether a run still goes on, as last read. It is asked again a second after each answer, never two at once, so
// that a slow answer is not overtaken, and a call that failed is tried again, as the run goes on all the same. It stops
// when the page is left.
export function useImportPoll(ask: () => Promise<unknown>, going: () => boolean): ImportPoll {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let following = false;

  function stop(): void {
    following = false;
    clearTimeout(timer);
    timer = undefined;
  }

  function follow(): void {
    stop();
    if (!going()) {
      return;
    }
    following = true;
    timer = setTimeout(async () => {
      timer = undefined;
      try {
        await ask();
      } catch {
        // The page says what went wrong, and the next answer may be better.
      }
      if (following) {
        follow();
      }
    }, POLL_EVERY);
  }

  onBeforeUnmount(stop);
  return { follow, stop };
}
