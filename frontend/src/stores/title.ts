// SPDX-License-Identifier: Apache-2.0
// The title of the tab has two parts: what the page is, which its route says, and the product's name, which App.vue
// adds. A page that cannot say what it is until it has read something (which customer, which invoice) gives its own
// title here, and takes it back when it goes. Admin's bar ends with the same words, as the place the page is.
//
// A page whose bar says something else, as Home's greets whoever it is for where its tab says Home, gives the bar its
// words here too (crumb).

import { acceptHMRUpdate, defineStore } from "pinia";
import { ref } from "vue";

export const useTitleStore = defineStore("title", () => {
  // own is what the page on show has said of itself, or "" when it has said nothing and its route's title is used.
  const own = ref("");
  // crumb is what the page on show has given admin's bar to end with, or "" when the bar ends with its title.
  const crumb = ref("");

  function setOwn(title: string): void {
    own.value = title;
  }

  function setCrumb(words: string): void {
    crumb.value = words;
  }

  return { own, setOwn, crumb, setCrumb };
});

if (import.meta.hot) {
  import.meta.hot.accept(acceptHMRUpdate(useTitleStore, import.meta.hot));
}
