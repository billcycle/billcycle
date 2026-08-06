<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import OrgTile from "@/components/OrgTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import { getAccount, getActivity, getCustomer, getPeople, restoreCustomer } from "@/features/customers/api";
import CustomerActivity from "@/features/customers/components/CustomerActivity.vue";
import CustomerAutopay from "@/features/customers/components/CustomerAutopay.vue";
import CustomerBalance from "@/features/customers/components/CustomerBalance.vue";
import CustomerCredit from "@/features/customers/components/CustomerCredit.vue";
import CustomerDetails from "@/features/customers/components/CustomerDetails.vue";
import CustomerInvoices from "@/features/customers/components/CustomerInvoices.vue";
import CustomerMethods from "@/features/customers/components/CustomerMethods.vue";
import CustomerNotes from "@/features/customers/components/CustomerNotes.vue";
import CustomerOpenInvoices from "@/features/customers/components/CustomerOpenInvoices.vue";
import CustomerPayments from "@/features/customers/components/CustomerPayments.vue";
import CustomerPeople from "@/features/customers/components/CustomerPeople.vue";
import CustomerProjects from "@/features/customers/components/CustomerProjects.vue";
import CustomerQuotes from "@/features/customers/components/CustomerQuotes.vue";
import CustomerRecentPayments from "@/features/customers/components/CustomerRecentPayments.vue";
import CustomerSubscriptions from "@/features/customers/components/CustomerSubscriptions.vue";
import CustomerWaitingQuote from "@/features/customers/components/CustomerWaitingQuote.vue";
import { getCreditNotes } from "@/features/credit-notes/api";
import { getCustomFields } from "@/features/custom-fields/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { getInvoices } from "@/features/invoices/api";
import { getAutopay, getCredit, getKept, getPayments, type StaffAutopay } from "@/features/payments/api";
import { getCustomerProjects } from "@/features/projects/api";
import { getQuotes } from "@/features/quotes/api";
import { getSubscriptions } from "@/features/subscriptions/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { monthAndYear, shortDay } from "@/utils/dates";

// One customer, at /customers/{slug}: who they are, with a tab for each kind of thing they have. Overview has where
// they stand, their details and what happened lately; Invoices (/customers/{slug}/invoices), with how many they have,
// every invoice written to them, under what they were billed this year and what is open; Quotes
// (/customers/{slug}/quotes), with how many they have, every quote written to them, under how many were approved and
// wait on them; Subscriptions
// (/customers/{slug}/subscriptions), with how many they have, each of theirs and the invoices they issued lately;
// Payments (/customers/{slug}/payments),
// with how many they have made, every payment from them, under what this year's brought in; Credit
// (/customers/{slug}/credit), their account credit and the payments and credit notes that hold it, and every credit note
// issued to them, read each time it is opened, as an invoice's page may have spent some since, or a credit note been
// issued; Payment methods (/customers/{slug}/payment-methods), with how many they
// have saved, the cards and bank accounts they saved in the portal, which a role that may charge them may remove, and
// their autopay, which the same role may turn off; People (/customers/{slug}/people), with how many they have, who
// signs in to the portal for them and what each gets by email, which a role that may change customers adds, changes and
// takes off, read each time it is opened, as the portal's People page may have changed it since; Projects
// (/customers/{slug}/projects), with how many they have, each of theirs; Notes
// (/customers/{slug}/notes), what staff wrote about them beside everything that happened. New invoice, in the head,
// starts one to them. A customer nobody has is the not-found page, at the address asked for.
//
// The Overview is the drawing's: their balance, the invoices open, the latest quote waiting on them and their latest
// payments down its wide column, and their autopay while it is on or paused, the details and the activity down its
// narrow one. The open invoices, the quote and the payments are left out while there are none; the other tabs join as what each names is built. Activity is for the roles that may read it: Staff see the
// details and the notes alone. Its card on Notes leads to the whole trail about the customer on the Activity page, from
// the first entry.
//
// View as customer, first in the head, opens their portal as their contact sees it, for the roles that may, while the
// customer's portal is open to anybody: an archived customer's is closed.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useCustomerWords();

const slug = computed(() => String(route.params.slug ?? ""));
const TABS: Record<string, string> = {
  "admin-customer-invoices": "invoices",
  "admin-customer-quotes": "quotes",
  "admin-customer-subscriptions": "subscriptions",
  "admin-customer-payments": "payments",
  "admin-customer-credit": "credit",
  "admin-customer-methods": "methods",
  "admin-customer-people": "people",
  "admin-customer-projects": "projects",
  "admin-customer-notes": "notes",
};
const tab = computed(() => TABS[String(route.name)] ?? "overview");
const onNotes = computed(() => tab.value === "notes");
const canEdit = computed(() => session.can("customers.edit"));
const canWrite = computed(() => session.can("documents.write"));
const canRecord = computed(() => session.can("payments.record"));
const canCharge = computed(() => session.can("payments.charge"));
const canTurnOn = computed(() => session.can("autopay.turn_on"));
const canSeeActivity = computed(() => session.can("records.read"));
// View as customer is offered while somebody at the customer can sign in: there is no portal to see for a customer whose
// people only get copies, or who has nobody, and a button that only refuses would say so too late.
const canViewAs = computed(() => session.can("customers.view_as") && (customer.data.value?.portal.signers ?? 0) > 0);
const viewing = useViewAsCustomer();

// The Overview shows the latest few entries and payments; the Notes tab a screenful; the Invoices, Quotes and Payments
// tabs, and the Credit tab's credit notes, a page of them at a time.
const RECENT = 4;
const RECENT_PAYMENTS = 3;
const SCREENFUL = 20;
const INVOICES = 20;
const QUOTES = 20;
const PAYMENTS = 20;
const NOTES = 20;
// A customer has a handful of subscriptions: the tab shows them all, and under them the latest few invoices they issued.
const SUBSCRIPTIONS = 50;
const LATELY = 4;

// A customer nobody has is the not-found page, put in this one's place at the same address; the read then has nothing.
// One read is among what the search box lists as opened lately.
const recent = useOpened();
const customer = useLoad(async () => {
  try {
    const read = await getCustomer(slug.value);
    recent.note(`customer:${read.slug}`);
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
const c = computed(() => customer.data.value);
const activity = useLoad(() => getActivity(slug.value, SCREENFUL));
const entries = computed(() => {
  const all = activity.data.value?.items ?? [];
  return onNotes.value ? all : all.slice(0, RECENT);
});

// Their invoices, whenever they are dated, for the tab and its count; and how many are dated this year, for the title
// of the tab's card, which is counted when the tab is first opened.
const invoicesFrom = ref(0);
const invoices = useLoad(() =>
  getInvoices({ customer: slug.value, when: "any-time", limit: INVOICES, offset: invoicesFrom.value }),
);
const year = useLoad(() => getInvoices({ customer: slug.value, limit: 1 }));
// Where they stand, for the Overview's balance and open invoices and the Invoices tab's line of what was billed and
// what is open.
const account = useLoad(() => getAccount(slug.value));
watch(invoicesFrom, () => void invoices.load());

// Their quotes, whenever they are dated, for the tab and its count, with how many were approved and wait on them.
const quotesFrom = ref(0);
const quotes = useLoad(() =>
  getQuotes({ customer: slug.value, when: "any-time", limit: QUOTES, offset: quotesFrom.value }),
);
watch(quotesFrom, () => void quotes.load());
// The latest quote sent that waits on them, for the Overview, read apart, so that paging through the tab leaves it be.
const waiting = useLoad(() => getQuotes({ customer: slug.value, status: "pending", when: "any-time", limit: 1 }));

// Their payments, whenever they came in, for the tab and its count, with this year's figures; and the latest few, for
// the Overview, read apart, so that paging through the tab leaves them be.
const paymentsFrom = ref(0);
const payments = useLoad(() =>
  getPayments({ customer: slug.value, when: "any-time", limit: PAYMENTS, offset: paymentsFrom.value }),
);
const latest = useLoad(() => getPayments({ customer: slug.value, when: "any-time", limit: RECENT_PAYMENTS }));
watch(paymentsFrom, () => void payments.load());
// Their subscriptions, for the tab and its count; and the latest invoices those issued, whenever they are dated, for
// the tab's second card, which are read when the tab is first opened.
const subscriptions = useLoad(() => getSubscriptions({ customer: slug.value, limit: SUBSCRIPTIONS }));
const lately = useLoad(() =>
  getInvoices({ customer: slug.value, made: "subscription", when: "any-time", limit: LATELY }),
);
// The cards and bank accounts they saved, for the Payment methods tab and its count; and their autopay, for the
// Overview, Details and the Payment methods tab.
const kept = useLoad(() => getKept(slug.value));
const autopay = useLoad(() => getAutopay(slug.value));
// The business's own fields on customers, for Details, which shows what the customer holds in each: read once, after
// the customer, as every customer has the same.
const customFields = useLoad(() => getCustomFields());
const ownFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "customer"));
// Their account credit, for the Credit tab, which has no count, and the credit notes issued to them, a page at a time,
// from the first page for each customer.
const credit = useLoad(() => getCredit(slug.value));
const notesFrom = ref(0);
const notes = useLoad(() => getCreditNotes({ customer: slug.value, limit: NOTES, offset: notesFrom.value }));
// Their people, for the People tab, whose count is the customer's own.
const people = useLoad(() => getPeople(slug.value));
// Their projects, for the tab and its count.
const projects = useLoad(() => getCustomerProjects(slug.value));
function pageNotes(to: number): void {
  notesFrom.value = to;
  void notes.load();
}
watch(
  [slug, tab],
  ([now, on], before) => {
    if (now && on === "invoices" && (before?.[0] !== now || year.data.value === null)) {
      void year.load();
    }
    if (now && on === "subscriptions" && (before?.[0] !== now || lately.data.value === null)) {
      void lately.load();
    }
    if (before?.[0] !== now) {
      notesFrom.value = 0;
    }
    if (now && on === "credit") {
      void credit.load();
      void notes.load();
    }
    if (now && on === "people") {
      void people.load();
    }
  },
  { immediate: true },
);

// The customer is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page takes this one's place.
watch(
  slug,
  (now, before) => {
    if (now) {
      void customer.load();
      void account.load();
      void latest.load();
      void waiting.load();
      void subscriptions.load();
      void kept.load();
      void autopay.load();
      void projects.load();
      if (canSeeActivity.value) {
        void activity.load();
      }
      if (before && invoicesFrom.value !== 0) {
        invoicesFrom.value = 0;
      } else {
        void invoices.load();
      }
      if (before && quotesFrom.value !== 0) {
        quotesFrom.value = 0;
      } else {
        void quotes.load();
      }
      if (before && paymentsFrom.value !== 0) {
        paymentsFrom.value = 0;
      } else {
        void payments.load();
      }
    }
  },
  { immediate: true },
);

void customFields.load();

usePageTitle(() => c.value?.name ?? "");

const sub = computed(() => {
  const x = c.value;
  if (!x) {
    return "";
  }
  return [x.contact, x.email, words.place(x), t("customers.since", { date: monthAndYear(x.since) })]
    .filter(Boolean)
    .join(" · ");
});

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const tabs = computed(() => [
  { id: "overview", label: t("customers.overview"), to: { name: "admin-customer", params: { slug: slug.value } } },
  {
    id: "invoices",
    label: t("customers.invoices"),
    to: { name: "admin-customer-invoices", params: { slug: slug.value } },
    count: invoices.data.value?.total,
  },
  {
    id: "quotes",
    label: t("customers.quotes"),
    to: { name: "admin-customer-quotes", params: { slug: slug.value } },
    count: quotes.data.value?.total,
  },
  {
    id: "subscriptions",
    label: t("customers.subscriptions"),
    to: { name: "admin-customer-subscriptions", params: { slug: slug.value } },
    count: subscriptions.data.value?.total,
  },
  {
    id: "payments",
    label: t("customers.payments"),
    to: { name: "admin-customer-payments", params: { slug: slug.value } },
    count: payments.data.value?.total,
  },
  {
    id: "credit",
    label: t("customers.creditTab"),
    to: { name: "admin-customer-credit", params: { slug: slug.value } },
  },
  {
    id: "methods",
    label: t("customers.paymentMethods"),
    to: { name: "admin-customer-methods", params: { slug: slug.value } },
    count: kept.data.value?.saved.length,
  },
  {
    id: "people",
    label: t("customers.peopleTab"),
    to: { name: "admin-customer-people", params: { slug: slug.value } },
    count: c.value?.portal.people,
  },
  {
    id: "projects",
    label: t("customers.projectsTab"),
    to: { name: "admin-customer-projects", params: { slug: slug.value } },
    count: projects.data.value?.items.length,
  },
  { id: "notes", label: t("customers.notes"), to: { name: "admin-customer-notes", params: { slug: slug.value } } },
]);

const restoring = useAction(async () => {
  const restored = await restoreCustomer(slug.value);
  customer.data.value = restored;
  toasts.success(t("customers.restored", { name: restored.name }));
  if (canSeeActivity.value) {
    await activity.load();
  }
});

// Autopay turned off, a support code sent, or autopay turned on with one, is put in the page as the server left it,
// and is on the trail. Off or on, which of their subscriptions charges itself changed, so the Subscriptions tab is read
// again.
function changedAutopay(now: StaffAutopay): void {
  autopay.data.value = now;
  void subscriptions.load();
  noted();
}

// A method removed is read again with what removing it changes: autopay, which waits for another once the one it charged
// is gone, the subscriptions it charged, and the trail.
function removedMethod(): void {
  void kept.load();
  void autopay.load();
  void subscriptions.load();
  noted();
}

// Somebody added, changed, taken off or sent a sign-in link is read again with the customer, whose count of people,
// and of those who can sign in, View as customer goes by; and it is on the trail.
function changedPeople(): void {
  void people.load();
  void customer.load();
  noted();
}

function noted(): void {
  if (canSeeActivity.value) {
    void activity.load();
  }
}
</script>

<template>
  <div v-if="customer.error.value" class="alert alert-danger" role="alert">{{ customer.error.value }}</div>
  <template v-if="c">
    <PageHead :title="c.name" :sub="sub">
      <template #title
        ><OrgTile :name="c.name" /><span>{{ c.name }}</span></template
      >
      <template v-if="canEdit || ((canWrite || canViewAs) && !c.archived_at)" #actions>
        <button
          v-if="canViewAs && !c.archived_at"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="viewing.busy.value"
          @click="viewing.open(c.slug)"
        >
          <i class="bi bi-eye" aria-hidden="true"></i>{{ t("customers.viewAs") }}
        </button>
        <RouterLink
          v-if="canEdit"
          :to="{ name: 'admin-customer-edit', params: { slug: c.slug } }"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("customers.edit") }}
        </RouterLink>
        <RouterLink
          v-if="canWrite && !c.archived_at"
          :to="{ name: 'admin-invoice-new', query: { customer: c.slug } }"
          class="btn btn-primary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.newInvoice") }}
        </RouterLink>
      </template>
    </PageHead>
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('customers.sections')">
        <RouterLink
          v-for="one in tabs"
          :key="one.id"
          :to="one.to"
          class="nav-link"
          :class="{ active: one.id === tab }"
          :aria-current="one.id === tab ? 'page' : undefined"
        >
          {{ one.label }}
          <span v-if="one.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(one.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>

    <div
      v-if="c.archived_at"
      class="alert alert-warning d-flex gap-2 align-items-start mb-4"
      :class="{ 'bc-alert-acts': canEdit }"
      role="status"
    >
      <i class="bi bi-archive flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("customers.archivedOn", { date: shortDay(c.archived_at) }) }}</b>
        {{ t("customers.archivedMore", { name: c.name }) }}
        <div v-if="restoring.error.value" class="text-danger small mt-1">{{ restoring.error.value }}</div>
      </div>
      <div v-if="canEdit" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button
          type="button"
          class="btn btn-sm btn-outline-secondary"
          :disabled="restoring.busy.value"
          @click="restoring.run()"
        >
          {{ t("customers.bringBack") }}
        </button>
      </div>
    </div>

    <template v-if="tab === 'invoices'">
      <div v-if="invoices.error.value" class="alert alert-danger" role="alert">{{ invoices.error.value }}</div>
      <CustomerInvoices
        v-if="invoices.data.value"
        v-model:offset="invoicesFrom"
        :customer="c"
        :page="invoices.data.value"
        :year="year.data.value?.total ?? null"
        :account="account.data.value"
        :limit="INVOICES"
      />
    </template>

    <template v-else-if="tab === 'quotes'">
      <div v-if="quotes.error.value" class="alert alert-danger" role="alert">{{ quotes.error.value }}</div>
      <CustomerQuotes
        v-if="quotes.data.value"
        v-model:offset="quotesFrom"
        :customer="c"
        :page="quotes.data.value"
        :limit="QUOTES"
      />
    </template>

    <template v-else-if="tab === 'subscriptions'">
      <div v-if="subscriptions.error.value" class="alert alert-danger" role="alert">
        {{ subscriptions.error.value }}
      </div>
      <CustomerSubscriptions
        v-if="subscriptions.data.value"
        :customer="c"
        :list="subscriptions.data.value"
        :lately="lately.data.value"
      />
    </template>

    <template v-else-if="tab === 'payments'">
      <div v-if="payments.error.value" class="alert alert-danger" role="alert">{{ payments.error.value }}</div>
      <CustomerPayments
        v-if="payments.data.value"
        v-model:offset="paymentsFrom"
        :customer="c"
        :page="payments.data.value"
        :limit="PAYMENTS"
      />
    </template>

    <template v-else-if="tab === 'credit'">
      <div v-if="credit.error.value" class="alert alert-danger" role="alert">{{ credit.error.value }}</div>
      <div v-if="notes.error.value" class="alert alert-danger" role="alert">{{ notes.error.value }}</div>
      <CustomerCredit
        v-if="credit.data.value && notes.data.value"
        :offset="notesFrom"
        :customer="c"
        :credit="credit.data.value"
        :notes="notes.data.value"
        :limit="NOTES"
        @update:offset="pageNotes"
      />
    </template>

    <template v-else-if="tab === 'methods'">
      <div v-if="kept.error.value" class="alert alert-danger" role="alert">{{ kept.error.value }}</div>
      <div v-if="autopay.error.value" class="alert alert-danger" role="alert">{{ autopay.error.value }}</div>
      <CustomerMethods
        v-if="kept.data.value"
        :customer="c"
        :kept="kept.data.value"
        :autopay="autopay.data.value"
        :removable="canCharge"
        :turn-on="canTurnOn"
        @removed="removedMethod"
        @autopay="changedAutopay"
      />
    </template>

    <template v-else-if="tab === 'people'">
      <div v-if="people.error.value" class="alert alert-danger" role="alert">{{ people.error.value }}</div>
      <CustomerPeople
        v-if="people.data.value"
        :customer="c"
        :people="people.data.value.items"
        :can-edit="canEdit"
        :can-view-as="session.can('customers.view_as')"
        @changed="changedPeople"
      />
    </template>

    <template v-else-if="tab === 'projects'">
      <div v-if="projects.error.value" class="alert alert-danger" role="alert">{{ projects.error.value }}</div>
      <CustomerProjects v-if="projects.data.value" :customer="c" :projects="projects.data.value.items" />
    </template>

    <div v-else-if="onNotes" class="row g-4">
      <div :class="canSeeActivity ? 'col-xl-6' : 'col-xl-8'">
        <CustomerNotes :slug="c.slug" :can-edit="canEdit" @changed="noted" />
      </div>
      <div v-if="canSeeActivity" class="col-xl-6">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.activity") }}</h2>
              <p class="bc-sub">{{ t("customers.activitySub") }}</p>
            </div>
            <div class="bc-acts">
              <RouterLink
                :to="{ name: 'admin-activity', query: { customer: c.slug, when: 'any' } }"
                class="btn btn-sm btn-outline-secondary"
              >
                {{ t("customers.activityEvery") }}
              </RouterLink>
            </div>
          </div>
          <div class="card-body">
            <div v-if="activity.error.value" class="alert alert-danger mb-0" role="alert">
              {{ activity.error.value }}
            </div>
            <CustomerActivity v-else-if="entries.length > 0" :entries="entries" />
            <p v-else-if="activity.data.value" class="small text-body-secondary mb-0">
              {{ t("customers.activityNone") }}
            </p>
          </div>
        </div>
      </div>
    </div>

    <div v-else class="row g-4">
      <div class="col-xl-8 d-grid gap-4 align-content-start">
        <div v-if="account.error.value" class="alert alert-danger mb-0" role="alert">{{ account.error.value }}</div>
        <template v-else-if="account.data.value">
          <CustomerBalance :slug="c.slug" :account="account.data.value" :record="canRecord && !c.archived_at" />
          <CustomerOpenInvoices
            v-if="account.data.value.open.length > 0"
            :slug="c.slug"
            :account="account.data.value"
          />
        </template>
        <div v-if="waiting.error.value" class="alert alert-danger mb-0" role="alert">{{ waiting.error.value }}</div>
        <CustomerWaitingQuote v-else-if="waiting.data.value?.items[0]" :quote="waiting.data.value.items[0]" />
        <div v-if="latest.error.value" class="alert alert-danger mb-0" role="alert">{{ latest.error.value }}</div>
        <CustomerRecentPayments
          v-else-if="latest.data.value && latest.data.value.items.length > 0"
          :slug="c.slug"
          :payments="latest.data.value.items"
        />
      </div>
      <div class="col-xl-4 d-grid gap-4 align-content-start">
        <div v-if="autopay.error.value" class="alert alert-danger mb-0" role="alert">{{ autopay.error.value }}</div>
        <CustomerAutopay
          v-else-if="autopay.data.value && autopay.data.value.status !== 'off'"
          :customer="c"
          :autopay="autopay.data.value"
        />
        <CustomerDetails :customer="c" :can-edit="canEdit" :autopay="autopay.data.value" :fields="ownFields" />
        <div v-if="customFields.error.value" class="alert alert-danger mb-0" role="alert">
          {{ customFields.error.value }}
        </div>
        <div v-if="canSeeActivity" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.activity") }}</h2>
            </div>
            <div class="bc-acts">
              <RouterLink
                :to="{ name: 'admin-customer-notes', params: { slug: c.slug } }"
                class="btn btn-sm btn-outline-secondary"
              >
                {{ t("customers.activityAll") }}
              </RouterLink>
            </div>
          </div>
          <div class="card-body">
            <div v-if="activity.error.value" class="alert alert-danger mb-0" role="alert">
              {{ activity.error.value }}
            </div>
            <CustomerActivity v-else-if="entries.length > 0" :entries="entries" />
            <p v-else-if="activity.data.value" class="small text-body-secondary mb-0">
              {{ t("customers.activityNone") }}
            </p>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
