<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import StatusBadge from "@/components/StatusBadge.vue";
import type { EmailStatus } from "@/features/emails/api";

// Where an email stands, as a badge: waiting in the outbox, taken by the mail server, or given up on, which for one the
// server took is that it came back (bounced). Sent is what BillCycle knows: the server took it, not that it reached the
// inbox.
defineProps<{ status: EmailStatus; bounced: boolean }>();
const { t } = useI18n();
const TONES = { queued: "accent", sent: "ok", failed: "danger" } as const;
</script>

<template>
  <StatusBadge :tone="TONES[status]">{{ t(`emails.statuses.${bounced ? "bounced" : status}`) }}</StatusBadge>
</template>
