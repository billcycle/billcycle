<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, reactive, ref, toRefs } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { refusedField } from "@/api/http";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import {
  addAddress,
  chooseCurrency,
  chooseLanguage,
  getAccount,
  removeAddress,
  saveCompany,
  type Account,
  type AccountField,
  type CompanyCard,
} from "@/features/portal-account/api";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { type FieldValue, type FieldValues, heldAlike, shownValue } from "@/utils/customFields";
import { longDay, timeOfDay } from "@/utils/dates";
import { keepTyped } from "@/utils/typed";
import { inSentence } from "@/utils/words";
import { sentences } from "@/utils/lists";

// The customer's company as the drawing's portal-account has it. The Company card is a form beside a box that shows it
// as an invoice prints it, as it is typed, and saves with the card's foot, which counts what is not saved yet. Under it,
// the addresses every invoice goes to, each taken off with Remove (the last stays) and another added with Add, then the
// language and the currency they are written to and billed in. Each of those is saved as it is made.
//
// With one currency for everyone, the currency says that a card or a PayPal account in another still pays, converted
// by the customer's bank or PayPal, as drawn, naming each only while the customer can pay with it online now, as the
// frame's account card has it (the Pay page's answer), and saying nothing of either while they can pay with neither.
//
// The language is one of those the business offers, and the portal is in it from the moment it is saved, whatever was
// chosen at the foot of its pages before. The currency is chosen here only when the business lets customers choose, and
// only before their first invoice, whose day it names, as drawn, once a subscription's is coming, as the frame's
// subscriptions have it; with one for everyone it says so. Each address names the person it belongs to, with their
// title there, as drawn, and the card's line leads to People, which sets what else each person gets: an address taken
// off here takes that person's invoices with it, and one added that is a person's sends them theirs. The box prints the
// address as invoices do: its second line under the street, and the country. Staff viewing the portal as the contact
// sees it find every control off, as the server would refuse the change.
//
// While Settings › Customer portal has changing the company's details turned off, the Company card is the box alone, as
// invoices print it, and the addresses have no Remove and no Add: each says whom to write to instead. The language and
// the currency are not the company's details, and stay as they are.
//
// The business's own fields on customers that Settings › Custom fields shows in the portal join the card. The drawing's
// are all for staff alone, so its card has none; one shown in the portal is asked for after Phone, in the list's order,
// while the customer may change it, saved with the card and counted by its foot as the card's own are; and every one is
// in the box, as the portal's invoices print it under Bill to, "Preferred contact: Email", one holding nothing left
// out. One required of them, always or while a yes-or-no field of theirs says yes, is marked, and the server's refusal
// of it said under it.
const { t, te } = useI18n();
const words = useCustomerWords();
const business = useBusinessStore();
const standing = usePortalAccountStore();
const session = usePortalSessionStore();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const viewing = computed(() => session.me?.viewing != null);

// The Company card's fields, in the order the form has them, and the card as it was last saved.
const FIELDS = ["name", "address_line1", "address_line2", "city", "region", "postcode", "tax_id", "phone"] as const;
type Field = (typeof FIELDS)[number];
const cardOf = (from: CompanyCard): CompanyCard =>
  Object.fromEntries(FIELDS.map((f) => [f, from[f]])) as unknown as CompanyCard;
const form = reactive<CompanyCard>(cardOf({} as CompanyCard));
const kept = ref<CompanyCard>(cardOf({} as CompanyCard));

const load = useLoad(() => getAccount());
const account = computed(() => load.data.value);

// The business's own fields the portal shows, as the server last said; those the customer may change, which the card
// asks for; and what is typed in them, beside what they held when the card was last saved, by variable.
const fields = computed(() => account.value?.fields ?? []);
const editable = computed(() => fields.value.filter((f) => f.edits));
const heldOf = (a: Account): FieldValues =>
  Object.fromEntries(a.fields.filter((f) => f.edits).map((f) => [f.var, f.value]));
const values = ref<FieldValues>({});
const keptValues = ref<FieldValues>({});

// What is typed, as the server keeps it: trimmed, its runs of spaces made one.
const tidy = (s: string | undefined): string => (s ?? "").trim().replace(/\s+/g, " ");
const changes = computed(
  () =>
    FIELDS.filter((f) => tidy(form[f]) !== tidy(kept.value[f])).length +
    editable.value.filter((f) => !heldAlike(f.kind, values.value[f.var], keptValues.value[f.var])).length,
);

// keep takes what the server said of the company as the way it stands, and the card's form with it, but for what has
// been typed since a save was asked for (keepTyped). The frame's name for the customer follows, so that the account card
// says what was saved.
const card = reactive({ ...toRefs(form), values });
let take = keepTyped(card, "values");
function keep(a: Account): void {
  load.data.value = a;
  kept.value = cardOf(a);
  keptValues.value = heldOf(a);
  take({ ...cardOf(a), values: heldOf(a) });
  session.renamed(a.name);
}

// read is the first read, again from Try again when it failed. Only it fills the form: a later answer, to a change
// below, leaves what is being typed alone.
async function read(): Promise<void> {
  await load.load();
  if (load.data.value) {
    keep(load.data.value);
  }
}
onMounted(() => void read());

// The business by name where the words have it, or without it before the business has one.
const businessName = computed(() => business.facts?.name ?? "");
// detailsOn is whether Settings › Customer portal lets customers change their company's details and addresses here.
const detailsOn = computed(() => business.portal.company_details);
const said = (key: string, args: Record<string, unknown> = {}): string =>
  businessName.value
    ? t(`portalAccount.${key}`, { ...args, business: businessName.value })
    : t(`portalAccount.${key}NoName`, args);

// The state and ZIP code are a region and a postcode outside the US, and Canada's region a province, as the customer
// form has them.
const inUS = computed(() => account.value?.country === "US");
const regionLabel = computed(() => {
  if (inUS.value) {
    return t("portalAccount.state");
  }
  return account.value?.country === "CA" ? t("portalAccount.province") : t("portalAccount.region");
});

// The box beside the form: who an invoice is to, as the sheet prints it, from what is typed.
const billTo = computed(() => {
  const a = account.value!;
  const typed = {
    address_line1: tidy(form.address_line1),
    address_line2: tidy(form.address_line2),
    city: tidy(form.city),
    region: tidy(form.region),
    postcode: tidy(form.postcode),
    country: a.country,
  };
  const taxID = tidy(form.tax_id);
  return [
    a.contact,
    ...words.addressLines(typed),
    a.email,
    taxID ? t("invoices.sheet.taxId", { id: taxID }) : "",
    ...fields.value.map((f) => {
      const v = printed(f);
      return v.length > 0 ? t("customFields.line", { name: f.name, value: shownValue(f, v) }) : "";
    }),
  ].filter(Boolean);
});

// printed is what an invoice would print of field f: what is typed in it when the customer may change it, and what they
// hold in it otherwise, as the server keeps it. Yes or no always holds an answer, no until it is yes. A date is written
// as the pages write one.
function printed(f: AccountField): FieldValue {
  const v = f.edits ? (values.value[f.var] ?? "") : f.value;
  if (f.kind === "yes_no") {
    return v === "yes" ? "yes" : "no";
  }
  return Array.isArray(v) ? v : tidy(v);
}

// theirs is what the customer holds in each field the portal shows, as typed, which says whether a field required while
// one of theirs is yes is required now. The server has said already of one whose yes-or-no field the portal does not
// show.
const theirs = computed<FieldValues>(() => Object.fromEntries(fields.value.map((f) => [f.var, printed(f)])));

// What a save changed, as its notice names it: the address is its fields together, and the business's own fields,
// which the notice calls "your changes", are one part.
const PART: Record<Field, string> = {
  name: "name",
  address_line1: "address",
  address_line2: "address",
  city: "address",
  region: "address",
  postcode: "address",
  tax_id: "tax_id",
  phone: "phone",
};

// savedNotice says what a save changed, as the drawing's does: one thing an invoice prints by name ("your tax ID"),
// several as "your changes", and a phone number, which invoices do not print, only as told. Something taken off, as a
// tax ID cleared, is a change and not shown.
function savedNotice(parts: Set<string>, typed: CompanyCard): string {
  if (parts.size === 1 && parts.has("phone")) {
    return said("savedTold");
  }
  const [one] = [...parts];
  const shown = parts.size === 1 && FIELDS.some((f) => PART[f] === one && typed[f] !== "");
  return said("saved", { what: t(`portalAccount.savedWhat.${shown ? one : "changes"}`) });
}

// Saving the card. What the server refuses about a field is said under it; anything else above the form.
const busy = ref(false);
const saveError = ref("");
const refused = ref<{ field: string; message: string } | null>(null);
// When the card was last saved, as the server said, "" before it is.
const savedAt = ref("");
const refusal = (f: Field): string => (refused.value?.field === f ? refused.value.message : "");
// A refusal the inputs say under a field of the business's, which the server names fields.<var>.
const placed = (field: string): boolean =>
  (FIELDS as readonly string[]).includes(field) || editable.value.some((f) => field === `fields.${f.var}`);

async function save(): Promise<void> {
  if (changes.value === 0 || busy.value) {
    return;
  }
  busy.value = true;
  saveError.value = "";
  refused.value = null;
  take = keepTyped(card, "values");
  try {
    const typed = Object.fromEntries(FIELDS.map((f) => [f, tidy(form[f])])) as unknown as CompanyCard;
    const parts = new Set(FIELDS.filter((f) => typed[f] !== tidy(kept.value[f])).map((f) => PART[f]));
    if (editable.value.some((f) => !heldAlike(f.kind, values.value[f.var], keptValues.value[f.var]))) {
      parts.add("fields");
    }
    // Every field the customer may change, one emptied as nothing, which empties it.
    const own = Object.fromEntries(
      editable.value.map((f) => [f.var, values.value[f.var] ?? (f.kind === "several_of" ? [] : "")]),
    );
    const a = await saveCompany(typed, own);
    keep(a);
    savedAt.value = a.updated_at;
    toasts.success(savedNotice(parts, typed));
  } catch (e) {
    const [field, message] = [refusedField(e), whyNot(e)];
    if (placed(field)) {
      refused.value = { field, message };
    } else {
      saveError.value = message;
    }
  } finally {
    busy.value = false;
  }
}

function discard(): void {
  Object.assign(form, kept.value);
  values.value = { ...keptValues.value };
  refused.value = null;
  saveError.value = "";
}

// Who an address belongs to, as the server names the person at it, with their title there after a comma: "Dana
// Whitlock, office manager". An address that is nobody's, or that of somebody known only by it, names nobody.
function whose(email: string): string {
  const w = account.value!.whose.find((x) => x.email.toLowerCase() === email.toLowerCase());
  if (!w) {
    return "";
  }
  return w.title ? t("portalAccount.whose", { name: w.name, title: inSentence(w.title) }) : w.name;
}

// Adding and taking off an address, and choosing the language or the currency: each saved as it is made, with what went
// wrong said beside it. One at a time, so that two quick clicks make one change.
const adding = ref("");
const addError = ref("");
const listError = ref("");
const languageError = ref("");
const currencyError = ref("");
const changing = ref(false);

async function change(
  make: () => Promise<Account>,
  error: { value: string },
  done: (a: Account) => void,
): Promise<void> {
  if (changing.value) {
    return;
  }
  changing.value = true;
  addError.value = listError.value = languageError.value = currencyError.value = "";
  try {
    const a = await make();
    load.data.value = a;
    done(a);
  } catch (e) {
    error.value = whyNot(e);
  } finally {
    changing.value = false;
  }
}

function add(): void {
  const email = adding.value.trim();
  void change(
    () => addAddress(email),
    addError,
    () => {
      adding.value = "";
      toasts.success(t("portalAccount.added", { email }));
    },
  );
}

function remove(email: string): void {
  void change(
    () => removeAddress(email),
    listError,
    () => toasts.success(t("portalAccount.removed", { email })),
  );
}

// pickLanguage saves the language picked, which the portal is then in, and says so once it is, so that the notice reads
// in it. The select is put back to the one that stands afterwards, as the currency's is.
async function pickLanguage(event: Event): Promise<void> {
  const select = event.target as HTMLSelectElement;
  await change(
    () => chooseLanguage(select.value),
    languageError,
    (a) =>
      void session
        .written(a.language)
        .then(() => toasts.success(t("portalAccount.languageChosen", { language: words.language(a.language) }))),
  );
  select.value = account.value!.language;
}

// choose saves the currency picked. The select is put back to the one that stands afterwards, so that a refusal does
// not leave it showing a currency that was not saved.
async function choose(event: Event): Promise<void> {
  const select = event.target as HTMLSelectElement;
  await change(
    () => chooseCurrency(select.value),
    currencyError,
    (a) => toasts.success(t("portalAccount.currencyChosen", { currency: words.currency(a.currency) })),
  );
  select.value = account.value!.currency;
}

// The currency: chosen from those offered while the business lets customers choose and nothing has been billed yet;
// otherwise shown, with why it stays.
const canChoose = computed(() => account.value!.choose && !account.value!.billed);
const currencies = computed(() => (canChoose.value ? account.value!.currencies : [account.value!.currency]));
// Currencies by their name for many of them, "US dollars", or their code when the words have no name.
const inPlural = (code: string): string => (te(`currencies.${code}`) ? t(`currencies.${code}`, 2) : code);
// converts is what pays in another currency, of the ways the customer can pay online now, and "" for neither.
const converts = computed(() => {
  const card = standing.ways.includes("card");
  if (standing.ways.includes("paypal")) {
    return card ? t("portalAccount.convertsCardPayPal") : t("portalAccount.convertsPayPal");
  }
  return card ? t("portalAccount.convertsCard") : "";
});
// first is the day the first invoice comes, while it is still to come, and "" when no subscription has it coming: the
// frame's subscriptions say which comes first.
const first = computed(() => standing.coming?.next?.on ?? "");
const currencyHelp = computed(() => {
  const a = account.value!;
  if (!a.choose) {
    return sentences([said("currencyOne", { currency: inPlural(a.currency) }), converts.value]);
  }
  if (a.billed) {
    return t("portalAccount.currencyFixed");
  }
  return first.value ? said("currencyChooseOn", { day: longDay(first.value) }) : said("currencyChoose");
});
</script>

<template>
  <PageHead :title="t('portalAccount.title')" :sub="t('portalAccount.sub')" />
  <div v-if="load.error.value && !account" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ load.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="read()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <fieldset v-if="account" class="vstack gap-4" :disabled="viewing">
    <form class="card" novalidate @submit.prevent="save">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalAccount.company") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <div v-if="saveError" class="alert alert-danger" role="alert">{{ saveError }}</div>
        <div class="row g-4">
          <div v-if="detailsOn" class="col-lg-7">
            <div class="row g-3">
              <div class="col-12">
                <label class="form-label" for="pa-name">{{ t("portalAccount.name") }}</label>
                <input
                  id="pa-name"
                  v-model="form.name"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('name') }"
                  autocomplete="organization"
                />
                <div v-if="refusal('name')" class="invalid-feedback d-block">{{ refusal("name") }}</div>
              </div>
              <div class="col-12">
                <label class="form-label" for="pa-line1">{{ t("portalAccount.address") }}</label>
                <input
                  id="pa-line1"
                  v-model="form.address_line1"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('address_line1') }"
                  autocomplete="address-line1"
                />
                <div v-if="refusal('address_line1')" class="invalid-feedback d-block">
                  {{ refusal("address_line1") }}
                </div>
              </div>
              <div class="col-12">
                <label class="form-label" for="pa-line2"
                  >{{ t("portalAccount.line2") }}
                  <span class="text-body-secondary fw-normal">{{ t("portalAccount.optional") }}</span></label
                >
                <input
                  id="pa-line2"
                  v-model="form.address_line2"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('address_line2') }"
                  autocomplete="address-line2"
                />
                <div v-if="refusal('address_line2')" class="invalid-feedback d-block">
                  {{ refusal("address_line2") }}
                </div>
              </div>
              <div class="col-sm-6">
                <label class="form-label" for="pa-city">{{ t("portalAccount.city") }}</label>
                <input
                  id="pa-city"
                  v-model="form.city"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('city') }"
                  autocomplete="address-level2"
                />
                <div v-if="refusal('city')" class="invalid-feedback d-block">{{ refusal("city") }}</div>
              </div>
              <div class="col-6 col-sm-3">
                <label class="form-label" for="pa-state">{{ regionLabel }}</label>
                <input
                  id="pa-state"
                  v-model="form.region"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('region') }"
                  autocomplete="address-level1"
                />
                <div v-if="refusal('region')" class="invalid-feedback d-block">{{ refusal("region") }}</div>
              </div>
              <div class="col-6 col-sm-3">
                <label class="form-label" for="pa-zip">{{
                  inUS ? t("portalAccount.zip") : t("portalAccount.postcode")
                }}</label>
                <input
                  id="pa-zip"
                  v-model="form.postcode"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('postcode') }"
                  autocomplete="postal-code"
                />
                <div v-if="refusal('postcode')" class="invalid-feedback d-block">{{ refusal("postcode") }}</div>
              </div>
              <div class="col-sm-6">
                <label class="form-label" for="pa-tax"
                  >{{ t("portalAccount.taxId") }}
                  <span class="text-body-secondary fw-normal">{{ t("portalAccount.optional") }}</span></label
                >
                <input
                  id="pa-tax"
                  v-model="form.tax_id"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('tax_id') }"
                  :placeholder="t('portalAccount.taxIdPlaceholder')"
                  aria-describedby="pa-tax-help"
                />
                <div id="pa-tax-help" class="form-text">{{ t("portalAccount.taxIdHelp") }}</div>
                <div v-if="refusal('tax_id')" class="invalid-feedback d-block">{{ refusal("tax_id") }}</div>
              </div>
              <div class="col-sm-6">
                <label class="form-label" for="pa-phone"
                  >{{ t("portalAccount.phone") }}
                  <span class="text-body-secondary fw-normal">{{ t("portalAccount.optional") }}</span></label
                >
                <input
                  id="pa-phone"
                  v-model="form.phone"
                  type="tel"
                  class="form-control"
                  :class="{ 'is-invalid': refusal('phone') }"
                  autocomplete="tel"
                />
                <div v-if="refusal('phone')" class="invalid-feedback d-block">{{ refusal("phone") }}</div>
              </div>
              <CustomFieldInputs
                v-model="values"
                :fields="editable"
                :theirs="theirs"
                :error="refused ?? undefined"
                col="col-sm-6"
              />
            </div>
          </div>
          <div :class="detailsOn ? 'col-lg-5' : 'col-12'">
            <div class="bc-label mb-2">{{ t("portalAccount.onInvoices") }}</div>
            <div class="border rounded-3 bg-body-tertiary p-3 small" data-testid="bill-to">
              <div class="bc-label mb-1">{{ t("invoices.sheet.billTo") }}</div>
              <b>{{ tidy(form.name) }}</b>
              <template v-for="line in billTo" :key="line"><br />{{ line }}</template>
            </div>
            <p v-if="detailsOn" class="small text-body-secondary mt-2 mb-0">{{ said("told") }}</p>
            <PortalTurnedOff v-else what="company_details" class="mt-2" />
          </div>
        </div>
      </div>
      <div v-if="detailsOn" class="card-footer bg-transparent">
        <div class="d-flex flex-wrap align-items-center gap-2">
          <span v-if="changes > 0" class="small text-primary fw-semibold me-auto" role="status">
            {{ t("portalAccount.unsaved", changes) }}
          </span>
          <span v-else-if="savedAt" class="small text-body-secondary me-auto" role="status">
            <i class="bi bi-check2 text-success me-1" aria-hidden="true"></i
            >{{ t("portalAccount.savedAt", { time: timeOfDay(savedAt) }) }}
          </span>
          <span v-else class="small text-body-secondary me-auto" role="status">{{ t("portalAccount.noChanges") }}</span>
          <div class="d-flex gap-2 ms-auto">
            <button type="button" class="btn btn-outline-secondary" :disabled="changes === 0 || busy" @click="discard">
              {{ t("portalAccount.discard") }}
            </button>
            <button type="submit" class="btn btn-primary" :disabled="changes === 0 || busy">
              {{ t("portalAccount.save") }}
            </button>
          </div>
        </div>
      </div>
    </form>

    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("portalAccount.invoicesAndEmails") }}</h2>
          <p class="bc-sub">
            <I18nT keypath="portalAccount.invoicesSub" scope="global">
              <template #people>
                <RouterLink :to="{ name: 'portal-people' }">{{ t("portalAccount.people") }}</RouterLink>
              </template>
            </I18nT>
          </p>
        </div>
      </div>
      <div class="card-body">
        <ul class="list-group list-group-flush border-bottom">
          <li
            v-for="email in account.send_to"
            :key="email"
            class="list-group-item d-flex align-items-center gap-3 px-0"
          >
            <i class="bi bi-envelope text-body-secondary flex-none" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <div class="fw-semibold text-break">{{ email }}</div>
              <div v-if="whose(email)" class="small text-body-secondary">{{ whose(email) }}</div>
            </div>
            <button
              v-if="detailsOn"
              type="button"
              class="btn btn-outline-secondary btn-sm flex-none"
              :disabled="account.send_to.length < 2 || changing"
              :aria-label="t('portalAccount.removeAbout', { email })"
              @click="remove(email)"
            >
              {{ t("portalAccount.remove") }}
            </button>
          </li>
        </ul>
        <div v-if="listError" class="alert alert-danger mt-3 mb-0" role="alert">{{ listError }}</div>
        <PortalTurnedOff v-if="!detailsOn" what="company_details" class="mt-3" />
        <form v-else class="mt-3" novalidate @submit.prevent="add">
          <div class="input-group bc-add">
            <input
              v-model="adding"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': addError }"
              :placeholder="t('portalAccount.addPlaceholder')"
              :aria-label="t('portalAccount.addLabel')"
              autocomplete="email"
            />
            <button
              type="submit"
              class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              :disabled="changing"
            >
              <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("portalAccount.add") }}
            </button>
          </div>
          <div v-if="addError" class="invalid-feedback d-block">{{ addError }}</div>
        </form>
        <hr class="my-4" />
        <div class="row g-3">
          <div class="col-sm-6">
            <label class="form-label" for="pa-language">{{ t("portalAccount.language") }}</label>
            <select
              id="pa-language"
              class="form-select"
              :class="{ 'is-invalid': languageError }"
              :value="account.language"
              :disabled="changing"
              aria-describedby="pa-language-help"
              @change="pickLanguage"
            >
              <option v-for="code in account.languages" :key="code" :value="code" :lang="code">
                {{ words.language(code) }}
              </option>
            </select>
            <div id="pa-language-help" class="form-text">{{ t("portalAccount.languageAbout") }}</div>
            <div v-if="languageError" class="invalid-feedback d-block">{{ languageError }}</div>
          </div>
          <div class="col-sm-6">
            <label class="form-label" for="pa-currency">{{ t("portalAccount.currency") }}</label>
            <select
              id="pa-currency"
              class="form-select"
              :class="{ 'is-invalid': currencyError }"
              :value="account.currency"
              :disabled="!canChoose || changing"
              aria-describedby="pa-currency-help"
              @change="choose"
            >
              <option v-for="code in currencies" :key="code" :value="code">{{ words.currency(code) }}</option>
            </select>
            <div id="pa-currency-help" class="form-text">{{ currencyHelp }}</div>
            <div v-if="currencyError" class="invalid-feedback d-block">{{ currencyError }}</div>
          </div>
        </div>
      </div>
    </div>
  </fieldset>
</template>
