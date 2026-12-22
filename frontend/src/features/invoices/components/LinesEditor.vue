<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import { readRow, type Part, type Row } from "@/features/invoices/lines";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { currencySymbol, money, moneyTyped } from "@/utils/money";

// The lines of a draft being written, as the drawing's: a table from md up, and a line at a time on a phone, where a
// row of six fields cannot fit. Each item has what it is, with details under it, how many, at what rate, and whether
// it is taxable; what it comes to; and a button that takes it away. A discount has what it is for and what it takes
// off, a percent or an amount; it is not taxed, and comes to below zero.
//
// What each line comes to is the server's (amounts, in the order of the rows), so that the editor shows what will be
// kept, to the cent; a line not complete enough to be worked out yet shows a dash. A number typed that cannot be read
// says so under it at once; what the server refuses, it says under the field it names (errorOf, by the row's key).
//
// From md up a line is moved by its handle: dragged, or with the up and down arrows while the handle has the focus,
// which a screen reader hears the line's new place for. The drawing gives a phone no handle.
//
// A quote's lines (billed) each say whether they are billed once or every month, in a column of their own after the
// item, and on a phone above the quantity, as the drawing's quote editor has them; one billed every month says so after
// what it comes to, for a month. A discount comes off what is billed once, which its row says in place of the choice.
//
// A line billing a project's time says so under its details, as drawn: "9.25 h from Office move, network and phones",
// project being the name of the project whose work the draft bills.
const rows = defineModel<Row[]>("rows", { required: true });
const props = withDefaults(
  defineProps<{
    amounts: (number | null)[];
    currency: string;
    errorOf: (key: number, part: string) => string;
    billed?: boolean;
    project?: string;
  }>(),
  { billed: false, project: "" },
);
const { t, locale } = useI18n();
const projectWords = useProjectWords();
// The chip of a line billing time: its hours, and the project they are from; "" for any other line.
const timeChip = (r: Row): string =>
  props.project && r.timeRef && r.minutes
    ? t("invoices.timeFrom", { hours: projectWords.hours(r.minutes), project: props.project })
    : "";

const symbol = computed(() => currencySymbol(props.currency, locale.value));
// How much wider a rate's column is than "$" needs, for a sign as long as "CA$" or "USD": a price is never cut short.
// The item gives the room.
const wider = computed(() => 9 * (symbol.value.length - 1));
// A rate not typed yet shows nothing in the currency's places, as the drawing's new line does, without anything to
// clear before the rate is typed.
const zero = computed(() => moneyTyped(0, props.currency, locale.value));
const amountOf = (i: number): string => {
  const a = props.amounts[i];
  return a === null || a === undefined ? t("invoices.notYet") : money(a, props.currency, locale.value);
};
// Whether the row at i is billed every month, which only a quote's can be.
const perMonth = (i: number): boolean => props.billed && rows.value[i]!.kind === "item" && rows.value[i]!.monthly;

// What a row's numbers say when they cannot be read, under the field they were typed in.
const unread = computed(() =>
  rows.value.map((r) => {
    const parts = readRow(r, props.currency, locale.value).unread;
    const example = moneyTyped(12500, props.currency, locale.value);
    const said: Partial<Record<Part, string>> = {};
    if (parts.includes("quantity")) {
      said.quantity = t("invoices.quantityUnread");
    }
    if (parts.includes("unit_price")) {
      said.unit_price = t("invoices.priceUnread", { example });
    }
    if (parts.includes("discount")) {
      said.discount = r.by === "percent" ? t("invoices.percentUnread") : t("invoices.amountUnread", { example });
    }
    return said;
  }),
);
// problem is what is wrong with a part of the row at i, as typed or as the server said; the description also carries
// what the server says of the line's product or kind.
function problem(i: number, part: string): string {
  const r = rows.value[i]!;
  const typed = unread.value[i]?.[part as Part];
  if (typed) {
    return typed;
  }
  if (part === "description") {
    return props.errorOf(r.key, "description") || props.errorOf(r.key, "product") || props.errorOf(r.key, "kind");
  }
  return props.errorOf(r.key, part);
}

// The details get the rows they need, up to three: about 55 characters to a row in the table, 30 on a phone.
const detailRows = (r: Row, perRow: number): number =>
  Math.min(3, Math.max(1, Math.ceil(r.details.length / perRow), r.details.split("\n").length));

function remove(i: number): void {
  rows.value = rows.value.filter((_, at) => at !== i);
}

// ---- moving a line
const moved = ref("");
function move(from: number, to: number): void {
  if (to < 0 || to >= rows.value.length || to === from) {
    return;
  }
  const list = [...rows.value];
  const [r] = list.splice(from, 1);
  list.splice(to, 0, r!);
  rows.value = list;
  moved.value = t("invoices.moved", { n: to + 1, total: list.length });
}
async function moveBy(i: number, by: number): Promise<void> {
  const key = rows.value[i]!.key;
  move(i, i + by);
  await nextTick();
  document.querySelector<HTMLElement>(`[data-handle="${key}"]`)?.focus();
}

// A line is dragged by its handle alone, so that text in its fields can still be chosen with the pointer: the row is
// draggable only while the handle is held. Where it would go is ruled above or below the row under the pointer.
const armed = ref<number | null>(null);
const dragging = ref<number | null>(null);
const dropAt = ref<{ index: number; below: boolean } | null>(null);
function dragStart(i: number, event: DragEvent): void {
  dragging.value = i;
  event.dataTransfer?.setData("text/plain", String(rows.value[i]!.key));
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = "move";
  }
}
function dragOver(i: number, event: DragEvent): void {
  if (dragging.value === null) {
    return;
  }
  event.preventDefault();
  const box = (event.currentTarget as HTMLElement).getBoundingClientRect();
  dropAt.value = { index: i, below: event.clientY > box.top + box.height / 2 };
}
function drop(event: DragEvent): void {
  event.preventDefault();
  const from = dragging.value;
  const at = dropAt.value;
  if (from !== null && at) {
    const to = at.index + (at.below ? 1 : 0);
    move(from, to > from ? to - 1 : to);
  }
  dragEnd();
}
function dragEnd(): void {
  armed.value = null;
  dragging.value = null;
  dropAt.value = null;
}
const dropClass = (i: number): Record<string, boolean> => ({
  "bc-dragging": dragging.value === i,
  "bc-drop-above": dropAt.value?.index === i && !dropAt.value.below && dragging.value !== i,
  "bc-drop-below": dropAt.value?.index === i && dropAt.value.below && dragging.value !== i,
});

// focus puts the focus in a part of a line, as it is drawn at this width: the table's or the phone's.
async function focus(key: number, part: "description" | "off"): Promise<void> {
  await nextTick();
  const shown = [...document.querySelectorAll<HTMLElement>(`[data-row="${key}"][data-part="${part}"]`)].find(
    (el) => el.offsetParent !== null,
  );
  shown?.focus();
}
defineExpose({ focus });
</script>

<template>
  <div class="table-responsive d-none d-md-block">
    <table class="table bc-lines-edit bc-admin-lines mb-0">
      <thead>
        <tr>
          <th scope="col" style="width: 28px">
            <span class="visually-hidden">{{ t("invoices.moveHead") }}</span>
          </th>
          <th scope="col">{{ t("invoices.item") }}</th>
          <th v-if="billed" scope="col">{{ t("invoices.billed") }}</th>
          <th scope="col" class="text-end">{{ t("invoices.qty") }}</th>
          <th scope="col" class="text-end">{{ t("invoices.rate") }}</th>
          <th scope="col">{{ t("invoices.tax") }}</th>
          <th scope="col" class="bc-money">{{ t("invoices.amount") }}</th>
          <th scope="col">
            <span class="visually-hidden">{{ t("invoices.removeHead") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr
          v-for="(r, i) in rows"
          :key="r.key"
          :class="dropClass(i)"
          :draggable="armed === i"
          @dragstart="dragStart(i, $event)"
          @dragover="dragOver(i, $event)"
          @drop="drop"
          @dragend="dragEnd"
        >
          <td class="bc-handle pt-3">
            <button
              type="button"
              class="btn p-0 border-0 lh-1"
              :data-handle="r.key"
              :aria-label="t('invoices.move', { n: i + 1 })"
              @mousedown="armed = i"
              @mouseup="armed = null"
              @keydown.up.prevent="moveBy(i, -1)"
              @keydown.down.prevent="moveBy(i, 1)"
            >
              <i class="bi bi-grip-vertical" aria-hidden="true"></i>
            </button>
          </td>
          <td :style="{ minWidth: `${240 - wider}px` }">
            <input
              v-model="r.description"
              class="form-control"
              :class="{ 'is-invalid': problem(i, 'description') }"
              :data-row="r.key"
              data-part="description"
              :aria-label="r.kind === 'discount' ? t('invoices.discount') : t('invoices.item')"
              :placeholder="r.kind === 'discount' ? t('invoices.discount') : t('invoices.itemPlaceholder')"
              autocomplete="off"
            />
            <div v-if="problem(i, 'description')" class="invalid-feedback">{{ problem(i, "description") }}</div>
            <template v-if="r.kind === 'item'">
              <textarea
                v-model="r.details"
                class="form-control mt-1"
                :class="{ 'is-invalid': problem(i, 'details') }"
                :rows="detailRows(r, 55)"
                :aria-label="t('invoices.details')"
                :placeholder="t('invoices.detailsPlaceholder')"
              ></textarea>
              <div v-if="problem(i, 'details')" class="invalid-feedback">{{ problem(i, "details") }}</div>
              <div v-if="timeChip(r)" class="mt-2" data-test="time-chip">
                <BaseChip tone="primary" icon="stopwatch">{{ timeChip(r) }}</BaseChip>
              </div>
            </template>
          </td>
          <td v-if="billed" style="width: 150px">
            <select v-if="r.kind === 'item'" v-model="r.monthly" class="form-select" :aria-label="t('invoices.billed')">
              <option :value="false">{{ t("invoices.once") }}</option>
              <option :value="true">{{ t("invoices.everyMonth") }}</option>
            </select>
            <span v-else class="d-inline-block pt-2 text-body-secondary">{{ t("invoices.once") }}</span>
          </td>
          <td style="width: 78px">
            <template v-if="r.kind === 'item'">
              <input
                v-model="r.quantity"
                class="form-control text-end"
                :class="{ 'is-invalid': problem(i, 'quantity') }"
                inputmode="decimal"
                :aria-label="t('invoices.quantity')"
                autocomplete="off"
              />
              <div v-if="problem(i, 'quantity')" class="invalid-feedback">{{ problem(i, "quantity") }}</div>
            </template>
          </td>
          <td :style="{ width: `${132 + wider}px`, minWidth: `${132 + wider}px` }">
            <template v-if="r.kind === 'item'">
              <div class="input-group" :class="{ 'has-validation': problem(i, 'unit_price') }">
                <span class="input-group-text">{{ symbol }}</span>
                <input
                  v-model="r.price"
                  class="form-control text-end"
                  :class="{ 'is-invalid': problem(i, 'unit_price') }"
                  inputmode="decimal"
                  :placeholder="zero"
                  :aria-label="t('invoices.rate')"
                  autocomplete="off"
                />
                <div v-if="problem(i, 'unit_price')" class="invalid-feedback">{{ problem(i, "unit_price") }}</div>
              </div>
            </template>
            <div v-else class="input-group" :class="{ 'has-validation': problem(i, 'discount') }">
              <input
                v-model="r.off"
                class="form-control text-end"
                :class="{ 'is-invalid': problem(i, 'discount') }"
                inputmode="decimal"
                :data-row="r.key"
                data-part="off"
                :aria-label="t('invoices.discountOff')"
                autocomplete="off"
              />
              <select v-model="r.by" class="form-select flex-grow-0 w-auto" :aria-label="t('invoices.discountBy')">
                <option value="percent">{{ t("invoices.byPercent") }}</option>
                <option value="amount">{{ symbol }}</option>
              </select>
              <div v-if="problem(i, 'discount')" class="invalid-feedback">{{ problem(i, "discount") }}</div>
            </div>
          </td>
          <td style="width: 150px">
            <select v-if="r.kind === 'item'" v-model="r.taxable" class="form-select" :aria-label="t('invoices.tax')">
              <option :value="true">{{ t("invoices.taxable") }}</option>
              <option :value="false">{{ t("invoices.notTaxable") }}</option>
            </select>
            <span v-else class="d-inline-block pt-2 text-body-secondary">{{ t("invoices.nothing") }}</span>
          </td>
          <td class="bc-money pt-3 fw-semibold" :class="{ 'text-body-secondary': amounts[i] == null }">
            {{ amountOf(i)
            }}<span v-if="perMonth(i)" class="text-body-secondary fw-normal">{{ t("invoices.perMonth") }}</span>
          </td>
          <td class="pt-2" style="width: 44px">
            <button
              type="button"
              class="btn btn-sm btn-link text-body-secondary"
              :title="t('invoices.remove')"
              :aria-label="t('invoices.remove')"
              @click="remove(i)"
            >
              <i class="bi bi-x-lg" aria-hidden="true"></i>
            </button>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
  <ul class="list-group list-group-flush d-md-none">
    <li v-for="(r, i) in rows" :key="r.key" class="list-group-item py-3">
      <div class="d-flex align-items-start gap-2">
        <div class="flex-grow-1 min-w-0">
          <input
            v-model="r.description"
            class="form-control"
            :class="{ 'is-invalid': problem(i, 'description') }"
            :data-row="r.key"
            data-part="description"
            :aria-label="r.kind === 'discount' ? t('invoices.discount') : t('invoices.item')"
            :placeholder="r.kind === 'discount' ? t('invoices.discount') : t('invoices.itemPlaceholder')"
            autocomplete="off"
          />
          <div v-if="problem(i, 'description')" class="invalid-feedback">{{ problem(i, "description") }}</div>
          <template v-if="r.kind === 'item'">
            <textarea
              v-model="r.details"
              class="form-control mt-1"
              :class="{ 'is-invalid': problem(i, 'details') }"
              :rows="detailRows(r, 30)"
              :aria-label="t('invoices.details')"
              :placeholder="t('invoices.detailsPlaceholder')"
            ></textarea>
            <div v-if="problem(i, 'details')" class="invalid-feedback">{{ problem(i, "details") }}</div>
            <div v-if="timeChip(r)" class="mt-2" data-test="time-chip">
              <BaseChip tone="primary" icon="stopwatch">{{ timeChip(r) }}</BaseChip>
            </div>
          </template>
        </div>
        <button
          type="button"
          class="btn btn-sm btn-link text-body-secondary"
          :title="t('invoices.remove')"
          :aria-label="t('invoices.remove')"
          @click="remove(i)"
        >
          <i class="bi bi-x-lg" aria-hidden="true"></i>
        </button>
      </div>
      <div v-if="r.kind === 'item'" class="row g-2 mt-1">
        <div v-if="billed" class="col-12">
          <select v-model="r.monthly" class="form-select" :aria-label="t('invoices.billed')">
            <option :value="false">{{ t("invoices.once") }}</option>
            <option :value="true">{{ t("invoices.everyMonth") }}</option>
          </select>
        </div>
        <div class="col-4">
          <input
            v-model="r.quantity"
            class="form-control text-end"
            :class="{ 'is-invalid': problem(i, 'quantity') }"
            inputmode="decimal"
            :aria-label="t('invoices.quantity')"
            autocomplete="off"
          />
          <div v-if="problem(i, 'quantity')" class="invalid-feedback">{{ problem(i, "quantity") }}</div>
        </div>
        <div class="col-8">
          <div class="input-group" :class="{ 'has-validation': problem(i, 'unit_price') }">
            <span class="input-group-text">{{ symbol }}</span>
            <input
              v-model="r.price"
              class="form-control text-end"
              :class="{ 'is-invalid': problem(i, 'unit_price') }"
              inputmode="decimal"
              :placeholder="zero"
              :aria-label="t('invoices.rate')"
              autocomplete="off"
            />
            <div v-if="problem(i, 'unit_price')" class="invalid-feedback">{{ problem(i, "unit_price") }}</div>
          </div>
        </div>
        <div class="col-7">
          <select v-model="r.taxable" class="form-select" :aria-label="t('invoices.tax')">
            <option :value="true">{{ t("invoices.taxable") }}</option>
            <option :value="false">{{ t("invoices.notTaxable") }}</option>
          </select>
        </div>
        <div class="col-5 text-end bc-money fw-semibold pt-2" :class="{ 'text-body-secondary': amounts[i] == null }">
          {{ amountOf(i)
          }}<span v-if="perMonth(i)" class="text-body-secondary fw-normal">{{ t("invoices.perMonth") }}</span>
        </div>
      </div>
      <div v-else class="row g-2 mt-1">
        <div class="col-7">
          <div class="input-group" :class="{ 'has-validation': problem(i, 'discount') }">
            <input
              v-model="r.off"
              class="form-control text-end"
              :class="{ 'is-invalid': problem(i, 'discount') }"
              inputmode="decimal"
              :data-row="r.key"
              data-part="off"
              :aria-label="t('invoices.discountOff')"
              autocomplete="off"
            />
            <select v-model="r.by" class="form-select flex-grow-0 w-auto" :aria-label="t('invoices.discountBy')">
              <option value="percent">{{ t("invoices.byPercent") }}</option>
              <option value="amount">{{ symbol }}</option>
            </select>
            <div v-if="problem(i, 'discount')" class="invalid-feedback">{{ problem(i, "discount") }}</div>
          </div>
        </div>
        <div class="col-5 text-end bc-money fw-semibold pt-2" :class="{ 'text-body-secondary': amounts[i] == null }">
          {{ amountOf(i) }}
        </div>
      </div>
    </li>
  </ul>
  <div class="visually-hidden" aria-live="polite">{{ moved }}</div>
</template>
