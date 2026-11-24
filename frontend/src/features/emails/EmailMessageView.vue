<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, type RouteLocationRaw } from "vue-router";

import { usePageTitle } from "@/composables/usePageTitle";
import { useLoad } from "@/composables/useLoad";
import {
  getComingInvoice,
  getComingQuote,
  getComingReminder,
  getComingRun,
  getMessage,
  type ComingMessage,
  type Message,
} from "@/features/emails/api";
import { creditNotePDF } from "@/features/credit-notes/api";
import { sentStatement } from "@/features/customers/api";
import { invoicePDF } from "@/features/invoices/api";
import { quotePDF } from "@/features/quotes/api";
import MailFrame from "@/components/MailFrame.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { mailDate, wallMailDate } from "@/utils/dates";

// See the message: an email as it landed, as the drawing has it, outside admin's frame, with a mail app's head over the
// message: who it was from and to, its subject and when. What it said is written again by the server from what was kept
// of it (api/v1/admin/emails), and shown in a frame of its own, always light, as most mail apps show mail, sized to it
// so that the page scrolls rather than the frame.
//
// The frame (MailFrame) takes out the links in it, as what opened anything was never kept, and the head says why the
// button leads nowhere (hidden), with the invoice, credit note or quote the email carried for whoever came for it. An
// email that carried its invoice's, credit note's or quote's PDF, or a customer's statement, ends with the file, which
// the frame points at that PDF: a statement's as it was sent, as the account has moved on since.
//
// A reminder, a scheduled invoice, a subscription's run or a quote's reminder Coming up lists opens here too, as it
// will be sent, with today's figures: dated when it goes, and badged Scheduled, as the drawing heads it. Its link is
// made only when it goes, one for each address it goes to, so its button leads nowhere either, and the head says so,
// and how many addresses it goes to past the one it names. A scheduled invoice, and a run's invoice, take their number
// when they go, so the email names the number it would take now, and the head says that too. A scheduled invoice leads
// to its draft, for a role that may change one, a run to its subscription, a reminder to its invoice, and a quote's
// reminder to its quote.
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
    case "admin-email-coming-run":
      return getComingRun(Number(route.params.id), String(route.params.day));
    case "admin-email-coming-quote":
      return getComingQuote(String(route.params.number));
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
  const number = v.draft?.number ?? v.run?.number ?? "";
  return {
    date: wallMailDate(v.local),
    coming: true,
    number: number ? t("emails.message.comingNumber", { number }) : "",
    link: t("emails.message.comingLink", { n: v.addresses }, v.addresses),
  };
});

// Where the head leads: to the invoice, credit note or quote the email is about, to the draft a scheduled invoice
// sends, or to the subscription whose run it is.
const leads = computed((): { to: RouteLocationRaw; label: string } | null => {
  const v = m.value;
  if (v?.invoice) {
    return {
      to: { name: "admin-invoice", params: { number: v.invoice.number } },
      label: t("emails.message.openInvoice", { number: v.invoice.number }),
    };
  }
  if (v && "credit_note" in v && v.credit_note) {
    return {
      to: { name: "admin-credit-note", params: { number: v.credit_note.number } },
      label: t("emails.message.openInvoice", { number: v.credit_note.number }),
    };
  }
  if (v?.quote) {
    return {
      to: { name: "admin-quote", params: { number: v.quote.number } },
      label: t("emails.message.openInvoice", { number: v.quote.number }),
    };
  }
  if (v && "draft" in v && v.draft && session.can("documents.write")) {
    return {
      to: { name: "admin-invoice-draft", params: { id: String(v.draft.id) } },
      label: t("emails.message.openDraft"),
    };
  }
  if (v && "run" in v && v.run && session.can("customers.read")) {
    return {
      to: { name: "admin-subscription", params: { id: String(v.run.id) } },
      label: t("emails.message.openSubscription"),
    };
  }
  return null;
});

// The PDF an email carried, which ends it: its invoice's, its credit note's, its quote's, or the statement's.
const attachment = computed((): string | undefined => {
  const v = m.value;
  if (v?.invoice) {
    return invoicePDF(v.invoice.number);
  }
  if (v?.quote) {
    return quotePDF(v.quote.number);
  }
  if (v && "statement" in v && v.statement) {
    return sentStatement(v.statement.customer, v.statement.id);
  }
  return v && "credit_note" in v && v.credit_note ? creditNotePDF(v.credit_note.number) : undefined;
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
        <MailFrame :html="m.html" :title="m.subject" :attachment="attachment" />
      </template>
    </div>
  </main>
</template>
