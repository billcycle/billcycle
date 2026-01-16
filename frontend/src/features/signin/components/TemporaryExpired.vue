<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import { requestReset } from "@/features/signin/api";
import EntryHead from "@/features/signin/components/EntryHead.vue";
import { shortDay } from "@/utils/dates";

// A temporary password that has been used once already, or was not used within its day: who set it, for which address,
// and who can set a new one. One set on the server (billcycle admins password) names nobody, because nobody in admin
// set it.
//
// An account with an address can have a reset link emailed to it instead, to choose its own password. The card sends
// it at once and says where it went, rather than going on to Forgot your password? as the drawing does: the server has
// already named the address, so there is nothing to keep back, and nothing more to type.
const props = defineProps<{ username: string; setBy: string; setAt: string; email: string }>();
const emit = defineEmits<{ back: [] }>();
const { t } = useI18n();

const day = computed(() => (props.setAt ? shortDay(props.setAt) : ""));

const minutes = ref(0);
const busy = ref(false);
const error = ref("");
async function send(): Promise<void> {
  busy.value = true;
  error.value = "";
  try {
    minutes.value = (await requestReset(props.username)).minutes;
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <EntryHead icon="hourglass-bottom" tone="warning" :title="t('expired.title')" />
  <p v-if="setBy">{{ t("expired.setBy", { name: setBy, email, day }) }}</p>
  <p v-else>{{ t("expired.setOnServer", { email, day }) }}</p>
  <p class="mb-4">
    {{ setBy ? t("expired.askThem", { name: setBy }) : t("expired.askAnAdmin") }}
    <template v-if="email">{{ t("expired.orLink") }}</template>
  </p>
  <div v-if="minutes" class="alert alert-info d-flex gap-2 align-items-start mb-3" role="status">
    <i class="bi bi-envelope flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("expired.sentLead", { email }) }}</b> {{ t("expired.sentRest", { minutes }) }}
    </div>
  </div>
  <div v-if="error" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ error }}</div>
  </div>
  <div class="d-grid gap-2">
    <button v-if="email" type="button" class="btn btn-primary" :disabled="busy" @click="send">
      {{ minutes ? t("expired.again") : t("expired.sendLink") }}
    </button>
    <button type="button" class="btn btn-outline-secondary" @click="emit('back')">{{ t("expired.back") }}</button>
  </div>
</template>
