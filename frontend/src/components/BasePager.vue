<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

// What a list can be of, as the line under it names its rows: pager.of.<what> in the words.
export type PagerWhat =
  | "customers"
  | "quotes"
  | "invoices"
  | "subscriptions"
  | "payments"
  | "declined"
  | "clearing"
  | "refunds"
  | "creditNotes"
  | "products"
  | "projects"
  | "emails"
  | "events"
  | "entries";

// The foot of a list, as the drawing draws it under every list: how many of its rows are shown, of how many and of
// what, "15 of 39 customers", and for a list longer than a page the pages by number, between the arrows to the one
// before and the one after. A list that fits one page has the line alone, and an empty list, which says so in its
// own words, nothing at all. offset is the first row shown, counted from 0 (v-model:offset); a page holds limit rows.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ total: number; limit: number; what: PagerWhat }>();
const { t, locale } = useI18n();

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const last = computed(() => Math.min(offset.value + props.limit, props.total));
// The words agree with how many there are in all: "1 of 1 customer", "15 of 39 customers".
const shown = computed(() =>
  t(
    `pager.of.${props.what}`,
    { shown: count(Math.max(0, last.value - offset.value)), total: count(props.total) },
    props.total,
  ),
);

const pages = computed(() => Math.ceil(props.total / props.limit));
const current = computed(() => Math.floor(offset.value / props.limit) + 1);
// The pages offered by number. Up to seven are all offered; beyond that, seven places at the most, so that the row
// keeps its width from page to page and fits a phone: the first and the last always, the one shown with those either
// side of it, and a gap (null) where pages are left out. Near either end the five pages there are offered, so that
// a gap never stands for a single page.
const numbers = computed<(number | null)[]>(() => {
  const n = pages.value;
  const c = current.value;
  const run = (from: number, to: number): number[] => Array.from({ length: to - from + 1 }, (_, i) => from + i);
  if (n <= 7) {
    return run(1, n);
  }
  if (c <= 4) {
    return [...run(1, 5), null, n];
  }
  if (c >= n - 3) {
    return [1, null, ...run(n - 4, n)];
  }
  return [1, null, c - 1, c, c + 1, null, n];
});
const go = (page: number) => {
  offset.value = (page - 1) * props.limit;
};
</script>

<template>
  <div
    v-if="total > 0"
    class="d-flex flex-wrap align-items-center justify-content-between gap-2 px-3 py-2 border-top small text-body-secondary"
  >
    <span>{{ shown }}</span>
    <nav v-if="pages > 1" :aria-label="t('pager.pages')">
      <ul class="pagination pagination-sm mb-0">
        <li class="page-item" :class="{ disabled: offset === 0 }">
          <button
            type="button"
            class="page-link"
            :disabled="offset === 0"
            :aria-label="t('pager.previous')"
            @click="offset = Math.max(0, offset - limit)"
          >
            <i class="bi bi-chevron-left" aria-hidden="true"></i>
          </button>
        </li>
        <template v-for="(page, i) in numbers" :key="page ?? `gap${i}`">
          <li v-if="page === null" class="page-item disabled">
            <span class="page-link">{{ t("pager.gap") }}</span>
          </li>
          <li v-else class="page-item" :class="{ active: page === current }">
            <button
              type="button"
              class="page-link"
              :aria-current="page === current ? 'page' : undefined"
              @click="go(page)"
            >
              {{ count(page) }}
            </button>
          </li>
        </template>
        <li class="page-item" :class="{ disabled: last >= total }">
          <button
            type="button"
            class="page-link"
            :disabled="last >= total"
            :aria-label="t('pager.next')"
            @click="offset = offset + limit"
          >
            <i class="bi bi-chevron-right" aria-hidden="true"></i>
          </button>
        </li>
      </ul>
    </nav>
  </div>
</template>
