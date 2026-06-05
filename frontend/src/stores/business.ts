// SPDX-License-Identifier: Apache-2.0
// The business's public facts, for the feet of pages: its name and how to reach it, and which BillCycle it runs. A foot
// shows them whether anybody is signed in or not, so they are asked for with no credential, once for the page, and kept
// here for every foot on it.
//
// Each page asks its own API, the site's page the site's and admin's page admin's, which may be at another address
// altogether, so each entry point names the path (main.ts, admin.ts). Until one has, nothing is asked, and a foot drawn
// without an entry point, as in a test, says nothing.

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

import { call } from "@/api/http";

// Business is what the server says of the business (api/v1/business, businessResponse). Each part but the version and
// the site is "" until setup has asked for it. site is the address customers sign in at, as they type it
// ("billing.fjord.example"), which a quote waiting on them says they can answer it at.
export interface Business {
  name: string;
  email: string;
  phone: string;
  version: string;
  site: string;
}

export const useBusinessStore = defineStore("business", () => {
  // facts are what the server last said, or null until it has answered.
  const facts = ref<Business | null>(null);
  let path = "";
  let asked: Promise<void> | null = null;
  // asking numbers the questions, so that an answer to an older one, arriving late, does not undo a newer one's.
  let asking = 0;

  // init names the path this page's facts are asked at, which is in the page's own API.
  function init(p: string): void {
    path = p;
  }

  function ask(): Promise<void> {
    const n = ++asking;
    return call<Business>("GET", path).then(
      (answer) => {
        if (n === asking) {
          facts.value = answer;
        }
      },
      () => {
        // A foot without its words is no reason to trouble the page. The next foot to want them asks again.
        asked = null;
      },
    );
  }

  // load asks once for the page: a foot that asks while the question is out waits for the same answer.
  function load(): Promise<void> {
    if (!path) {
      return Promise.resolve();
    }
    asked ??= ask();
    return asked;
  }

  // refresh asks again, once the business's name or how to reach it has been changed (Settings › General, and setup).
  function refresh(): Promise<void> {
    asked = null;
    return load();
  }

  return { facts, init, load, refresh };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useBusinessStore, import.meta.hot));
}
