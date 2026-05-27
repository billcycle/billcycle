<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import {
  chooseInvoices,
  chooseQuotes,
  chooseReminders,
  getEmails,
  type PortalEmails,
} from "@/features/portal-emails/api";
import PortalSentTable from "@/features/portal-emails/components/PortalSentTable.vue";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

// What the customer's contact gets by email, and what has been sent, as the drawing's portal-emails has it. What you
// get: a switch for each kind of email there is so far. Invoices come to the contact's address while it is among those
// Company details sends them to, which this switch adds it to or takes it off; while it is the only one, the switch
// stays on, as invoices must go somewhere. A new quote comes to it while the Quotes switch is on, whatever the Invoices
// switch says. Reminders are the customer's own, the switch staff have on the customer's form. Sign-in links always go
// out, so their switch cannot be turned. Under it, the last 10 emails sent to the
// company, each opening as it landed.
//
// The drawing's other kinds (receipts, autopay notices and support codes) join with what sends them, and its
// Everyone else card with the People page; the card it stands beside keeps its width, as drawn.
//
// Each switch answers with the page as it then stands. One that fails is said in a notice, the switch is put back,
// and the page is read again, as what it showed may be out of date. Staff viewing the portal as the contact sees it
// find the switches off, as the server would refuse the change, and every sent email still to open.
const { t } = useI18n();
const session = usePortalSessionStore();
const toasts = useToastsStore();
const viewing = computed(() => session.me?.viewing != null);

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
  const invoices = t("portalEmails.invoicesSub");
  return [
    {
      key: "invoices",
      title: t("portalEmails.invoices"),
      sub: p.only ? `${invoices} ${t("portalEmails.invoicesOnly")}` : invoices,
      on: p.invoices,
      turn: p.only ? undefined : chooseInvoices,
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
    {
      key: "signin",
      title: t("portalEmails.signIn"),
      sub: `${t("portalEmails.signInSub")} ${t("portalEmails.always")}`,
      on: true,
    },
  ];
});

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
