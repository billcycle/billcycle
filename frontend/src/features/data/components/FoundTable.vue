<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useId } from "vue";
import { useI18n } from "vue-i18n";

import type { Found } from "@/features/data/api";
import { leaving } from "@/features/data/steps";

// What the file holds, kind by kind, as the drawing's table has it: a box to bring the kind or leave it out, the kind as
// the file names it, how many there are, what each becomes in BillCycle, and how it comes across. Leaving a kind out
// leaves out the kinds that need it, as an invoice cannot come without its customer (leaving): their boxes wait, with a
// line under the kind saying what it needs, until what it needs is brought back. left is the kinds left out, which the
// page sends with the dry run.
const props = withDefaults(defineProps<{ found: Found[]; disabled?: boolean }>(), { disabled: false });
const left = defineModel<string[]>("left", { required: true });
const { t, te, locale } = useI18n();
const id = useId();

// waitsFor is what a kind needs that is left out, in the file's order.
const waitsFor = (f: Found): string[] => f.needs.filter((need) => left.value.includes(need));
// The line under a kind that waits: "Invoices need their customers and tax rates."
function needsLine(f: Found): string {
  const their = waitsFor(f).map((need) =>
    te(`imports.found.their.${need}`) ? t(`imports.found.their.${need}`) : need,
  );
  return t("imports.found.needs", {
    kind: name(f.kind),
    list: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(their),
  });
}

const name = (kind: string): string => (te(`imports.kinds.${kind}`) ? t(`imports.kinds.${kind}`) : kind);
const becomes = (kind: string): string => (te(`imports.becomes.${kind}`) ? t(`imports.becomes.${kind}`) : kind);
const bring = (kind: string): string =>
  te(`imports.found.bringKind.${kind}`) ? t(`imports.found.bringKind.${kind}`) : `${t("imports.found.bring")} ${kind}`;

// How a kind comes across. The invoices say the numbers they keep, the first and last that fit the form set for them,
// or one, or none when every one is a draft.
function how(f: Found): string {
  if (f.kind === "invoices") {
    if (!f.first) {
      return t("imports.how.invoicesNone");
    }
    return f.first === f.last
      ? t("imports.how.invoicesOne", { first: f.first })
      : t("imports.how.invoices", { first: f.first, last: f.last });
  }
  return te(`imports.how.${f.kind}`) ? t(`imports.how.${f.kind}`) : "";
}

function tick(kind: string, e: Event): void {
  left.value = leaving(props.found, left.value, kind, (e.target as HTMLInputElement).checked);
}
</script>

<template>
  <div class="table-responsive">
    <table class="table align-middle mb-0">
      <thead>
        <tr>
          <th scope="col">
            <span class="visually-hidden">{{ t("imports.found.bring") }}</span>
          </th>
          <th scope="col">{{ t("imports.found.inFile") }}</th>
          <th scope="col" class="bc-money">{{ t("imports.found.count") }}</th>
          <th scope="col">{{ t("imports.found.becomes") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("imports.found.how") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="f in found" :key="f.kind" :data-kind="f.kind">
          <td>
            <input
              class="form-check-input"
              type="checkbox"
              :checked="!left.includes(f.kind)"
              :disabled="disabled || waitsFor(f).length > 0"
              :aria-label="bring(f.kind)"
              :aria-describedby="waitsFor(f).length > 0 ? `${id}-${f.kind}` : undefined"
              @change="tick(f.kind, $event)"
            />
          </td>
          <td>
            <span class="fw-semibold">{{ name(f.kind) }}</span>
            <div v-if="waitsFor(f).length > 0" :id="`${id}-${f.kind}`" class="small text-body-secondary">
              {{ needsLine(f) }}
            </div>
          </td>
          <td class="bc-money">{{ f.count.toLocaleString(locale) }}</td>
          <td>{{ becomes(f.kind) }}</td>
          <td class="d-none d-lg-table-cell">
            <span class="small text-body-secondary">{{ how(f) }}</span>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
