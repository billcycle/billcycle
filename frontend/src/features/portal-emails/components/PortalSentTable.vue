<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import StatusBadge from "@/components/StatusBadge.vue";
import type { Sending } from "@/features/portal-emails/api";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// The emails sent to the customer's company, as the drawing's Sent table lists them, the newest first: when each went,
// its subject, who it went to (the first address, and how many others), and where it stands. On a phone only when and
// what are left. Each row opens the email as it landed; its subject is the link to it, for the keyboard. A list with
// nothing in it says so (empty).
//
// The drawing badges each "delivered", which BillCycle cannot know: it knows the mail server took an email (Sent), not
// that it reached the inbox. An email waiting to go is Sending, and one the server would not take is Not delivered.
defineProps<{ sent: Sending[]; empty: string }>();
const { t } = useI18n();
const router = useRouter();
const TONES = { queued: "accent", sent: "ok", failed: "danger" } as const;

const opening = (s: Sending): RouteLocationRaw => ({ name: "portal-email", params: { id: String(s.id) } });
const when = (s: Sending): string => startSentence(dayAndTime(s.at));

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(s: Sending, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(s));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("portalEmails.when") }}</th>
          <th scope="col">{{ t("portalEmails.email") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("portalEmails.to") }}</th>
          <th scope="col" class="d-none d-md-table-cell">
            <span class="visually-hidden">{{ t("portalEmails.status") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in sent" :key="s.id" @click="open(s, $event)">
          <td>
            <span class="text-nowrap">{{ when(s) }}</span>
          </td>
          <td>
            <RouterLink :to="opening(s)" class="text-reset text-decoration-none">{{ s.subject }}</RouterLink>
          </td>
          <td class="d-none d-md-table-cell">
            {{ s.to[0] }}
            <span v-if="s.to.length > 1" class="bc-cell-sub">{{
              t("portalEmails.others", { n: s.to.length - 1 }, s.to.length - 1)
            }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <div class="text-end">
              <StatusBadge :tone="TONES[s.status]">{{ t(`portalEmails.statuses.${s.status}`) }}</StatusBadge>
            </div>
          </td>
        </tr>
        <tr v-if="sent.length === 0">
          <td colspan="4" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
