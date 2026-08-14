<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import BaseLogo from "@/components/BaseLogo.vue";
import { app } from "@/content/app";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useFailingAutopayStore } from "@/stores/failingAutopay";
import { useFailedEventsStore } from "@/stores/failedEvents";
import { useOverdueStore } from "@/stores/overdue";
import { useWaitingQuotesStore } from "@/stores/waitingQuotes";

// Admin's ink rail: the logo, the places, and at its foot Settings and Open the portal, which opens the portal's front
// page as customers see it, in a tab of its own, for everybody. It is ink in either mode, so what is drawn on it
// takes the dark scheme's colours (data-bs-theme on its inner part). The same rail is the panel the menu button opens on
// a phone (AdminLayout).
//
// A place is here once its page is built, and only for a role that may open it: Home, above every group, for every
// role; Customers, Quotes, Invoices, Subscriptions, Credit notes and Payments, under Billing; Projects, the first of
// Work, Time after it for the roles that log time, and Products, the last; Reports, Emails, Payment events and
// Activity, under Records. The rest of the drawing's places join as their pages do. Beside Invoices is how many are
// overdue, and beside Emails and Payment events how many failed that nobody has dealt with, each in red while any are,
// as the frame last asked (AdminLayout) or a page last counted. Beside Subscriptions is how many autopay is failing
// for, in the warning colour, and beside Quotes how many wait on customers, in the plain count's, as drawn. The place
// one is on is marked for a screen reader (aria-current) and drawn with the mark's pulse beside it.
//
// Under Settings, in small grey type, which BillCycle this is and whose, as the drawing has it: what somebody asking for
// help is asked first.
const session = useAdminSessionStore();
const route = useRoute();
const { t } = useI18n();

// A place is the one somebody is on anywhere under it: a customer's page and its form are in Customers, and a draft
// in Invoices.
const under = (place: string): boolean => route.path === place || route.path.startsWith(`${place}/`);
const inSettings = computed(() => under("/settings"));
const inCustomers = computed(() => under("/customers"));
const inQuotes = computed(() => under("/quotes"));
const inInvoices = computed(() => under("/invoices"));
const inSubscriptions = computed(() => under("/subscriptions"));
const inCreditNotes = computed(() => under("/credit-notes"));
const inPayments = computed(() => under("/payments"));
const inProjects = computed(() => under("/projects"));
const inTime = computed(() => under("/time"));
const inProducts = computed(() => under("/products"));
const inReports = computed(() => under("/reports"));

const business = useBusinessStore();
onMounted(() => void business.load());

const overdue = useOverdueStore();
const failedEmails = useFailedEmailsStore();
const failedEvents = useFailedEventsStore();
const failingAutopay = useFailingAutopayStore();
const waitingQuotes = useWaitingQuotesStore();
const product = computed(() => {
  const facts = business.facts;
  if (!facts) {
    return "";
  }
  return [facts.version ? `${app.name} ${facts.version}` : app.name, facts.name].filter(Boolean).join(" · ");
});
</script>

<template>
  <aside class="bc-rail">
    <div class="bc-rail-in" data-bs-theme="dark">
      <RouterLink to="/" class="bc-rail-logo" :aria-label="t('admin.home')"><BaseLogo variant="small" /></RouterLink>
      <nav :aria-label="t('admin.nav')">
        <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-home' }" custom>
          <a
            :href="href"
            class="bc-rail-link"
            :aria-current="route.name === 'admin-home' ? 'page' : undefined"
            @click="navigate"
          >
            <i class="bi bi-house" aria-hidden="true"></i><span>{{ t("admin.homePage") }}</span>
          </a>
        </RouterLink>
        <template v-if="session.can('customers.read')">
          <div class="bc-rail-group">{{ t("admin.billing") }}</div>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-customers' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inCustomers ? 'page' : undefined" @click="navigate">
              <i class="bi bi-people" aria-hidden="true"></i><span>{{ t("admin.customers") }}</span>
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-quotes' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inQuotes ? 'page' : undefined" @click="navigate">
              <i class="bi bi-file-earmark-text" aria-hidden="true"></i><span>{{ t("admin.quotes") }}</span>
              <span
                v-if="waitingQuotes.count > 0"
                class="bc-count"
                :title="t('admin.quotesWaiting', { n: waitingQuotes.count })"
                ><span aria-hidden="true">{{ waitingQuotes.count }}</span
                ><span class="visually-hidden">{{ t("admin.quotesWaiting", { n: waitingQuotes.count }) }}</span></span
              >
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-invoices' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inInvoices ? 'page' : undefined" @click="navigate">
              <i class="bi bi-receipt" aria-hidden="true"></i><span>{{ t("admin.invoices") }}</span>
              <span v-if="overdue.count > 0" class="bc-count danger" :title="t('admin.overdue', { n: overdue.count })"
                ><span aria-hidden="true">{{ overdue.count }}</span
                ><span class="visually-hidden">{{ t("admin.overdue", { n: overdue.count }) }}</span></span
              >
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-subscriptions' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inSubscriptions ? 'page' : undefined" @click="navigate">
              <i class="bi bi-arrow-repeat" aria-hidden="true"></i><span>{{ t("admin.subscriptions") }}</span>
              <span
                v-if="failingAutopay.count > 0"
                class="bc-count warn"
                :title="t('admin.autopayFailing', { n: failingAutopay.count })"
                ><span aria-hidden="true">{{ failingAutopay.count }}</span
                ><span class="visually-hidden">{{ t("admin.autopayFailing", { n: failingAutopay.count }) }}</span></span
              >
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-credit-notes' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inCreditNotes ? 'page' : undefined" @click="navigate">
              <i class="bi bi-file-earmark-minus" aria-hidden="true"></i><span>{{ t("admin.creditNotes") }}</span>
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-payments' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inPayments ? 'page' : undefined" @click="navigate">
              <i class="bi bi-credit-card" aria-hidden="true"></i><span>{{ t("admin.payments") }}</span>
            </a>
          </RouterLink>
          <div class="bc-rail-group">{{ t("admin.work") }}</div>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-projects' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inProjects ? 'page' : undefined" @click="navigate">
              <i class="bi bi-kanban" aria-hidden="true"></i><span>{{ t("admin.projects") }}</span>
            </a>
          </RouterLink>
          <RouterLink v-if="session.can('time.log')" v-slot="{ href, navigate }" :to="{ name: 'admin-time' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inTime ? 'page' : undefined" @click="navigate">
              <i class="bi bi-stopwatch" aria-hidden="true"></i><span>{{ t("admin.time") }}</span>
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-products' }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inProducts ? 'page' : undefined" @click="navigate">
              <i class="bi bi-box-seam" aria-hidden="true"></i><span>{{ t("admin.products") }}</span>
            </a>
          </RouterLink>
        </template>
        <template v-if="session.can('records.read')">
          <div class="bc-rail-group">{{ t("admin.records") }}</div>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-reports', params: { report: 'revenue' } }" custom>
            <a :href="href" class="bc-rail-link" :aria-current="inReports ? 'page' : undefined" @click="navigate">
              <i class="bi bi-bar-chart-line" aria-hidden="true"></i><span>{{ t("admin.reports") }}</span>
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-emails' }" custom>
            <a
              :href="href"
              class="bc-rail-link"
              :aria-current="route.name === 'admin-emails' ? 'page' : undefined"
              @click="navigate"
            >
              <i class="bi bi-envelope" aria-hidden="true"></i><span>{{ t("admin.emails") }}</span>
              <span
                v-if="failedEmails.count > 0"
                class="bc-count danger"
                :title="t('admin.notDelivered', { n: failedEmails.count })"
                ><span aria-hidden="true">{{ failedEmails.count }}</span
                ><span class="visually-hidden">{{ t("admin.notDelivered", { n: failedEmails.count }) }}</span></span
              >
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-payment-events' }" custom>
            <a
              :href="href"
              class="bc-rail-link"
              :aria-current="route.name === 'admin-payment-events' ? 'page' : undefined"
              @click="navigate"
            >
              <i class="bi bi-lightning-charge" aria-hidden="true"></i><span>{{ t("admin.paymentEvents") }}</span>
              <span
                v-if="failedEvents.count > 0"
                class="bc-count danger"
                :title="t('admin.eventsFailed', { n: failedEvents.count })"
                ><span aria-hidden="true">{{ failedEvents.count }}</span
                ><span class="visually-hidden">{{ t("admin.eventsFailed", { n: failedEvents.count }) }}</span></span
              >
            </a>
          </RouterLink>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-activity' }" custom>
            <a
              :href="href"
              class="bc-rail-link"
              :aria-current="route.name === 'admin-activity' ? 'page' : undefined"
              @click="navigate"
            >
              <i class="bi bi-clock-history" aria-hidden="true"></i><span>{{ t("admin.activity") }}</span>
            </a>
          </RouterLink>
        </template>
      </nav>
      <div class="bc-rail-foot">
        <RouterLink
          v-if="session.can('settings.read')"
          v-slot="{ href, navigate }"
          :to="{ name: 'admin-settings' }"
          custom
        >
          <a :href="href" class="bc-rail-link" :aria-current="inSettings ? 'page' : undefined" @click="navigate">
            <i class="bi bi-gear" aria-hidden="true"></i><span>{{ t("admin.settings") }}</span>
          </a>
        </RouterLink>
        <a href="/" class="bc-rail-link" target="_blank" rel="noopener">
          <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i><span>{{ t("admin.openPortal") }}</span
          ><span class="visually-hidden">{{ t("admin.newTab") }}</span>
        </a>
        <p v-if="product" class="mt-3 mb-0 px-1">{{ product }}</p>
      </div>
    </div>
  </aside>
</template>
