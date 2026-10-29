<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";
import { useI18n } from "vue-i18n";

import type { Autopay, ChargeOn } from "@/features/portal-autopay/api";
import AgreedWords from "@/features/portal-autopay/components/AgreedWords.vue";
import { CHARGE_ONS, useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import type { NextInvoice } from "@/features/portal-subscriptions/api";

// Use it for autopay, in the windows Payment methods saves a card, a bank account or a PayPal account in, as the
// drawing's have it: the switch (on), with what it does under it (help); and while it is on, When it charges, the day
// each invoice is issued or its due date, chosen (day) while autopay is not on and no Admin fixes one, said with the day
// it next charges the soonest invoice (next, first for a subscription's first); and What you agree to, the words that
// follow the way and the day (words). Autopay on already keeps its day, which the words say.
const on = defineModel<boolean>("on", { required: true });
const day = defineModel<ChargeOn>("day", { required: true });
defineProps<{
  autopay: Autopay;
  help: string;
  words: string;
  next: NextInvoice | null;
  first: boolean;
  today: string;
  business: string;
}>();
const { t } = useI18n();
const autopayWords = useAutopayWords();
const ids = { autopay: useId(), when: useId() };
</script>

<template>
  <div>
    <div class="form-check form-switch">
      <input
        :id="ids.autopay"
        v-model="on"
        class="form-check-input"
        type="checkbox"
        role="switch"
        :aria-describedby="`${ids.autopay}-help`"
      />
      <label class="form-check-label" :for="ids.autopay">{{ t("portalMethods.useForAutopay") }}</label>
      <div :id="`${ids.autopay}-help`" class="form-text mt-0">{{ help }}</div>
    </div>
    <template v-if="on">
      <fieldset v-if="autopay.status !== 'on'" class="mt-3">
        <legend class="form-label fs-6">{{ t("portalAutopay.when") }}</legend>
        <p v-if="autopay.fixed" class="small mb-0">
          {{
            business
              ? t(`portalAutopay.fixed.${autopay.charge_on}`, { business })
              : t(`portalAutopay.fixedNoName.${autopay.charge_on}`)
          }}
        </p>
        <div v-else class="small">
          <div v-for="d in CHARGE_ONS" :key="d" class="form-check">
            <input
              :id="`${ids.when}-${d}`"
              v-model="day"
              class="form-check-input"
              type="radio"
              :name="ids.when"
              :value="d"
            />
            <label class="form-check-label" :for="`${ids.when}-${d}`">
              {{ autopayWords.choice(d, next, first, today).label
              }}<span v-if="next" class="text-body-secondary text-nowrap">
                · {{ autopayWords.choice(d, next, first, today).when }}</span
              >
            </label>
          </div>
        </div>
      </fieldset>
      <div
        class="border rounded-3 bg-body-tertiary p-3 small"
        :class="autopay.status === 'on' ? 'mt-2' : 'mt-3'"
        data-test="agree"
      >
        <div class="fw-semibold mb-1">
          <i class="bi bi-shield-check text-success me-1" aria-hidden="true"></i>{{ t("portalAutopay.agree") }}
        </div>
        <AgreedWords :words="words" />
      </div>
    </template>
  </div>
</template>
