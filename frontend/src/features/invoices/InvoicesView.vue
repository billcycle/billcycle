<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import { errorMessage } from "@/api/http";
import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  getInvoices,
  invoicePDFs,
  periods,
  remindChosen,
  remindOverdue,
  type Listed,
  type Standing,
  type When,
} from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import RecordPaymentsModal, { type Chosen } from "@/features/invoices/components/RecordPaymentsModal.vue";
import { useInvoiceCsv } from "@/features/invoices/composables/useInvoiceCsv";
import { useReminded } from "@/features/invoices/composables/useReminded";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import { csv, download } from "@/utils/csv";
import { everyPage } from "@/utils/everyPage";
import { money } from "@/utils/money";

// Invoices: every invoice, the latest dated first, a page at a time. All is every one, those sent before the drafts;
// Drafts, those not sent yet; Due, those sent and not yet due, part paid or not; Overdue, those past their due day, the
// longest overdue first; Paid, those paid in full; Void, those voided. A search finds words in the number, what it is
// for or the customer's name, or an invoice by its total typed as an amount; Customer narrows the list to one
// customer's, and When to the invoices dated in a period, this year until another is chosen. Each tab's count is how
// many it would list with the same search, customer and period; the line under the title counts the year's, whatever
// the filters, and says what every open invoice comes to, in each currency it is owed in, the business's first. The tab
// and the filters are in the address (?status=overdue&customer=kestrel-law&when=last-year&q=redesign), so that coming
// back from an invoice finds the list as it was left.
//
// With no invoice yet, the page says how to begin rather than show an empty list: no customer has an invoice, which
// the Customer filter's choices say whatever the filters. It offers New invoice to the roles that write invoices, New
// subscription to those that send them, which a subscription does, and the import from another system to those who may
// import (Admins), whose sentence alone says what an import brings. The drawing's More filters waits for what it names.
//
// Export gives the list as it stands, its tab, search, customer and period, every page of it, as a CSV of the list's
// columns, read a few hundred at a time. Like New invoice, it waits for the first.
//
// Over the Overdue tab, while anything is, the drawing's notice says what is overdue across every invoice, whatever the
// filters, in each currency it is owed in, and when reminders go out on their own, as Settings › Late fees sets them,
// with Change the rules for a role that may read Settings. Remind all now, for a role that may send invoices, sends each
// overdue invoice a reminder there and then, passing over, as the daily reminders do, those left out and those
// reminded today, and says so. While Settings › Late fees adds them, the notice also says, as drawn, how long after the
// due date the first late fee is added.
//
// Rows chosen by their boxes bring the drawing's bar over the list: how many are chosen; Send reminders, for a role that
// may send invoices, which sends those owed the reminder that fits the day, passing over, as the daily reminders do,
// those left out and those reminded today, and says so (it waits until one owed is chosen); Download PDFs, which saves
// the PDFs of those sent in one zip (a draft has none, so it waits until one sent is chosen); Record payments, for a
// role that may record payments, which waits until one chosen can be paid something; and Clear. What is chosen is of
// the page listed, and goes with it.
//
// Record payments records what those owed come to, each paid in full, passing over a draft, a void or a paid one beside
// them, and one a bank payment clearing brings all it owes, and says so as Send reminders does. A payment is one
// customer's, in one currency: when those owed are all one customer's in one currency, it opens Record a payment with
// that customer chosen and only those invoices ticked, each filled to what is left to pay of it, with a notice saying
// what it passed over; when they are more, the window for several customers (RecordPaymentsModal), which records one
// payment for each and says what came of each, after which the list is read again.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();

const LIMIT = 50;
const TABS: Standing[] = ["draft", "due", "overdue", "paid", "void"];
// The tab the address names, or "" for All.
const status = computed<Standing | "">(() =>
  TABS.includes(route.query.status as Standing) ? (route.query.status as Standing) : "",
);
const customer = computed(() => (typeof route.query.customer === "string" ? route.query.customer : ""));
const when = computed<When>(() =>
  periods.includes(route.query.when as When) ? (route.query.when as When) : "this-year",
);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const canWrite = computed(() => session.can("documents.write"));
const canSend = computed(() => session.can("invoices.send"));
const canImport = computed(() => session.can("settings.server"));
const canSettings = computed(() => session.can("settings.read"));
const canRecord = computed(() => session.can("payments.record"));

// The words typed go into the address a moment after typing stops, rather than at every key, and the list follows the
// address.
const words = ref(searched.value);
let typing: ReturnType<typeof setTimeout> | undefined;
watch(words, (typed) => {
  clearTimeout(typing);
  typing = setTimeout(() => changeQuery({ q: typed.trim() || undefined }), 250);
});
onBeforeUnmount(() => clearTimeout(typing));
// Back to an address with other words in it puts them in the box.
watch(searched, (q) => {
  if (q !== words.value.trim()) {
    words.value = q;
  }
});

function changeQuery(change: Record<string, string | undefined>): void {
  const query: LocationQuery = { ...route.query };
  for (const [key, value] of Object.entries(change)) {
    if (value === undefined) {
      delete query[key];
    } else {
      query[key] = value;
    }
  }
  void router.replace({ query });
}

const offset = ref(0);
const list = useLoad(() =>
  getInvoices({
    status: status.value || undefined,
    customer: customer.value || undefined,
    q: searched.value,
    when: when.value === "this-year" ? undefined : when.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
const chosen = ref<number[]>([]);
watch(page, () => {
  chosen.value = [];
});
// The numbers of the chosen invoices that have been sent, whose PDFs Download PDFs saves.
const numbers = computed(() =>
  (page.value?.items ?? []).filter((inv) => chosen.value.includes(inv.id) && inv.number).map((inv) => inv.number),
);
// The chosen invoices that are owed, which Send reminders reminds: a draft or a void invoice beside them is left out
// here, rather than said to be passed over.
const owed = computed(() =>
  (page.value?.items ?? [])
    .filter((inv) => chosen.value.includes(inv.id) && (inv.status === "due" || inv.status === "overdue"))
    .map((inv) => inv.id),
);
const toasts = usePageToasts();
const told = useReminded();
// reminding is which of the two is sending reminders: those chosen, or every one overdue.
const reminding = ref<"" | "chosen" | "overdue">("");
async function sendReminders(which: "chosen" | "overdue"): Promise<void> {
  reminding.value = which;
  try {
    told(await (which === "chosen" ? remindChosen(owed.value) : remindOverdue()));
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    reminding.value = "";
  }
}

// ---- Record payments
// An invoice owed can be paid what a bank payment clearing does not bring it already: one clearing all it owes can be
// paid nothing more until the bank answers, as Record a payment does not list it.
const payableNow = (inv: Listed): boolean =>
  (inv.status === "due" || inv.status === "overdue") && inv.balance > inv.clearing;
const payable = computed(() =>
  (page.value?.items ?? []).filter((inv) => chosen.value.includes(inv.id) && payableNow(inv)),
);
// What Record payments passes over of those chosen, by why: "1 draft", "2 paid".
function passedOver(items: Listed[]): string[] {
  const of = (st: Standing): number => items.filter((inv) => inv.status === st).length;
  const clearing = items.filter((inv) => (inv.status === "due" || inv.status === "overdue") && !payableNow(inv)).length;
  const why: [number, string][] = [
    [of("draft"), "drafts"],
    [of("void"), "void"],
    [of("paid"), "paid"],
    [clearing, "clearing"],
  ];
  return why.filter(([n]) => n > 0).map(([n, key]) => t(`invoices.recordPassed.${key}`, { n: count(n) }, n));
}
// The window's payments, as Record payments last opened it: the list read again behind it leaves them as they were.
const several = ref<{ payments: Chosen[]; passedOver: string[] }>({ payments: [], passedOver: [] });
const recordingSeveral = ref(false);
function recordPayments(): void {
  const payments: Chosen[] = [];
  for (const inv of payable.value) {
    const one = payments.find((p) => p.customer.slug === inv.customer.slug && p.currency === inv.currency);
    if (one) {
      one.numbers.push(inv.number);
    } else {
      payments.push({ customer: inv.customer, currency: inv.currency, numbers: [inv.number] });
    }
  }
  const passed = passedOver((page.value?.items ?? []).filter((inv) => chosen.value.includes(inv.id)));
  if (payments.length > 1) {
    several.value = { payments, passedOver: passed };
    recordingSeveral.value = true;
    return;
  }
  if (passed.length) {
    toasts.success(t("invoices.recordPassed.passedOver", { list: and(passed) }));
  }
  // The button waits until one chosen can be paid, so there is one payment here.
  const [one] = payments;
  void router.push({ name: "admin-payment-new", query: { customer: one!.customer.slug, invoice: one!.numbers } });
}
// Once the window has recorded, the list, and what is overdue, are read again.
function recordedSeveral(): void {
  void list.load();
  void overdue.load();
}

// ---- the Overdue tab's notice, of every invoice overdue whatever the filters, read afresh as the tab is shown.
const overdue = useOverdueStore();
watch(
  status,
  (now) => {
    if (now === "overdue") {
      void overdue.load();
    }
  },
  { immediate: true },
);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const overdueTitle = computed(() => {
  const n = overdue.count;
  const total = and(overdue.totals.map((o) => money(o.total, o.currency, locale.value)));
  const key = overdue.totals.length > 1 ? "invoices.overdueNotice.titleSeveral" : "invoices.overdueNotice.title";
  return t(key, { total, n: count(n) }, n);
});
// The days after the due date reminders go, as the source lines of Settings › Late fees say them: a day after is "1
// day after", and any other list is days; and, while late fees are added, the day after it the first comes, as drawn.
const dayList = useDayList();
const remindersLine = computed(() => {
  const days = overdue.remindAfter;
  const fees = overdue.feesAfter;
  const after = fees === null ? "" : t("invoices.overdueNotice.days", { n: count(fees) }, fees);
  if (days.length === 0) {
    return fees === null
      ? t("invoices.overdueNotice.noReminders")
      : t("invoices.overdueNotice.noRemindersFees", { after });
  }
  const one = days.length === 1 && days[0] === 1;
  const key = fees === null ? "invoices.overdueNotice.reminders" : "invoices.overdueNotice.remindersFees";
  return t(key, { list: dayList(days.map(count)), after }, one ? 1 : 2);
});
// A new tab, search, customer or period starts at the first page, which is read once, whether or not the page changed.
watch([status, customer, when, searched], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const nobody = computed(() => page.value !== null && page.value.customers.length === 0);

// The list as it stands, every page of it, as a CSV. An invoice made while it reads moves the rest a place along, so
// one can be read twice: each is kept once.
const files = useInvoiceCsv();
const exporting = useAction(async () => {
  const listed = await everyPage(
    (limit, at) =>
      getInvoices({
        status: status.value || undefined,
        customer: customer.value || undefined,
        q: searched.value,
        when: when.value === "this-year" ? undefined : when.value,
        limit,
        offset: at,
      }),
    (inv) => inv.id,
  );
  download(files.file(), csv(files.rows(listed)));
});
const sub = computed(() => {
  const p = page.value;
  if (!p || nobody.value) {
    return "";
  }
  const year = t("invoices.count", { n: count(p.counts.this_year) }, p.counts.this_year);
  const owed = p.outstanding.map((o) => money(o.total, o.currency, locale.value)).join(" + ");
  return `${year} · ${owed ? t("invoices.outstanding", { amount: owed }) : t("invoices.nothingOutstanding")}`;
});

const tabs = computed(() => {
  const counts = page.value?.counts;
  const keep = { ...route.query };
  delete keep.status;
  return [
    { id: "", label: t("invoices.all"), count: counts?.all, query: keep },
    { id: "draft", label: t("invoices.drafts"), count: counts?.draft, query: { ...keep, status: "draft" } },
    { id: "due", label: t("invoices.dueTab"), count: counts?.due, query: { ...keep, status: "due" } },
    { id: "overdue", label: t("invoices.overdueTab"), count: counts?.overdue, query: { ...keep, status: "overdue" } },
    { id: "paid", label: t("invoices.paidTab"), count: counts?.paid, query: { ...keep, status: "paid" } },
    { id: "void", label: t("invoices.voidTab"), count: counts?.void, query: { ...keep, status: "void" } },
  ];
});

// The customers the filter offers, with the one in the address among them even when it has no invoices, so that the
// filter still says whose list it is.
const customers = computed(() => {
  const offered = page.value?.customers ?? [];
  if (customer.value && !offered.some((c) => c.slug === customer.value)) {
    return [...offered, { slug: customer.value, name: customer.value }];
  }
  return offered;
});

const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  return t("invoices.matched", { n: count(p.total), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('invoices.title')" :sub="sub">
    <template v-if="!nobody" #actions>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="exporting.busy.value"
        @click="exporting.run()"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("invoices.export") }}
      </button>
      <RouterLink
        v-if="canWrite"
        :to="{ name: 'admin-invoice-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("invoices.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>
  <div v-if="exporting.error.value" class="alert alert-danger" role="alert">{{ exporting.error.value }}</div>

  <div v-if="nobody" class="card">
    <div class="card-body">
      <EmptyState :title="t('invoices.none')">
        {{ canImport ? t("invoices.noneImport") : t("invoices.noneMore") }}
        <template v-if="canWrite || canSend || canImport" #actions>
          <RouterLink
            v-if="canWrite"
            :to="{ name: 'admin-invoice-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("invoices.new") }}
          </RouterLink>
          <RouterLink v-if="canSend" :to="{ name: 'admin-subscription-new' }" class="btn btn-outline-secondary">
            {{ t("invoices.newSubscription") }}
          </RouterLink>
          <RouterLink v-if="canImport" :to="{ name: 'admin-settings-data-import' }" class="btn btn-outline-secondary">
            {{ t("invoices.importElsewhere") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else>
    <div class="border-bottom mb-4">
      <nav class="nav nav-underline bc-tabs" :aria-label="t('invoices.tabs')">
        <RouterLink
          v-for="tab in tabs"
          :key="tab.label"
          :to="{ query: tab.query }"
          class="nav-link"
          :class="{ active: tab.id === status }"
          :aria-current="tab.id === status ? 'page' : undefined"
        >
          {{ tab.label }}
          <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
            count(tab.count)
          }}</span>
        </RouterLink>
      </nav>
    </div>
    <div
      v-if="status === 'overdue' && overdue.count > 0"
      class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-3"
      role="status"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ overdueTitle }}</b> {{ remindersLine }}
        <template v-if="canSettings">
          <RouterLink :to="{ name: 'admin-settings-late-fees' }">{{ t("invoices.overdueNotice.rules") }}</RouterLink>.
        </template>
      </div>
      <div v-if="canSend" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button
          type="button"
          class="btn btn-sm btn-outline-secondary"
          :disabled="reminding !== ''"
          @click="sendReminders('overdue')"
        >
          {{ t("invoices.overdueNotice.remindAll") }}
        </button>
      </div>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="words"
            type="search"
            class="form-control"
            :placeholder="t('invoices.find')"
            :aria-label="t('invoices.find')"
          />
        </div>
      </div>
      <select
        :value="customer"
        class="form-select"
        :aria-label="t('invoices.customer')"
        @change="changeQuery({ customer: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("invoices.allCustomers") }}</option>
        <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
      </select>
      <select
        :value="when"
        class="form-select"
        :aria-label="t('invoices.when')"
        @change="
          changeQuery({
            when:
              ($event.target as HTMLSelectElement).value === 'this-year'
                ? undefined
                : ($event.target as HTMLSelectElement).value,
          })
        "
      >
        <option v-for="p in periods" :key="p" :value="p">{{ t(`invoices.periods.${p}`) }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <div
        v-if="chosen.length"
        class="d-flex flex-wrap align-items-center gap-2 px-3 py-2 border-bottom bg-primary-subtle"
        role="region"
        :aria-label="t('invoices.chosen', { n: count(chosen.length) })"
      >
        <b class="me-2">{{ t("invoices.chosen", { n: count(chosen.length) }) }}</b>
        <button
          v-if="canSend"
          type="button"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="!owed.length || reminding !== ''"
          @click="sendReminders('chosen')"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("invoices.remindChosen") }}
        </button>
        <a
          :href="numbers.length ? invoicePDFs(numbers) : undefined"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          :class="{ disabled: !numbers.length }"
          :aria-disabled="!numbers.length"
        >
          <i class="bi bi-download" aria-hidden="true"></i>{{ t("invoices.downloadPDFs") }}
        </a>
        <button
          v-if="canRecord"
          type="button"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="!payable.length"
          @click="recordPayments"
        >
          <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("invoices.recordChosen") }}
        </button>
        <span class="ms-auto">
          <button type="button" class="btn btn-sm btn-link" @click="chosen = []">{{ t("invoices.clear") }}</button>
        </span>
      </div>
      <InvoiceTable
        v-model:chosen="chosen"
        choosing
        :invoices="page.items"
        :empty="t('invoices.noMatch')"
        :today="page.today"
      />
      <BasePager
        v-if="page.total > LIMIT || !matched"
        v-model:offset="offset"
        :total="page.total"
        :limit="LIMIT"
        what="invoices"
      />
      <div v-else class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
  <RecordPaymentsModal
    v-if="canRecord"
    v-model:open="recordingSeveral"
    :payments="several.payments"
    :passed-over="several.passedOver"
    @done="recordedSeveral"
  />
</template>
