<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { useAction } from "@/composables/useAction";
import { useStaffLengths } from "@/composables/useStaffLengths";
import { useAdminSessionStore } from "@/stores/adminSession";

// The password asked for again, for a change the server makes only when it was typed lately, for as long as the
// session's rules say (composables/useRecent.ts). It opens over the page that asked, and goes with it; typed, the change
// goes ahead, and put aside, it does not. A wrong password is said here, and counts towards the account's lock as any
// other.
const session = useAdminSessionStore();
const { t } = useI18n();
const { recentFor } = useStaffLengths();
const id = useId();
const field = useTemplateRef<HTMLInputElement>("field");
const password = ref("");

const open = computed({
  get: () => session.confirming,
  set: (value: boolean) => {
    if (!value) {
      session.answered(false);
    }
  },
});

const { run, busy, error } = useAction(async () => {
  await session.confirm(password.value);
  session.answered(true);
});

// Nothing typed stays in the page once the window has gone. It starts afresh as it opens too: a wrong password can be
// refused after it was put aside.
function clear(): void {
  password.value = "";
  error.value = "";
}
watch(open, (now) => now && clear());
</script>

<template>
  <BaseModal v-model:open="open" :title="t('recent.title')" @submit="run" @shown="field?.focus()" @closed="clear">
    <p class="text-body-secondary">{{ t("recent.body", { length: recentFor }) }}</p>
    <label class="form-label" :for="id">{{ t("recent.password") }}</label>
    <input
      :id="id"
      ref="field"
      v-model="password"
      type="password"
      class="form-control"
      :class="{ 'is-invalid': error }"
      autocomplete="current-password"
      required
    />
    <div v-if="error" class="invalid-feedback d-block">{{ error }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !password">{{ t("recent.submit") }}</button>
    </template>
  </BaseModal>
</template>
