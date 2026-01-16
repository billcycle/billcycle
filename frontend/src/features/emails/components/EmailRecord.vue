<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import type { EmailRecord, Try } from "@/features/emails/api";
import { useEmailWords } from "@/features/emails/composables/useEmailWords";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// An email's delivery record: who it went to, its kind, when it was queued and sent, or when it is tried next, and
// then each try with what the server answered, newest first, down to when it went into the outbox. What the email said
// is not kept once it is done with, so it is not here.
//
// A queued email waits for a server while the outbox is held (held), and is not tried until it has one.
const props = defineProps<{ record: EmailRecord; held: boolean }>();
const { t } = useI18n();
const { kind } = useEmailWords();

const when = (iso: string): string => startSentence(dayAndTime(iso));
const tries = computed(() => [...props.record.tries].reverse());
const TONES = { sent: "ok", retry: "warn", failed: "danger" } as const;
const queued = computed(() => props.record.status === "queued");

function said(attempt: Try): string {
  switch (attempt.result) {
    case "retry":
      return t("emails.record.notSent", { reply: attempt.reply });
    case "failed":
      return t("emails.record.failed", { reply: attempt.reply });
    default:
      return t("emails.record.taken");
  }
}
</script>

<template>
  <dl class="bc-dl">
    <dt>{{ t("emails.record.to") }}</dt>
    <dd class="text-break">{{ record.to_address }}</dd>
    <template v-if="record.to_name">
      <dt>{{ t("emails.record.name") }}</dt>
      <dd class="fw-semibold">{{ record.to_name }}</dd>
    </template>
    <dt>{{ t("emails.record.kind") }}</dt>
    <dd>{{ kind(record.template) }}</dd>
    <dt>{{ t("emails.record.queued") }}</dt>
    <dd>{{ when(record.created_at) }}</dd>
    <template v-if="record.sent_at">
      <dt>{{ t("emails.record.sent") }}</dt>
      <dd>{{ when(record.sent_at) }}</dd>
    </template>
    <template v-if="queued">
      <dt>{{ t("emails.record.nextTry") }}</dt>
      <dd>
        {{ held || !record.next_attempt_at ? t("emails.record.onceServer") : when(record.next_attempt_at) }}
      </dd>
    </template>
    <template v-if="queued && record.expires_at">
      <dt>{{ t("emails.record.expires") }}</dt>
      <dd>{{ when(record.expires_at) }}</dd>
    </template>
    <template v-if="record.status === 'failed' && record.last_error">
      <dt>{{ t("emails.record.why") }}</dt>
      <dd>{{ startSentence(record.last_error) }}</dd>
    </template>
    <template v-if="record.message_id">
      <dt>{{ t("emails.record.messageId") }}</dt>
      <dd class="bc-mono text-break">{{ record.message_id }}</dd>
    </template>
  </dl>
  <h3 class="h6 fw-semibold mt-4 mb-3">{{ t("emails.record.delivery") }}</h3>
  <ul class="bc-tl">
    <li v-for="(attempt, i) in tries" :key="i" :class="TONES[attempt.result]">
      {{ said(attempt)
      }}<template v-if="attempt.result === 'sent' && attempt.reply"
        >: <span class="bc-mono">{{ attempt.reply }}</span></template
      >
      <span class="when">{{ when(attempt.at) }}</span>
    </li>
    <li>
      {{ t("emails.record.put") }}
      <span class="when">{{ when(record.created_at) }}</span>
    </li>
  </ul>
</template>
