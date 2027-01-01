<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { usePersonWords } from "@/features/customers/composables/usePersonWords";
import {
  chooseInvoices,
  chooseQuotes,
  chooseReceipts,
  chooseReminders,
  getEmails,
  type PortalEmails,
} from "@/features/portal-emails/api";
import PortalSentTable from "@/features/portal-emails/components/PortalSentTable.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { sentences } from "@/utils/lists";

// What the customer's contact gets by email, and what has been sent, as the drawing's portal-emails has it. What you
// get: a switch for each kind of email, in the drawing's order. Invoices come to the contact's address while it is
// among those Company details sends them to, which this switch adds it to or takes it off; while it is the only one,
// the switch stays on, as invoices must go somewhere. A new quote, a receipt and a reminder come to it while their
// switch is on, whatever the Invoices switch says; each is the person's own, and none is the switch staff have on the
// customer's form, which leaves the whole customer out of reminders.
// Autopay's emails and support codes go to the account owner whatever anyone chooses, as the charge and the code are
// theirs, and sign-in links always go out, so those switches cannot be turned; Autopay's says which emails Settings
// sends. Under it, the last 10 emails sent to the company, each opening as it landed.
//
// Beside it, for an account owner, the drawing's Everyone else: each of the customer's other people, by their initials
// and name, with what they get by email, as People says it, and Change, which opens People, where they are changed.
// Anybody else has What you get alone, at the width it has beside it, as People is not theirs to open.
//
// Each switch answers with the page as it then stands. One that fails is said in a notice, the switch is put back,
// and the page is read again, as what it showed may be out of date. Staff viewing the portal as the contact sees it
// find the switches off, as the server would refuse the change, and every sent email still to open.
const { t, te } = useI18n();
const session = usePortalSessionStore();
const business = useBusinessStore();
const toasts = usePageToasts();
const viewing = computed(() => session.me?.viewing != null);
const { named, gets } = usePersonWords();

const load = useLoad(() => getEmails());
onMounted(load.load);
const page = computed(() => load.data.value);
const busy = ref(false);

// Kind is one row of What you get: its title, what it is, whether it is on, and how it is turned, unless it cannot be.
interface Kind {
  key: string;
  title: string;
  sub: string;
  on: boolean;
  turn?: (on: boolean) => Promise<PortalEmails>;
}

const kinds = computed((): Kind[] => {
  const p = page.value;
  if (!p) {
    return [];
  }
  // An invoice's link pays it while customers can pay online, as its email's button says.
  const invoices = business.facts?.can_pay ? t("portalEmails.invoicesSubPay") : t("portalEmails.invoicesSub");
  const owner = t("portalEmails.toOwner");
  const name = business.facts?.name ?? "";
  const minutes = p.code_minutes;
  const codes = name
    ? t("portalEmails.supportCodesSub", { business: name, minutes })
    : t("portalEmails.supportCodesSubNoName", { minutes });
  return [
    {
      key: "invoices",
      title: t("portalEmails.invoices"),
      sub: p.only ? sentences([invoices, t("portalEmails.invoicesOnly")]) : invoices,
      on: p.invoices,
      turn: p.only ? undefined : chooseInvoices,
    },
    {
      key: "receipts",
      title: t("portalEmails.receipts"),
      sub: t("portalEmails.receiptsSub"),
      on: p.receipts,
      turn: chooseReceipts,
    },
    {
      key: "quotes",
      title: t("portalEmails.quotes"),
      sub: t("portalEmails.quotesSub"),
      on: p.quotes,
      turn: chooseQuotes,
    },
    {
      key: "reminders",
      title: t("portalEmails.reminders"),
      sub: t("portalEmails.remindersSub"),
      on: p.reminders,
      turn: chooseReminders,
    },
    { key: "autopay", title: t("portalEmails.autopay"), sub: `${autopayWhen(p)} ${owner}`, on: true },
    { key: "codes", title: t("portalEmails.supportCodes"), sub: `${codes} ${owner}`, on: true },
    {
      key: "signin",
      title: t("portalEmails.signIn"),
      sub: sentences([t("portalEmails.signInSub"), t("portalEmails.always")]),
      on: true,
    },
  ];
});

// autopayWhen is when autopay emails the account owner, as Settings › Autopay & retries has it: some days before each
// charge, if a charge fails, both or, with neither, only when autopay is turned on or changed.
function autopayWhen(p: PortalEmails): string {
  const key = `portalEmails.autopayBefore.d${p.autopay_before}`;
  const before = te(key) ? t(key) : t("portalEmails.autopayBeforeDays", { n: p.autopay_before });
  if (p.autopay_before > 0) {
    return p.autopay_failed
      ? t("portalEmails.autopayBoth", { before })
      : t("portalEmails.autopayBeforeOnly", { before });
  }
  return p.autopay_failed ? t("portalEmails.autopayFailedOnly") : t("portalEmails.autopayNeither");
}

async function turned(kind: Kind, event: Event): Promise<void> {
  const box = event.target as HTMLInputElement;
  busy.value = true;
  try {
    load.data.value = await kind.turn!(box.checked);
  } catch (e) {
    box.checked = !box.checked;
    toasts.error(errorMessage(e));
    await load.load();
  } finally {
    busy.value = false;
  }
}

const customer = computed(() => session.me?.customer.name ?? "");
</script>

<template>
  <PageHead :title="t('portalEmails.title')" :sub="t('portalEmails.sub')" />
  <div v-if="load.error.value && !page" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="load.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="page">
    <div class="row g-4">
      <div class="col-lg-7">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("portalEmails.mine") }}</h2>
              <p class="bc-sub">{{ t("portalEmails.mineSub", { email: page.email }) }}</p>
            </div>
          </div>
          <fieldset class="card-body" :disabled="viewing">
            <ul class="list-group list-group-flush">
              <li
                v-for="kind in kinds"
                :key="kind.key"
                class="list-group-item d-flex align-items-center gap-3 px-0"
                :data-testid="kind.key"
              >
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold">{{ kind.title }}</div>
                  <div class="small text-body-secondary">{{ kind.sub }}</div>
                </div>
                <div class="form-check form-switch m-0">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                    :checked="kind.on"
                    :disabled="!kind.turn || busy"
                    :aria-label="kind.title"
                    @change="turned(kind, $event)"
                  />
                </div>
              </li>
            </ul>
          </fieldset>
        </div>
      </div>
      <div v-if="page.others" class="col-lg-5">
        <div class="card" data-testid="everyone">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("portalEmails.everyone") }}</h2>
            </div>
            <div class="bc-acts">
              <RouterLink :to="{ name: 'portal-people' }" class="btn btn-outline-secondary btn-sm">{{
                t("portalEmails.change")
              }}</RouterLink>
            </div>
          </div>
          <div class="card-body">
            <ul v-if="page.others.length > 0" class="list-group list-group-flush">
              <li v-for="p in page.others" :key="p.email" class="list-group-item d-flex align-items-center gap-3 px-0">
                <StaffAvatar :name="named(p)" />
                <div class="flex-grow-1 min-w-0">
                  <div class="fw-semibold text-break">{{ named(p) }}</div>
                  <div class="small text-body-secondary">{{ gets(p) }}</div>
                </div>
              </li>
            </ul>
            <p v-else class="text-body-secondary mb-0">{{ t("portalEmails.nobodyElse", { customer }) }}</p>
          </div>
        </div>
      </div>
    </div>
    <div class="card mt-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalEmails.sent", { customer }) }}</h2>
          <p class="bc-sub">{{ t("portalEmails.sentSub") }}</p>
        </div>
      </div>
      <PortalSentTable :sent="page.sent" :empty="t('portalEmails.noneSent', { customer })" />
    </div>
  </template>
</template>
