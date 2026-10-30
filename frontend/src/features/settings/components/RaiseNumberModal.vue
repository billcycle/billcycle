<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { raiseCounter, type Count } from "@/features/settings/api";
import { around, formatNumber, padded } from "@/utils/numbering";

// The raise of the next invoice number: the place in the count the next invoice takes, typed between what the number
// says either side of it (INV-2026- and the place), as the form saved writes it. A number goes up, never down, so that
// none is given twice: the numbers between are skipped, and Activity records that they were skipped on purpose. The
// server has the last word on where the count stands, which may have moved since the page read it; what it refuses is
// said under the field. It answers with the count as the raise left it, which the page is told once the window has
// gone (raised).
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ count: Count; form: string; digits: number }>();
const emit = defineEmits<{ raised: [count: Count] }>();
const { t } = useI18n();
const ids = { next: useId(), help: useId() };
const field = useTemplateRef<HTMLInputElement>("field");

const typed = ref("");
const busy = ref(false);
const error = reactive({ field: "", message: "" });

watch(open, (now) => {
  if (now) {
    typed.value = "";
    Object.assign(error, { field: "", message: "" });
  }
});

const next = computed(() => formatNumber(props.form, props.digits, props.count.year, props.count.next));
const sides = computed(() => around(props.form, props.count.year));
// to is the place typed, or null when what is typed is not one: digits alone, at most nine of them.
const to = computed<number | null>(() => (/^\d{1,9}$/.test(typed.value.trim()) ? Number(typed.value.trim()) : null));
const higher = computed(() => to.value !== null && to.value > props.count.next);

// The help says which numbers the raise skips, once a higher one is typed: "0436 to 0499 are skipped".
const help = computed(() => {
  if (!higher.value || to.value === null) {
    return t("invoicing.skipsAny");
  }
  const first = padded(props.count.next, props.digits);
  if (to.value === props.count.next + 1) {
    return t("invoicing.skipsOne", { first });
  }
  return t("invoicing.skips", { first, last: padded(to.value - 1, props.digits) });
});

// What the raise answered, kept until the window has gone.
let answer: Count | null = null;

async function raise(): Promise<void> {
  if (busy.value) {
    return;
  }
  if (to.value === null) {
    Object.assign(error, { field: "next", message: t("invoicing.typeNumber") });
    return;
  }
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    answer = await raiseCounter(props.count.kind, to.value);
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the number was being raised: it was raised all the same, and the page shows it now.
      closed();
    }
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (answer) {
    emit("raised", answer);
    answer = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('invoicing.raiseTitle')"
    @submit="raise"
    @shown="field?.focus()"
    @closed="closed"
  >
    <div v-if="error.message && error.field !== 'next'" class="alert alert-danger" role="alert">
      {{ error.message }}
    </div>
    <p>
      <I18nT keypath="invoicing.raiseBody" scope="global">
        <template #number>
          <b class="font-monospace">{{ next }}</b>
        </template>
      </I18nT>
    </p>
    <div class="mb-0">
      <label class="form-label" :for="ids.next">{{ t("invoicing.nextNumber") }}</label>
      <div class="input-group" :class="{ 'has-validation': error.field === 'next' }">
        <span v-if="sides.before" class="input-group-text font-monospace">{{ sides.before }}</span>
        <input
          :id="ids.next"
          ref="field"
          v-model="typed"
          class="form-control font-monospace"
          :class="{ 'is-invalid': error.field === 'next' }"
          inputmode="numeric"
          maxlength="9"
          :placeholder="padded(count.next, digits)"
          autocomplete="off"
          :aria-describedby="ids.help"
          required
        />
        <span v-if="sides.after" class="input-group-text font-monospace">{{ sides.after }}</span>
        <div v-if="error.field === 'next'" class="invalid-feedback">{{ error.message }}</div>
      </div>
      <div :id="ids.help" class="form-text">{{ help }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary" :disabled="busy">
        {{ higher && to !== null ? t("invoicing.raiseTo", { n: padded(to, digits) }) : t("invoicing.raise") }}
      </button>
    </template>
  </BaseModal>
</template>
