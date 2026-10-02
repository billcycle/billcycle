<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

import type { SetUp } from "@/features/two-step/api";
import BackupCodes from "@/features/two-step/components/BackupCodes.vue";

// The three steps of setting two-step sign-in up, as the drawing has them in the profile's window for a new phone, and
// as the page at sign-in shows them too: the QR code the authenticator app scans, or its key to type in; the code the
// app then shows, typed back, which proves it holds the key; and the ten backup codes that come with it, shown this
// once. On a new phone (newPhone) the words say that the old phone and the old codes go on working until it is
// finished.
//
// The QR code comes from the server as SVG, black on white whatever the colour scheme, as readers look for dark on
// light, and is shown as an image made of it, not put into the page: an image runs nothing an SVG could hold, and the
// page's policy allows images from data. The answer it came in is never kept by the browser (Cache-Control: no-store,
// on every answer of the API).
const props = defineProps<{ begun: SetUp; username: string; newPhone?: boolean; error?: string }>();
const code = defineModel<string>("code", { required: true });
const { t } = useI18n();
const ids = { help: useId(), error: useId() };

const qr = computed(() => `data:image/svg+xml;charset=utf-8,${encodeURIComponent(props.begun.qr_code)}`);

const canCopy = !!globalThis.navigator?.clipboard;
// Copied says so on the button for a moment, by its icon.
const copied = ref(false);
async function copyKey(): Promise<void> {
  try {
    // The app takes the key with its spaces or without.
    await navigator.clipboard.writeText(props.begun.key.replace(/\s+/g, ""));
  } catch {
    // The browser said no: the key is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}
</script>

<template>
  <ol class="list-unstyled d-grid gap-4 mb-0">
    <li class="d-flex gap-3">
      <span class="bc-work-step" aria-hidden="true">1</span>
      <div class="flex-grow-1 min-w-0">
        <h3 class="h6 fw-semibold mb-2">
          {{ newPhone ? t("twoStep.setUp.scanNewPhone") : t("twoStep.setUp.scan") }}
        </h3>
        <div class="d-flex flex-wrap align-items-center gap-3">
          <div class="bc-work-qr bg-white text-black border rounded">
            <img :src="qr" :alt="t('twoStep.setUp.qr')" width="140" height="140" />
          </div>
          <div class="bc-work-qrside small">
            <div class="text-body-secondary mb-1">{{ t("twoStep.setUp.cannotScan") }}</div>
            <div class="bc-code">
              <span class="user-select-all" data-test="two-step-key">{{ begun.key }}</span>
              <button
                v-if="canCopy"
                type="button"
                class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
                :title="t('twoStep.setUp.copyKey')"
                :aria-label="t('twoStep.setUp.copyKey')"
                @click="copyKey"
              >
                <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
              </button>
            </div>
            <div class="text-body-secondary mt-2">{{ t("twoStep.setUp.anyApp") }}</div>
          </div>
        </div>
      </div>
    </li>
    <li class="d-flex gap-3">
      <span class="bc-work-step" aria-hidden="true">2</span>
      <div class="flex-grow-1 min-w-0">
        <h3 class="h6 fw-semibold mb-2">{{ t("twoStep.setUp.type") }}</h3>
        <input
          v-model="code"
          class="form-control bc-work-code bc-mono"
          :class="{ 'is-invalid': error }"
          :placeholder="t('twoStep.setUp.codePlaceholder')"
          :aria-label="t('twoStep.setUp.codeLabel')"
          :aria-describedby="error ? `${ids.error} ${ids.help}` : ids.help"
          inputmode="numeric"
          autocomplete="one-time-code"
          maxlength="7"
          spellcheck="false"
          required
        />
        <div v-if="error" :id="ids.error" class="invalid-feedback">{{ error }}</div>
        <div :id="ids.help" class="form-text">{{ t("twoStep.setUp.proves") }}</div>
      </div>
    </li>
    <li class="d-flex gap-3">
      <span class="bc-work-step" aria-hidden="true">3</span>
      <div class="flex-grow-1 min-w-0">
        <h3 class="h6 fw-semibold mb-1">{{ t("twoStep.setUp.keep") }}</h3>
        <p class="small text-body-secondary mb-2">
          {{ newPhone ? t("twoStep.setUp.keepHelpNewPhone") : t("twoStep.setUp.keepHelp") }}
        </p>
        <BackupCodes :codes="begun.backup_codes" :username="username" />
      </div>
    </li>
  </ol>
</template>
