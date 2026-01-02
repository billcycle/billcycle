// SPDX-License-Identifier: Apache-2.0
import { nextTick } from "vue";
import { START_LOCATION, type Router, type RouterScrollBehavior } from "vue-router";

// What the router does whenever the page changes: where the page is scrolled to, and where the focus goes.

// An address's # names a place on the page only when it is an element's ID. A link from an email may carry a token
// there instead (#token=…), which is nobody's ID and is not scrolled to.
const PLACE = /^#[A-Za-z][\w-]*$/;

// placeOnPage scrolls to a place on a page once it is there. A page that reads something before it draws the place
// would otherwise be scrolled before it has it, which does nothing. It waits a second at most, and then stays at the
// top.
function placeOnPage(hash: string): Promise<{ el: string } | { top: number }> {
  return new Promise((resolve) => {
    const until = Date.now() + 1000;
    const look = (): void => {
      if (document.querySelector(hash)) {
        resolve({ el: hash });
      } else if (Date.now() > until) {
        resolve({ top: 0 });
      } else {
        window.setTimeout(look, 50);
      }
    };
    look();
  });
}

// A page that is arrived at begins at its top, a page that is gone back to is as it was left, and an address with a #
// that names a place goes to it. A change of the query alone, which is a filter or a page of a list, stays where it is.
export const scrollBehavior: RouterScrollBehavior = (to, from, saved) => {
  if (saved) {
    return saved;
  }
  if (to.hash && PLACE.test(to.hash)) {
    return placeOnPage(to.hash);
  }
  return to.path !== from.path ? { top: 0, behavior: "instant" } : false;
};

// focusTheContent leaves the keyboard, and a screen reader, on the page a link leads to rather than on the link, once
// the page has been drawn. The main region takes the focus (it is made able to, because the skip link goes to it),
// unless the page has already put it somewhere inside, as a form does with its first field, or the person is typing in
// a search box, where they stay to search again. The first page of a visit is left alone, and so is a change of the
// query alone.
export function focusTheContent(router: Router): void {
  router.afterEach(async (to, from, failure) => {
    if (failure || from === START_LOCATION || to.path === from.path) {
      return;
    }
    await nextTick();
    const main = document.getElementById("main");
    const typing = document.activeElement?.closest('[role="search"]');
    if (main && !main.contains(document.activeElement) && !typing) {
      main.focus({ preventScroll: true });
    }
  });
}
