<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
// The one line a portal page shows where a control would be that Settings › Customer portal has turned off (what, the
// switch's name): that the business does it for them, and where to write to ask, the business's email a link. What
// was done before it was turned off stays as it was, and the page shows it as it did.
import { computed } from "vue";
import { I18nT } from "vue-i18n";

import { useBusinessStore, type Switch } from "@/stores/business";

defineProps<{ what: Switch }>();

const business = useBusinessStore();
const email = computed(() => business.facts?.email ?? "");
const name = computed(() => business.facts?.name ?? "");
</script>

<template>
  <p class="small text-body-secondary d-flex gap-2 mb-0" data-test="turned-off">
    <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
    <I18nT :keypath="`portal.turnedOff.${what}`" tag="span" scope="global">
      <template #email
        ><a v-if="email" :href="`mailto:${email}`">{{ email }}</a
        ><template v-else>{{ name }}</template></template
      >
      <template #business>{{ name }}</template>
    </I18nT>
  </p>
</template>
