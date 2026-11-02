// SPDX-License-Identifier: Apache-2.0
import type Offcanvas from "bootstrap/js/dist/offcanvas";

// letGo lets go of a panel, Bootstrap's offcanvas on node, that is taken away with the page it is on. Bootstrap tidies
// up after a panel it closes, not one taken away, so what it put on the page for an open one goes here: the backdrop,
// and the hold on the page's scrolling.
//
// Opening and closing finish on a timer of Bootstrap's own, which finds a panel disposed before then emptied out, and
// fails on it. A panel taken away part of the way is disposed once Bootstrap is done with it: the page it held is let
// go if it had finished opening, while closing lets the page go by itself. One asked to close while it was still
// opening is done once it has closed, which is the later of the two.
export function letGo(node: HTMLElement, panel: Offcanvas): void {
  if (node.classList.contains("hiding")) {
    node.addEventListener("hidden.bs.offcanvas", () => panel.dispose(), { once: true });
  } else if (node.classList.contains("showing")) {
    node.addEventListener(
      "shown.bs.offcanvas",
      () => {
        panel.dispose();
        release();
      },
      { once: true },
    );
  } else {
    panel.dispose();
    if (node.classList.contains("show")) {
      release();
    }
  }
}

function release(): void {
  document.querySelectorAll(".offcanvas-backdrop").forEach((backdrop) => backdrop.remove());
  document.body.style.removeProperty("overflow");
  document.body.style.removeProperty("padding-right");
}
