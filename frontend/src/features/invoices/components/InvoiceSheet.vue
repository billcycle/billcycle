<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { useDocumentLanguage } from "@/composables/useDocumentLanguage";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import PoweredBy from "@/components/PoweredBy.vue";
import type { Billed, Business, SentPaying } from "@/features/invoices/api";
import SheetLogo from "@/features/invoices/components/SheetLogo.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid } from "@/features/invoices/paid";
import { payingNote } from "@/features/invoices/paying";
import { fieldWords, printed, type SheetInvoice, type SheetLine } from "@/features/invoices/sheet";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import type { SentField } from "@/utils/customFields";
import { longDay, monthDay } from "@/utils/dates";

// An invoice drawn as the customer reads it, as the drawing's sheet: who it is from, under the logo it was sent with,
// with the invoice's number and its days; who it is to and what it is for; its lines; the totals, with a line for each
// tax on what it is charged on, and one for each late fee standing, with the day it was added and, on one taxed, the
// tax on it under it, as the PDF prints them; how to pay and whom to ask; and at the foot, the business, the number and
// the page, and once the business's own logo heads it, Powered by BillCycle.
//
// It prints what the editor's fields say they print, each only when it has something to say: the invoice's note under
// the totals, its terms at the foot, and the note Settings puts on every invoice under them; the business's legal name
// over its address and its tax number under it; and the customer's contact, address, email and Tax ID. How to pay says
// where it can be paid online, as the invoice said when it was sent (paying), and to send a check to the address
// above, while the business has one. The rate column shows when Settings › Taxes puts each line's rate on documents
// (showRates), and one that charges tax is headed Tax invoice when it asks for that (taxHeading), as the PDF is.
//
// A sent invoice is stamped beside the parties with where it stands: due, overdue and paid in the brand kit's stamps,
// one due that payments have paid some of as Part paid in due's, and void in the plain frame. Under the total is what
// payments have paid of it as they came in, once they have, and what the customer's account credit paid, once it has,
// each on a line of its own as the drawing's sheet has them, and then what is left: the balance due, or the balance
// once nothing is left. A paid invoice says when it was paid in place of how to pay, and a void one that nothing is owed. A draft is
// not stamped: it is not the customer's yet. The customer is who it is to, as a customer kept, or as a sent invoice
// kept them when it was sent.
//
// The business's own fields that a customer is shown print as the PDF prints them: the invoice's in the facts after
// its terms, and the customer's under Bill to, a line each, "PO required: Yes". One kept for staff alone is not
// printed.
const props = withDefaults(
  defineProps<{
    invoice: SheetInvoice;
    business: Business;
    customer: Billed;
    // The language the document is written in: as a sent one was, or a draft's customer's.
    language: string;
    showRates: boolean;
    taxHeading?: boolean;
    // The note Settings › Invoices & quotes puts at the foot of every invoice.
    footNote: string;
    // How the invoice says it can be paid online: as a sent one said it, or as a draft would say it if it were sent
    // now; null when it cannot be.
    paying: SentPaying | null;
    // What the invoice holds in the business's own fields on invoices, and the customer in theirs, as a sent one kept
    // them or a draft would.
    fields?: SentField[];
    customerFields?: SentField[];
  }>(),
  { taxHeading: false, fields: () => [], customerFields: () => [] },
);
// The sheet speaks the document's language, whatever the page around it does.
const speech = useDocumentLanguage(() => ({ language: props.language, country: props.customer.country }));
const { t, locale } = speech;
const words = useInvoiceWords(speech);
const customerWords = useCustomerWords(speech);
const tax = useTaxWords(speech);

const inv = computed(() => props.invoice);
const amount = (minor: number): string => words.amount(minor, inv.value.currency);
const day = (d: string): string => words.day(d, props.business.date_format);

const facts = computed(() => [
  { label: t("invoices.sheet.number"), value: inv.value.number },
  { label: t("invoices.sheet.date"), value: day(inv.value.issued_on) },
  { label: t("invoices.sheet.due"), value: day(inv.value.due_on) },
  { label: t("invoices.sheet.terms"), value: words.terms(inv.value.terms_days) },
  ...printed(props.fields).map((f) => ({ label: f.name, value: fieldWords(f, day, locale.value) })),
]);

// Who it is to, a line at a time: their contact, their address, their email, their Tax ID when they have one, by the
// name of the tax when they account for it themselves, and their own fields.
const billTo = computed(() => {
  const c = props.customer;
  return [
    c.contact,
    ...customerWords.addressLines(c),
    c.email,
    words.customerNumber(c.tax_id, inv.value.taxes) || (c.tax_id ? t("invoices.sheet.taxId", { id: c.tax_id }) : ""),
    ...printed(props.customerFields).map((f) =>
      t("customFields.line", { name: f.name, value: fieldWords(f, day, locale.value) }),
    ),
  ].filter(Boolean);
});

// The rate beside a taxable line: every tax the invoice charges, together. A line that is not taxable, or an invoice
// that charges none, shows a dash.
const lineRate = computed(() => (inv.value.taxes.length > 0 ? words.rate(inv.value.taxes) : ""));
function taxCell(l: SheetLine): string {
  return l.kind === "item" && l.taxable && lineRate.value ? lineRate.value : t("invoices.nothing");
}
// What a discount takes off, beside it in the rate column: "10%" for a percent; an amount says it in the amount alone.
const rateCell = (l: SheetLine): string =>
  l.kind === "discount"
    ? l.discount_percent > 0
      ? tax.percent(String(l.discount_percent / 1000))
      : ""
    : amount(l.unit_price);

// A tax on nothing (no line was taxable) is not printed.
const taxes = computed(() => inv.value.taxes.filter((x) => x.base !== 0));
const reverse = computed(() => words.reverseNote(taxes.value));
// What heads it. A tax the customer accounts for themselves is one it has all the same.
const word = computed(() =>
  props.taxHeading && taxes.value.length > 0 ? t("invoices.sheet.taxWord") : t("invoices.sheet.word"),
);

const voided = computed(() => inv.value.status === "void");
const paid = computed(() => inv.value.status === "paid");
// The stamp: the kit's own for due, overdue and paid, which say their word in their colour, with part paid in due's;
// void in the plain frame.
const stamp = computed(() => {
  const s = inv.value.status;
  if (s === "draft") {
    return null;
  }
  if (s === "void") {
    return { status: undefined, word: t("invoices.sheet.void") };
  }
  return { status: s, word: partPaid(inv.value) ? words.status("partial") : words.status(s) };
});

const seller = computed(() => props.business.name);
const questions = computed(() => [props.business.email, props.business.phone].filter(Boolean).join(" · "));
const checksTo = computed(() => props.business.legal_name || props.business.name);

// How to pay, word for word as the PDF says it (payingNote): empty, the note is left out.
const payingSaid = computed(() =>
  payingNote(props.paying, { address: props.business.address, to: checksTo.value }, inv.value.currency, locale.value),
);

// The foot names the business, the invoice and the page, as the PDF's does. A draft has no number yet, and before the
// business has a name the foot starts with the invoice, not with the separator that would follow the name.
const foot = computed(() => {
  const n = inv.value.number;
  const at = { page: 1, pages: 1 };
  if (seller.value) {
    return n
      ? t("invoices.sheet.foot", { seller: seller.value, number: n, ...at })
      : t("invoices.sheet.footNoNumber", { seller: seller.value, ...at });
  }
  return n ? t("invoices.sheet.footNoName", { number: n, ...at }) : t("invoices.sheet.footNoNumberNoName", at);
});
</script>

<template>
  <article class="bc-sheet" :lang="locale" :aria-label="`${word} ${inv.number}`.trim()">
    <div class="bc-sheet-top">
      <div class="bc-sheet-from">
        <SheetLogo :logo="business.logo" :name="seller" />
        <p v-if="seller" class="bc-sheet-seller">{{ seller }}</p>
        <p v-if="business.legal_name && business.legal_name !== seller">{{ business.legal_name }}</p>
        <p v-if="business.address">{{ business.address }}</p>
        <p v-for="line in words.taxNumbers(business.tax_number, taxes)" :key="line">{{ line }}</p>
        <p v-if="business.email">{{ business.email }}</p>
      </div>
      <div class="bc-sheet-heading">
        <div class="bc-sheet-word">{{ word }}</div>
        <dl class="bc-sheet-facts">
          <template v-for="(fact, i) in facts" :key="i">
            <dt>{{ fact.label }}</dt>
            <dd>{{ fact.value }}</dd>
          </template>
        </dl>
      </div>
    </div>
    <div class="bc-sheet-parties">
      <div>
        <p class="bc-sheet-label">{{ t("invoices.sheet.billTo") }}</p>
        <p class="bc-sheet-party">
          <b>{{ customer.name }}</b><template v-for="(line, i) in billTo" :key="i">{{ "\n" + line }}</template>
        </p>
      </div>
      <div v-if="inv.title">
        <p class="bc-sheet-label">{{ t("invoices.sheet.for") }}</p>
        <p class="bc-sheet-party">{{ inv.title }}</p>
      </div>
      <div v-if="stamp" class="bc-sheet-stamp">
        <span class="bc-stamp" :data-status="stamp.status">{{ stamp.word }}</span>
      </div>
    </div>
    <div class="bc-sheet-scroll">
      <table class="bc-lines">
        <thead>
          <tr>
            <th>{{ t("invoices.sheet.description") }}</th>
            <th class="r">{{ t("invoices.sheet.qty") }}</th>
            <th class="r rate">{{ t("invoices.sheet.rate") }}</th>
            <th v-if="showRates" class="r tax">{{ t("invoices.sheet.tax") }}</th>
            <th class="r">{{ t("invoices.sheet.amount") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="(l, i) in inv.lines" :key="i">
            <td>
              {{ l.description }}<span v-if="l.details" class="desc">{{ l.details }}</span>
            </td>
            <td class="r">{{ l.kind === "item" ? words.quantity(l.quantity) : "" }}</td>
            <td class="r rate">{{ rateCell(l) }}</td>
            <td v-if="showRates" class="r tax">{{ taxCell(l) }}</td>
            <td class="r">{{ amount(l.amount) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <dl class="bc-totals">
      <dt>{{ t("invoices.sheet.subtotal") }}</dt>
      <dd>{{ amount(inv.subtotal) }}</dd>
      <template v-for="(x, i) in taxes" :key="i">
        <dt>{{ t("invoices.sheet.taxOn", { tax: words.taxName(x), base: amount(x.base) }) }}</dt>
        <dd>{{ amount(x.amount) }}</dd>
      </template>
      <template v-if="inv.deposit">
        <dt>
          {{
            inv.deposit.number
              ? t("invoices.sheet.depositOn", { number: inv.deposit.number })
              : t("invoices.sheet.deposit")
          }}
        </dt>
        <dd>{{ amount(-inv.deposit.amount) }}</dd>
      </template>
      <template v-for="f in inv.late_fees" :key="f.fee_no">
        <dt>{{ t("invoices.sheet.lateFee", { day: monthDay(f.added_on, locale) }) }}</dt>
        <dd>{{ amount(f.amount) }}</dd>
        <template v-if="f.tax !== 0">
          <dt>{{ t("invoices.sheet.lateFeeTax") }}</dt>
          <dd>{{ amount(f.tax) }}</dd>
        </template>
      </template>
      <dt class="total">{{ t("invoices.sheet.total") }}</dt>
      <dd class="total">{{ amount(inv.total) }}</dd>
      <template v-if="inv.amount_paid > inv.amount_credit">
        <dt>{{ t("invoices.sheet.paid") }}</dt>
        <dd>{{ amount(inv.amount_credit - inv.amount_paid) }}</dd>
      </template>
      <template v-if="inv.amount_credit > 0">
        <dt>{{ t("invoices.sheet.credit") }}</dt>
        <dd>{{ amount(-inv.amount_credit) }}</dd>
      </template>
      <dt class="due">{{ inv.balance > 0 ? t("invoices.sheet.balanceDue") : t("invoices.sheet.balance") }}</dt>
      <dd class="due">{{ amount(inv.balance) }}</dd>
    </dl>
    <p v-if="inv.note" class="bc-sheet-message">{{ inv.note }}</p>
    <div class="bc-sheet-notes">
      <div v-if="reverse">
        <b>{{ t("invoices.sheet.reverse") }}</b>{{ reverse }}
      </div>
      <div v-if="voided">
        <b>{{ t("invoices.sheet.void") }}</b>{{ t("invoices.sheet.voidNote") }}
      </div>
      <div v-else-if="paid">
        <b>{{ t("invoices.sheet.paid") }}</b>{{
          inv.paid_on
            ? t("invoices.sheet.paidInFull", { date: longDay(inv.paid_on, locale) })
            : t("invoices.sheet.paidInFullUndated")
        }}
      </div>
      <div v-else-if="payingSaid">
        <b>{{ t("invoices.sheet.paying") }}</b>{{ payingSaid }}
      </div>
      <div v-if="questions">
        <b>{{ t("invoices.sheet.questions") }}</b>{{ questions }}
      </div>
      <div v-if="inv.terms_text">
        <b>{{ t("invoices.sheet.terms") }}</b>{{ inv.terms_text }}
      </div>
    </div>
    <p v-if="footNote" class="bc-sheet-message">{{ footNote }}</p>
    <div class="bc-sheet-foot">
      <span>{{ foot }}</span>
      <PoweredBy v-if="business.logo" />
    </div>
  </article>
</template>
