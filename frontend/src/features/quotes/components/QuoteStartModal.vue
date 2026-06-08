<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { moveStart, type Quote } from "@/features/quotes/api";
import { dayAndYear, longDay } from "@/utils/dates";

// Move the start, in a window the drawing does not have, over an approved quote: what it started is billed from the
// first run of its subscription after the approval, and when the new work starts later, staff move it to a later run,
// while no run has billed it. The runs offered are those its page offers, the next first, and the next is chosen as
// it opens. What it bills every month and what it bills once with it move together; nobody is emailed, as what is
// billed is what was approved, from a later run.
//
// What the server refuses is said under the choice when it names it, and over the buttons otherwise. Once moved, the
// window closes, and only then says so (moved), with the quote as its page shows it.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ quote: Quote }>();
const emit = defineEmits<{ moved: [quote: Quote] }>();
const { t } = useI18n();
const id = useId();

const moves = computed(() => props.quote.started?.moves ?? []);
const from = computed(() => props.quote.started?.billed_from.monthly ?? "");
const once = computed(() => props.quote.started?.billed_from.once ?? "");
const on = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
let done: Quote | null = null;

const standing = computed(() => {
  const r = refusal.value;
  return r && (r.field !== "on" || on.value === r.seen) ? r : null;
});
const fieldError = computed(() => (standing.value?.field === "on" ? standing.value.message : ""));
const formError = computed(() => (standing.value && standing.value.field !== "on" ? standing.value.message : ""));

// Each time it opens, the window starts afresh, on the next run it can move to.
watch(open, (now) => {
  if (now) {
    on.value = moves.value[0] ?? "";
    refusal.value = null;
    done = null;
  }
});

async function submit(): Promise<void> {
  if (busy.value || on.value === "") {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = await moveStart(props.quote.number, on.value);
    if (open.value) {
      open.value = false;
    } else {
      // Closed while it was being moved: it moved all the same, and is told of now.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e), seen: on.value };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("moved", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('quotes.moving.title', { number: quote.number })"
    @submit="submit"
    @closed="closed"
  >
    <p>
      {{
        t("quotes.moving.about", {
          name: quote.subscription?.name ?? "",
          number: quote.number,
          day: from ? longDay(from) : "",
        })
      }}
    </p>
    <label class="form-label" :for="id">{{ t("quotes.moving.on") }}</label>
    <select :id="id" v-model="on" class="form-select" :class="{ 'is-invalid': fieldError }">
      <option v-for="m in moves" :key="m" :value="m">{{ dayAndYear(m) }}</option>
    </select>
    <div v-if="fieldError" class="invalid-feedback">{{ fieldError }}</div>
    <p v-if="once" class="small text-body-secondary mt-2 mb-0">{{ t("quotes.moving.once") }}</p>
    <p class="small text-body-secondary mb-0" :class="once ? 'mt-1' : 'mt-2'">{{ t("quotes.moving.told") }}</p>
    <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("quotes.moving.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="on === '' || busy">
        {{ t("quotes.moving.move") }}
      </button>
    </template>
  </BaseModal>
</template>
