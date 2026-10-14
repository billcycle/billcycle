<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { getProduct, getProducts, kinds, type Kind, type Opened, type Product } from "@/features/products/api";
import ProductModal from "@/features/products/components/ProductModal.vue";
import ProductTable from "@/features/products/components/ProductTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

// Products: the price list, by name, a page at a time, which invoice lines are filled in from. A search finds words in
// the name or the SKU, Kind narrows it to one kind, and Show archived lists the archived with the rest. The filters
// are in the address (?q=care&kind=recurring&archived=1), so that a product opened and closed again finds the list as
// it was left.
//
// A product opens in a window over the list, at an address of its own (/products/web-care), so that it can be linked
// to, as Activity does; a new one at /products/new, which is why no product's slug is ever "new". Closing the window
// goes back to the list's address. A product nobody has is the not-found page, at the address asked for.
//
// Import CSV, beside New product as drawn, opens the import of a CSV file under Settings › Import & export with products
// chosen, for those who may import (Admins), and goes beside New product where there are none yet.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();

const LIMIT = 50;
const canEdit = computed(() => session.can("products.edit"));
const importer = computed(() => session.can("settings.server"));
const importCsv = { name: "admin-settings-data-csv", query: { holds: "products" } };
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const kind = computed<Kind | "">(() => (kinds.includes(route.query.kind as Kind) ? (route.query.kind as Kind) : ""));
const archived = computed(() => route.query.archived === "1");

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
  getProducts({
    q: searched.value,
    kind: kind.value || undefined,
    archived: archived.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// New filters start at the first page, which is read once, whether or not the page changed.
watch([searched, kind, archived], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
const sub = computed(() => {
  const all = page.value?.counts.all;
  return all ? t("products.count", { n: count(all) }, all) : "";
});
// With nothing added yet, the page says how to begin rather than show an empty list.
const nothing = computed(() => page.value !== null && page.value.counts.all + page.value.counts.archived === 0);
const empty = computed(() => (searched.value ? t("products.noMatch", { q: searched.value }) : t("products.noneHere")));
const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  const all = archived.value ? p.counts.all + p.counts.archived : p.counts.all;
  return t("products.matched", { n: count(p.total), total: count(all), q: searched.value }, p.total);
});

// ---- the window
const adding = computed(() => route.name === "admin-product-new");
const slug = computed(() => (route.name === "admin-product" ? String(route.params.slug ?? "") : ""));
// shown is the product in the window, or null for a new one; it stays while the window closes, so that what the window
// shows does not change as it goes.
const shown = ref<Opened | null>(null);
const windowOpen = ref(false);
const openError = ref("");
let reading = 0;

// The window follows the address. A new product's opens it at once. A product's is read first, each time the address
// names it, so that the window shows it as it is kept: from the list, the window opens once it has been read, and from
// another product's window, as the way to a product with the name typed leads, the window stays open while it is read.
// The list's address closes it. A product nobody has is the not-found page, put in this one's place.
watch(
  () => [route.name, slug.value] as const,
  async ([name, now]) => {
    const mine = ++reading;
    openError.value = "";
    if (name === "admin-product-new") {
      shown.value = null;
      windowOpen.value = true;
      return;
    }
    if (!now) {
      windowOpen.value = false;
      return;
    }
    try {
      const got = await getProduct(now);
      if (mine === reading) {
        shown.value = got;
        windowOpen.value = true;
      }
    } catch (e) {
      if (mine !== reading) {
        return;
      }
      if (!isRefusal(e, "not_found")) {
        openError.value = errorMessage(e);
        windowOpen.value = false;
        return;
      }
      await router.replace({
        name: "admin-not-found",
        params: { pathMatch: route.path.slice(1).split("/") },
        query: route.query,
        hash: route.hash,
      });
    }
  },
  { immediate: true },
);

// The window closed by the person (its Cancel, its close button, Escape, or a click beside it) goes back to the list's
// address, which is where every way of closing it ends.
function closed(open: boolean): void {
  if (!open) {
    windowOpen.value = false;
    backToList();
  }
}

function backToList(): void {
  if (route.name !== "admin-products") {
    void router.push({ name: "admin-products", query: route.query });
  }
}

// The tab names the product in the window, or the new one, so that a product's address is told apart in the browser's
// history; the bar behind the window still says Products, as the drawing's does.
usePageTitle(() => (adding.value ? t("products.new") : windowOpen.value && shown.value ? shown.value.name : ""));
usePageCrumb(() => t("products.title"));

function saved(p: Product, added: boolean): void {
  toasts.success(t(added ? "products.added" : "products.saved", { name: p.name }));
  void list.load();
  backToList();
}
function archivedIt(p: Product): void {
  toasts.success(t("products.archivedToast", { name: p.name }), t("products.archivedToastMore"));
  void list.load();
  backToList();
}
function restored(p: Product): void {
  // Brought back, it bills the subscriptions it billed while it was archived.
  shown.value = { ...p, subscriptions: shown.value?.subscriptions ?? 0 };
  toasts.success(t("products.restored", { name: p.name }));
  void list.load();
}
</script>

<template>
  <PageHead :title="t('products.title')" :sub="nothing ? '' : sub">
    <template v-if="(canEdit || importer) && !nothing" #actions>
      <RouterLink
        v-if="importer"
        :to="importCsv"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        data-test="import-csv"
      >
        <i class="bi bi-upload" aria-hidden="true"></i>{{ t("products.importCsv") }}
      </RouterLink>
      <RouterLink
        v-if="canEdit"
        :to="{ name: 'admin-product-new', query: route.query }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("products.new") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value || openError" class="alert alert-danger" role="alert">
    {{ list.error.value || openError }}
  </div>

  <div v-if="nothing" class="card">
    <div class="card-body">
      <EmptyState :title="t('products.none')">
        {{ t("products.noneMore") }}
        <template v-if="canEdit || importer" #actions>
          <RouterLink
            v-if="canEdit"
            :to="{ name: 'admin-product-new' }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("products.new") }}
          </RouterLink>
          <RouterLink
            v-if="importer"
            :to="importCsv"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            data-test="import-csv"
          >
            <i class="bi bi-upload" aria-hidden="true"></i>{{ t("products.importCsv") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
  </div>

  <template v-else>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="words"
            type="search"
            class="form-control"
            :placeholder="t('products.find')"
            :aria-label="t('products.find')"
          />
        </div>
      </div>
      <select
        :value="kind"
        class="form-select"
        :aria-label="t('products.kind')"
        @change="changeQuery({ kind: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("products.allKinds") }}</option>
        <option v-for="k in kinds" :key="k" :value="k">{{ t(`products.kinds.${k}`) }}</option>
      </select>
      <div class="form-check form-check-inline ms-1 mb-0">
        <input
          id="products-archived"
          class="form-check-input"
          type="checkbox"
          :checked="archived"
          @change="changeQuery({ archived: ($event.target as HTMLInputElement).checked ? '1' : undefined })"
        />
        <label class="form-check-label" for="products-archived">{{ t("products.showArchived") }}</label>
      </div>
    </div>
    <div v-if="page" class="card">
      <ProductTable :products="page.items" :picked="windowOpen && !adding ? (shown?.slug ?? '') : ''" :empty="empty" />
      <BasePager
        v-if="page.total > LIMIT || !matched"
        v-model:offset="offset"
        :total="page.total"
        :limit="LIMIT"
        what="products"
      />
      <div v-else class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>

  <ProductModal
    v-if="page"
    :open="windowOpen"
    :product="adding ? null : shown"
    :currency="page.currency"
    :tax-by="page.tax_by"
    :can-edit="canEdit"
    @saved="saved"
    @archived="archivedIt"
    @restored="restored"
    @update:open="closed"
  />
</template>
