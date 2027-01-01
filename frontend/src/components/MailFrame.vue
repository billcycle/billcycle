<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";

// What an email said, as it landed: in a frame of its own, always light, as most mail apps show mail, sized to the
// message so that the page scrolls rather than the frame. Admin's See the message and the portal's own view of an
// email sent to the customer both show an email this way, under their mail app's head.
//
// The frame is sandboxed so that nothing in the email runs, while the page can still measure it and reach into it. What
// opened anything was never kept, so each such link was written as "#". In a frame written from srcdoc that is read
// against the page's own address, and a click would load the page in the frame, which the server's headers refuse: the
// links are taken out once the frame has loaded, and the page's head says why the button leads nowhere.
//
// An email that carried its invoice's PDF ends with the file, as a mail app shows it under the message. Its link stands
// in too, and is pointed at attachment, the PDF, in a tab of its own, which the sandbox lets it open (and lets the tab
// out of the sandbox, for the browser's viewer to show it). With no attachment to point at, it leads nowhere like the
// rest.
//
// A link that was kept leads to a page anybody may ask for, such as the portal's Emails page, which a customer's email
// links to from its foot. The server's headers refuse to show any of its pages in a frame, so such a link opens in a
// tab of its own, as the PDF does.
const props = defineProps<{ html: string; title: string; attachment?: string }>();

const frame = useTemplateRef<HTMLIFrameElement>("frame");
const height = ref(0);
const STAND_IN = "#";

function fit(): void {
  const doc = frame.value?.contentDocument;
  if (doc?.documentElement) {
    height.value = Math.ceil(doc.documentElement.getBoundingClientRect().height);
  }
}

// outside points a at href, in a tab of its own.
function outside(a: HTMLAnchorElement, href: string): void {
  a.setAttribute("href", href);
  a.setAttribute("target", "_blank");
  a.setAttribute("rel", "noopener");
}

function loaded(): void {
  frame.value?.contentDocument?.querySelectorAll("a").forEach((a) => {
    const href = a.getAttribute("href");
    if (props.attachment && a.hasAttribute("data-attachment")) {
      outside(a, props.attachment);
    } else if (href === STAND_IN) {
      a.removeAttribute("href");
    } else if (href) {
      outside(a, href);
    }
  });
  fit();
}

// A narrower window makes the message longer, so the frame is measured again.
let pending = 0;
function resized(): void {
  cancelAnimationFrame(pending);
  pending = requestAnimationFrame(fit);
}
onMounted(() => window.addEventListener("resize", resized));
onBeforeUnmount(() => {
  window.removeEventListener("resize", resized);
  cancelAnimationFrame(pending);
});
</script>

<template>
  <div class="bc-mail-body" data-bs-theme="light">
    <iframe
      ref="frame"
      class="bc-mail-frame"
      :srcdoc="html"
      sandbox="allow-same-origin allow-popups allow-popups-to-escape-sandbox"
      :title="title"
      :style="height ? { height: `${height}px` } : undefined"
      @load="loaded"
    ></iframe>
  </div>
</template>
