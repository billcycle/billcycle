<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref } from "vue";
import { useI18n } from "vue-i18n";

import { app } from "@/content/app";
import { useBusinessStore } from "@/stores/business";

// Ten backup codes, shown this once, in two columns as the drawing has them, with the three ways to keep them: a text
// file downloaded, a page printed, and the clipboard. The file and the page say whose codes they are and what they are
// for, as the codes alone would not, months later.
//
// Printing prints the codes alone: a page of their own is put on the page for as long as it prints, and the print
// styles leave out everything else (the page, and the window the codes are shown in), which no print of a window over
// a page lays out well.
//
// The clipboard is there only on a page served over HTTPS or from the computer it is opened on. Without it there is no
// Copy, and the codes are there to select.
const props = defineProps<{ codes: string[]; username: string }>();
const { t } = useI18n();
const business = useBusinessStore();

const heading = computed(() => t("twoStep.codes.heading", { username: props.username }));
const where = computed(() => t("twoStep.codes.where", { business: business.facts?.name || app.name }));
const text = computed(() => [heading.value, where.value, t("twoStep.codes.about"), "", ...props.codes, ""].join("\n"));

function download(): void {
  const url = URL.createObjectURL(new Blob([text.value], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = t("twoStep.codes.file", { username: props.username });
  document.body.append(link);
  link.click();
  link.remove();
  // The download has its own hold on the file once it has begun.
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// printing puts the page that prints on the page, and marks the document for the print styles, until the browser says
// the printing is over.
const printing = ref(false);
function printed(): void {
  document.documentElement.classList.remove("bc-printing-codes");
  printing.value = false;
}
async function print(): Promise<void> {
  printing.value = true;
  await nextTick();
  document.documentElement.classList.add("bc-printing-codes");
  window.addEventListener("afterprint", printed, { once: true });
  window.print();
}
onBeforeUnmount(() => {
  window.removeEventListener("afterprint", printed);
  printed();
});

const canCopy = !!globalThis.navigator?.clipboard;
// Copied says so on the button for a moment.
const copied = ref(false);
async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(props.codes.join("\n"));
  } catch {
    // The browser said no: the codes are still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}
</script>

<template>
  <ul
    class="bc-work-codes list-unstyled bc-mono border rounded bg-body-tertiary px-3 py-2 mb-2"
    :aria-label="t('twoStep.codes.label')"
  >
    <li v-for="code in codes" :key="code">{{ code }}</li>
  </ul>
  <div class="d-flex flex-wrap gap-2">
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
      @click="download"
    >
      <i class="bi bi-download" aria-hidden="true"></i>{{ t("twoStep.codes.download") }}
    </button>
    <button
      type="button"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
      @click="print"
    >
      <i class="bi bi-printer" aria-hidden="true"></i>{{ t("twoStep.codes.print") }}
    </button>
    <button
      v-if="canCopy"
      type="button"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
      @click="copy"
    >
      <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i
      >{{ copied ? t("twoStep.codes.copied") : t("twoStep.codes.copy") }}
    </button>
  </div>
  <Teleport v-if="printing" to="body">
    <div class="bc-work-print">
      <h1 class="h4">{{ heading }}</h1>
      <p class="mb-1">{{ where }}</p>
      <p>{{ t("twoStep.codes.about") }}</p>
      <ul class="bc-work-codes list-unstyled bc-mono">
        <li v-for="code in codes" :key="code">{{ code }}</li>
      </ul>
    </div>
  </Teleport>
</template>
