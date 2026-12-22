<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId } from "vue";
import { useI18n } from "vue-i18n";

import { languageName, LANGUAGES } from "@/i18n/languages";

// The languages offered to customers, as a row of checks, each by its own name, in the order BillCycle lists them. What
// is offered is written as the server keeps it: the codes between commas, in that order, so that a language taken off
// and put back is no change. The language new customers start in (starting) is always among them, ticked, and cannot
// be taken off here: it is chosen in the row above.
const offered = defineModel<string>({ required: true });
const props = withDefaults(
  defineProps<{ starting: string; labelledby?: string; describedby?: string; invalid?: boolean }>(),
  { labelledby: undefined, describedby: undefined, invalid: false },
);
const { t } = useI18n();
const id = useId();

const codes = Object.keys(LANGUAGES);
const offering = computed(() => [props.starting, ...offered.value.split(",").map((c) => c.trim())]);

function offer(code: string, on: boolean): void {
  const kept = new Set(offering.value);
  if (on) {
    kept.add(code);
  } else {
    kept.delete(code);
  }
  offered.value = codes.filter((c) => kept.has(c)).join(",");
}
</script>

<template>
  <div class="d-grid gap-1" role="group" :aria-labelledby="labelledby" :aria-describedby="describedby">
    <div v-for="code in codes" :key="code" class="form-check">
      <input
        :id="`${id}-${code}`"
        class="form-check-input"
        type="checkbox"
        :class="{ 'is-invalid': invalid }"
        :checked="offering.includes(code)"
        :disabled="code === starting"
        :aria-describedby="code === starting ? `${id}-starting` : undefined"
        @change="offer(code, ($event.target as HTMLInputElement).checked)"
      />
      <label class="form-check-label" :for="`${id}-${code}`" :lang="code">{{ languageName(code) }}</label>
      <div v-if="code === starting" :id="`${id}-starting`" class="form-text mt-0">
        {{ t("general.newCustomersLanguage") }}
      </div>
    </div>
  </div>
</template>
