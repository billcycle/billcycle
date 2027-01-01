<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import type { EmailRecord, Try } from "@/features/emails/api";
import { useEmailWords } from "@/features/emails/composables/useEmailWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// An email's delivery record: who it went to and for which customer, its kind, when it was queued and sent, or when it
// is tried next, or came back, and then each try with what the server answered, and what servers further on wrote back,
// newest first, down to when it went into the outbox.
// Under it is what the email said, opened on a page of its own (See the message), for an email whose words were kept.
//
// A failure nobody has dealt with opens with what can be done about it, as the drawing has it: Resend, for an invoice's
// email (resend, which the page answers with its window), Change the address, on the customer's form, and Mark as
// handled (handle), for one dealt with some other way, which waits while the page marks it (busy). Each is offered only
// to a role that may do it. Once dealt with, the record says who dealt with it and when, and leads to the email that sent
// it again, when that is how.
//
// A queued email waits for a server while the outbox is held (held), and is not tried until it has one.
const props = defineProps<{ record: EmailRecord; held: boolean; busy?: boolean }>();
const emit = defineEmits<{ resend: []; handle: [] }>();
const { t } = useI18n();
const { kind } = useEmailWords();
const route = useRoute();
const session = useAdminSessionStore();

const when = (iso: string): string => startSentence(dayAndTime(iso));
const tries = computed(() => [...props.record.tries].reverse());
const TONES = {
  sent: "ok",
  retry: "warn",
  failed: "danger",
  copied: "ok",
  not_copied: "warn",
  delayed: "warn",
  bounced: "danger",
} as const;
const queued = computed(() => props.record.status === "queued");

const open = computed(() => props.record.status === "failed" && !props.record.handled);
const canResend = computed(() => open.value && props.record.resendable && session.can("records.resend"));
const canChange = computed(() => open.value && props.record.customer !== null && session.can("customers.edit"));
const canHandle = computed(() => open.value && session.can("records.resend"));

const handled = computed(() => {
  const r = props.record;
  if (!r.handled_at) {
    return "";
  }
  const words = { who: r.handled_by, when: dayAndTime(r.handled_at) };
  return r.resent_as ? t("emails.record.resentBy", words) : t("emails.record.handledBy", words);
});

function said(attempt: Try): string {
  switch (attempt.result) {
    case "retry":
      return t("emails.record.notSent", { reply: attempt.reply });
    case "failed":
      return t("emails.record.failed", { reply: attempt.reply });
    case "copied":
      return t("emails.record.copied", { address: attempt.reply });
    case "not_copied":
      return t("emails.record.notCopied", { reply: attempt.reply });
    case "delayed":
      return t("emails.record.delayed", { reply: attempt.reply });
    case "bounced":
      return t("emails.record.bounced", { reply: attempt.reply });
    default:
      return t("emails.record.taken");
  }
}
</script>

<template>
  <div v-if="canResend || canChange || canHandle" class="d-flex flex-wrap gap-2 mb-4">
    <button
      v-if="canResend"
      type="button"
      class="btn btn-primary btn-sm d-inline-flex align-items-center gap-2"
      :disabled="busy"
      @click="emit('resend')"
    >
      <i class="bi bi-send" aria-hidden="true"></i>{{ t("emails.record.resend") }}
    </button>
    <RouterLink
      v-if="canChange"
      :to="{ name: 'admin-customer-edit', params: { slug: record.customer!.slug } }"
      class="btn btn-outline-secondary btn-sm"
    >
      {{ t("emails.record.changeAddress") }}
    </RouterLink>
    <button
      v-if="canHandle"
      type="button"
      class="btn btn-outline-secondary btn-sm"
      :disabled="busy"
      @click="emit('handle')"
    >
      {{ t("emails.record.markHandled") }}
    </button>
  </div>
  <dl class="bc-dl">
    <dt>{{ t("emails.record.to") }}</dt>
    <dd class="text-break">{{ record.to_address }}</dd>
    <template v-if="record.to_name">
      <dt>{{ t("emails.record.name") }}</dt>
      <dd class="fw-semibold">{{ record.to_name }}</dd>
    </template>
    <template v-if="record.customer">
      <dt>{{ t("emails.record.customer") }}</dt>
      <dd>
        <RouterLink
          :to="{ name: 'admin-customer', params: { slug: record.customer.slug } }"
          class="fw-semibold link-body-emphasis"
          >{{ record.customer.name }}</RouterLink
        >
      </dd>
    </template>
    <dt>{{ t("emails.record.kind") }}</dt>
    <dd>{{ kind(record.template) }}</dd>
    <dt>{{ t("emails.record.queued") }}</dt>
    <dd>{{ when(record.created_at) }}</dd>
    <template v-if="record.sent_at">
      <dt>{{ t("emails.record.sent") }}</dt>
      <dd>{{ when(record.sent_at) }}</dd>
    </template>
    <template v-if="record.bounced_at">
      <dt>{{ t("emails.record.cameBack") }}</dt>
      <dd>{{ when(record.bounced_at) }}</dd>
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
    <template v-if="handled">
      <dt>{{ t("emails.record.handled") }}</dt>
      <dd>
        {{ handled }}
        <RouterLink
          v-if="record.resent_as"
          :to="{ query: { ...route.query, email: String(record.resent_as) } }"
          class="d-block small"
          >{{ t("emails.record.seeResent") }}</RouterLink
        >
      </dd>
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
  <template v-if="record.kept">
    <hr class="my-4" />
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2">
      <span class="small text-body-secondary">{{
        queued ? t("emails.record.messageQueued") : t("emails.record.message")
      }}</span>
      <RouterLink
        :to="{ name: 'admin-email-message', params: { id: String(record.id) } }"
        class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-envelope-open" aria-hidden="true"></i>{{ t("emails.record.seeMessage") }}
      </RouterLink>
    </div>
  </template>
</template>
