// SPDX-License-Identifier: Apache-2.0
// How many emails failed that nobody has dealt with, which admin's rail counts beside Emails. The rail asks once it is
// drawn, for a role that may read the emails. Emails and the home page count the same failures with what they read, and
// say what they counted, so that a failure sent again or marked handled leaves the rail as it leaves the list. It is
// asked here rather than through Emails' own calls because the rail, which shows it, sits below the features.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

// Failed is how many failures wait (failedResponse).
interface Failed {
  count: number;
}

export const useFailedEmailsStore = defineStore("failedEmails", () => {
  // What the server last said, and nothing until it has said.
  const count = ref(0);
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer count.
  let asking = 0;

  async function load(): Promise<void> {
    const n = ++asking;
    try {
      const answer = await call<Failed>("GET", "/admin/emails/failed");
      if (n === asking) {
        count.value = answer.count;
      }
    } catch {
      // A count the server could not give is no reason to trouble the page: the rail keeps the one it has, and the
      // next page that counts the failures says.
    }
  }

  // heard is a count a page read with what it shows, newer than any answer still on its way.
  function heard(n: number): void {
    asking++;
    count.value = n;
  }

  return { count, load, heard };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useFailedEmailsStore, import.meta.hot));
}
