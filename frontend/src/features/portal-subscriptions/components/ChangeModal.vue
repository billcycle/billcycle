<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { askForChange, changeKinds, type ChangeKind, type SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";

// Asking for a change, in the drawing's window: for which subscription, at what it bills now, and that the business
// replies by email and nothing changes until the customer agrees; what they would like, of four kinds, with a word that
// ending it is Cancel subscription, while it can be cancelled; what more they would say; and from when, which may be
// left out. Send request sends it to staff, and the window closes; what the server refuses is said under the field it
// names, or under them all.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ sub: SubscriptionPage; business: string }>();
const emit = defineEmits<{ done: [] }>();
const { t } = useI18n();
const words = useSubscriptionWords();
const ids = { what: useId(), whatHelp: useId(), more: useId(), from: useId() };

const form = reactive<{ what: ChangeKind; more: string; from: string }>({ what: "add", more: "", from: "" });
const busy = ref(false);
const refusal = ref<{ field: string; message: string } | null>(null);
let sent = false;

watch(open, (now) => {
  if (now) {
    Object.assign(form, { what: "add", more: "", from: "" });
    refusal.value = null;
    sent = false;
  }
});

const fieldError = (field: string): string => (refusal.value?.field === field ? refusal.value.message : "");
const formError = computed(() =>
  refusal.value && !["what", "more", "from"].includes(refusal.value.field) ? refusal.value.message : "",
);
const now = computed(() => words.amountPer(props.sub.amount, props.sub.currency, props.sub));

async function submit(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    await askForChange(props.sub.id, { what: form.what, more: form.more.trim(), from: form.from });
    sent = true;
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the request was being sent: it went all the same, and the page says so now.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e) };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (sent) {
    sent = false;
    emit("done");
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('portalSubscriptions.askChange')" @submit="submit" @closed="closed">
    <p class="text-body-secondary">
      {{
        business
          ? t("portalSubscriptions.changeFor", { name: sub.name, amount: now, business })
          : t("portalSubscriptions.changeForNoName", { name: sub.name, amount: now })
      }}
    </p>
    <div class="mb-3">
      <label class="form-label" :for="ids.what">{{ t("portalSubscriptions.changeWhat") }}</label>
      <select
        :id="ids.what"
        v-model="form.what"
        class="form-select"
        :class="{ 'is-invalid': fieldError('what') }"
        :aria-describedby="sub.cancel_ends ? ids.whatHelp : undefined"
      >
        <option v-for="k in changeKinds" :key="k" :value="k">{{ t(`portalSubscriptions.changeKinds.${k}`) }}</option>
      </select>
      <div v-if="fieldError('what')" class="invalid-feedback">{{ fieldError("what") }}</div>
      <div v-if="sub.cancel_ends" :id="ids.whatHelp" class="form-text">
        {{ t("portalSubscriptions.changeEndHelp") }}
      </div>
    </div>
    <div class="mb-3">
      <label class="form-label" :for="ids.more">{{ t("portalSubscriptions.changeMore") }}</label>
      <textarea
        :id="ids.more"
        v-model="form.more"
        class="form-control"
        :class="{ 'is-invalid': fieldError('more') }"
        rows="3"
        maxlength="2000"
        :placeholder="t('portalSubscriptions.changeMorePlaceholder')"
      ></textarea>
      <div v-if="fieldError('more')" class="invalid-feedback">{{ fieldError("more") }}</div>
    </div>
    <div class="mb-0">
      <label class="form-label" :for="ids.from"
        >{{ t("portalSubscriptions.changeFrom") }}
        <span class="text-body-secondary fw-normal">{{ t("portalSubscriptions.optional") }}</span></label
      >
      <input
        :id="ids.from"
        v-model="form.from"
        type="date"
        class="form-control"
        :class="{ 'is-invalid': fieldError('from') }"
        :min="sub.today"
      />
      <div v-if="fieldError('from')" class="invalid-feedback">{{ fieldError("from") }}</div>
    </div>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("portalSubscriptions.changeCancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy">{{ t("portalSubscriptions.changeSend") }}</button>
    </template>
  </BaseModal>
</template>
