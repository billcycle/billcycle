<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { I18nT } from "vue-i18n";
import { RouterLink } from "vue-router";

// Which open invoices the Pay page leaves out, as they are paid by check or bank transfer: their numbers, each leading
// to its invoice.
defineProps<{ numbers: string[] }>();
</script>

<template>
  <I18nT keypath="portalPay.notHere" tag="span" scope="global" :plural="numbers.length">
    <template #numbers>
      <template v-for="(number, i) in numbers" :key="number"
        >{{ i > 0 ? ", " : ""
        }}<RouterLink :to="{ name: 'portal-invoice', params: { number } }" class="text-nowrap">{{
          number
        }}</RouterLink></template
      >
    </template>
  </I18nT>
</template>
