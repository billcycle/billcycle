<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import type { OpenedQuote } from "@/features/links/api";

// Declining a quote, in the drawing's window, which the link's Decline opens as the portal's does: that the business is
// told and the quote stays, marked declined; and why, which may be left out. Decline quote sends it (send, the link's
// call or the portal's), and the quote as the page then shows it is handed on once the window has gone (done).
//
// A quote answered, changed or run out since the page showed it is refused, which says so here; the page reads it
// again (stale) for what it is now.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ number: string; business: string; send: (reason: string) => Promise<OpenedQuote> }>();
const emit = defineEmits<{ done: [q: OpenedQuote]; stale: [] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t } = useI18n();
const ids = { why: useId(), help: useId() };

const reason = ref("");
const busy = ref(false);
const problem = ref("");

watch(open, (now) => {
  if (now) {
    reason.value = "";
    problem.value = "";
  }
});

async function submit(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  problem.value = "";
  try {
    handOn("done", await props.send(reason.value.trim()));
  } catch (e) {
    problem.value = whyNot(e);
    if (isRefusal(e, "conflict")) {
      emit("stale");
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('quoteAnswer.declineTitle', { number })" @submit="submit" @closed="closed">
    <p>{{ business ? t("quoteAnswer.declineTold", { business }) : t("quoteAnswer.declineToldNoName") }}</p>
    <div v-if="problem" class="alert alert-danger" role="alert">{{ problem }}</div>
    <div class="mb-0">
      <label class="form-label" :for="ids.why"
        >{{ t("quoteAnswer.why") }}
        <span class="text-body-secondary fw-normal">{{ t("quoteAnswer.optional") }}</span></label
      >
      <textarea
        :id="ids.why"
        v-model="reason"
        class="form-control"
        rows="3"
        maxlength="1000"
        :placeholder="t('quoteAnswer.whyPlaceholder')"
        :aria-describedby="business ? ids.help : undefined"
      ></textarea>
      <div v-if="business" :id="ids.help" class="form-text">{{ t("quoteAnswer.whyHelp", { business }) }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("quoteAnswer.cancel") }}
      </button>
      <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("quoteAnswer.declineQuote") }}</button>
    </template>
  </BaseModal>
</template>
