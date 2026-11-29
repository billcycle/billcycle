<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import type { Email } from "@/features/emails/api";
import EmailStatus from "@/features/emails/components/EmailStatus.vue";
import { useEmailWords } from "@/features/emails/composables/useEmailWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, timeOfDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// A list of emails: when each went (or was queued, until it goes), its subject and kind, who it went to, for which
// customer, and where it stands. Each row opens the email's delivery record beside the list, by its address (?email=),
// so that Back closes it; its subject is the link to it, for the keyboard. On a phone the time moves under the subject,
// and the address goes.
//
// A queued email says when it is tried next, or that it waits for a server while the outbox is held (held). Where the
// list offers it (resends), a failure that can be sent again has Resend beside its status, for a role that may, which
// the page answers with its window (resend).
withDefaults(defineProps<{ emails: Email[]; held: boolean; empty: string; resends?: boolean }>(), { resends: false });
const emit = defineEmits<{ resend: [email: Email] }>();
const { t } = useI18n();
const { kind } = useEmailWords();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();

const when = (e: Email): string => startSentence(dayAndTime(e.sent_at ?? e.created_at));
const opening = (e: Email): RouteLocationRaw => ({ query: { ...route.query, email: String(e.id) } });

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(e: Email, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(e));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col" class="d-none d-sm-table-cell">{{ t("emails.when") }}</th>
          <th scope="col">{{ t("emails.email") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("emails.to") }}</th>
          <th scope="col">{{ t("emails.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in emails" :key="e.id" @click="open(e, $event)">
          <td class="d-none d-sm-table-cell">
            <span class="bc-num">{{ when(e) }}</span>
          </td>
          <td>
            <RouterLink :to="opening(e)" class="fw-semibold text-reset text-decoration-none">{{
              e.subject
            }}</RouterLink>
            <span class="bc-cell-sub">
              {{ kind(e.template) }}<span class="d-sm-none"> · {{ when(e) }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            {{ e.to_address }}
            <span v-if="e.customer || e.to_name" class="bc-cell-sub">{{ e.customer?.name || e.to_name }}</span>
          </td>
          <td>
            <EmailStatus :status="e.status" :bounced="e.bounced_at !== null" />
            <span
              v-if="resends && e.resendable && session.can('records.resend')"
              class="d-inline-flex flex-wrap gap-2 ms-2"
            >
              <button type="button" class="btn btn-outline-secondary btn-sm" @click="emit('resend', e)">
                {{ t("emails.resend") }}
              </button>
            </span>
            <span v-if="e.status === 'failed' && e.handled" class="bc-cell-sub text-nowrap">{{
              t("emails.record.handled")
            }}</span>
            <span v-if="e.status === 'queued'" class="bc-cell-sub text-nowrap">
              {{
                held || !e.next_attempt_at
                  ? t("emails.waitsForServer")
                  : t("emails.nextTry", { time: timeOfDay(e.next_attempt_at) })
              }}
            </span>
          </td>
        </tr>
        <tr v-if="emails.length === 0">
          <td colspan="4" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
