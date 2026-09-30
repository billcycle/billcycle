<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { useStaffLengths } from "@/composables/useStaffLengths";
import type { WithTemporary } from "@/features/team/api";

// A temporary password, shown this once, with how to pass it on and what it does. Somebody just added has no browsers to
// be signed out of, so the last line is said only of somebody who was on the team already.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ given: WithTemporary | null; added: boolean }>();
const { t } = useI18n();
const { temporaryFor } = useStaffLengths();

const name = computed(() => props.given?.member.name ?? "");
const first = computed(() => name.value.split(/\s+/)[0] ?? "");

// The clipboard is there only on a page served over HTTPS or from the computer it is opened on, which a new install's
// page often is not. Without it there is no Copy, and the password is there to select, with one click.
const canCopy = !!globalThis.navigator?.clipboard;
// Copied says so on the button for a moment.
const copied = ref(false);
async function copy(): Promise<void> {
  if (!props.given) {
    return;
  }
  try {
    await navigator.clipboard.writeText(props.given.temporary_password);
  } catch {
    // The browser said no: the password is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('team.temporaryTitle', { name })" @submit="open = false">
    <template v-if="given">
      <p>{{ t("team.temporaryGive", { first }) }}</p>
      <div class="bc-code mb-3">
        <span class="fs-6 user-select-all">{{ given.temporary_password }}</span>
        <button
          v-if="canCopy"
          type="button"
          class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
          :title="t('team.copy')"
          :aria-label="t('team.copy')"
          @click="copy"
        >
          <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
          <span v-if="copied">{{ t("team.copied") }}</span>
        </button>
      </div>
      <ul class="ps-3 mb-0">
        <li>{{ t("team.temporaryOnce", { length: temporaryFor }) }}</li>
        <I18nT keypath="team.temporarySignsIn" tag="li" scope="global">
          <template #first>{{ first }}</template>
          <template #username
            ><span class="font-monospace">{{ given.member.username }}</span></template
          >
        </I18nT>
        <li v-if="!added">{{ t("team.temporarySignedOut", { first }) }}</li>
      </ul>
    </template>
    <template #footer>
      <button type="submit" class="btn btn-primary">{{ t("team.done") }}</button>
    </template>
  </BaseModal>
</template>
