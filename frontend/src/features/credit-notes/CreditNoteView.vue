<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { creditNotePDF, getCreditNote, sendCreditNote } from "@/features/credit-notes/api";
import { useCreditNoteWords } from "@/features/credit-notes/composables/useCreditNoteWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndTime, dayAndYear, longDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// One credit note, at /credit-notes/{number}, as the drawing's: its number and where it stands, whose it is and why it
// was given. Over the page, while credit is left of it, that it is kept as account credit, which comes off the
// customer's next invoice on its own, on the day their subscription makes it, with Apply to the invoice it can go to
// now, for a role that may record payments, which opens that invoice; once all of it is used, where it went, and how.
// On the left the credit note as the customer gets it: who it credits, its number and day, the reason, and its lines,
// what it credits, any tax it takes off, each share an invoice took, each a link to the invoice, and what is left to
// use. On the right what is left of it, or that it was all used, with Apply while some is left and an invoice can take
// it, or its PDF to save; then its history, the latest first. The head's PDF opens it as it stands, and Send, for a role
// that may send invoices, emails it to the customer again while their invoices go somewhere. A number nobody has is the
// not-found page, at the address asked for.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useCreditNoteWords();
const taxWords = useTaxWords();

const number = computed(() => String(route.params.number ?? ""));
const note = useLoad(async () => {
  try {
    return await getCreditNote(number.value);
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
const n = computed(() => note.data.value);
// The credit note is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page takes this one's place.
watch(
  number,
  (now) => {
    if (now) {
      void note.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => n.value?.number ?? "");

const amount = (minor: number): string => words.amount(minor, n.value?.currency ?? "USD");
const list = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);

// Apply goes to the invoice the credit can go to now, whose page opens its window for applying credit.
const applyOn = computed(() =>
  n.value && n.value.unused > 0 && session.can("payments.record") ? n.value.use_on : null,
);
const applyTo = (inv: string): RouteLocationRaw => ({
  name: "admin-invoice",
  params: { number: inv },
  query: { apply: "credit" },
});

// What is said over the page while credit is left: when it comes off on its own, and the invoice it can go to now.
const kept = computed(() => {
  const x = n.value;
  if (!x || x.unused <= 0) {
    return "";
  }
  const filled = {
    amount: amount(x.unused),
    customer: x.customer.name,
    day: x.next ? calendarDay(x.next.on) : "",
    number: x.use_on ?? "",
  };
  const key = x.next ? (x.use_on ? "keptNextUse" : "keptNext") : x.use_on ? "keptUse" : "kept";
  return t(`creditNotes.view.${key}`, filled);
});

// Where all of it went, once it is used: to one invoice, as it was sent, as the credit note was issued, or otherwise
// on a day; or to several, the last of them on a day.
const went = computed(() => {
  const x = n.value;
  const last = x?.applied.at(-1);
  if (!x || x.unused > 0 || !last) {
    return null;
  }
  const invoices = words.invoicesOf(x);
  if (invoices.length > 1) {
    return { key: "appliedMany", invoice: "", invoices: list(invoices), day: longDay(last.on) };
  }
  const key = last.how === "sent" ? "appliedSent" : last.how === "issued" ? "appliedIssued" : "appliedOn";
  return { key, invoice: last.invoice, invoices: "", day: longDay(last.on) };
});

// ---- sending it again
const canSend = computed(() => session.can("invoices.send") && (n.value?.customer.send_to.length ?? 0) > 0);
const sending = ref(false);
async function send(): Promise<void> {
  const x = n.value;
  if (!x || sending.value) {
    return;
  }
  sending.value = true;
  try {
    note.data.value = await sendCreditNote(x.number);
    toasts.success(t("creditNotes.view.onItsWay", { number: x.number, to: list(x.customer.send_to) }));
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    sending.value = false;
  }
}
</script>

<template>
  <div v-if="note.error.value" class="alert alert-danger" role="alert">{{ note.error.value }}</div>
  <template v-if="n">
    <PageHead :title="n.number">
      <template #title>
        {{ n.number }} <StatusBadge :tone="words.tone(n.status)">{{ words.status(n.status) }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT keypath="creditNotes.view.sub" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: n.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ n.customer.name }}</RouterLink
            >
          </template>
          <template #reason>{{ n.reason }}</template>
        </I18nT>
      </template>
      <template #actions>
        <button
          v-if="canSend"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="sending"
          @click="send"
        >
          <i class="bi bi-send" aria-hidden="true"></i
          >{{ sending ? t("creditNotes.view.sending") : t("creditNotes.view.send") }}
        </button>
        <a
          :href="creditNotePDF(n.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("creditNotes.view.pdf") }}
        </a>
      </template>
    </PageHead>

    <div
      v-if="kept"
      class="alert alert-info d-flex gap-2 align-items-start mb-3"
      :class="{ 'bc-alert-acts': applyOn }"
      role="note"
      data-test="kept"
    >
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("creditNotes.view.keptHead") }}</b> {{ kept }}
      </div>
      <div v-if="applyOn" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <RouterLink :to="applyTo(applyOn)" class="btn btn-outline-secondary btn-sm">{{
          t("creditNotes.view.applyTo", { number: applyOn })
        }}</RouterLink>
      </div>
    </div>
    <div v-else-if="went" class="alert alert-success d-flex gap-2 align-items-start mb-3" role="note" data-test="went">
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <I18nT :keypath="`creditNotes.view.${went.key}`" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #head
          ><b>{{ t("creditNotes.view.appliedHead") }}</b></template
        >
        <template #invoice
          ><span class="text-nowrap">{{ went.invoice }}</span></template
        >
        <template #invoices>{{ went.invoices }}</template>
        <template #day>{{ went.day }}</template>
      </I18nT>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("creditNotes.view.document") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="d-flex flex-wrap justify-content-between gap-3 pb-3 border-bottom">
              <div>
                <div class="bc-label">{{ t("creditNotes.view.creditTo") }}</div>
                <div class="fw-semibold">{{ n.customer.name }}</div>
                <div class="small text-body-secondary">
                  {{ [n.customer.contact, n.customer.email].filter(Boolean).join(" · ") }}
                </div>
              </div>
              <div class="text-md-end">
                <dl class="bc-dl">
                  <dt>{{ t("creditNotes.view.number") }}</dt>
                  <dd>{{ n.number }}</dd>
                  <dt>{{ t("creditNotes.view.issued") }}</dt>
                  <dd>{{ dayAndYear(n.issued_on) }}</dd>
                </dl>
              </div>
            </div>
            <div class="py-3 border-bottom">
              <div class="bc-label mb-1">{{ t("creditNotes.view.reason") }}</div>
              <span class="bc-note">{{ n.reason }}</span>
            </div>
            <div class="pt-3" data-test="lines">
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("creditNotes.view.credit") }}</span><span class="text-end"
                  ><span class="bc-money">{{ amount(n.amount) }}</span></span
                >
              </div>
              <div v-for="x in n.taxes" :key="`${x.kind}:${x.region}:${x.town}:${x.name}`" class="bc-row-line">
                <span class="text-body-secondary">{{ taxWords.applied(x) }}</span><span class="text-end"
                  ><span class="bc-money">{{ amount(x.amount) }}</span></span
                >
              </div>
              <div v-for="(a, i) in n.applied" :key="i" class="bc-row-line">
                <I18nT keypath="creditNotes.view.appliedLine" tag="span" class="text-body-secondary" scope="global">
                  <template #invoice
                    ><RouterLink :to="{ name: 'admin-invoice', params: { number: a.invoice } }">{{
                      a.invoice
                    }}</RouterLink></template
                  >
                  <template #day>{{ calendarDay(a.on) }}</template> </I18nT
                ><span class="text-end"
                  ><span class="bc-money">{{ amount(-a.amount) }}</span></span
                >
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary"
                  ><b class="text-body">{{ t("creditNotes.view.leftToUse") }}</b></span
                ><span class="text-end"
                  ><b class="bc-money">{{ amount(n.unused) }}</b></span
                >
              </div>
            </div>
          </div>
        </div>
      </div>
      <div class="col-xl-4 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-body" data-test="side">
            <template v-if="n.unused > 0">
              <div class="bc-label">{{ t("creditNotes.view.creditLeft") }}</div>
              <div class="bc-figure">{{ amount(n.unused) }}</div>
              <p class="small text-body-secondary mt-1 mb-3">
                {{ t("creditNotes.view.ofKept", { total: amount(n.total), customer: n.customer.name }) }}
              </p>
            </template>
            <template v-else>
              <div class="bc-label">{{ t("creditNotes.view.used") }}</div>
              <div class="bc-figure">{{ amount(n.total) }}</div>
              <p class="small text-body-secondary mt-1 mb-3">
                {{ t("creditNotes.view.all", { total: amount(n.total) }) }}
              </p>
            </template>
            <div class="d-grid gap-2">
              <RouterLink
                v-if="applyOn"
                :to="applyTo(applyOn)"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-receipt" aria-hidden="true"></i>{{ t("creditNotes.view.applyTo", { number: applyOn }) }}
              </RouterLink>
              <a
                v-else
                :href="creditNotePDF(n.number, true)"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-download" aria-hidden="true"></i>{{ t("creditNotes.view.download") }}
              </a>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("creditNotes.view.history") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="bc-tl">
              <li v-for="(e, i) in n.history" :key="i" :class="words.said(e, n).tone">
                <I18nT :keypath="words.said(e, n).keypath" scope="global">
                  <template #who
                    ><b>{{ words.said(e, n).who }}</b></template
                  >
                  <template #amount>{{ words.said(e, n).amount }}</template>
                  <template #invoice
                    ><span class="text-nowrap">{{ words.said(e, n).invoice }}</span></template
                  >
                  <template #to
                    ><span class="text-break">{{ words.said(e, n).to }}</span></template
                  > </I18nT
                ><span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
