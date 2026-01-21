<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref } from "vue";
import { useI18n } from "vue-i18n";

import EntryHead from "@/components/EntryHead.vue";

// Setup once its thirty minutes are up with nobody made: how to open it again, by starting BillCycle again while the
// database is empty, or with the command that asks the same questions on the server, there to copy.
//
// The clipboard is there only on a page served over HTTPS or from the computer it is opened on, which a new install's
// page often is not. Without it there is no Copy, and the command is there to select, with one click.
const { t } = useI18n();
const command = "billcycle setup";
const canCopy = !!globalThis.navigator?.clipboard;
// copied says so on the button for a moment.
const copied = ref(false);

async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(command);
  } catch {
    // The browser said no: the command is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}
</script>

<template>
  <div class="card bc-bare-card wide">
    <div class="card-body">
      <EntryHead icon="hourglass-bottom" tone="warning" :title="t('setup.closed')" />
      <p>{{ t("setup.closedWhy") }}</p>
      <p class="mb-2">{{ t("setup.closedEither") }}</p>
      <ul class="mb-3">
        <li>{{ t("setup.closedRestart") }}</li>
        <li>{{ t("setup.closedCommand") }}</li>
      </ul>
      <div class="bc-code">
        <span class="user-select-all">{{ command }}</span>
        <button
          v-if="canCopy"
          type="button"
          class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
          :title="t('setup.copy')"
          :aria-label="t('setup.copy')"
          @click="copy"
        >
          <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
          <span v-if="copied">{{ t("setup.copied") }}</span>
        </button>
      </div>
    </div>
  </div>
</template>
