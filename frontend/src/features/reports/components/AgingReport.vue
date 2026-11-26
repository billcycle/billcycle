<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import KpiTile from "@/components/KpiTile.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import type { StatementsSent } from "@/features/customers/api";
import SendStatementsModal from "@/features/customers/components/SendStatementsModal.vue";
import type { Aging } from "@/features/reports/api";
import { AGES, AGE_COLOURS } from "@/features/reports/ages";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useAdminSessionStore } from "@/stores/adminSession";

// Aging, as drawn: what is owed today by how late it is, by admin's home's spans, so that its totals are home's. The
// figures: in all, overdue (in red while anything is), not yet due, and the invoice overdue the longest. Then the spans
// as home's stacked bar and as a table with each one's share; the invoices overdue, the longest first, each opening its
// invoice; and every customer who owes anything in the same spans, the most overdue first, each opening the customer.
// Send statements over the customers, where the drawing has Statement, opens a window that emails each of those chosen
// their own, for the roles that send invoices.
// A due day is written as the drawing writes a short day, with its year when it is not this year's, so that an invoice
// overdue since last year does not read as due this year.
const props = defineProps<{ report: Aging }>();
const { t } = useI18n();
const words = useReportWords();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = usePageToasts();

const say = (minor: number): string => words.amount(minor, props.report.currency);
const oldest = computed(() => props.report.late[0] ?? null);

const tiles = computed(() => {
  const r = props.report;
  const o = oldest.value;
  return [
    {
      label: t("reports.aging.outstanding"),
      value: say(r.outstanding.amount),
      sub: t("reports.openInvoices", { n: words.count(r.outstanding.count) }, r.outstanding.count),
      icon: "receipt",
      to: { name: "admin-invoices" },
    },
    {
      label: t("reports.aging.overdue"),
      value: say(r.overdue.amount),
      sub: t("reports.invoices", { n: words.count(r.overdue.count) }, r.overdue.count),
      icon: "exclamation-octagon",
      tone: r.overdue.count > 0 ? ("danger" as const) : ("" as const),
      to: { name: "admin-invoices", query: { status: "overdue" } },
    },
    {
      label: t("reports.ages.notDue"),
      value: say(r.spans[0]?.amount ?? 0),
      sub: t("reports.invoices", { n: words.count(r.spans[0]?.count ?? 0) }, r.spans[0]?.count ?? 0),
    },
    o
      ? {
          label: t("reports.aging.oldest"),
          value: t("reports.days", { n: words.count(o.days) }, o.days),
          sub: t("reports.aging.oldestSub", { number: o.number, customer: o.customer }),
          to: { name: "admin-invoice", params: { number: o.number } },
        }
      : { label: t("reports.aging.oldest"), value: t("reports.none"), sub: t("reports.aging.nothingOverdue") },
  ];
});

const ages = computed(() =>
  props.report.spans.map((s, i) => ({
    key: AGES[i]!,
    label: t(`reports.ages.${AGES[i]}`),
    short: t(`reports.agesShort.${AGES[i]}`),
    colour: AGE_COLOURS[i]!,
    ...s,
  })),
);

const invoice = (number: string): RouteLocationRaw => ({ name: "admin-invoice", params: { number } });
const customer = (slug: string): RouteLocationRaw => ({ name: "admin-customer", params: { slug } });

// A click anywhere on a row opens what it counts, but a click on the link in it is the link's own.
function open(to: RouteLocationRaw, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(to);
  }
}

// Statements sent change nothing on the report, so the page only says what they came to.
const sending = ref(false);
function sent(came: StatementsSent): void {
  toasts.success(
    t("customers.statementsAtOnce.sent", { n: words.count(came.sent) }, came.sent),
    came.today ? t("customers.statementsAtOnce.passedOver", { n: words.count(came.today) }) : undefined,
  );
}
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-5">
      <div class="card" data-test="by-age">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.aging.byAge") }}</h2>
            <p class="bc-sub">
              {{
                t("reports.aging.byAgeSub", {
                  amount: say(report.outstanding.amount),
                  invoices: t(
                    "reports.openInvoices",
                    { n: words.count(report.outstanding.count) },
                    report.outstanding.count,
                  ),
                })
              }}
            </p>
          </div>
        </div>
        <div class="card-body">
          <div class="bc-stackbar mb-3" role="img" :aria-label="t('reports.aging.byAgeLabel')">
            <template v-for="age in ages" :key="age.key">
              <span
                v-if="age.amount > 0"
                :style="{ flex: `${age.amount} 1 0`, '--c': age.colour }"
                :title="t('reports.aging.ageTitle', { age: age.label, amount: say(age.amount) })"
              ></span>
            </template>
          </div>
          <div class="table-responsive">
            <table class="table align-middle mb-0 table-sm">
              <thead>
                <tr>
                  <th scope="col">{{ t("reports.aging.age") }}</th>
                  <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.invoicesHead") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.amount") }}</th>
                  <th scope="col" class="bc-money">{{ t("reports.share") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="age in ages" :key="age.key">
                  <td>
                    <span class="d-inline-flex align-items-center gap-2 text-nowrap"
                      ><i class="bc-dot" :style="{ '--bc-tone': age.colour }"></i>{{ age.label }}</span
                    >
                  </td>
                  <td class="bc-money d-none d-sm-table-cell">{{ words.count(age.count) }}</td>
                  <td class="bc-money">{{ say(age.amount) }}</td>
                  <td class="bc-money">{{ words.share(age.amount, report.outstanding.amount) }}</td>
                </tr>
              </tbody>
              <tfoot>
                <tr class="fw-semibold">
                  <td>{{ t("reports.total") }}</td>
                  <td class="bc-money d-none d-sm-table-cell">{{ words.count(report.outstanding.count) }}</td>
                  <td class="bc-money">{{ say(report.outstanding.amount) }}</td>
                  <td class="bc-money">
                    {{ words.share(report.outstanding.amount, report.outstanding.amount) }}
                  </td>
                </tr>
              </tfoot>
            </table>
          </div>
        </div>
      </div>
    </div>
    <div class="col-xl-7">
      <div class="card" data-test="overdue">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.aging.overdueFirst") }}</h2>
            <p class="bc-sub">
              {{
                t("reports.aging.overdueSub", {
                  invoices: t("reports.invoices", { n: words.count(report.overdue.count) }, report.overdue.count),
                })
              }}
            </p>
          </div>
          <div class="bc-acts">
            <RouterLink
              :to="{ name: 'admin-invoices', query: { status: 'overdue' } }"
              class="btn btn-outline-secondary btn-sm"
            >
              {{ t("reports.aging.overdueInvoices") }}
            </RouterLink>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.aging.invoice") }}</th>
                <th scope="col" class="d-none d-md-table-cell">{{ t("reports.customer") }}</th>
                <th scope="col">{{ t("reports.aging.due") }}</th>
                <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("reports.aging.daysLate") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.aging.balance") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.late.length === 0">
                <td colspan="5" class="text-body-secondary">{{ t("reports.aging.noneOverdue") }}</td>
              </tr>
              <tr v-for="i in report.late" :key="i.number" @click="open(invoice(i.number), $event)">
                <td>
                  <RouterLink :to="invoice(i.number)" class="fw-semibold text-reset text-decoration-none"
                    ><span class="text-nowrap">{{ i.number }}</span></RouterLink
                  ><span v-if="i.title" class="bc-cell-sub">{{ i.title }}</span>
                </td>
                <td class="d-none d-md-table-cell">{{ i.customer }}</td>
                <td>
                  <span class="bc-num text-nowrap">{{ words.day(i.due_on, report.today) }}</span>
                </td>
                <td class="bc-money d-none d-sm-table-cell">
                  <span class="text-danger">{{ words.count(i.days) }}</span>
                </td>
                <td class="bc-money">{{ say(i.balance) }}</td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td>{{ t("reports.total") }}</td>
                <td class="d-none d-md-table-cell"></td>
                <td></td>
                <td class="bc-money d-none d-sm-table-cell"></td>
                <td class="bc-money">{{ say(report.overdue.amount) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </div>
    <div class="col-12">
      <div class="card" data-test="by-customer">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.aging.byCustomer") }}</h2>
            <p class="bc-sub">
              {{
                t("reports.aging.byCustomerSub", {
                  customers: t(
                    "reports.customers",
                    { n: words.count(report.customers.length) },
                    report.customers.length,
                  ),
                })
              }}
            </p>
          </div>
          <div v-if="report.customers.length > 0 && session.can('invoices.send')" class="bc-acts">
            <button
              type="button"
              class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
              @click="sending = true"
            >
              <i class="bi bi-file-earmark-text" aria-hidden="true"></i>{{ t("customers.statementsAtOnce.button") }}
            </button>
            <SendStatementsModal v-model:open="sending" :currency="report.currency" @sent="sent" />
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.customer") }}</th>
                <th v-for="age in ages" :key="age.key" scope="col" class="bc-money d-none d-md-table-cell">
                  {{ age.short }}
                </th>
                <th scope="col" class="bc-money d-md-none">{{ t("reports.aging.overdue") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.total") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.customers.length === 0">
                <td colspan="8" class="text-body-secondary">{{ t("reports.aging.noneOwed") }}</td>
              </tr>
              <tr v-for="c in report.customers" :key="c.slug" @click="open(customer(c.slug), $event)">
                <td>
                  <RouterLink :to="customer(c.slug)" class="text-reset text-decoration-none">{{ c.name }}</RouterLink>
                </td>
                <td v-for="(v, i) in c.spans" :key="i" class="bc-money d-none d-md-table-cell">
                  <template v-if="v">{{ say(v) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money d-md-none">
                  <template v-if="c.overdue">{{ say(c.overdue) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money">
                  <b>{{ say(c.total) }}</b>
                </td>
              </tr>
            </tbody>
            <tfoot>
              <tr class="fw-semibold">
                <td>{{ t("reports.total") }}</td>
                <td v-for="age in ages" :key="age.key" class="bc-money d-none d-md-table-cell">
                  {{ say(age.amount) }}
                </td>
                <td class="bc-money d-md-none">{{ say(report.overdue.amount) }}</td>
                <td class="bc-money">{{ say(report.outstanding.amount) }}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      </div>
    </div>
  </div>
</template>
