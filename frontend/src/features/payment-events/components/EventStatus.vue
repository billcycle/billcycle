<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import StatusBadge from "@/components/StatusBadge.vue";
import type { EventStatus } from "@/features/payment-events/api";

// Where a payment event stands, as a badge, in the kit's colours: processed in green, failed in red, and ignored in its
// muted grey. One waiting for its first try, which the drawing does not show, takes the accent of an email waiting in
// the outbox.
defineProps<{ status: EventStatus }>();
const { t } = useI18n();
const TONES = { pending: "accent", processed: "ok", failed: "danger", ignored: undefined } as const;
</script>

<template>
  <StatusBadge :tone="TONES[status]">{{ t(`paymentEvents.statuses.${status}`) }}</StatusBadge>
</template>
