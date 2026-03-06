<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, type RouteLocationRaw } from "vue-router";

import { usePageTitle } from "@/composables/usePageTitle";
import { useLoad } from "@/composables/useLoad";
import {
  getComingInvoice,
  getComingReminder,
  getMessage,
  type ComingMessage,
  type Message,
} from "@/features/emails/api";
import { invoicePDF } from "@/features/invoices/api";
import MailFrame from "@/components/MailFrame.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { mailDate, wallMailDate } from "@/utils/dates";

// See the message: an email as it landed, as the drawing has it, outside admin's frame, with a mail app's head over the
// message: who it was from and to, its subject and when. What it said is written again by the server from what was kept
// of it (api/v1/admin/emails), and shown in a frame of its own, always light, as most mail apps show mail, sized to it so
// that the page scrolls rather than the frame.
//
// The frame (MailFrame) takes out the links in it, as what opened anything was never kept, and the head says why the
// button leads nowhere (hidden), with the invoice the email carried for whoever came for it. An email that carried its
// invoice's PDF ends with the file, which the frame points at the invoice's PDF.
//
// A reminder or a scheduled invoice Coming up lists opens here too, as it will be sent, with today's figures: dated
// when it goes where the business is, and badged Scheduled, as the drawing heads it. Its link is made only when it goes,
// one for each address
// it goes to, so its button leads nowhere either, and the head says so, and how many addresses it goes to past the one
// it names. A scheduled invoice takes its number when it goes, so its email names the number it would take now, and
// the head says that too; it leads to its draft, for a role that may change one, where a reminder leads to its invoice.
const { t } = useI18n();
const route = useRoute();
const session = useAdminSessionStore();

// What the page was opened for: an email that went, or one coming.
function read(): Promise<Message | ComingMessage> {
  switch (route.name) {
    case "admin-email-coming-reminder":
      return getComingReminder(String(route.params.number), String(route.params.day));
    case "admin-email-coming-invoice":
      return getComingInvoice(Number(route.params.id));
    default:
      return getMessage(Number(route.params.id));
  }
}
const message = useLoad(read);
const m = computed(() => message.data.value);
onMounted(() => void message.load());
usePageTitle(() => m.value?.subject ?? "");

// When it is dated, whether it is still to go, the number a scheduled invoice would take, and why its button leads
// nowhere here, if it does: its link was not kept, or is made when it goes.
const said = computed(() => {
  const v = m.value;
  if (!v) {
    return null;
  }
  if (!("addresses" in v)) {
    return {
      date: mailDate(v.sent_at ?? v.created_at),
      coming: false,
      number: "",
      link: v.hidden ? t("emails.message.notKept") : "",
    };
  }
  return {
    date: wallMailDate(v.local),
    coming: true,
    number: v.draft ? t("emails.message.comingNumber", { number: v.draft.number }) : "",
    link: t("emails.message.comingLink", { n: v.addresses }, v.addresses),
  };
});

// Where the head leads: to the invoice the email is about, or to the draft a scheduled invoice sends.
const leads = computed((): { to: RouteLocationRaw; label: string } | null => {
  const v = m.value;
  if (v?.invoice) {
    return {
      to: { name: "admin-invoice", params: { number: v.invoice.number } },
      label: t("emails.message.openInvoice", { number: v.invoice.number }),
    };
  }
  if (v && "draft" in v && v.draft && session.can("documents.write")) {
    return {
      to: { name: "admin-invoice-draft", params: { id: String(v.draft.id) } },
      label: t("emails.message.openDraft"),
    };
  }
  return null;
});

const address = (name: string, email: string): string => (name ? `${name} <${email}>` : email);
</script>

<template>
  <main class="bc-content">
    <div class="bc-mail">
      <div v-if="message.error.value" class="alert alert-danger" role="alert">{{ message.error.value }}</div>
      <template v-else-if="m && said">
        <dl class="bc-mail-head">
          <dt>{{ t("emails.message.from") }}</dt>
          <dd>{{ address(m.from_name, m.from_address) }}</dd>
          <dt>{{ t("emails.message.to") }}</dt>
          <dd>{{ address(m.to_name, m.to_address) }}</dd>
          <dt>{{ t("emails.message.subject") }}</dt>
          <dd class="subj">{{ m.subject }}</dd>
          <dt>{{ t("emails.message.date") }}</dt>
          <dd>
            {{ said.date }}
            <StatusBadge v-if="said.coming" tone="accent">{{ t("emails.message.scheduled") }}</StatusBadge>
          </dd>
          <template v-if="said.number">
            <dt>{{ t("emails.message.number") }}</dt>
            <dd>{{ said.number }}</dd>
          </template>
          <template v-if="said.link">
            <dt>{{ t("emails.message.link") }}</dt>
            <dd>
              {{ said.link }}
              <RouterLink v-if="leads" :to="leads.to">{{ leads.label }}</RouterLink>
            </dd>
          </template>
        </dl>
        <MailFrame
          :html="m.html"
          :title="m.subject"
          :attachment="m.invoice ? invoicePDF(m.invoice.number) : undefined"
        />
      </template>
    </div>
  </main>
</template>
