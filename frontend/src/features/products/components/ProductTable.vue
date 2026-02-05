<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import type { Kind, Product } from "@/features/products/api";
import { money } from "@/utils/money";

// The price list: each product's name with its SKU under it, its kind, whether it is taxed, and what one unit costs,
// per its unit. A phone leaves off the kind, and a tablet the tax, as the drawing has it. Each row opens the product in
// its window over the list, keeping the list's filters in the address; its name is the link to it, for the keyboard.
// The row of the product open in the window is marked (picked). A list with none in it says why (empty).
defineProps<{ products: Product[]; picked: string; empty: string }>();
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();

// The icon beside each kind, as the drawing gives it.
const ICONS: Record<Kind, string> = {
  recurring: "arrow-repeat",
  time: "stopwatch",
  product: "box-seam",
  service: "tools",
};

const opening = (p: Product): RouteLocationRaw => ({
  name: "admin-product",
  params: { slug: p.slug },
  query: route.query,
});

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(p: Product, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(p));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("products.product") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("products.kind") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("products.tax") }}</th>
          <th scope="col" class="bc-money">{{ t("products.price") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in products" :key="p.slug" :class="{ 'bc-picked': p.slug === picked }" @click="open(p, $event)">
          <td>
            <RouterLink :to="opening(p)" class="fw-semibold text-reset text-decoration-none">{{ p.name }}</RouterLink>
            <span v-if="p.sku || p.archived_at" class="bc-cell-sub">
              <span v-if="p.sku" class="bc-mono">{{ p.sku }}</span>
              <template v-if="p.sku && p.archived_at"> · </template>
              <template v-if="p.archived_at">{{ t("products.archived") }}</template>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <BaseChip :icon="ICONS[p.kind]">{{ t(`products.kinds.${p.kind}`) }}</BaseChip>
          </td>
          <td class="d-none d-lg-table-cell">
            <template v-if="p.taxable">{{ t("products.taxable") }}</template>
            <span v-else class="text-body-secondary">{{ t("products.notTaxable") }}</span>
          </td>
          <td class="bc-money">
            {{ money(p.price, p.currency, locale)
            }}<span v-if="p.unit" class="bc-cell-sub">{{ t("products.per", { unit: p.unit }) }}</span>
          </td>
        </tr>
        <tr v-if="products.length === 0">
          <td colspan="4" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
