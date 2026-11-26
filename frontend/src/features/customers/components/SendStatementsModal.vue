<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  customerStatement,
  getStatementsOffered,
  sendStatements,
  type StatementOffered,
  type StatementsOffered,
  type StatementsSent,
} from "@/features/customers/api";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// The window that emails several customers their statements at once, each their own: everybody who owes in the report's
// currency, the most overdue first, with where their invoices go, what of it is overdue and what they owe in all. The
// day they start is the start of last month until another is chosen, and each statement can be looked at first, as it
// would go. Everybody is chosen to begin with but the archived, who may still be, and whoever was sent one today, whom
// the server passes over: another goes from their page.
//
// The list is read each time the window opens. When sending stops halfway, the window says why and reads the list
// again, so that those who have theirs by then say so. Once all are sent, the window closes, and only then hands what
// it came to on to the page (sent).
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ currency: string }>();
const emit = defineEmits<{ sent: [came: StatementsSent] }>();
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const { t, locale } = useI18n();
const ids = { from: useId(), fromHelp: useId() };

const offered = ref<StatementsOffered | null>(null);
const loadError = ref("");
const from = ref("");
const picked = ref<Set<string>>(new Set());
const busy = ref(false);
const refusal = ref<{ field: string; message: string; from: string } | null>(null);
const fromError = computed(() =>
  refusal.value?.field === "from" && refusal.value.from === from.value ? refusal.value.message : "",
);
const formError = computed(() => (refusal.value && refusal.value.field !== "from" ? refusal.value.message : ""));

const customers = computed(() => offered.value?.customers ?? []);
const free = computed(() => customers.value.filter((c) => !c.sent_today));
const chosen = computed(() => free.value.filter((c) => picked.value.has(c.slug)));
const all = computed(() => free.value.length > 0 && chosen.value.length === free.value.length);
const some = computed(() => chosen.value.length > 0 && !all.value);
function pickAll(on: boolean): void {
  picked.value = new Set(on ? free.value.map((c) => c.slug) : []);
}
function pick(c: StatementOffered, on: boolean): void {
  const next = new Set(picked.value);
  if (on) {
    next.add(c.slug);
  } else {
    next.delete(c.slug);
  }
  picked.value = next;
}

const amount = (minor: number): string => money(minor, props.currency, locale.value);
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);

// What comes of a list asked for by an opening before this one, which was closed while it was being read, is not this
// one's.
let opening = 0;
watch(
  open,
  async (now) => {
    const mine = ++opening;
    if (!now) {
      return;
    }
    offered.value = null;
    loadError.value = "";
    refusal.value = null;
    try {
      const o = await getStatementsOffered(props.currency);
      if (mine === opening) {
        offered.value = o;
        from.value = o.from;
        picked.value = new Set(o.customers.filter((c) => !c.archived).map((c) => c.slug));
      }
    } catch (e) {
      if (mine === opening) {
        loadError.value = errorMessage(e);
      }
    }
  },
  { immediate: true },
);

async function submit(): Promise<void> {
  if (busy.value || chosen.value.length === 0) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  const mine = opening;
  try {
    handOn(
      "sent",
      await sendStatements(
        chosen.value.map((c) => c.slug),
        from.value,
      ),
    );
  } catch (e) {
    refusal.value = { field: refusedField(e), message: whyNot(e), from: from.value };
    const now = await getStatementsOffered(props.currency).catch(() => null);
    if (now && mine === opening) {
      offered.value = now;
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('customers.statementsAtOnce.title')"
    size="lg"
    @submit="submit"
    @closed="closed"
  >
    <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
    <template v-else-if="offered">
      <p class="text-body-secondary">{{ t("customers.statementsAtOnce.about") }}</p>
      <div class="mb-3">
        <label class="form-label" :for="ids.from">{{ t("customers.statementsAtOnce.from") }}</label>
        <input
          :id="ids.from"
          v-model="from"
          type="date"
          class="form-control w-auto"
          :class="{ 'is-invalid': fromError }"
          :max="offered.today"
          :aria-describedby="ids.fromHelp"
        />
        <div v-if="fromError" class="invalid-feedback d-block">{{ fromError }}</div>
        <div :id="ids.fromHelp" class="form-text">
          {{ t("customers.statementsAtOnce.fromHelp", { day: calendarDay(offered.today) }) }}
        </div>
      </div>
      <div v-if="customers.length === 0" class="border rounded p-3 small text-body-secondary">
        {{ t("customers.statementsAtOnce.none") }}
      </div>
      <div v-else class="border rounded">
        <div class="table-responsive">
          <table class="table align-middle mb-0 table-sm">
            <thead>
              <tr>
                <th scope="col" class="text-center">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="all"
                    :indeterminate="some"
                    :disabled="free.length === 0"
                    :aria-label="t('customers.statementsAtOnce.chooseAll')"
                    @change="pickAll(($event.target as HTMLInputElement).checked)"
                  />
                </th>
                <th scope="col">{{ t("customers.statementsAtOnce.customer") }}</th>
                <th scope="col" class="bc-money d-none d-sm-table-cell">
                  {{ t("customers.statementsAtOnce.overdue") }}
                </th>
                <th scope="col" class="bc-money">{{ t("customers.statementsAtOnce.balance") }}</th>
                <td></td>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in customers" :key="c.slug">
                <td class="text-center">
                  <input
                    class="form-check-input"
                    type="checkbox"
                    :checked="!c.sent_today && picked.has(c.slug)"
                    :disabled="c.sent_today"
                    :aria-label="t('customers.statementsAtOnce.choose', { name: c.name })"
                    @change="pick(c, ($event.target as HTMLInputElement).checked)"
                  />
                </td>
                <td>
                  <span class="fw-semibold text-break">{{ c.name }}</span>
                  <template v-if="c.sent_today">
                    {{ " " }}<StatusBadge tone="ok">{{ t("customers.statementsAtOnce.sentToday") }}</StatusBadge>
                  </template>
                  <template v-if="c.archived">
                    {{ " " }}<StatusBadge>{{ t("customers.statementsAtOnce.archived") }}</StatusBadge>
                  </template>
                  <span class="bc-cell-sub text-break">{{ c.to.join(", ") }}</span>
                </td>
                <td class="bc-money d-none d-sm-table-cell">
                  <template v-if="c.overdue">{{ amount(c.overdue) }}</template>
                  <span v-else class="text-body-secondary">{{ t("customers.statementsAtOnce.nothing") }}</span>
                </td>
                <td class="bc-money">{{ amount(c.total) }}</td>
                <td class="text-end">
                  <a
                    :href="customerStatement(c.slug, from)"
                    target="_blank"
                    rel="noopener"
                    class="d-inline-block px-1"
                    :aria-label="t('customers.statementsAtOnce.see', { name: c.name })"
                    :title="t('customers.statementsAtOnce.see', { name: c.name })"
                    ><i class="bi bi-file-earmark-pdf" aria-hidden="true"></i
                  ></a>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("customers.statementsAtOnce.cancel") }}
      </button>
      <button
        type="submit"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="chosen.length === 0 || busy"
      >
        <i class="bi bi-send" aria-hidden="true"></i
        >{{ t("customers.statementsAtOnce.send", { n: count(chosen.length) }, chosen.length) }}
      </button>
    </template>
  </BaseModal>
</template>
