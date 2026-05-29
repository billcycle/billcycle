<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { getOutgoing, getQuote, quotePDF, remindQuote, sendQuote, type Quote } from "@/features/quotes/api";
import QuoteSendModal from "@/features/quotes/components/QuoteSendModal.vue";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import QuoteStands from "@/features/quotes/components/QuoteStands.vue";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, fromToday, longDay } from "@/utils/dates";
import { bankName, cardName } from "@/utils/methodNames";

// A quote sent, at /quotes/{number}, as the drawing's page: the quote as its customer reads it, beside what it comes
// to, what can be done with it, the customer's link and Where it stands. A draft has no page of its own: its address
// opens the editor.
//
// One waiting on its customer (pending) can be sent a reminder at once, opened in the editor to be changed and sent
// again (Edit and resend), and viewed as its customer does in the portal; the summary says how soon it runs out, and
// gives the link staff copy, which opens it as the customer's own links do, and When it is approved says what approving
// it sets going, as the editor chose: the deposit invoice, or an invoice for all it bills once, or neither; its monthly
// lines added to the subscription they join, or one of their own. One run out (expired) cannot be approved,
// which the notice over it says: Extend and resend sends it again with a new last day, and Copy into a new quote starts
// another from it. Sending is for the roles that send quotes, and changing or copying one for those that write them.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useQuoteWords();
const viewing = useViewAsCustomer();

const number = computed(() => String(route.params.number ?? ""));
const canSend = computed(() => session.can("quotes.send"));
const canWrite = computed(() => session.can("documents.write"));
const canViewAs = computed(() => session.can("customers.view_as"));

// One read is among what the search box lists as opened lately, as a draft the editor opens is.
const recent = useOpened();
const quote = useLoad(async () => {
  try {
    const read = await getQuote(number.value);
    if (read.status === "draft") {
      await router.replace({ name: "admin-quote-edit", params: { number: read.number } });
      return null;
    }
    recent.note(`quote:${read.number}`);
    return read;
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "admin-not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const q = computed(() => quote.data.value);
// The quote is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page or the editor takes this one's place.
watch(
  number,
  (now) => {
    if (now) {
      void quote.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => q.value?.number ?? "");

const pending = computed(() => q.value?.status === "pending");
const expired = computed(() => q.value?.status === "expired");
const amount = (minor: number): string => words.amount(minor, q.value?.currency ?? "USD");

// The line under the figure: what it bills every month after, or that it bills nothing monthly; and the deposit it asks
// for, when it asks for one.
const monthlyLine = computed(() => {
  if (!q.value) {
    return "";
  }
  const line =
    q.value.monthly_total > 0
      ? t("quotes.view.thenMonthly", { amount: amount(q.value.monthly_total) })
      : t("quotes.view.nothingMonthly");
  return q.value.deposit > 0
    ? t("quotes.view.withDeposit", { line, percent: q.value.deposit_percent, amount: amount(q.value.deposit) })
    : line;
});

// When it is approved, a line for each part, with the drawing's icon for each: what is invoiced at once, what the
// monthly lines do, and what is left to invoice later.
const whenApproved = computed(() => {
  const x = q.value;
  if (!x) {
    return [];
  }
  const out: { icon: string; text: string }[] = [];
  const deposit = x.one_time_as === "deposit" && x.deposit > 0;
  if (deposit) {
    out.push({
      icon: "receipt",
      text: t("quotes.view.whenDeposit", { amount: amount(x.deposit), percent: x.deposit_percent }),
    });
  } else if (x.one_time_as === "invoice" && x.total > 0) {
    out.push({ icon: "receipt", text: t("quotes.view.whenAll", { amount: amount(x.total) }) });
  }
  if (x.monthly_total > 0) {
    const sub = x.subscription;
    if (x.monthly_as === "add" && sub) {
      const said = { monthly: amount(x.monthly_total), name: sub.name, amount: amount(sub.monthly + x.monthly_total) };
      const m = sub.charges?.status === "on" ? sub.charges.method : null;
      out.push({
        icon: "arrow-repeat",
        text: m
          ? t("quotes.view.whenAdd", {
              ...said,
              method: m.method === "card" ? cardName(m.brand, m.last4) : bankName(m.bank, m.last4),
            })
          : t("quotes.view.whenAddEmailed", said),
      });
    } else {
      out.push({ icon: "arrow-repeat", text: t("quotes.view.whenOwn", { monthly: amount(x.monthly_total) }) });
    }
  }
  if (deposit) {
    out.push({ icon: "hourglass-split", text: t("quotes.view.whenRest", { amount: amount(x.total - x.deposit) }) });
  } else if (x.one_time_as === "later" && x.total > 0) {
    out.push({ icon: "hourglass-split", text: t("quotes.view.whenLater", { amount: amount(x.total) }) });
  }
  return out;
});
// "Valid until Dec 30, in 3 weeks.", counted from the business's today.
const validLine = computed(() =>
  q.value
    ? t("quotes.view.validLine", {
        date: calendarDay(q.value.valid_until),
        when: fromToday(q.value.valid_until, q.value.today),
      })
    : "",
);

// The link as the drawing shows it: without its scheme, which a browser adds by itself, and free to break after the
// site's address, so that a long one breaks where it reads well.
const shownLink = computed(() => {
  const bare = (q.value?.link ?? "").replace(/^https?:\/\//, "");
  const cut = bare.indexOf("/") + 1 || bare.length;
  return { site: bare.slice(0, cut), rest: bare.slice(cut) };
});
// The link, copied, all of it: the clipboard is there only on a page served over HTTPS or from the computer it is
// opened on, so without it there is no Copy, and the link is there to select, with one click. Copied says so on the
// button for a moment.
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref(false);
async function copy(): Promise<void> {
  if (!q.value?.link) {
    return;
  }
  try {
    await navigator.clipboard.writeText(q.value.link);
  } catch {
    // The browser said no: the link is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}

// Send a reminder emails it to where the quote went, now, and says so.
const reminding = useAction(async () => {
  const read = await remindQuote(number.value);
  quote.data.value = read;
  toasts.success(t("quotes.view.reminded", { to: read.send_to.join(", ") }));
});

// Extend and resend: the send window, with a new last day.
const extending = ref(false);
function extended(read: Quote): void {
  quote.data.value = read;
  toasts.success(t("quotes.sending.sent", { number: read.number, to: read.send_to.join(", ") }));
}
</script>

<template>
  <div v-if="quote.error.value" class="alert alert-danger" role="alert">{{ quote.error.value }}</div>
  <template v-if="q && q.sent_as">
    <PageHead :title="q.number">
      <template #title>
        <span>{{ q.number }}</span>
        <StatusBadge :status="words.stamp(q.status)">{{ words.status(q.status) }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT :keypath="q.title ? 'quotes.draftSub' : 'quotes.view.subUntitled'" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: q.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ q.customer.name }}</RouterLink
            >
          </template>
          <template #title>{{ q.title }}</template>
        </I18nT>
      </template>
      <template #actions>
        <button
          v-if="pending && canSend"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="reminding.busy.value"
          @click="reminding.run()"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("quotes.view.remind") }}
        </button>
        <a
          :href="quotePDF(q.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("quotes.pdf") }}
        </a>
        <button
          v-if="pending && canViewAs"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="viewing.busy.value"
          @click="viewing.open(q.customer.slug, `/quotes/${encodeURIComponent(q.number)}`)"
        >
          <i class="bi bi-eye" aria-hidden="true"></i>{{ t("quotes.view.viewAs") }}
        </button>
        <div v-if="canWrite" class="dropdown">
          <button
            type="button"
            class="btn btn-outline-secondary"
            data-bs-toggle="dropdown"
            aria-expanded="false"
            :title="t('quotes.more')"
            :aria-label="t('quotes.more')"
          >
            <i class="bi bi-three-dots" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end">
            <li>
              <RouterLink
                :to="{ name: 'admin-quote-new', query: { from: q.number } }"
                class="dropdown-item d-flex align-items-center gap-2"
              >
                <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
              </RouterLink>
            </li>
          </ul>
        </div>
      </template>
    </PageHead>

    <div v-if="reminding.error.value" class="alert alert-danger" role="alert">{{ reminding.error.value }}</div>
    <div
      v-if="expired"
      class="alert alert-warning d-flex gap-2 align-items-start mb-3"
      :class="{ 'bc-alert-acts': canSend }"
      role="alert"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <I18nT keypath="quotes.view.expiredAlert" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #ranOut
          ><b>{{ t("quotes.view.ranOut", { date: longDay(q.valid_until) }) }}</b></template
        >
      </I18nT>
      <div v-if="canSend" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="extending = true">
          {{ t("quotes.view.extend") }}
        </button>
      </div>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 order-2 order-xl-1">
        <QuoteSheet
          :quote="q"
          :business="q.sent_as.business"
          :customer="q.sent_as.customer"
          :show-rates="q.sent_as.show_rates"
          unstamped
        />
      </div>
      <div class="col-xl-4 order-1 order-xl-2 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-body">
            <div class="bc-label">{{ t("quotes.view.onceTotal") }}</div>
            <div class="bc-figure">{{ amount(q.total) }}</div>
            <p
              class="small text-body-secondary mt-1"
              :class="pending || (expired && (canSend || canWrite)) ? 'mb-3' : 'mb-0'"
            >
              {{ monthlyLine }}
            </p>
            <template v-if="pending">
              <div v-if="canSend" class="d-grid gap-2">
                <button
                  type="button"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                  :disabled="reminding.busy.value"
                  @click="reminding.run()"
                >
                  <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("quotes.view.remind") }}
                </button>
                <RouterLink
                  v-if="canWrite"
                  :to="{ name: 'admin-quote-edit', params: { number: q.number } }"
                  role="button"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("quotes.view.editResend") }}
                </RouterLink>
              </div>
              <p class="small text-body-secondary mb-0" :class="{ 'mt-2': canSend }">{{ validLine }}</p>
              <template v-if="q.link">
                <hr />
                <div class="small text-body-secondary mb-1">{{ t("quotes.view.theLink") }}</div>
                <div class="bc-code">
                  <span class="user-select-all">{{ shownLink.site }}<wbr />{{ shownLink.rest }}</span>
                  <button
                    v-if="canCopy"
                    type="button"
                    class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
                    :title="t('quotes.view.copyLink')"
                    :aria-label="t('quotes.view.copyLink')"
                    @click="copy"
                  >
                    <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
                    <span v-if="copied">{{ t("quotes.view.copied") }}</span>
                  </button>
                </div>
                <p class="small text-body-secondary mt-2 mb-0">{{ t("quotes.view.linkAbout") }}</p>
              </template>
            </template>
            <div v-else-if="expired && (canSend || canWrite)" class="d-grid gap-2">
              <button
                v-if="canSend"
                type="button"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
                @click="extending = true"
              >
                <i class="bi bi-send" aria-hidden="true"></i>{{ t("quotes.view.extend") }}
              </button>
              <RouterLink
                v-if="canWrite"
                :to="{ name: 'admin-quote-new', query: { from: q.number } }"
                role="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
              </RouterLink>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.stands") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <QuoteStands :entries="q.stands" :status="q.status" :valid-until="q.valid_until" />
          </div>
        </div>
        <div v-if="pending && whenApproved.length > 0" class="card" data-test="when-approved">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.whenApproved") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="list-unstyled d-grid gap-3 mb-0 small">
              <li v-for="w in whenApproved" :key="w.text" class="d-flex gap-2">
                <i class="bi flex-none mt-1 text-body-secondary" :class="`bi-${w.icon}`" aria-hidden="true"></i
                ><span>{{ w.text }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>

    <QuoteSendModal
      v-if="canSend"
      v-model:open="extending"
      :number="q.number"
      extend
      :today="q.today"
      :load="() => getOutgoing(q!.number)"
      :send="(email) => sendQuote(q!.number, email)"
      @sent="extended"
    />
  </template>
</template>
