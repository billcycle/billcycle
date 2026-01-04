// SPDX-License-Identifier: Apache-2.0
// A page's code is fetched the first time the page is visited, under the names of the build the tab was opened on. A
// server that has been upgraded since no longer has those files, and the tab would stay broken until somebody reloaded
// it. Vite says when a fetch of that kind fails: the tab reloads, which brings the new build, and does so once a minute
// at most, so that a server that really is down is not asked again and again.

const REMEMBER = "billcycle-reloaded-for-a-new-build";
const A_MINUTE = 60_000;

export function reloadForANewBuild(): void {
  window.addEventListener("vite:preloadError", (event) => {
    try {
      const last = Number(sessionStorage.getItem(REMEMBER));
      if (Date.now() - last < A_MINUTE) {
        return;
      }
      sessionStorage.setItem(REMEMBER, String(Date.now()));
    } catch {
      // Where nothing can be remembered, a reload could not be told from the one before it, and the error is left to
      // be seen.
      return;
    }
    event.preventDefault();
    window.location.reload();
  });
}
