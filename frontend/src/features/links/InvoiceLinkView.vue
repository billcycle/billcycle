<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { useAction } from "@/composables/useAction";
import { usePageTitle } from "@/composables/usePageTitle";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { getLink, linkPDF, renewLink, type Opened, type Stopped } from "@/features/links/api";
import { daysApart, localDay, longDay } from "@/utils/dates";

// What View invoice in an email opens, at /i/{token}, without signing in, as the drawing's: under the bar, the invoice
// as it was sent, stamped with where it stands, and beside it what is owed and by when, and that the link opens this
// invoice alone, so it is safe to forward, with the way to sign in to the account. Download PDF saves it as its PDF
// prints, void or not. A void invoice is owed nothing, and says so. One payments have paid some of is owed what is
// left. One paid in full has the drawing's paid box in place of what is owed: stamped Paid, with thanks, what it came to
// and the day it was paid, and Download invoice (the drawing's receipt joins with receipts). Nothing is left to pay, so
// the box no longer says the link is safe to forward to whoever pays; the bar's Sign in still leads to the account. On a
// phone the box comes first.
//
// A link that has run out (links last 90 days) is the drawing's expired page instead: which invoice it opened and when
// it stopped, and Email me a new link, which sends a fresh one to the address this one was sent to, masked; a link staff
// copied was sent to nobody, so it says to ask for one. Either way a customer can sign in instead, to see every invoice
// they have. A link that opens nothing is the not-found page, at the address asked for. The drawing's Pay joins with
// payments.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = useInvoiceWords();

const token = computed(() => String(route.params.token ?? ""));
const opened = ref<Opened | null>(null);
const stopped = ref<Stopped | null>(null);
const loadError = ref("");

// stoppedOf is what a link that has run out said of itself, read for the types it should be.
function stoppedOf(e: ApiError): Stopped {
  const text = (v: unknown): string => (typeof v === "string" ? v : "");
  return { number: text(e.details.number), stopped_at: text(e.details.stopped_at), sent_to: text(e.details.sent_to) };
}

watch(
  token,
  async (now) => {
    if (!now) {
      return;
    }
    opened.value = null;
    stopped.value = null;
    loadError.value = "";
    try {
      const o = await getLink(now);
      if (token.value === now) {
        opened.value = o;
      }
    } catch (e) {
      if (token.value !== now) {
        return;
      }
      if (isRefusal(e, "link_expired")) {
        stopped.value = stoppedOf(e);
      } else if (isRefusal(e, "not_found")) {
        await router.replace({
          name: "not-found",
          params: { pathMatch: route.path.slice(1).split("/") },
          query: route.query,
          hash: route.hash,
        });
      } else {
        loadError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);

usePageTitle(() =>
  opened.value ? t("links.title", { number: opened.value.number }) : stopped.value ? t("links.expired") : "",
);

const amount = (minor: number): string => words.amount(minor, opened.value?.currency ?? "USD");
const late = computed(() =>
  opened.value?.status === "overdue" ? Math.max(1, daysApart(opened.value.due_on, opened.value.today)) : 0,
);
const label = computed(() => {
  const s = opened.value?.status;
  return s === "void" ? t("links.nothingOwed") : s === "overdue" ? t("links.overdue") : t("links.amountDue");
});
const line = computed(() => {
  const o = opened.value;
  if (!o) {
    return "";
  }
  if (o.status === "void") {
    return t("links.voided");
  }
  const date = longDay(o.due_on);
  return late.value ? t("links.wasDue", { date, n: late.value }, late.value) : t("links.due", { date });
});

// Email me a new link sends one, once; the page then says where it went.
const sentTo = ref("");
const renewing = useAction(async () => {
  sentTo.value = (await renewLink(token.value)).sent_to;
});
</script>

<template>
  <BarePage :bar="opened ? t('links.bar') : ''">
    <div v-if="opened" class="bc-bare-doc">
      <div class="row g-4">
        <div class="col-lg-8 order-2 order-lg-1">
          <InvoiceSheet
            :invoice="opened"
            :business="opened.sent_as.business"
            :customer="opened.sent_as.customer"
            :show-rates="opened.sent_as.show_rates"
            :foot-note="opened.sent_as.foot_note"
            :paying="opened.sent_as.paying"
          />
        </div>
        <div class="col-lg-4 order-1 order-lg-2">
          <div class="d-grid gap-3">
            <div class="card">
              <div class="card-body">
                <div v-if="opened.status === 'paid'" class="text-center py-2">
                  <span class="bc-stamp" data-status="paid" style="font-size: 1.5rem">{{ t("links.paidStamp") }}</span>
                  <h2 class="h5 mt-3">{{ t("links.paidThanks") }}</h2>
                  <p class="text-body-secondary small">
                    {{
                      t("links.paidLine", {
                        amount: amount(opened.total),
                        date: opened.paid_on ? longDay(opened.paid_on) : "",
                      })
                    }}
                  </p>
                  <div class="d-grid gap-2">
                    <a
                      :href="linkPDF(token)"
                      class="btn btn-outline-secondary d-inline-flex align-items-center justify-content-center gap-2"
                    >
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.paidPdf") }}
                    </a>
                  </div>
                </div>
                <template v-else>
                  <div class="bc-label">{{ label }}</div>
                  <div class="bc-figure">{{ amount(opened.balance) }}</div>
                  <p class="small mt-1" :class="late ? 'text-danger fw-semibold' : 'text-body-secondary'">{{ line }}</p>
                  <div class="d-grid gap-2">
                    <a :href="linkPDF(token)" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
                      <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("links.pdf") }}
                    </a>
                  </div>
                  <hr />
                  <p class="small text-body-secondary mb-0">
                    <i class="bi bi-shield-check" aria-hidden="true"></i> {{ t("links.safe") }}
                    <I18nT keypath="links.account" scope="global">
                      <template #signIn>
                        <RouterLink :to="{ name: 'portal-signin' }">{{ t("links.accountSignIn") }}</RouterLink>
                      </template>
                    </I18nT>
                  </p>
                </template>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-else-if="stopped" class="card bc-bare-card">
      <div class="card-body">
        <template v-if="sentTo">
          <EntryHead icon="envelope-check" tone="primary" :title="t('links.renewed')" />
          <p class="mb-0">{{ t("links.renewedBody", { number: stopped.number, address: sentTo }) }}</p>
        </template>
        <template v-else>
          <EntryHead icon="link-45deg" tone="warning" :title="t('links.expired')" />
          <I18nT keypath="links.stopped" tag="p" scope="global">
            <template #number
              ><b class="text-nowrap">{{ stopped.number }}</b></template
            >
            <template #date>{{ stopped.stopped_at ? longDay(localDay(stopped.stopped_at)) : "" }}</template>
          </I18nT>
          <p class="mb-4">
            {{ stopped.sent_to ? t("links.still", { address: stopped.sent_to }) : t("links.stillAsk") }}
          </p>
          <div v-if="renewing.error.value" class="alert alert-danger" role="alert">{{ renewing.error.value }}</div>
          <div class="d-grid gap-2">
            <button
              v-if="stopped.sent_to"
              type="button"
              class="btn btn-primary"
              :disabled="renewing.busy.value"
              @click="renewing.run()"
            >
              {{ t("links.renew") }}
            </button>
            <RouterLink :to="{ name: 'portal-signin' }" class="btn btn-outline-secondary">{{
              t("links.signInAll")
            }}</RouterLink>
          </div>
        </template>
      </div>
    </div>

    <div v-else-if="loadError" class="card bc-bare-card">
      <div class="card-body">
        <div class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
      </div>
    </div>
  </BarePage>
</template>
