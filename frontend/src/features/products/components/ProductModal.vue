<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import {
  addProduct,
  archiveProduct,
  kinds,
  restoreProduct,
  saveProduct,
  type Kind,
  type Opened,
  type Product,
  type ProductForm,
  type TaxBy,
} from "@/features/products/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { shortDay } from "@/utils/dates";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// The window a product is added and changed in, over the price list: its name and SKU, its kind and unit, its price,
// whether it is taxed, and the description printed under its line. product is the one being changed, or null for a
// new one, which is priced in currency, the business's. A product keeps the currency it was added in.
//
// A new product starts as a taxable product, the kind most often taxed. While a price is being changed, the price it
// had is said under it, and the window asks whether the subscriptions that bill the product at that price change with
// it: unticked, as it starts, they keep it. A name or a SKU another product has is refused under its field, with the
// way to that product. For a role that may not change products, the window shows the product and changes nothing.
//
// The window closes once the product is saved or archived, and stays open as its address goes from one product to
// another. So what is asked of one, and answered once the person has gone on to the next, neither closes the window on
// that one nor says there why it was refused: a notice does, and names the product.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ product: Opened | null; currency: string; taxBy: TaxBy; canEdit: boolean }>();
const emit = defineEmits<{
  saved: [product: Product, added: boolean];
  archived: [product: Product];
  restored: [product: Product];
  closed: [];
}>();
const tell = useLateEmit(emit);
const toasts = useToastsStore();
const { t, locale } = useI18n();
const route = useRoute();
const session = useAdminSessionStore();
const ids = {
  name: useId(),
  sku: useId(),
  kind: useId(),
  unit: useId(),
  unitHelp: useId(),
  price: useId(),
  priceHelp: useId(),
  tax: useId(),
  taxHelp: useId(),
  description: useId(),
  descriptionHelp: useId(),
  subscriptions: useId(),
  subscriptionsHelp: useId(),
};
const nameInput = useTemplateRef<HTMLInputElement>("nameInput");

const form = reactive({
  name: "",
  sku: "",
  kind: "product" as Kind,
  unit: "",
  price: "",
  taxable: true,
  description: "",
  subscriptions: false,
});
// What a save was refused for, under the field the server named or over the form when it named none; and the product
// that has the name or the SKU typed, when that was why.
const error = reactive({ field: "", message: "" });
const other = ref<{ slug: string; name: string } | null>(null);
const busy = ref(false);

const currency = computed(() => props.product?.currency ?? props.currency);
const symbol = computed(() => currencySymbol(currency.value, locale.value));

// The form starts again each time the window opens, and when it is given another product: not the same one brought back,
// which leaves what has been typed as it is. starts counts the times.
let starts = 0;
function fill(): void {
  starts++;
  const p = props.product;
  Object.assign(form, {
    name: p?.name ?? "",
    sku: p?.sku ?? "",
    kind: p?.kind ?? "product",
    unit: p?.unit ?? "",
    price: p ? moneyTyped(p.price, p.currency, locale.value) : "",
    taxable: p?.taxable ?? true,
    description: p?.description ?? "",
    subscriptions: false,
  });
  Object.assign(error, { field: "", message: "" });
  other.value = null;
}
watch([open, () => props.product?.slug], ([isOpen]) => isOpen && fill(), { immediate: true });

const title = computed(() => {
  const p = props.product;
  if (!p) {
    return t("products.new");
  }
  return props.canEdit ? t("products.editTitle", { name: p.name }) : p.name;
});

const typedPrice = computed(() => parseMoney(form.price, currency.value, locale.value));
// The price it had, while it is being changed to another.
const was = computed(() => {
  const p = props.product;
  return p && typedPrice.value !== null && typedPrice.value !== p.price
    ? t("products.was", { price: money(p.price, p.currency, locale.value) })
    : "";
});
// The question of the subscriptions that bill the product at the price it had, asked while it is being changed to
// another, in their number: none, while it is not.
const also = computed(() => {
  const p = props.product;
  const price = typedPrice.value;
  if (!p || !p.subscriptions || price === null || price === p.price) {
    return null;
  }
  const n = p.subscriptions;
  return {
    label: t("products.alsoSubscriptions", { n: new Intl.NumberFormat(locale.value).format(n), name: p.name }, n),
    help: t(
      "products.alsoHelp",
      { was: money(p.price, p.currency, locale.value), price: money(price, p.currency, locale.value) },
      n,
    ),
  };
});
const unitHelp = computed(() => {
  const unit = form.unit.trim();
  return unit ? t("products.unitHelp", { unit }) : t("products.unitHelpBlank");
});

const FIELDS = new Set(["name", "sku", "kind", "unit", "price", "taxable", "description"]);
const fieldError = (field: string): string => (error.field === field ? error.message : "");
const formError = computed(() => (error.message && !FIELDS.has(error.field) ? error.message : ""));

// ask asks the server for something to be done with the product in the window, and says whether the window is still that
// product's once it has been. By then the person may have closed it, opened it afresh, or gone on to another product.
async function ask(call: () => Promise<void>): Promise<boolean> {
  const name = props.product?.name ?? (form.name.trim() || t("products.new"));
  const [path, start] = [route.path, starts];
  const still = (): boolean => open.value && route.path === path && starts === start;
  busy.value = true;
  try {
    await call();
    return still();
  } catch (e) {
    if (!still()) {
      toasts.error(name, errorMessage(e));
      return false;
    }
    Object.assign(error, { field: refusedField(e), message: errorMessage(e) });
    const d = isRefusal(e, "conflict") ? e.details : {};
    if (typeof d.slug === "string" && typeof d.name === "string" && d.slug !== props.product?.slug) {
      other.value = { slug: d.slug, name: d.name };
    }
    return false;
  } finally {
    busy.value = false;
  }
}

async function save(): Promise<void> {
  if (!props.canEdit || busy.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  other.value = null;
  const price = typedPrice.value;
  if (price === null) {
    const example = moneyTyped(8500, currency.value, locale.value);
    Object.assign(error, {
      field: "price",
      message: form.price.trim() ? t("products.priceUnread", { example }) : t("products.priceNeeded"),
    });
    return;
  }
  const sent: ProductForm = {
    name: form.name,
    sku: form.sku,
    kind: form.kind,
    unit: form.unit,
    price,
    taxable: form.taxable,
    description: form.description,
    subscriptions: also.value !== null && form.subscriptions,
  };
  const p = props.product;
  const kept = async (): Promise<Product> => (p ? saveProduct(p.slug, sent) : addProduct(sent));
  if (await ask(async () => tell("saved", await kept(), p === null))) {
    open.value = false;
  }
}

// Archiving and bringing back act on the product as it is kept, whatever has been typed.
async function setArchived(archived: boolean): Promise<void> {
  const p = props.product;
  if (!p || busy.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  other.value = null;
  if (!archived) {
    await ask(async () => tell("restored", await restoreProduct(p.slug)));
  } else if (await ask(async () => tell("archived", await archiveProduct(p.slug)))) {
    open.value = false;
  }
}

const openOther = computed(() =>
  other.value ? { name: "admin-product", params: { slug: other.value.slug }, query: route.query } : null,
);
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="title"
    size="lg"
    @submit="save"
    @shown="canEdit && nameInput?.focus()"
    @closed="emit('closed')"
  >
    <div v-if="product?.archived_at" class="alert alert-secondary" role="status">
      {{ t("products.archivedOn", { date: shortDay(product.archived_at) }) }}
    </div>
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <fieldset :disabled="!canEdit">
      <div class="row g-3">
        <div class="col-md-8">
          <label class="form-label" :for="ids.name">
            {{ t("products.name") }} <span class="text-danger" aria-hidden="true">*</span>
          </label>
          <input
            :id="ids.name"
            ref="nameInput"
            v-model="form.name"
            class="form-control"
            :class="{ 'is-invalid': fieldError('name') }"
            required
          />
          <div v-if="fieldError('name')" class="invalid-feedback">
            {{ fieldError("name") }}
            <RouterLink v-if="openOther" :to="openOther">{{
              t("products.openOther", { name: other!.name })
            }}</RouterLink>
          </div>
        </div>
        <div class="col-md-4">
          <label class="form-label" :for="ids.sku">{{ t("products.sku") }}</label>
          <input
            :id="ids.sku"
            v-model="form.sku"
            class="form-control"
            :class="{ 'is-invalid': fieldError('sku') }"
            autocapitalize="characters"
            spellcheck="false"
          />
          <div v-if="fieldError('sku')" class="invalid-feedback">
            {{ fieldError("sku") }}
            <RouterLink v-if="openOther" :to="openOther">{{
              t("products.openOther", { name: other!.name })
            }}</RouterLink>
          </div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.kind">{{ t("products.kind") }}</label>
          <select :id="ids.kind" v-model="form.kind" class="form-select" :class="{ 'is-invalid': fieldError('kind') }">
            <option v-for="k in kinds" :key="k" :value="k">{{ t(`products.kinds.${k}`) }}</option>
          </select>
          <div v-if="fieldError('kind')" class="invalid-feedback">{{ fieldError("kind") }}</div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.unit">{{ t("products.unit") }}</label>
          <input
            :id="ids.unit"
            v-model="form.unit"
            class="form-control"
            :class="{ 'is-invalid': fieldError('unit') }"
            :aria-describedby="ids.unitHelp"
          />
          <div v-if="fieldError('unit')" class="invalid-feedback">{{ fieldError("unit") }}</div>
          <div :id="ids.unitHelp" class="form-text">{{ unitHelp }}</div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.price">
            {{ t("products.price") }} <span class="text-danger" aria-hidden="true">*</span>
          </label>
          <div class="input-group" :class="{ 'has-validation': fieldError('price') }">
            <span class="input-group-text">{{ symbol }}</span>
            <input
              :id="ids.price"
              v-model="form.price"
              class="form-control text-end"
              :class="{ 'is-invalid': fieldError('price') }"
              inputmode="decimal"
              required
              :aria-describedby="was ? ids.priceHelp : undefined"
            />
            <div v-if="fieldError('price')" class="invalid-feedback">{{ fieldError("price") }}</div>
          </div>
          <div v-if="was" :id="ids.priceHelp" class="form-text">{{ was }}</div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.tax">{{ t("products.tax") }}</label>
          <select :id="ids.tax" v-model="form.taxable" class="form-select" :aria-describedby="ids.taxHelp">
            <option :value="false">{{ t("products.notTaxable") }}</option>
            <option :value="true">{{ t("products.taxable") }}</option>
          </select>
          <div :id="ids.taxHelp" class="form-text">
            <I18nT :keypath="`products.taxHelp.${taxBy}`" scope="global">
              <template #settings>
                <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-taxes' }">{{
                  t("products.settingsTaxes")
                }}</RouterLink>
                <template v-else>{{ t("products.settingsTaxes") }}</template>
              </template>
            </I18nT>
          </div>
        </div>
        <div class="col-12">
          <label class="form-label" :for="ids.description">
            {{ t("products.description") }}
            <span class="text-body-secondary fw-normal">{{ t("products.optional") }}</span>
          </label>
          <textarea
            :id="ids.description"
            v-model="form.description"
            class="form-control"
            :class="{ 'is-invalid': fieldError('description') }"
            rows="2"
            :aria-describedby="ids.descriptionHelp"
          ></textarea>
          <div v-if="fieldError('description')" class="invalid-feedback">{{ fieldError("description") }}</div>
          <div :id="ids.descriptionHelp" class="form-text">{{ t("products.descriptionHelp") }}</div>
        </div>
        <div v-if="also" class="col-12">
          <div class="border rounded p-3 bg-body-tertiary">
            <div class="form-check">
              <input
                :id="ids.subscriptions"
                v-model="form.subscriptions"
                class="form-check-input"
                type="checkbox"
                :aria-describedby="ids.subscriptionsHelp"
              />
              <label class="form-check-label" :for="ids.subscriptions">{{ also.label }}</label>
              <div :id="ids.subscriptionsHelp" class="form-text mt-0">{{ also.help }}</div>
            </div>
          </div>
        </div>
      </div>
    </fieldset>
    <template #footer>
      <template v-if="canEdit">
        <button
          v-if="product && !product.archived_at"
          type="button"
          class="btn btn-outline-danger me-auto"
          :disabled="busy"
          @click="setArchived(true)"
        >
          {{ t("products.archive") }}
        </button>
        <button
          v-else-if="product"
          type="button"
          class="btn btn-outline-secondary me-auto"
          :disabled="busy"
          @click="setArchived(false)"
        >
          {{ t("products.bringBack") }}
        </button>
        <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
          {{ t("products.cancel") }}
        </button>
        <button type="submit" class="btn btn-primary" :disabled="busy">{{ t("products.save") }}</button>
      </template>
      <button v-else type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("products.close") }}
      </button>
    </template>
  </BaseModal>
</template>
