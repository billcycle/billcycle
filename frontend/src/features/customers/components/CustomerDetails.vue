<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import CustomFieldList from "@/components/CustomFieldList.vue";
import type { Customer } from "@/features/customers/api";
import { fileURL } from "@/features/files/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import type { StaffAutopay } from "@/features/payments/api";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import type { FieldShape } from "@/utils/customFields";

// A customer's details, on their page: who to deal with, where they are, how they are billed, the sales tax they pay,
// and who their invoices go to, with Edit for whoever may change them (canEdit). Under the contact's name, their role,
// as the contact is always the account's owner, and once they have signed in, that they sign in to the portal, as
// drawn: not before, when it would not yet be so. The phone and the tax ID show when
// there are any. Under the sales tax, where it comes from: the address, the business's one rate, the Tax ID of a
// customer who accounts for it themselves, or that theirs is not one that can, or, for a customer who is exempt, their
// certificate, which downloads the copy kept of it while there is one. A customer whose processing
// fees are waived has it said after their language,
// where the form's switch sits among how they are billed, while Settings › Payments adds a fee: the drawing has no row
// for it, and a customer paying the fees as everybody does needs none. Then whether they are in reminders, and, as
// drawn, in late fees, said only while Settings adds them, as being left out changes nothing until it does; and how far
// their contact has come into the portal (their last visit, or since when they were invited). While their autopay is
// on or paused, the day it charges each invoice is among them, as drawn: "On the issue date, Dana's choice". Last, under
// who their invoices go to, what they hold in the business's own fields on customers (fields), every one in their
// order, as drawn, while there are any.
const props = withDefaults(
  defineProps<{ customer: Customer; canEdit: boolean; autopay?: StaffAutopay | null; fields?: FieldShape[] }>(),
  { autopay: null, fields: () => [] },
);
const { t } = useI18n();
const words = useCustomerWords();
const tax = useTaxWords();
const autopayWords = useAutopayWords();

const charges = computed(() => {
  const a = props.autopay;
  const c = props.customer;
  return a && a.status !== "off"
    ? autopayWords.dayStart(a.charge_on, a.fixed, autopayWords.whose(c.contact, c.name))
    : "";
});

const contactLine = computed(() => {
  const role = t("people.can.owner.title");
  return props.customer.portal.contact.standing === "visited" ? t("customers.contactSignsIn", { role }) : role;
});
const address = computed(() => words.addressLines(props.customer));
const taxSaid = computed(() => {
  const c = props.customer;
  return c.tax ? tax.words(c.tax, { country: c.country, region: c.region }) : "";
});
const taxFrom = computed(() => {
  const c = props.customer;
  if (c.tax_exempt) {
    // A copy is a certificate on file, though nobody typed its number.
    return !c.exemption_certificate && c.exemption_copy
      ? t("customers.copyOnFile")
      : tax.certificate(c.exemption_certificate, c.exemption_expires);
  }
  if (c.tax?.bad_number) {
    return t("customers.taxIdNotVat", { country: tax.country(c.country) });
  }
  if (tax.reversed(c.tax?.rates ?? [])) {
    return t("customers.taxReversedLine");
  }
  return c.tax?.by === "one_rate" ? t("customers.taxOneRateLine") : t("customers.taxFromAddressLine");
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.details") }}</h2>
      </div>
      <div v-if="canEdit" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-customer-edit', params: { slug: customer.slug } }"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
        >
          <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("customers.edit") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <dl class="bc-dl">
        <dt>{{ t("customers.contact") }}</dt>
        <dd>
          <template v-if="customer.contact">
            {{ customer.contact }}
            <span class="d-block small text-body-secondary" data-test="contact-role">{{ contactLine }}</span>
          </template>
          <span v-else class="text-body-secondary">{{ t("customers.nothing") }}</span>
        </dd>
        <template v-if="customer.phone">
          <dt>{{ t("customers.phone") }}</dt>
          <dd>{{ customer.phone }}</dd>
        </template>
        <dt>{{ t("customers.address") }}</dt>
        <dd>
          <template v-if="address.length > 0">
            <span v-for="line in address" :key="line" class="d-block">{{ line }}</span>
          </template>
          <span v-else class="text-body-secondary">{{ t("customers.nothing") }}</span>
        </dd>
        <template v-if="customer.tax_id">
          <dt>{{ t("customers.taxId") }}</dt>
          <dd>{{ customer.tax_id }}</dd>
        </template>
        <dt>{{ t("customers.terms") }}</dt>
        <dd>{{ words.terms(customer.terms_days) }}</dd>
        <template v-if="taxSaid">
          <dt>{{ tax.label(customer.country) }}</dt>
          <dd>
            {{ taxSaid }}
            <span class="d-block small text-body-secondary">
              <a
                v-if="customer.tax_exempt && customer.exemption_copy"
                :href="fileURL(customer.exemption_copy.id)"
                download
                data-test="copy"
                >{{ taxFrom }}</a
              >
              <template v-else>{{ taxFrom }}</template>
            </span>
          </dd>
        </template>
        <dt>{{ t("customers.currency") }}</dt>
        <dd>{{ words.currency(customer.currency) }}</dd>
        <dt>{{ t("customers.language") }}</dt>
        <dd>{{ words.language(customer.language) }}</dd>
        <template v-if="customer.processing_fees && !customer.fees">
          <dt>{{ t("customers.processingFee.row") }}</dt>
          <dd data-test="fees-waived">{{ t("customers.processingFee.waived") }}</dd>
        </template>
        <template v-if="charges">
          <dt>{{ t("customers.autopay.charges") }}</dt>
          <dd>{{ charges }}</dd>
        </template>
        <dt>{{ t("customers.remindersRow") }}</dt>
        <dd>{{ customer.reminders ? t("customers.remindersOn") : t("customers.remindersOff") }}</dd>
        <template v-if="customer.adds_fees">
          <dt>{{ t("customers.lateFeesRow") }}</dt>
          <dd>{{ customer.late_fees ? t("customers.lateFeesOn") : t("customers.lateFeesOff") }}</dd>
        </template>
        <dt>{{ t("customers.portal.row") }}</dt>
        <dd>{{ words.portal(customer.portal) }}</dd>
      </dl>
      <hr />
      <div class="bc-label mb-2">{{ t("customers.sendTo") }}</div>
      <div class="small">
        <span v-for="to in customer.send_to" :key="to" class="d-block text-break">{{ to }}</span>
      </div>
      <template v-if="fields.length > 0">
        <hr />
        <div class="bc-label mb-2">{{ t("customFields.card") }}</div>
        <CustomFieldList :fields="fields" :values="customer.fields ?? {}" data-test="custom-fields" />
      </template>
    </div>
  </div>
</template>
