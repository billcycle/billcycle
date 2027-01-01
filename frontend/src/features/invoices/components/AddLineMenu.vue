<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Dropdown from "bootstrap/js/dist/dropdown";
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import { getProducts, type Product } from "@/features/products/api";
import { money } from "@/utils/money";

// Add a line, and its menu, as the drawing's: the price list's products and services, found by a search at the top
// of the menu, each with its SKU, its price per unit and whether it is taxed; then a discount, and a blank line. A
// product brings its name, its description, its price and whether it is taxed into the line it makes.
//
// The products offered are those priced in the draft's currency, since a price in another would be read as this one.
// They are asked for when the menu first opens, and again a moment after the search is typed in. Each opening starts
// as the drawing shows the menu, with nothing searched for and the whole price list as last read: closing the menu
// lets go of what was searched for, and calls off a search still to be made, whose answer would otherwise come in as
// the menu opens again and move its choices under the pointer. Time from a project, for the roles that invoice time
// (time), puts a project's time not invoiced yet on the draft, as the editor's window chooses it.
const props = withDefaults(defineProps<{ currency: string; time?: boolean }>(), { time: false });
const emit = defineEmits<{ product: [p: Product]; time: []; discount: []; blank: [] }>();
const { t, te, locale } = useI18n();

const toggle = useTemplateRef<HTMLButtonElement>("toggle");
const search = useTemplateRef<HTMLInputElement>("search");
const q = ref("");
const found = ref<Product[] | null>(null);
const error = ref("");
// The whole price list, as last read with nothing searched for, which each opening starts from.
let all: Product[] | null = null;
let asking: AbortController | null = null;
let typing: ReturnType<typeof setTimeout> | undefined;

async function ask(): Promise<void> {
  asking?.abort();
  const mine = new AbortController();
  asking = mine;
  const wanted = q.value.trim();
  try {
    const page = await getProducts({ q: wanted, limit: 100 }, mine.signal);
    if (asking === mine) {
      found.value = page.items;
      error.value = "";
      if (wanted === "") {
        all = page.items;
      }
    }
  } catch (e) {
    if (asking === mine && !mine.signal.aborted) {
      error.value = errorMessage(e);
    }
  }
}

// A search is made a moment after the typing stops. It follows what is typed rather than the search's value, so
// that clearing the search as the menu closes asks for nothing.
function typed(): void {
  clearTimeout(typing);
  typing = setTimeout(() => void ask(), 200);
}

const shown = computed(() => (found.value ?? []).filter((p) => p.currency === props.currency));
const currencyWords = computed(() =>
  te(`currencies.${props.currency}`) ? t(`currencies.${props.currency}`, 2) : props.currency,
);
const none = computed(() =>
  q.value.trim()
    ? t("invoices.noProducts", { currency: currencyWords.value })
    : t("invoices.noProductsYet", { currency: currencyWords.value }),
);

// A product's second line: "HW-7020 · $620.00 each · taxed".
function about(p: Product): string {
  const price = money(p.price, p.currency, locale.value);
  return [
    p.sku,
    p.unit ? t("invoices.productPer", { price, unit: p.unit }) : t("invoices.productEach", { price }),
    p.taxable ? t("invoices.taxed") : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

// Opening the menu puts the focus in its search, and asks for the price list when there is none to show yet.
function opened(): void {
  search.value?.focus();
  if (found.value === null) {
    void ask();
  }
}

// Closing it puts it back as the next opening starts. A price list never read whole, its asking called off by a search
// or by the closing, is asked for again then.
function closed(): void {
  clearTimeout(typing);
  asking?.abort();
  asking = null;
  q.value = "";
  found.value = all;
  error.value = "";
}
onMounted(() => {
  toggle.value?.addEventListener("shown.bs.dropdown", opened);
  toggle.value?.addEventListener("hidden.bs.dropdown", closed);
});
onBeforeUnmount(() => {
  toggle.value?.removeEventListener("shown.bs.dropdown", opened);
  toggle.value?.removeEventListener("hidden.bs.dropdown", closed);
  clearTimeout(typing);
  asking?.abort();
});

// The down arrow in the search goes to the first choice under it, as it does from the button.
function down(): void {
  toggle.value?.closest(".dropdown")?.querySelector<HTMLElement>(".dropdown-menu .dropdown-item")?.focus();
}

function choose(what: () => void): void {
  if (toggle.value) {
    Dropdown.getOrCreateInstance(toggle.value).hide();
  }
  what();
}
</script>

<template>
  <div class="dropdown">
    <button
      ref="toggle"
      type="button"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
      data-bs-toggle="dropdown"
      aria-expanded="false"
    >
      <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("invoices.addLine")
      }}<i class="bi bi-chevron-down small" aria-hidden="true"></i>
    </button>
    <div class="dropdown-menu bc-admin-addmenu">
      <div class="px-3 pt-1 pb-2">
        <div class="bc-find">
          <div class="input-group">
            <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
            <input
              ref="search"
              v-model="q"
              type="search"
              class="form-control"
              :placeholder="t('invoices.findProduct')"
              :aria-label="t('invoices.findProduct')"
              autocomplete="off"
              @input="typed"
              @keydown.down.prevent="down"
            />
          </div>
        </div>
      </div>
      <h6 class="dropdown-header">{{ t("invoices.products") }}</h6>
      <div class="bc-admin-addmenu-list">
        <button
          v-for="p in shown"
          :key="p.slug"
          type="button"
          class="dropdown-item d-flex align-items-center gap-2"
          @click="choose(() => emit('product', p))"
        >
          <i class="bi bi-box-seam" aria-hidden="true"></i>
          <span class="flex-grow-1 min-w-0"
            >{{ p.name }}<span class="d-block small text-body-secondary">{{ about(p) }}</span></span
          >
        </button>
        <p v-if="error" class="px-3 mb-2 small text-danger">{{ error }}</p>
        <p v-else-if="found !== null && shown.length === 0" class="px-3 mb-2 small text-body-secondary">{{ none }}</p>
      </div>
      <hr class="dropdown-divider" />
      <button
        v-if="time"
        type="button"
        class="dropdown-item d-flex align-items-center gap-2"
        @click="choose(() => emit('time'))"
      >
        <i class="bi bi-stopwatch" aria-hidden="true"></i>
        <span class="flex-grow-1"
          >{{ t("invoices.timeFromProject")
          }}<span class="d-block small text-body-secondary">{{ t("invoices.timeFromProjectMore") }}</span></span
        >
      </button>
      <button
        type="button"
        class="dropdown-item d-flex align-items-center gap-2"
        @click="choose(() => emit('discount'))"
      >
        <i class="bi bi-percent" aria-hidden="true"></i>
        <span class="flex-grow-1"
          >{{ t("invoices.discount")
          }}<span class="d-block small text-body-secondary">{{ t("invoices.discountMore") }}</span></span
        >
      </button>
      <button type="button" class="dropdown-item d-flex align-items-center gap-2" @click="choose(() => emit('blank'))">
        <i class="bi bi-plus-lg" aria-hidden="true"></i><span class="flex-grow-1">{{ t("invoices.blankLine") }}</span>
      </button>
    </div>
  </div>
</template>
