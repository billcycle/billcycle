<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import { useLateEmit } from "@/composables/useLateEmit";
import { useWhyNot } from "@/composables/useWhyNot";
import { getCustomFields, type CustomField } from "@/features/custom-fields/api";
import {
  addProject,
  billings,
  getChoices,
  saveProject,
  type Billing,
  type Choices,
  type Opened,
  type ProjectForm,
  type Startable,
} from "@/features/projects/api";
import { hoursTyped, typedHours } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import type { FieldValues } from "@/utils/customFields";
import { currencySymbol, money, moneyTyped, parseMoney } from "@/utils/money";

// The window a project is started and changed in, over the list and over its page: who it is for, its name, how it is
// billed, its rate, its budget in hours, when it is due, who leads it, and, for a new project by the hour, the quote it
// starts from. project is the one being changed, or null for a new one.
//
// The fields are the drawing's, for a project by the hour. A fixed price has no rate: it is its milestones, each with
// its name, its amount, and the day it is invoiced on or what it waits for, added up under them. An internal project
// is the business's own, for nobody, so it has no customer, no rate and no price. A price is in the currency of the
// customer chosen, and in the business's until one is.
//
// A quote chosen fills in what it gives: its title as the name, while none is typed; the price of its time as the
// rate, which says the product it came from while it is unchanged; and its hours as the budget, which says the quote's
// number while it is unchanged. Its lines become the project's first tasks.
//
// The business's own fields on projects, as Settings › Custom fields sets them, follow, each in its type. One required
// while the customer's yes-or-no field is yes is marked so by what the customer chosen holds, which the choices say; an
// internal project is nobody's, so none is required of it that way.
//
// A project being changed is marked done, or reopened, from the window's foot, with whatever has been typed.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ project: Opened | null }>();
const emit = defineEmits<{ saved: [project: Opened, added: boolean]; closed: [] }>();
const tell = useLateEmit(emit);
const whyNot = useWhyNot(open);
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const ids = {
  customer: useId(),
  name: useId(),
  billing: useId(),
  rate: useId(),
  rateHelp: useId(),
  budget: useId(),
  budgetHelp: useId(),
  due: useId(),
  lead: useId(),
  leadHelp: useId(),
  quote: useId(),
  quoteHelp: useId(),
  milestonesHelp: useId(),
};
const firstField = useTemplateRef<HTMLSelectElement>("firstField");
const nameInput = useTemplateRef<HTMLInputElement>("nameInput");

// A milestone as its row holds it: its amount as typed, and the ID of the one it is, or 0 for a new one.
interface Row {
  key: number;
  id: number;
  name: string;
  amount: string;
  due_on: string;
  waits_for: string;
}
let rowKeys = 0;
const blankRow = (): Row => ({ key: ++rowKeys, id: 0, name: "", amount: "", due_on: "", waits_for: "" });

const form = reactive({
  customer: "",
  name: "",
  billing: "hourly" as Billing,
  rate: "",
  budget: "",
  due: "",
  lead: null as number | null,
  quote: "",
  milestones: [] as Row[],
});
// What a save was refused for, under the field the server named or over the form when it named none.
const error = reactive({ field: "", message: "" });
const busy = ref(false);

const choices = ref<Choices | null>(null);
const choicesError = ref("");
// The quotes of the customer chosen that a project may start from, read again as the customer changes.
const quotes = ref<Startable[]>([]);
let asking = 0;
// The customer whose quotes, and what they hold in their own fields, were last asked for.
let askedFor = "";
// The fields on projects, read each time the window opens, and what the project holds in them, as typed.
const fields = ref<CustomField[]>([]);
const values = ref<FieldValues>({});

const adding = computed(() => props.project === null);
const hourly = computed(() => form.billing === "hourly");
const fixed = computed(() => form.billing === "fixed");
const internal = computed(() => form.billing === "internal");

// The window starts again each time it opens, and when it is given another project.
function fill(): void {
  const p = props.project;
  Object.assign(form, {
    customer: p?.customer?.slug ?? "",
    name: p?.name ?? "",
    billing: p?.billing ?? "hourly",
    rate: p && p.billing === "hourly" ? moneyTyped(p.rate, p.currency, locale.value) : "",
    budget: hoursTyped(p?.budget_minutes ?? null, locale.value),
    due: p?.due_on ?? "",
    lead: p ? (p.lead?.id ?? null) : (session.me?.id ?? null),
    quote: "",
    milestones: (p?.milestones ?? []).map((m) => ({
      key: ++rowKeys,
      id: m.id,
      name: m.name,
      amount: moneyTyped(m.amount, p!.currency, locale.value),
      due_on: m.due_on,
      waits_for: m.waits_for,
    })),
  });
  if (form.milestones.length === 0) {
    form.milestones.push(blankRow());
  }
  values.value = { ...(p?.fields ?? {}) };
  Object.assign(error, { field: "", message: "" });
  quotes.value = [];
  void readChoices();
  void readFields();
}
watch(
  () => [open.value, props.project] as const,
  ([isOpen]) => isOpen && fill(),
  { immediate: true },
);

// readChoices reads what the window offers, with the quotes of the customer chosen and what they hold in their own
// fields. A new project's Lead starts as the person starting it, when they may lead one.
async function readChoices(): Promise<void> {
  const mine = ++asking;
  askedFor = form.customer;
  choicesError.value = "";
  try {
    const got = await getChoices(askedFor);
    if (mine !== asking) {
      return;
    }
    choices.value = got;
    quotes.value = got.quotes;
    if (adding.value && form.lead !== null && !got.leads.some((m) => m.id === form.lead)) {
      form.lead = null;
    }
  } catch (e) {
    if (mine === asking) {
      choicesError.value = errorMessage(e);
    }
  }
}

// readFields reads the business's own fields on projects. Until they are read the window asks for none; one that
// could not be read is said over the form, as the choices are.
async function readFields(): Promise<void> {
  try {
    fields.value = (await getCustomFields()).filter((f) => f.on === "project");
  } catch (e) {
    choicesError.value = errorMessage(e);
  }
}

// A new project's quotes are the customer's, and so is what decides which fields are required of their project: another
// customer chosen reads theirs, and the quote chosen goes.
watch(
  () => form.customer,
  (now) => {
    if (!open.value || now === askedFor) {
      return;
    }
    form.quote = "";
    quotes.value = [];
    void readChoices();
  },
);
// What the customer chosen holds in their own fields, which mark those on projects required while theirs are yes; an
// internal project is nobody's.
const theirs = computed<FieldValues>(() => (internal.value ? {} : (choices.value?.theirs ?? {})));

// The customers offered: those on the list, and the one a project being changed is for already, archived since.
const customers = computed(() => {
  const offered = choices.value?.customers ?? [];
  const p = props.project;
  return p?.customer && !offered.some((c) => c.slug === p.customer!.slug)
    ? [...offered, { ...p.customer, currency: p.currency }]
    : offered;
});
// Who may lead it: those who log time, and whoever leads a project being changed already, whatever has changed for
// them since.
const leads = computed(() => {
  const offered = choices.value?.leads ?? [];
  const lead = props.project?.lead;
  return lead && !offered.some((m) => m.id === lead.id) ? [...offered, lead] : offered;
});
// Nobody is offered only for a project that has nobody leading it, as a new one has somebody from the start.
const nobody = computed(() => props.project !== null && props.project.lead === null);

const currency = computed(
  () =>
    customers.value.find((c) => c.slug === form.customer)?.currency ??
    props.project?.currency ??
    choices.value?.currency ??
    "",
);
// Until the choices are read, a new project's currency is not known, and nothing typed is read as money.
const symbol = computed(() => (currency.value ? currencySymbol(currency.value, locale.value) : ""));
const amount = (minor: number): string => (currency.value ? money(minor, currency.value, locale.value) : "");
const typed = (text: string): number | null => (currency.value ? parseMoney(text, currency.value, locale.value) : null);

const typedRate = computed(() => typed(form.rate));
const quote = computed(() => quotes.value.find((q) => q.number === form.quote) ?? null);

// A quote chosen fills in what it gives, as the window says under each field while it stays as it was given.
watch(quote, (q) => {
  if (!q) {
    return;
  }
  if (!form.name.trim()) {
    form.name = q.title;
  }
  if (q.rate > 0) {
    form.rate = moneyTyped(q.rate, currency.value, locale.value);
  }
  if (q.budget_minutes !== null) {
    form.budget = hoursTyped(q.budget_minutes, locale.value);
  }
});
const rateHelp = computed(() => {
  const q = quote.value;
  return q?.product && q.rate > 0 && typedRate.value === q.rate
    ? t("projects.window.rateFrom", { product: q.product.name })
    : "";
});
const budgetHelp = computed(() => {
  const q = quote.value;
  return q && q.budget_minutes !== null && typedHours(form.budget, locale.value) === q.budget_minutes
    ? t("projects.window.budgetFrom", { number: q.number })
    : "";
});
const quoteHelp = computed(() => {
  const q = quote.value;
  if (!q) {
    return "";
  }
  return q.standing === "pending" ? t("projects.window.quotePending") : t("projects.window.quoteApproved");
});

// The price of a fixed price: its milestones added up, those whose amounts can be read.
const total = computed(() => form.milestones.reduce((sum, r) => sum + (typed(r.amount) ?? 0), 0));

function addMilestone(): void {
  form.milestones.push(blankRow());
}
function removeMilestone(i: number): void {
  form.milestones.splice(i, 1);
  if (error.field.startsWith("milestones.")) {
    Object.assign(error, { field: "", message: "" });
  }
}

const title = computed(() =>
  props.project ? t("projects.window.editTitle", { name: props.project.name }) : t("projects.new"),
);

// A field the window shows: a refusal of any other is said over the form.
function shown(field: string): boolean {
  switch (field) {
    case "name":
    case "billing":
    case "budget":
    case "due_on":
    case "lead":
      return true;
    case "customer":
      return !internal.value;
    case "rate":
      return hourly.value;
    case "quote":
      return hourly.value && adding.value;
    default:
      if (field.startsWith("fields.")) {
        return fields.value.some((f) => field === `fields.${f.var}`);
      }
      return fixed.value && /^milestones(\.\d+(\.(name|amount|due_on|waits_for))?)?$/.test(field);
  }
}
const fieldError = (field: string): string => (error.field === field ? error.message : "");
// What is wrong with the ith milestone, said under its row: the milestone itself, or any part of it.
const rowError = (i: number): string =>
  error.field === `milestones.${i}` || error.field.startsWith(`milestones.${i}.`) ? error.message : "";
const formError = computed(() => (error.message && !shown(error.field) ? error.message : ""));

// An amount typed that is not one is refused before anything is sent, with one that is as the example.
const example = (): string => moneyTyped(12500, currency.value, locale.value);

async function save(done: boolean | null = null): Promise<void> {
  if (busy.value || !choices.value) {
    return;
  }
  Object.assign(error, { field: "", message: "" });
  // An empty rate or amount is sent as nothing, which the server refuses in its own words.
  const rate = hourly.value && form.rate.trim() ? typedRate.value : 0;
  if (rate === null) {
    Object.assign(error, { field: "rate", message: t("projects.window.rateUnread", { example: example() }) });
    return;
  }
  const budget = typedHours(form.budget, locale.value);
  if (budget === undefined) {
    Object.assign(error, { field: "budget", message: t("projects.window.budgetUnread") });
    return;
  }
  const milestones = [];
  if (fixed.value) {
    for (const [i, r] of form.milestones.entries()) {
      const worth = r.amount.trim() ? typed(r.amount) : 0;
      if (worth === null) {
        const message = t("projects.window.amountUnread", { example: example() });
        Object.assign(error, { field: `milestones.${i}.amount`, message });
        return;
      }
      milestones.push({ id: r.id, name: r.name, amount: worth, due_on: r.due_on, waits_for: r.waits_for });
    }
  }
  const sent: ProjectForm = {
    customer: internal.value ? "" : form.customer,
    name: form.name,
    billing: form.billing,
    rate,
    budget_minutes: budget,
    due_on: form.due,
    lead: form.lead,
    quote: hourly.value && adding.value ? form.quote : "",
    milestones,
    done,
    fields: { ...values.value },
  };
  busy.value = true;
  try {
    const p = props.project;
    tell("saved", p ? await saveProject(p.id, sent) : await addProject(sent), p === null);
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}

function focus(): void {
  (firstField.value ?? nameInput.value)?.focus();
}
</script>

<template>
  <BaseModal v-model:open="open" :title="title" size="lg" @submit="save()" @shown="focus" @closed="emit('closed')">
    <div v-if="choicesError" class="alert alert-danger" role="alert">{{ choicesError }}</div>
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <div class="row g-3">
      <div v-if="!internal" class="col-md-6">
        <label class="form-label" :for="ids.customer">
          {{ t("projects.window.customer") }} <span class="text-danger" aria-hidden="true">*</span>
        </label>
        <select
          :id="ids.customer"
          ref="firstField"
          v-model="form.customer"
          class="form-select"
          :class="{ 'is-invalid': fieldError('customer') }"
          required
        >
          <option value="">{{ t("projects.window.chooseCustomer") }}</option>
          <option v-for="c in customers" :key="c.slug" :value="c.slug">{{ c.name }}</option>
        </select>
        <div v-if="fieldError('customer')" class="invalid-feedback">{{ fieldError("customer") }}</div>
      </div>
      <div :class="internal ? 'col-12' : 'col-md-6'">
        <label class="form-label" :for="ids.name">
          {{ t("projects.window.name") }} <span class="text-danger" aria-hidden="true">*</span>
        </label>
        <input
          :id="ids.name"
          ref="nameInput"
          v-model="form.name"
          class="form-control"
          :class="{ 'is-invalid': fieldError('name') }"
          required
        />
        <div v-if="fieldError('name')" class="invalid-feedback">{{ fieldError("name") }}</div>
      </div>
      <div class="col-12">
        <div :id="ids.billing" class="form-label">{{ t("projects.window.billedHow") }}</div>
        <div class="d-grid gap-2" role="radiogroup" :aria-labelledby="ids.billing">
          <div v-for="b in billings" :key="b" class="form-check">
            <input
              :id="`${ids.billing}-${b}`"
              v-model="form.billing"
              class="form-check-input"
              :class="{ 'is-invalid': fieldError('billing') }"
              type="radio"
              :name="ids.billing"
              :value="b"
              :aria-describedby="`${ids.billing}-${b}-help`"
            />
            <label class="form-check-label" :for="`${ids.billing}-${b}`">
              <I18nT
                v-if="b === 'hourly' && hourly && typedRate !== null && typedRate > 0"
                keypath="projects.window.hourlyAt"
                scope="global"
              >
                <template #rate
                  ><span class="bc-money">{{ amount(typedRate) }}</span></template
                >
              </I18nT>
              <template v-else>{{ t(`projects.window.billings.${b}`) }}</template>
            </label>
            <div :id="`${ids.billing}-${b}-help`" class="form-text mt-0">{{ t(`projects.window.helps.${b}`) }}</div>
          </div>
        </div>
        <div v-if="fieldError('billing')" class="invalid-feedback d-block">{{ fieldError("billing") }}</div>
      </div>

      <div v-if="hourly" class="col-md-4">
        <!-- Drawn without the mark the customer and the name carry: a rate is always there, from the product. -->
        <label class="form-label" :for="ids.rate">{{ t("projects.window.rate") }}</label>
        <div class="input-group" :class="{ 'has-validation': fieldError('rate') }">
          <span class="input-group-text">{{ symbol }}</span>
          <input
            :id="ids.rate"
            v-model="form.rate"
            class="form-control text-end"
            :class="{ 'is-invalid': fieldError('rate') }"
            inputmode="decimal"
            required
            :aria-describedby="rateHelp ? ids.rateHelp : undefined"
          />
          <span class="input-group-text">{{ t("projects.window.anHour") }}</span>
          <div v-if="fieldError('rate')" class="invalid-feedback">{{ fieldError("rate") }}</div>
        </div>
        <div v-if="rateHelp" :id="ids.rateHelp" class="form-text">{{ rateHelp }}</div>
      </div>
      <div :class="hourly ? 'col-md-4' : 'col-md-6'">
        <label class="form-label" :for="ids.budget">
          {{ t("projects.window.budget") }}
          <span class="text-body-secondary fw-normal">{{ t("projects.window.optional") }}</span>
        </label>
        <div class="input-group" :class="{ 'has-validation': fieldError('budget') }">
          <input
            :id="ids.budget"
            v-model="form.budget"
            class="form-control text-end"
            :class="{ 'is-invalid': fieldError('budget') }"
            inputmode="decimal"
            :aria-describedby="budgetHelp ? ids.budgetHelp : undefined"
          />
          <span class="input-group-text">{{ t("projects.window.hoursUnit") }}</span>
          <div v-if="fieldError('budget')" class="invalid-feedback">{{ fieldError("budget") }}</div>
        </div>
        <div v-if="budgetHelp" :id="ids.budgetHelp" class="form-text">{{ budgetHelp }}</div>
      </div>
      <div :class="hourly ? 'col-md-4' : 'col-md-6'">
        <label class="form-label" :for="ids.due">
          {{ t("projects.window.due") }}
          <span class="text-body-secondary fw-normal">{{ t("projects.window.optional") }}</span>
        </label>
        <input
          :id="ids.due"
          v-model="form.due"
          type="date"
          class="form-control"
          :class="{ 'is-invalid': fieldError('due_on') }"
        />
        <div v-if="fieldError('due_on')" class="invalid-feedback">{{ fieldError("due_on") }}</div>
      </div>
      <div class="col-md-6">
        <label class="form-label" :for="ids.lead">{{ t("projects.window.lead") }}</label>
        <select
          :id="ids.lead"
          v-model="form.lead"
          class="form-select"
          :class="{ 'is-invalid': fieldError('lead') }"
          :aria-describedby="ids.leadHelp"
        >
          <option v-if="nobody || form.lead === null" :value="null">{{ t("projects.window.nobody") }}</option>
          <option v-for="m in leads" :key="m.id" :value="m.id">{{ m.name }}</option>
        </select>
        <div v-if="fieldError('lead')" class="invalid-feedback">{{ fieldError("lead") }}</div>
        <div :id="ids.leadHelp" class="form-text">{{ t("projects.window.leadHelp") }}</div>
      </div>
      <div v-if="hourly && adding" class="col-md-6">
        <label class="form-label" :for="ids.quote">
          {{ t("projects.window.quote") }}
          <span class="text-body-secondary fw-normal">{{ t("projects.window.optional") }}</span>
        </label>
        <select
          :id="ids.quote"
          v-model="form.quote"
          class="form-select"
          :class="{ 'is-invalid': fieldError('quote') }"
          :aria-describedby="quoteHelp ? ids.quoteHelp : undefined"
        >
          <option value="">{{ t("projects.window.noQuote") }}</option>
          <option v-for="q in quotes" :key="q.number" :value="q.number">
            {{ t("projects.window.quoteOption", { number: q.number, title: q.title }) }}
          </option>
        </select>
        <div v-if="fieldError('quote')" class="invalid-feedback">{{ fieldError("quote") }}</div>
        <div v-if="quoteHelp" :id="ids.quoteHelp" class="form-text">{{ quoteHelp }}</div>
      </div>

      <div v-if="fixed" class="col-12" data-test="milestones">
        <div class="form-label">
          {{ t("projects.window.milestones") }} <span class="text-danger" aria-hidden="true">*</span>
        </div>
        <div class="row g-2 d-none d-lg-flex small text-body-secondary" aria-hidden="true">
          <div class="col-lg-3">{{ t("projects.window.milestone") }}</div>
          <div class="col-lg-3">{{ t("projects.window.amount") }}</div>
          <div class="col-lg-3">{{ t("projects.window.on") }}</div>
          <div class="col-lg">{{ t("projects.window.orOnce") }}</div>
        </div>
        <div v-for="(r, i) in form.milestones" :key="r.key" class="mt-1" data-test="milestone">
          <div class="row g-2">
            <div class="col-12 col-lg-3">
              <input
                v-model="r.name"
                class="form-control"
                :class="{ 'is-invalid': fieldError(`milestones.${i}.name`) }"
                :placeholder="t('projects.window.milestone')"
                :aria-label="t('projects.window.milestoneName', { n: i + 1 })"
              />
            </div>
            <div class="col-6 col-lg-3">
              <div class="input-group">
                <span class="input-group-text">{{ symbol }}</span>
                <input
                  v-model="r.amount"
                  class="form-control text-end"
                  :class="{ 'is-invalid': fieldError(`milestones.${i}.amount`) }"
                  inputmode="decimal"
                  :aria-label="t('projects.window.milestoneAmount', { n: i + 1 })"
                />
              </div>
            </div>
            <div class="col-6 col-lg-3">
              <input
                v-model="r.due_on"
                type="date"
                class="form-control"
                :class="{ 'is-invalid': fieldError(`milestones.${i}.due_on`) }"
                :aria-label="t('projects.window.milestoneOn', { n: i + 1 })"
              />
            </div>
            <div class="col col-lg">
              <input
                v-model="r.waits_for"
                class="form-control"
                :class="{ 'is-invalid': fieldError(`milestones.${i}.waits_for`) }"
                :placeholder="t('projects.window.waitsPlaceholder')"
                :aria-label="t('projects.window.milestoneWaits', { n: i + 1 })"
              />
            </div>
            <div class="col-auto">
              <button
                type="button"
                class="btn btn-outline-secondary"
                :disabled="form.milestones.length === 1"
                :aria-label="t('projects.window.removeMilestone', { n: i + 1 })"
                @click="removeMilestone(i)"
              >
                <i class="bi bi-x-lg" aria-hidden="true"></i>
              </button>
            </div>
          </div>
          <div v-if="rowError(i)" class="invalid-feedback d-block">{{ rowError(i) }}</div>
        </div>
        <div v-if="fieldError('milestones')" class="invalid-feedback d-block">{{ fieldError("milestones") }}</div>
        <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mt-2">
          <button
            type="button"
            class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
            @click="addMilestone"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("projects.window.addMilestone") }}
          </button>
          <span class="fw-semibold" data-test="milestones-total"
            >{{ t("projects.window.total") }} <span class="bc-money">{{ amount(total) }}</span></span
          >
        </div>
        <div :id="ids.milestonesHelp" class="form-text">{{ t("projects.window.milestonesHelp") }}</div>
      </div>
      <CustomFieldInputs v-model="values" :fields="fields" :theirs="theirs" :error="error" />
    </div>
    <template #footer>
      <template v-if="project">
        <button
          type="button"
          class="btn btn-outline-secondary me-auto"
          :disabled="busy || !choices"
          @click="save(project.status !== 'done')"
        >
          {{ project.status === "done" ? t("projects.window.reopen") : t("projects.window.markDone") }}
        </button>
      </template>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("projects.window.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy || !choices">
        {{ project ? t("projects.window.save") : t("projects.window.create") }}
      </button>
    </template>
  </BaseModal>
</template>
