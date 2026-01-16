<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

// The foot of a list too long for one page: which of its rows are shown, of how many, and the pages before and after.
// offset is the first row shown, counted from 0 (v-model:offset); a page holds limit rows.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ total: number; limit: number }>();
const { t, locale } = useI18n();

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const last = computed(() => Math.min(offset.value + props.limit, props.total));
const shown = computed(() =>
  t("pager.shown", {
    from: count(props.total === 0 ? 0 : offset.value + 1),
    to: count(last.value),
    total: count(props.total),
  }),
);
</script>

<template>
  <div
    class="d-flex flex-wrap align-items-center justify-content-between gap-2 px-3 py-2 border-top small text-body-secondary"
  >
    <span>{{ shown }}</span>
    <nav :aria-label="t('pager.pages')">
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
