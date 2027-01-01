<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, toRefs, useId, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import CustomFieldInputs from "@/components/CustomFieldInputs.vue";
import FileDrop from "@/components/FileDrop.vue";
import PageHead from "@/components/PageHead.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useAction } from "@/composables/useAction";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb, usePageTrail } from "@/composables/usePageCrumb";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  addCustomer,
  archiveCustomer,
  getAccount,
  getChoices,
  getCustomer,
  restoreCustomer,
  saveCustomer,
  sendSignInLink,
  type CertificateCopy,
  type Clash,
  type Customer,
  type CustomerForm,
  type ProcessingFee,
  uploadExemptionCopy,
} from "@/features/customers/api";
import { usePortalLengths } from "@/composables/usePortalLengths";
import { useWhyNot } from "@/composables/useWhyNot";
import { getCustomFields } from "@/features/custom-fields/api";
import ClashNotice from "@/features/customers/components/ClashNotice.vue";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import TurnOffAutopayModal from "@/features/customers/components/TurnOffAutopayModal.vue";
import { useClashCheck } from "@/features/customers/composables/useClashCheck";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { useLateFeeWords } from "@/features/invoices/composables/useLateFeeWords";
import { getAutopay, type StaffAutopay } from "@/features/payments/api";
import BrandMark from "@/features/payments/components/BrandMark.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { wayOf } from "@/features/portal-pay/saved";
import { standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { getPlace, type Tax } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { type FieldValues, needsWords } from "@/utils/customFields";
import { monthAndYear, shortDay } from "@/utils/dates";
import { feeTerms } from "@/utils/fees";
import { money } from "@/utils/money";
import { keepTyped } from "@/utils/typed";

// Adding a customer, at /customers/new, or changing one, at /customers/{slug}/edit: who they are and how they are
// billed, with what saving does beside it. Only the name and the email are needed. A name or an email another customer
// already has is said over the form as it is typed, with the way to that customer, and Save waits until it is changed.
//
// The drawing's address is one box; here it is the parts the portal's form has (street, its second line, town, state
// or region, postcode, country), since the tax a customer pays is worked out from their state and town, which a box
// would leave to guesswork. Sales tax says what the address pays as it is typed, asked of the server a moment after it
// changes, or Exempt, with the certificate's number, the last day it holds, and a copy of it, a PDF or a picture,
// uploaded as it is chosen and kept once the customer is saved naming it. The processing fee can be waived for
// the customer alone while Settings › Payments adds one, its switch saying the fees in numbers, a card's and PayPal's,
// as the pages name them; it is hidden while no fee is added, as there is nothing to waive. Reminders can be turned off
// for the customer alone, under when they go as Settings › Late fees sets them, and so can late fees while it adds
// them, under its rule, in the customer's currency, which their invoices take the fees in. The card is the drawing's
// "Reminders and late fees" then, and "Reminders" while there are none to turn off, as their switch is hidden.
//
// Customer portal, last: a new customer's contact is invited to it when saved, unless the switch is turned off, which
// starts as Settings › Customer portal has it; while it takes no passwords, nothing here says one is optional; a saved
// customer's card says who signs in, how, and how far they have come, with Send a sign-in link for a contact who needs
// one now, and, as drawn, a line under them to the People tab, where everybody else who signs in is.
//
// A saved customer's side card says, as drawn, what they owe, the same figure their page shows; their subscription, as
// the customers list's Subscription column says it; their autopay in a word; and since when they have been a customer.
//
// Custom fields, as Settings › Custom fields sets them, have their card after Billing, as drawn, while there are any on
// customers: every one, in their order, staff seeing them all. A yes-or-no field another field is required by while it
// is yes says so under it, as drawn: "When yes, an invoice cannot be sent without a PO number." Every field is sent each
// time, as the rest of the form is, and one the server refuses says why under it.
const { t, te, locale } = useI18n();
const lengths = usePortalLengths();
const route = useRoute();
const router = usePageRouter();
const session = useAdminSessionStore();
const business = useBusinessStore();
const toasts = usePageToasts(() => c.value?.name);
const whyNot = useWhyNot();
const words = useCustomerWords();
const feeWords = useLateFeeWords();
const taxWords = useTaxWords();
const formId = useId();
const ids = {
  name: useId(),
  contact: useId(),
  email: useId(),
  emailHelp: useId(),
  sendTo: useId(),
  sendToHelp: useId(),
  phone: useId(),
  taxId: useId(),
  line1: useId(),
  addressHelp: useId(),
  line2: useId(),
  city: useId(),
  region: useId(),
  regions: useId(),
  postcode: useId(),
  country: useId(),
  terms: useId(),
  termsHelp: useId(),
  currency: useId(),
  currencyHelp: useId(),
  language: useId(),
  languageHelp: useId(),
  tax: useId(),
  taxLabel: useId(),
  taxFrom: useId(),
  taxHelp: useId(),
  taxExempt: useId(),
  exemptHelp: useId(),
  certificate: useId(),
  expires: useId(),
  expiresHelp: useId(),
  copy: useId(),
  copyError: useId(),
  reminders: useId(),
  remindersHelp: useId(),
  lateFees: useId(),
  lateFeesHelp: useId(),
  fees: useId(),
  feesHelp: useId(),
  invite: useId(),
  inviteHelp: useId(),
};

// The customer being changed, "" for a new one until they are added.
const slug = ref(String(route.params.slug ?? ""));
const editing = computed(() => slug.value !== "");

const blank = () => ({
  name: "",
  contact: "",
  email: "",
  sendTo: [] as string[],
  phone: "",
  taxId: "",
  line1: "",
  line2: "",
  city: "",
  region: "",
  postcode: "",
  country: "",
  terms: 0,
  currency: "",
  language: "",
  exempt: false,
  certificate: "",
  expires: "",
  reminders: true,
  lateFees: true,
  fees: true,
  invite: true,
});
const form = reactive(blank());
// The copy of the certificate, uploaded or on file; while one is uploading; and what was wrong with the last chosen.
const copy = ref<CertificateCopy | null>(null);
const copying = ref(false);
const copyError = ref("");
// What a copy can be, as the chooser offers it.
const COPIES = "application/pdf,image/png,image/jpeg,.pdf,.png,.jpg,.jpeg";
async function chooseCopy(file: File): Promise<void> {
  copying.value = true;
  copyError.value = "";
  try {
    copy.value = await uploadExemptionCopy(file, file.name);
  } catch (e) {
    copyError.value = errorMessage(e);
  } finally {
    copying.value = false;
  }
}

const choices = useLoad(() => getChoices());
// The custom fields, read once, as the choices are: those on customers are asked for, and those on other records say
// under a yes-or-no field what its yes makes required.
const customFields = useLoad(() => getCustomFields());
const ownFields = computed(() => (customFields.data.value ?? []).filter((f) => f.on === "customer"));
const values = ref<FieldValues>({});
const fieldHelp = computed(() =>
  Object.fromEntries(
    ownFields.value
      .filter((f) => f.kind === "yes_no")
      .map((f) => [f.var, needsWords(f, customFields.data.value ?? [])])
      .filter(([, said]) => said !== ""),
  ),
);
// A customer nobody has is the not-found page, put in this one's place at the same address; the read then has nothing.
const customer = useLoad(() => router.orNotFound(getCustomer(slug.value)));
const c = computed(() => customer.data.value);
// The form is drawn once what it offers has been read, with the custom fields, and, for a customer being changed, the
// customer.
const ready = computed(
  () => choices.data.value !== null && customFields.data.value !== null && (!editing.value || c.value !== null),
);
const loadError = computed(() => choices.error.value || customFields.error.value || customer.error.value);

// A name or an email another customer has, as the check last answered or a save was refused for; and what else a save
// was refused for, under the field the server named or over the form when it named none.
const { clashes } = useClashCheck(() => ({
  name: form.name,
  email: form.email,
  except: editing.value ? slug.value : undefined,
}));
const error = reactive({ field: "", message: "" });
const busy = ref(false);

// typed is all that is typed and chosen, the form with the certificate's copy and the business's own fields, and take
// puts what the server kept of it in it, but for what has been typed since that was asked for (keepTyped).
const typed = reactive({ ...toRefs(form), copy, values });
let take = keepTyped(typed, "values");

// fill puts a customer in the form as they are kept, and gives the fields that keep what has been typed since. Invoices
// that go to the email alone show no recipients, so that they follow the email when it is changed; the server keeps the
// email as the one recipient when none is given.
function fill(x: Customer): string[] {
  const toEmailAlone = x.send_to.length === 1 && x.send_to[0]!.toLowerCase() === x.email.toLowerCase();
  const since = take({
    name: x.name,
    contact: x.contact,
    email: x.email,
    sendTo: toEmailAlone ? [] : [...x.send_to],
    phone: x.phone,
    taxId: x.tax_id,
    line1: x.address_line1,
    line2: x.address_line2,
    city: x.city,
    region: x.region,
    postcode: x.postcode,
    country: x.country,
    terms: x.terms_days,
    currency: x.currency,
    language: x.language,
    exempt: x.tax_exempt,
    certificate: x.exemption_certificate,
    expires: x.exemption_expires,
    reminders: x.reminders,
    lateFees: x.late_fees,
    fees: x.fees,
    copy: x.exemption_copy ?? null,
    values: { ...x.fields },
  });
  // An exempt customer's own tax says only that they are exempt, and the first choice says what their address pays: it
  // is asked for, as a new customer's is, and as an address typed since is.
  const elsewhere = since.some((name) => ["country", "region", "city"].includes(name));
  if (x.tax && x.tax.none !== "exempt" && !elsewhere) {
    place.value = x.tax;
    asked = placeKey();
  } else {
    askPlace();
  }
  return since;
}

// A new customer starts with what the business bills in and writes in, its terms for new customers, and the country
// the browser is set for, which is where most of the business's customers are likely to be.
function startNew(): void {
  const o = choices.data.value!;
  Object.assign(form, {
    terms: o.terms_days,
    currency: o.currency,
    language: o.language,
    invite: o.invite,
    country: o.countries.includes(browserCountry()) ? browserCountry() : "",
  });
  askPlace();
}

function browserCountry(): string {
  try {
    return new Intl.Locale(navigator.language).maximize().region ?? "";
  } catch {
    return "";
  }
}

// Their autopay, for Billing and the side card. It is read beside the customer and not waited for, as the form is
// whole without it.
const autopay = useLoad(() => getAutopay(slug.value));
// Where they stand, for the side card's balance, read beside the customer and not waited for, as autopay is.
const account = useLoad(() => getAccount(slug.value));

// The form is filled once what it offers has been read, with the customer when it changes one.
async function start(): Promise<void> {
  if (editing.value) {
    void autopay.load();
    void account.load();
  }
  await Promise.all([choices.load(), customFields.load(), editing.value ? customer.load() : undefined]);
  if (c.value) {
    fill(c.value);
  } else if (!editing.value && choices.data.value) {
    startNew();
  }
}
void start();

// ---- what the page says of itself
usePageTitle(() =>
  editing.value ? (c.value ? t("customers.editTitle", { name: c.value.name }) : "") : t("customers.new"),
);
usePageCrumb(() => (editing.value ? t("customers.edit") : ""));
usePageTrail(() =>
  editing.value && c.value
    ? [{ words: c.value.name, to: { name: "admin-customer", params: { slug: c.value.slug } } }]
    : [],
);
const title = computed(() =>
  editing.value ? t("customers.editTitle", { name: c.value?.name ?? "" }) : t("customers.new"),
);
const sub = computed(() =>
  editing.value
    ? c.value
      ? t("customers.editSub", { date: monthAndYear(c.value.since) })
      : ""
    : t("customers.newSub"),
);
const cancelTo = computed(() =>
  editing.value ? { name: "admin-customer", params: { slug: slug.value } } : { name: "admin-customers" },
);

const nameClash = computed(() => clashes.value.find((x) => x.field === "name"));
const emailClash = computed(() => clashes.value.find((x) => x.field === "email"));

// ---- the choices, as the form offers them
const o = computed(() => choices.data.value);
const isUS = computed(() => form.country === "US");
// The states or provinces the address's country keeps by their codes, offered as the field is typed in.
const regions = computed(() => o.value?.regions[form.country] ?? []);
const regionLabel = computed(() => {
  if (isUS.value) {
    return t("customers.state");
  }
  return form.country === "CA" ? t("customers.province") : t("customers.region");
});
const countries = computed(() =>
  (o.value?.countries ?? [])
    .map((code) => ({ code, name: words.country(code) }))
    .sort((a, b) => a.name.localeCompare(b.name)),
);
// The terms offered, with the customer's own among them when it is one an import brought that the list has not.
const terms = computed(() => {
  const days = [...(o.value?.terms ?? [])];
  if (!days.includes(form.terms)) {
    days.push(form.terms);
    days.sort((a, b) => a - b);
  }
  return days;
});
const currencies = computed(() => {
  const codes = [...(o.value?.currencies ?? [])];
  if (form.currency && !codes.includes(form.currency)) {
    codes.unshift(form.currency);
  }
  return codes;
});
const currencyFixed = computed(() => !o.value?.choose);
// What keeps a customer's own currency, when customers choose, in words: the invoices or payments in it that their read
// says fix it, or "" while nothing does. The field then shows it as it is, as the drawing has it, since nothing billed or
// paid is converted.
const currencyKept = computed(() => {
  const by = editing.value ? c.value?.fixed : undefined;
  if (!by) {
    return "";
  }
  const key = by === "payments" ? "customers.currencyFixedPayments" : "customers.currencyFixedInvoices";
  return t(key, { name: c.value!.name });
});
const languages = computed(() => {
  const codes = [...(o.value?.languages ?? [])];
  if (form.language && !codes.includes(form.language)) {
    codes.push(form.language);
  }
  return codes;
});
// What the invitation lets the contact do, in the drawing's words wherever they are true: their invoices, quotes and
// payments, which an account owner sees; saving a way to pay while Settings › Customer portal lets them and one can be
// saved in the customer's currency (choices' saving), and turning on autopay while it lets them and autopay charges one
// of those, which are all the help names then; and a password while it takes passwords. Of the ways, a card is named
// whenever it is among them, as the drawing names it beside the others its business offers; else the others.
const inviteHelp = computed(() => {
  const p = business.portal;
  const can = p.save_methods ? o.value?.saving[form.currency || o.value.currency] : undefined;
  const autopay = p.autopay && (can?.autopay.length ?? 0) > 0;
  const ways = (autopay ? can?.autopay : can?.ways) ?? [];
  const link = p.passwords ? "" : "Link";
  if (ways.length === 0) {
    return t(`customers.portal.inviteHelp${link}`);
  }
  const bank = ways.includes("bank_account");
  const pal = ways.includes("paypal");
  const named = ways.includes("card") ? "card" : bank && pal ? "bankOrPayPal" : bank ? "bank" : "paypal";
  const key = autopay ? "inviteHelpAutopay" : "inviteHelpSave";
  return t(`customers.portal.${key}${link}`, { ways: t(`customers.portal.saves.${named}`) });
});
// The business's name for the currency's help, when one currency is everyone's; the bar's foot has not asked for it.
watch(currencyFixed, (fixed) => fixed && void business.load(), { immediate: true });
const businessName = computed(() => business.facts?.name ?? "");
const currencyPlural = computed(() => {
  const code = o.value?.currency ?? "";
  return te(`currencies.${code}`) ? t(`currencies.${code}`, 2) : code;
});

// ---- sales tax
// What the address typed pays today, as the server works it out from Settings › Taxes: the customer's own, read with
// them, and asked again a moment after the address changes, or outside the United States their Tax ID, by which a
// business may account for the tax itself. A new customer's is asked at once, which is how a business that charges one
// rate everywhere sees it before any address is typed. An answer to an address since changed is not kept, and one that
// does not come leaves the form saying how tax is worked out, without the rates.
const place = ref<Tax | null>(null);
const typedPlace = () => ({
  country: form.country,
  region: form.region.trim(),
  city: form.city.trim(),
  tax_id: form.country === "US" ? "" : form.taxId.trim(),
});
const placeKey = (): string => JSON.stringify(typedPlace());
let asked = "";
let soon: number | undefined;
let asking: AbortController | null = null;

function askPlace(): void {
  const key = placeKey();
  if (key === asked) {
    return;
  }
  asked = key;
  asking?.abort();
  const mine = new AbortController();
  asking = mine;
  getPlace(typedPlace(), mine.signal).then(
    (got) => {
      if (asking === mine) {
        place.value = got;
      }
    },
    () => {
      if (asking === mine) {
        asked = "";
      }
    },
  );
}
watch(placeKey, () => {
  window.clearTimeout(soon);
  soon = window.setTimeout(askPlace, 300);
});
onBeforeUnmount(() => {
  window.clearTimeout(soon);
  asking?.abort();
});

const oneRate = computed(() => place.value?.by === "one_rate");
// The rates the address gives, or why there are none; nothing while it says nowhere yet.
const taxSaid = computed(() => {
  const p = place.value;
  if (!p || p.none === "no_place") {
    return "";
  }
  return taxWords.words(p, { country: form.country, region: taxWords.regionCode(form.country, form.region) });
});
// The help under it: whose rates they are, and where they are set.
const taxHelp = computed(() => {
  const p = place.value;
  if (oneRate.value) {
    return "customers.taxOneRateHelp";
  }
  if (!p || p.none === "no_place") {
    return "customers.taxOnceFilled";
  }
  if (taxWords.reversed(p.rates)) {
    return "customers.taxReversed";
  }
  return p.rates.length > 0 ? "customers.taxRatesOf" : "customers.taxWorkedOut";
});
// Said under the Tax ID when it is why they are charged VAT: it is not a VAT number of the country they are in.
const notVAT = computed(() =>
  place.value?.bad_number ? t("customers.taxIdNotVat", { country: taxWords.country(form.country) }) : "",
);
// When reminders go, as Settings › Late fees sets them, for the help under the switch: the words, the days after the
// due date as a list ("3, 7 and 14", as drawn), and the number that picks the plural, which is the day itself for one
// alone.
const dayList = useDayList();
const remindersHelp = computed(() => {
  const r = o.value?.reminders ?? { before: false, after: [] };
  const after = dayList(r.after.map(String));
  const n = r.after.length === 1 ? r.after[0]! : 2;
  if (r.before && r.after.length > 0) {
    return { key: "customers.remindersBoth", after, n };
  }
  if (r.before) {
    return { key: "customers.remindersBefore", after, n };
  }
  return { key: r.after.length > 0 ? "customers.remindersAfter" : "customers.remindersNone", after, n };
});
// The late fee's rule while Settings › Late fees adds them, for the help under its switch, in the customer's currency.
const feeRule = computed(() => o.value?.late_fee ?? null);
const feeCurrency = computed(() => form.currency || o.value?.currency || "USD");
// The processing fees Settings › Payments adds, for the switch that waives them, as drawn: "3% by card, 3.5% by PayPal",
// each in its terms as the pages name them, in the customer's currency, which a fixed part is in; "" while it adds
// none, when the switch is hidden.
const processingFees = computed(() => {
  const terms = (f: ProcessingFee) => feeTerms(f.percent, f.fixed, feeCurrency.value, locale.value);
  const card = o.value?.card_fee ? t("customers.processingFee.card", { terms: terms(o.value.card_fee) }) : "";
  const paypal = o.value?.paypal_fee ? t("customers.processingFee.paypal", { terms: terms(o.value.paypal_fee) }) : "";
  return card && paypal ? t("customers.processingFee.both", { card, paypal }) : card || paypal;
});
// Whose rates they are, as a list says where a customer is ("Portland, ME"), or the state's name with no town typed.
const taxPlace = computed(() => {
  const region = taxWords.regionCode(form.country, form.region);
  const city = form.city.trim();
  return city ? words.place({ city, region, country: form.country }) : taxWords.place(form.country, region);
});

// ---- saving
const fieldError = (field: string): string => (error.field === field ? error.message : "");
const nameError = computed(() => fieldError("name") || (nameClash.value ? t("customers.nameTaken") : ""));
const emailError = computed(
  () => fieldError("email") || (emailClash.value ? t("customers.emailTaken", { name: emailClash.value.name }) : ""),
);
// Whoever has the contact's address signs in as an account owner. So once there is something for them to own, which the
// server says (contact_held), it is greyed out for a role that gives no sign-ins, with why under it in its help's place.
const emailHeld = computed(() => (c.value?.contact_held ?? false) && !session.can("customers.sign_ins"));
const FIELDS = new Set([
  "name",
  "contact",
  "email",
  "send_to",
  "phone",
  "tax_id",
  "address_line1",
  "address_line2",
  "city",
  "region",
  "postcode",
  "country",
  "terms_days",
  "currency",
  "language",
  "tax_exempt",
  "exemption_certificate",
  "exemption_expires",
]);
// A refusal of a custom field is said under it, as the others are.
const placed = (field: string): boolean =>
  FIELDS.has(field) || ownFields.value.some((f) => field === `fields.${f.var}`);
const formError = computed(() => (error.message && !placed(error.field) ? error.message : ""));

function sent(): CustomerForm {
  return {
    name: form.name,
    contact: form.contact,
    email: form.email,
    send_to: form.sendTo,
    phone: form.phone,
    tax_id: form.taxId,
    address_line1: form.line1,
    address_line2: form.line2,
    city: form.city,
    region: form.region,
    postcode: form.postcode,
    country: form.country,
    terms_days: form.terms,
    // With one currency for everyone the field shows it and is not sent: the customer keeps theirs.
    currency: currencyFixed.value ? undefined : form.currency,
    language: form.language,
    tax_exempt: form.exempt,
    exemption_certificate: form.certificate,
    exemption_expires: form.expires,
    exemption_copy: copy.value?.id ?? 0,
    reminders: form.reminders,
    late_fees: form.lateFees,
    fees: form.fees,
    // Only a new customer's contact is invited by saving; one saved already is sent a link from the portal's card.
    invite: editing.value ? undefined : form.invite,
    // Every field, an empty one as nothing, which empties it.
    fields: Object.fromEntries(
      ownFields.value.map((f) => [f.var, values.value[f.var] ?? (f.kind === "several_of" ? [] : "")]),
    ),
  };
}

// save keeps the customer and goes to their page, unless more has been typed since it was asked for: that is still to be
// saved, so the form stays with it, and says why. It is then the customer's own form, for one just added too, whom
// another save changes.
async function save(): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  take = keepTyped(typed, "values");
  const adding = !editing.value;
  try {
    const saved = adding ? await addCustomer(sent()) : await saveCustomer(slug.value, sent());
    const more = fill(saved).length > 0;
    toasts.success(
      t(adding ? "customers.added" : "customers.saved", { name: saved.name }),
      more ? t("toasts.typedSince") : undefined,
    );
    if (!more) {
      await router.push({ name: "admin-customer", params: { slug: saved.slug } });
      return;
    }
    customer.data.value = saved;
    slug.value = saved.slug;
    if (adding) {
      void autopay.load();
      void account.load();
      await router.become({ name: "admin-customer-edit", params: { slug: saved.slug } });
    }
  } catch (e) {
    const message = whyNot(e);
    if (isRefusal(e, "conflict") && Array.isArray(e.details.clashes)) {
      clashes.value = e.details.clashes as Clash[];
    } else {
      Object.assign(error, { field: refusedField(e), message });
    }
  } finally {
    busy.value = false;
  }
}

// ---- archiving, and bringing back
const archiving = useAction(async () => {
  const archived = await archiveCustomer(slug.value);
  toasts.success(t("customers.archivedToast", { name: archived.name }), t("customers.archivedToastMore"));
  await router.push({ name: "admin-customer", params: { slug: archived.slug } });
});
const restoring = useAction(async () => {
  const restored = await restoreCustomer(slug.value);
  customer.data.value = restored;
  toasts.success(t("customers.restored", { name: restored.name }));
});
const sideError = computed(() => archiving.error.value || restoring.error.value);

// ---- the side card's balance
// What they owe, the same figure their page shows: in their own currency, nothing in it when nothing is owed, and then
// what they owe in each other currency, as nothing is converted, each after a plus as the customers list joins them.
// A read that failed says so where the balance would be, as their page does.
const balance = computed(() => {
  const a = account.data.value;
  if (!a) {
    return [];
  }
  const owed = a.owed.length > 0 ? a.owed : [{ currency: a.currency, total: 0 }];
  return owed.map((o) => money(o.total, o.currency, locale.value));
});

// ---- the side card's subscription
// The subscription the customers list shows for them, read with where they stand, and said as the list's Subscription
// column says it, so that the two agree: what each invoice bills before tax and how often ("$950.00 a month"), as
// drawn; and under it, while it is not billing as usual or they have others, the column's line of how it stands
// ("Paused until Jan 1, 2027", "Ended Jul 31", "Managed IT · 1 more"). The drawing's is one billing as usual, alone,
// which says no more. A customer the column says None for has no line.
const subWords = useSubscriptionWords();
const sideSub = computed(() => account.data.value?.subscription ?? null);
const sideSubState = computed(() => {
  const s = sideSub.value;
  return s && (standing(s) !== "active" || s.more > 0) ? words.subscription(s) : "";
});
// Archiving ends their subscriptions for good, which takes a role that sends invoices. So while one of them has not
// ended (the one shown has ended only when none is left), Archive customer is greyed out for any other role, with why.
const archiveHeld = computed(
  () => sideSub.value !== null && sideSub.value.status !== "ended" && !session.can("invoices.send"),
);

// ---- the portal
// Who signs in is the contact, or the email alone when the customer names none; the line under them says the address,
// whether a password works as well as a link, and how far they have come: their own way in and visits, not a
// bookkeeper's. A link sent makes them invited, if they had not visited, so the customer is put back as the server has
// them; what is typed in the form is kept. Under them, as drawn, a line leads to the People tab, where everybody else
// who signs in is.
const contactName = computed(() => c.value?.contact.trim() || c.value?.email || "");
const portalLine = computed(() => {
  const x = c.value;
  if (!x) {
    return "";
  }
  const own = x.portal.contact;
  const how = t(
    own.password && business.portal.passwords ? "customers.portal.passwordOrLink" : "customers.portal.link",
  );
  const standing =
    own.standing === "visited" && own.at
      ? t("customers.portal.formVisited", { day: shortDay(own.at) })
      : own.standing === "invited" && own.at
        ? t("customers.portal.formInvited", { day: shortDay(own.at) })
        : t("customers.portal.formNever");
  return [x.contact.trim() ? x.email : "", how, standing].filter(Boolean).join(" · ");
});
const linking = useAction(async () => {
  const updated = await sendSignInLink(slug.value);
  customer.data.value = updated;
  toasts.success(t("customers.portal.sent", { email: updated.email, length: lengths.linkFor.value }));
});

// ---- autopay
// Billing says their autopay as drawn: on, with the card or bank account it charges, who turned it on and the day it
// charges each invoice, and Turn off for a role that may charge saved methods; paused, waiting for another method, as
// the one it charged is gone, its last try at an invoice was declined or autopay is kept from the one it charged; or off,
// which a new customer always is. Staff never turn it on: the customer does, in the portal. Turned off, the window hands
// autopay back as the server left it, and the form keeps what was typed. The side card says it in a word: the method it
// charges, Paused or Off.
const canCharge = computed(() => session.can("payments.charge"));
const autopayWords = useAutopayWords();
const turningOff = ref(false);
const kept = computed(() => {
  const a = autopay.data.value;
  return a && a.status !== "off" ? a : null;
});
const autopayHead = computed(() => {
  const m = kept.value?.method;
  return m ? t("customers.autopay.formOn", { method: autopayWords.method(m) }) : t("customers.autopay.formPaused");
});
const autopayBody = computed(() => {
  const a = kept.value!;
  const x = c.value!;
  if (!a.method) {
    const who = autopayWords.who(x.contact, x.name);
    if (a.left_out) {
      return t("customers.autopay.formPausedBodyLeftOut", { why: autopayWords.leftOut(a.left_out), who });
    }
    return a.gave_up
      ? t("customers.autopay.formPausedBodyDeclined", { number: a.gave_up, who })
      : t("customers.autopay.formPausedBody", { who });
  }
  const said = {
    contact: a.agreement?.agreed_by || x.contact.trim() || x.name,
    day: autopayWords.day(a.charge_on, a.fixed, autopayWords.whose(x.contact, x.name)),
    back: t(a.codes ? "customers.autopay.formBackCode" : "customers.autopay.formBack"),
  };
  return a.agreement?.how === "support_code"
    ? t("customers.autopay.formOnCode", said)
    : t("customers.autopay.formOnBody", said);
});
// Off, it says how it is turned on: by the customer, with a PayPal account too while they can save one, and with a
// support code while Settings let staff, which a new customer's form takes them to, as the drawing's does.
const autopayOff = computed(() => {
  const a = autopay.data.value;
  const pal = a?.kinds.includes("paypal") ? "PayPal" : "";
  return t((a?.codes ?? !editing.value) ? `customers.autopay.formOffCode${pal}` : `customers.autopay.formOff${pal}`);
});
const autopaySide = computed(() => {
  const a = autopay.data.value!;
  if (a.status === "off") {
    return t("customers.autopay.sideOff");
  }
  return a.method ? autopayWords.method(a.method) : t("customers.autopay.sidePaused");
});

function turnedOff(now: StaffAutopay): void {
  autopay.data.value = now;
}
</script>

<template>
  <PageHead :title="title" :sub="sub">
    <template #actions>
      <RouterLink :to="cancelTo" class="btn btn-outline-secondary">{{ t("customers.cancel") }}</RouterLink>
      <button
        type="submit"
        class="btn btn-primary"
        :form="formId"
        :disabled="!ready || busy || copying || clashes.length > 0"
      >
        {{ editing ? t("customers.saveChanges") : t("customers.saveNew") }}
      </button>
    </template>
  </PageHead>
  <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
  <template v-if="ready && o">
    <ClashNotice v-if="clashes.length > 0" :clashes="clashes" />
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <div class="row g-4">
      <form :id="formId" class="col-xl-8 d-grid gap-4 align-content-start" novalidate @submit.prevent="save">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.details") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="row g-3">
              <div class="col-md-6">
                <label class="form-label" :for="ids.name">
                  {{ t("customers.name") }} <span class="text-danger" aria-hidden="true">*</span>
                </label>
                <input
                  :id="ids.name"
                  v-model="form.name"
                  class="form-control"
                  :class="{ 'is-invalid': nameError }"
                  :placeholder="t('customers.namePlaceholder')"
                  autocomplete="organization"
                  required
                />
                <div v-if="nameError" class="invalid-feedback">{{ nameError }}</div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.contact">{{ t("customers.contact") }}</label>
                <input
                  :id="ids.contact"
                  v-model="form.contact"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('contact') }"
                  :placeholder="t('customers.contactPlaceholder')"
                  autocomplete="off"
                />
                <div v-if="fieldError('contact')" class="invalid-feedback">{{ fieldError("contact") }}</div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.email">
                  {{ t("customers.email") }} <span class="text-danger" aria-hidden="true">*</span>
                </label>
                <input
                  :id="ids.email"
                  v-model="form.email"
                  type="email"
                  class="form-control"
                  :class="{ 'is-invalid': emailError }"
                  :placeholder="t('customers.emailPlaceholder')"
                  :disabled="emailHeld"
                  autocomplete="off"
                  :aria-describedby="emailError ? undefined : ids.emailHelp"
                  required
                />
                <div v-if="emailError" class="invalid-feedback">{{ emailError }}</div>
                <div v-else :id="ids.emailHelp" class="form-text">
                  {{ emailHeld ? t("customers.emailHeld") : t("customers.emailHelp") }}
                </div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.sendTo">{{ t("customers.sendToLabel") }}</label>
                <RecipientsField
                  :id="ids.sendTo"
                  v-model="form.sendTo"
                  :placeholder="form.sendTo.length > 0 ? t('customers.sendToAdd') : t('customers.sendToFirst')"
                  :invalid="fieldError('send_to') !== ''"
                  :describedby="ids.sendToHelp"
                />
                <div v-if="fieldError('send_to')" class="invalid-feedback d-block">{{ fieldError("send_to") }}</div>
                <div :id="ids.sendToHelp" class="form-text">{{ t("customers.sendToHelp") }}</div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.phone">
                  {{ t("customers.phone") }}
                  <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                </label>
                <input
                  :id="ids.phone"
                  v-model="form.phone"
                  type="tel"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('phone') }"
                  :placeholder="t('customers.phonePlaceholder')"
                  autocomplete="off"
                />
                <div v-if="fieldError('phone')" class="invalid-feedback">{{ fieldError("phone") }}</div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.taxId">
                  {{ t("customers.taxId") }}
                  <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                </label>
                <input
                  :id="ids.taxId"
                  v-model="form.taxId"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('tax_id') }"
                  :placeholder="t('customers.taxIdPlaceholder')"
                  autocomplete="off"
                  :aria-describedby="notVAT ? `${ids.taxId}-help` : undefined"
                />
                <div v-if="fieldError('tax_id')" class="invalid-feedback">{{ fieldError("tax_id") }}</div>
                <div v-if="notVAT" :id="`${ids.taxId}-help`" class="form-text" role="status">{{ notVAT }}</div>
              </div>
              <div class="col-12">
                <label class="form-label" :for="ids.line1">
                  {{ t("customers.address") }}
                  <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                </label>
                <input
                  :id="ids.line1"
                  v-model="form.line1"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('address_line1') }"
                  autocomplete="off"
                  :aria-describedby="ids.addressHelp"
                />
                <div v-if="fieldError('address_line1')" class="invalid-feedback">{{ fieldError("address_line1") }}</div>
                <div :id="ids.addressHelp" class="form-text">
                  {{
                    form.country && form.country !== "US"
                      ? t("customers.addressHelpAbroad")
                      : t("customers.addressHelp")
                  }}
                </div>
              </div>
              <div class="col-12">
                <label class="form-label" :for="ids.line2">
                  {{ t("customers.line2") }}
                  <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                </label>
                <input
                  :id="ids.line2"
                  v-model="form.line2"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('address_line2') }"
                  autocomplete="off"
                />
                <div v-if="fieldError('address_line2')" class="invalid-feedback">{{ fieldError("address_line2") }}</div>
              </div>
              <div class="col-sm-6">
                <label class="form-label" :for="ids.city">{{ t("customers.city") }}</label>
                <input
                  :id="ids.city"
                  v-model="form.city"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('city') }"
                  autocomplete="off"
                />
                <div v-if="fieldError('city')" class="invalid-feedback">{{ fieldError("city") }}</div>
              </div>
              <div class="col-6 col-sm-3">
                <label class="form-label" :for="ids.region">{{ regionLabel }}</label>
                <input
                  :id="ids.region"
                  v-model="form.region"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('region') }"
                  :list="regions.length > 0 ? ids.regions : undefined"
                  autocomplete="off"
                />
                <datalist v-if="regions.length > 0" :id="ids.regions">
                  <option v-for="code in regions" :key="code" :value="code"></option>
                </datalist>
                <div v-if="fieldError('region')" class="invalid-feedback">{{ fieldError("region") }}</div>
              </div>
              <div class="col-6 col-sm-3">
                <label class="form-label" :for="ids.postcode">{{
                  isUS ? t("customers.zip") : t("customers.postcode")
                }}</label>
                <input
                  :id="ids.postcode"
                  v-model="form.postcode"
                  class="form-control"
                  :class="{ 'is-invalid': fieldError('postcode') }"
                  autocomplete="off"
                />
                <div v-if="fieldError('postcode')" class="invalid-feedback">{{ fieldError("postcode") }}</div>
              </div>
              <div class="col-sm-6">
                <label class="form-label" :for="ids.country">{{ t("customers.country") }}</label>
                <select
                  :id="ids.country"
                  v-model="form.country"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('country') }"
                >
                  <option value="">{{ t("customers.noCountry") }}</option>
                  <option v-for="x in countries" :key="x.code" :value="x.code">{{ x.name }}</option>
                </select>
                <div v-if="fieldError('country')" class="invalid-feedback">{{ fieldError("country") }}</div>
              </div>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.billing") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="row g-3">
              <div class="col-md-6">
                <label class="form-label" :for="ids.terms">{{ t("customers.termsLabel") }}</label>
                <select
                  :id="ids.terms"
                  v-model.number="form.terms"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('terms_days') }"
                  :aria-describedby="ids.termsHelp"
                >
                  <option v-for="days in terms" :key="days" :value="days">{{ words.terms(days) }}</option>
                </select>
                <div v-if="fieldError('terms_days')" class="invalid-feedback">{{ fieldError("terms_days") }}</div>
                <div :id="ids.termsHelp" class="form-text">{{ t("customers.termsHelp") }}</div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.currency">{{ t("customers.currency") }}</label>
                <select
                  :id="ids.currency"
                  v-model="form.currency"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('currency') }"
                  :disabled="currencyFixed || currencyKept !== ''"
                  :aria-describedby="ids.currencyHelp"
                >
                  <option v-for="code in currencies" :key="code" :value="code">{{ words.currency(code) }}</option>
                </select>
                <div v-if="fieldError('currency')" class="invalid-feedback">{{ fieldError("currency") }}</div>
                <div :id="ids.currencyHelp" class="form-text">
                  <I18nT
                    v-if="currencyFixed"
                    :keypath="businessName ? 'customers.currencyOne' : 'customers.currencyOneNoName'"
                    scope="global"
                  >
                    <template #business>{{ businessName }}</template>
                    <template #currency>{{ currencyPlural }}</template>
                    <template #settings>
                      <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-general' }">{{
                        t("customers.settingsGeneral")
                      }}</RouterLink>
                      <template v-else>{{ t("customers.settingsGeneral") }}</template>
                    </template>
                  </I18nT>
                  <template v-else-if="currencyKept">{{ currencyKept }}</template>
                  <template v-else>{{ t("customers.currencyChoose") }}</template>
                </div>
              </div>
              <div class="col-md-6">
                <label class="form-label" :for="ids.language">{{ t("customers.language") }}</label>
                <select
                  :id="ids.language"
                  v-model="form.language"
                  class="form-select"
                  :class="{ 'is-invalid': fieldError('language') }"
                  :aria-describedby="ids.languageHelp"
                >
                  <option v-for="code in languages" :key="code" :value="code" :lang="code">
                    {{ words.language(code) }}
                  </option>
                </select>
                <div v-if="fieldError('language')" class="invalid-feedback">{{ fieldError("language") }}</div>
                <div :id="ids.languageHelp" class="form-text">{{ t("customers.languageHelp") }}</div>
              </div>
              <div class="col-12">
                <div :id="ids.taxLabel" class="form-label">{{ taxWords.label(form.country) }}</div>
                <div role="radiogroup" :aria-labelledby="ids.taxLabel">
                  <div class="form-check">
                    <input
                      :id="ids.taxFrom"
                      v-model="form.exempt"
                      class="form-check-input"
                      type="radio"
                      :name="ids.tax"
                      :value="false"
                      :aria-describedby="ids.taxHelp"
                    />
                    <label class="form-check-label" :for="ids.taxFrom">
                      <I18nT
                        v-if="taxSaid"
                        :keypath="oneRate ? 'customers.taxOneRateIs' : 'customers.taxFromAddressIs'"
                        scope="global"
                      >
                        <template #words>
                          <b>{{ taxSaid }}</b>
                        </template>
                      </I18nT>
                      <template v-else>{{ t("customers.taxFromAddress") }}</template>
                    </label>
                    <div :id="ids.taxHelp" class="form-text mt-0">
                      <I18nT :keypath="taxHelp" scope="global">
                        <template #place>{{ taxPlace }}</template>
                        <template #settings>
                          <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-taxes' }">{{
                            t("customers.settingsTaxes")
                          }}</RouterLink>
                          <template v-else>{{ t("customers.settingsTaxes") }}</template>
                        </template>
                      </I18nT>
                    </div>
                  </div>
                  <div class="form-check">
                    <input
                      :id="ids.taxExempt"
                      v-model="form.exempt"
                      class="form-check-input"
                      type="radio"
                      :name="ids.tax"
                      :value="true"
                      :aria-describedby="ids.exemptHelp"
                    />
                    <label class="form-check-label" :for="ids.taxExempt">{{ t("customers.exempt") }}</label>
                    <div :id="ids.exemptHelp" class="form-text mt-0">
                      {{ o.ask_certificate ? t("customers.exemptHelp") : t("customers.exemptHelpNoAsk") }}
                    </div>
                  </div>
                </div>
                <div v-if="fieldError('tax_exempt')" class="invalid-feedback d-block">
                  {{ fieldError("tax_exempt") }}
                </div>
              </div>
              <template v-if="form.exempt">
                <div class="col-md-6">
                  <label class="form-label" :for="ids.certificate">
                    {{ t("customers.certificate") }}
                    <span v-if="o.ask_certificate" class="text-danger" aria-hidden="true">*</span>
                    <span v-else class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                  </label>
                  <input
                    :id="ids.certificate"
                    v-model="form.certificate"
                    class="form-control"
                    :class="{ 'is-invalid': fieldError('exemption_certificate') }"
                    :placeholder="t('customers.certificatePlaceholder')"
                    autocomplete="off"
                    :required="o.ask_certificate"
                  />
                  <div v-if="fieldError('exemption_certificate')" class="invalid-feedback">
                    {{ fieldError("exemption_certificate") }}
                  </div>
                </div>
                <div class="col-md-6">
                  <label class="form-label" :for="ids.expires">
                    {{ t("customers.expires") }}
                    <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                  </label>
                  <input
                    :id="ids.expires"
                    v-model="form.expires"
                    type="date"
                    class="form-control"
                    :class="{ 'is-invalid': fieldError('exemption_expires') }"
                    :aria-describedby="ids.expiresHelp"
                  />
                  <div v-if="fieldError('exemption_expires')" class="invalid-feedback">
                    {{ fieldError("exemption_expires") }}
                  </div>
                  <div :id="ids.expiresHelp" class="form-text">{{ t("customers.expiresHelp") }}</div>
                </div>
                <div class="col-md-6">
                  <div :id="ids.copy" class="form-label">
                    {{ t("customers.copy") }}
                    <span class="text-body-secondary fw-normal">{{ t("customers.optional") }}</span>
                  </div>
                  <FileDrop
                    class="py-2"
                    :accept="COPIES"
                    :busy="copying"
                    :labelledby="ids.copy"
                    :describedby="copyError ? ids.copyError : undefined"
                    @choose="chooseCopy"
                  >
                    <template #default="{ open: choose }">
                      <i class="bi" :class="copy ? 'bi-paperclip' : 'bi-upload'" aria-hidden="true"></i>
                      <button
                        type="button"
                        class="btn btn-link p-0 text-reset text-decoration-none text-break stretched-link"
                        data-test="copy"
                        @click="choose"
                      >
                        {{ copy ? copy.name : t("customers.attachCopy") }}
                      </button>
                    </template>
                  </FileDrop>
                  <div v-if="copyError" :id="ids.copyError" class="invalid-feedback d-block">{{ copyError }}</div>
                </div>
              </template>
              <div v-if="processingFees" class="col-12">
                <div class="form-check form-switch">
                  <input
                    :id="ids.fees"
                    v-model="form.fees"
                    class="form-check-input"
                    type="checkbox"
                    role="switch"
                    :aria-describedby="ids.feesHelp"
                  />
                  <label class="form-check-label" :for="ids.fees">
                    {{ t("customers.processingFee.add", { fees: processingFees }) }}
                  </label>
                  <div :id="ids.feesHelp" class="form-text mt-0">{{ t("customers.processingFee.help") }}</div>
                </div>
              </div>
              <div class="col-12">
                <div class="form-label">{{ t("customers.autopay.form") }}</div>
                <div v-if="autopay.error.value" class="alert alert-danger mb-0" role="alert">
                  {{ autopay.error.value }}
                </div>
                <div
                  v-else-if="kept"
                  class="d-flex flex-wrap align-items-center gap-3 p-3 border rounded-3"
                  data-test="autopay"
                >
                  <BrandMark v-if="kept.method" :way="wayOf(kept.method)" />
                  <i v-else class="bi bi-pause-circle fs-4 text-warning" aria-hidden="true"></i>
                  <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                    <div class="fw-semibold">{{ autopayHead }}</div>
                    <div class="small text-body-secondary">{{ autopayBody }}</div>
                  </div>
                  <button
                    v-if="canCharge"
                    type="button"
                    class="btn btn-sm btn-outline-secondary"
                    @click="turningOff = true"
                  >
                    {{ t("customers.autopay.formTurnOff") }}
                  </button>
                </div>
                <p v-else-if="!editing || autopay.data.value" class="small text-body-secondary mb-0">
                  {{ autopayOff }}
                </p>
              </div>
            </div>
          </div>
        </div>
        <div v-if="ownFields.length > 0" class="card" data-test="custom-fields">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customFields.card") }}</h2>
              <p class="bc-sub">
                <I18nT keypath="customFields.cardSub" scope="global">
                  <template #settings>
                    <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-custom-fields' }">{{
                      t("customFields.settings")
                    }}</RouterLink>
                    <template v-else>{{ t("customFields.settings") }}</template>
                  </template>
                </I18nT>
              </p>
            </div>
          </div>
          <div class="card-body">
            <div class="row g-3">
              <CustomFieldInputs
                v-model="values"
                :fields="ownFields"
                :theirs="values"
                :error="error"
                :help="fieldHelp"
              />
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ feeRule ? t("customers.remindersFeesCard") : t("customers.remindersCard") }}</h2>
              <p class="bc-sub">{{ feeRule ? t("customers.remindersFeesSub") : t("customers.remindersSub") }}</p>
            </div>
          </div>
          <div class="card-body">
            <div class="form-check form-switch">
              <input
                :id="ids.reminders"
                v-model="form.reminders"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="ids.remindersHelp"
              />
              <label class="form-check-label" :for="ids.reminders">{{ t("customers.sendReminders") }}</label>
              <div :id="ids.remindersHelp" class="form-text mt-0">
                <I18nT :keypath="remindersHelp.key" :plural="remindersHelp.n" scope="global">
                  <template #after>{{ remindersHelp.after }}</template>
                  <template #settings>
                    <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-late-fees' }">{{
                      t("customers.settingsLateFees")
                    }}</RouterLink>
                    <template v-else>{{ t("customers.settingsLateFees") }}</template>
                  </template>
                </I18nT>
              </div>
            </div>
            <div v-if="feeRule" class="mt-3">
              <div class="form-check form-switch">
                <input
                  :id="ids.lateFees"
                  v-model="form.lateFees"
                  class="form-check-input"
                  type="checkbox"
                  role="switch"
                  :aria-describedby="ids.lateFeesHelp"
                />
                <label class="form-check-label" :for="ids.lateFees">{{ t("customers.addLateFees") }}</label>
                <div :id="ids.lateFeesHelp" class="form-text mt-0">
                  <I18nT keypath="customers.lateFeesHelp" scope="global">
                    <template #rule>{{ feeWords.rule(feeRule, feeCurrency) }}</template>
                    <template #after>{{ feeWords.after(feeRule) }}</template>
                    <template #most>{{ feeWords.most(feeRule) }}</template>
                    <template #settings>
                      <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-late-fees' }">{{
                        t("customers.settingsLateFees")
                      }}</RouterLink>
                      <template v-else>{{ t("customers.settingsLateFees") }}</template>
                    </template>
                  </I18nT>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.portal.card") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <template v-if="editing && c">
              <div class="d-flex flex-wrap align-items-center gap-3">
                <StaffAvatar :name="contactName" />
                <div class="flex-grow-1 min-w-0 bc-portal-who">
                  <div class="fw-semibold text-truncate">{{ contactName }}</div>
                  <div class="small text-body-secondary">{{ portalLine }}</div>
                </div>
                <button
                  v-if="!c.archived_at"
                  type="button"
                  class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                  :disabled="linking.busy.value"
                  @click="linking.run()"
                >
                  <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("customers.portal.sendLink") }}
                </button>
              </div>
              <div v-if="linking.error.value" class="alert alert-danger small mt-3 mb-0" role="alert">
                {{ linking.error.value }}
              </div>
              <I18nT
                keypath="customers.portal.others"
                tag="p"
                class="small text-body-secondary mt-3 mb-0"
                scope="global"
              >
                <template #tab
                  ><RouterLink :to="{ name: 'admin-customer-people', params: { slug: c.slug } }">{{
                    t("customers.portal.othersTab")
                  }}</RouterLink></template
                >
              </I18nT>
            </template>
            <div v-else class="form-check form-switch">
              <input
                :id="ids.invite"
                v-model="form.invite"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="ids.inviteHelp"
              />
              <label class="form-check-label" :for="ids.invite">{{
                form.contact.trim()
                  ? t("customers.portal.inviteNamed", { name: form.contact.trim() })
                  : t("customers.portal.invite")
              }}</label>
              <div :id="ids.inviteHelp" class="form-text mt-0">{{ inviteHelp }}</div>
            </div>
          </div>
        </div>
      </form>
      <div class="col-xl-4 d-grid gap-4 align-content-start">
        <div v-if="!editing" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("customers.whenYouSave") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="list-unstyled d-grid gap-3 mb-0 small">
              <li class="d-flex gap-2">
                <i class="bi bi-person-plus flex-none mt-1 text-body-secondary" aria-hidden="true"></i>
                <span>{{ t("customers.whenAdded") }}</span>
              </li>
              <li class="d-flex gap-2">
                <i class="bi bi-envelope flex-none mt-1 text-body-secondary" aria-hidden="true"></i>
                <span>{{ t("customers.whenInvited") }}</span>
              </li>
              <li class="d-flex gap-2">
                <i class="bi bi-receipt flex-none mt-1 text-body-secondary" aria-hidden="true"></i>
                <span>{{ t("customers.whenBilled") }}</span>
              </li>
            </ul>
          </div>
        </div>
        <div v-else-if="c" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ c.name }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div v-if="account.error.value" class="alert alert-danger small" role="alert">
              {{ account.error.value }}
            </div>
            <div v-else-if="account.data.value" class="bc-row-line" data-test="side-balance">
              <span class="text-body-secondary">{{ t("customers.balance") }}</span>
              <span class="text-end">
                <template v-for="(amount, i) in balance" :key="amount">
                  <template v-if="i > 0"> + </template><span class="bc-money">{{ amount }}</span>
                </template>
              </span>
            </div>
            <div v-if="sideSub" class="bc-row-line" data-test="side-subscription">
              <span class="text-body-secondary">{{ t("customers.sideSubscription") }}</span>
              <span class="text-end"
                ><span class="bc-money">{{ subWords.amount(sideSub.amount, sideSub.currency) }}</span>
                {{ subWords.per(sideSub) }}<span v-if="sideSubState" class="bc-cell-sub">{{ sideSubState }}</span></span
              >
            </div>
            <div v-if="autopay.data.value" class="bc-row-line">
              <span class="text-body-secondary">{{ t("customers.autopay.title") }}</span>
              <span class="text-end">{{ autopaySide }}</span>
            </div>
            <div class="bc-row-line">
              <span class="text-body-secondary">{{ t("customers.customerSince") }}</span>
              <span class="text-end">{{ monthAndYear(c.since) }}</span>
            </div>
            <hr />
            <template v-if="c.archived_at">
              <p class="small text-body-secondary">
                {{ t("customers.archivedAbout", { date: shortDay(c.archived_at) }) }}
              </p>
              <button
                type="button"
                class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                :disabled="restoring.busy.value"
                @click="restoring.run()"
              >
                <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("customers.bringBack") }}
              </button>
            </template>
            <template v-else>
              <p class="small text-body-secondary">{{ t("customers.archiveAbout") }}</p>
              <button
                type="button"
                class="btn btn-sm btn-outline-danger d-inline-flex align-items-center gap-2"
                :disabled="archiving.busy.value || archiveHeld"
                :title="archiveHeld ? t('customers.archiveHeld') : undefined"
                @click="archiving.run()"
              >
                <i class="bi bi-archive" aria-hidden="true"></i>{{ t("customers.archive") }}
              </button>
              <p v-if="archiveHeld" class="small text-body-secondary mt-2 mb-0" data-test="archive-held">
                <i class="bi bi-lock me-1" aria-hidden="true"></i>{{ t("customers.archiveHeld") }}
              </p>
            </template>
            <div v-if="sideError" class="alert alert-danger small mt-3 mb-0" role="alert">{{ sideError }}</div>
          </div>
        </div>
      </div>
    </div>
    <TurnOffAutopayModal
      v-if="c && autopay.data.value"
      v-model:open="turningOff"
      :customer="c"
      :autopay="autopay.data.value"
      @done="turnedOff"
    />
  </template>
</template>
