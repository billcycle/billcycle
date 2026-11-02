<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useRecent } from "@/composables/useRecent";
import { resetTwoStep, type Member, type TwoStepReset } from "@/features/team/api";

// Reset two-step, asked first, for somebody who lost their phone: what it does, as it cannot be undone. They are signed
// out everywhere, their backup codes stop working, and they set two-step sign-in up again at their next sign-in. No
// email goes, as an email is no proof of who reads it: whoever resets it tells them. It asks for the password typed
// lately, as the server does (useRecent). Once reset, the window closes, and only then says so (reset).
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ member: Member | null }>();
const emit = defineEmits<{ reset: [reset: TwoStepReset] }>();
const withRecent = useRecent();
const { t } = useI18n();

const name = computed(() => props.member?.name ?? "");
const first = computed(() => name.value.split(/\s+/)[0] ?? "");
const busy = ref(false);
const error = ref("");
let done: TwoStepReset | null = null;

watch(open, (now) => {
  if (now) {
    error.value = "";
    done = null;
  }
});

async function reset(): Promise<void> {
  const id = props.member?.id;
  if (!id || busy.value) {
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    done = await withRecent(() => resetTwoStep(id));
    if (open.value) {
      open.value = false;
    } else {
      // Closed while it was being reset: it was reset all the same, and the page says so now.
      closed();
    }
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("reset", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('team.resetTwoStepTitle', { name })" @submit="reset" @closed="closed">
    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <p class="mb-0">{{ t("team.resetTwoStepBody", { first }) }}</p>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("team.resetTwoStepSubmit") }}</button>
    </template>
  </BaseModal>
</template>
