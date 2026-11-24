<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import MailFrame from "@/components/MailFrame.vue";
import { usePageTitle } from "@/composables/usePageTitle";
import { useLoad } from "@/composables/useLoad";
import { getEmail } from "@/features/portal-emails/api";
import { invoicePDFShown, sentStatementShown } from "@/features/portal-invoices/api";
import { quotePDFShown } from "@/features/portal-quotes/api";
import { usePortalSessionStore } from "@/stores/portalSession";
import { mailDate } from "@/utils/dates";

// An email sent to the customer, as it landed, opened from Emails: as the drawing's doc-emails draws an email, outside
// the portal's frame, with a mail app's head over the message (who it was from and to, its subject and when) and the
// message in a frame of its own (MailFrame), written again by the server from what was kept of it.
//
// What opened anything (an invoice's link, a sign-in link) was never kept, so its button leads nowhere here, and the
// head says the button works from the email itself, with the invoice or quote the email carried, for whoever came for
// it. An email that carried its invoice's or quote's PDF, or a statement, ends with the file, which opens the PDF in the
// browser's viewer: a statement's as it was sent, as the account has moved on since. A void invoice is no longer in the
// portal, so its email leads to neither, and a quote's leads to neither for a person whose role at the customer does not
// see quotes (services/portal/roles.go).
const { t } = useI18n();
const route = useRoute();
const session = usePortalSessionStore();

const message = useLoad(() => getEmail(Number(route.params.id)));
const m = computed(() => message.data.value);
onMounted(() => void message.load());
usePageTitle(() => m.value?.subject ?? "");

const address = (name: string, email: string): string => (name ? `${name} <${email}>` : email);

// The PDF the email carried, if it carried one: its invoice's, its quote's or the statement's.
const attachment = computed(() => {
  const v = m.value;
  if (v?.invoice) {
    return invoicePDFShown(v.invoice.number);
  }
  if (v?.statement) {
    return sentStatementShown(v.statement.id);
  }
  return v?.quote && session.can("quotes") ? quotePDFShown(v.quote.number) : undefined;
});
</script>

<template>
  <main class="bc-content">
    <div class="bc-mail">
      <div v-if="message.error.value" class="alert alert-danger" role="alert">{{ message.error.value }}</div>
      <template v-else-if="m">
        <dl class="bc-mail-head">
          <dt>{{ t("portalEmails.message.from") }}</dt>
          <dd>{{ address(m.from_name, m.from_address) }}</dd>
          <dt>{{ t("portalEmails.message.to") }}</dt>
          <dd>{{ address(m.to_name, m.to_address) }}</dd>
          <dt>{{ t("portalEmails.message.subject") }}</dt>
          <dd class="subj">{{ m.subject }}</dd>
          <dt>{{ t("portalEmails.message.date") }}</dt>
          <dd>{{ mailDate(m.sent_at ?? m.created_at) }}</dd>
          <template v-if="m.hidden">
            <dt>{{ t("portalEmails.message.link") }}</dt>
            <dd>
              {{ t("portalEmails.message.notKept") }}
              <RouterLink v-if="m.invoice" :to="{ name: 'portal-invoice', params: { number: m.invoice.number } }">{{
                t("portalEmails.message.openInvoice", { number: m.invoice.number })
              }}</RouterLink>
              <RouterLink
                v-else-if="m.quote && session.can('quotes')"
                :to="{ name: 'portal-quote', params: { number: m.quote.number } }"
                >{{ t("portalEmails.message.openQuote", { number: m.quote.number }) }}</RouterLink
              >
            </dd>
          </template>
        </dl>
        <MailFrame :html="m.html" :title="m.subject" :attachment="attachment" />
      </template>
    </div>
  </main>
</template>
