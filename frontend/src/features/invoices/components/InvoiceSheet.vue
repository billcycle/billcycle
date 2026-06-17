<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import type { Billed, Business, SentPaying } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid } from "@/features/invoices/paid";
import type { SheetInvoice, SheetLine } from "@/features/invoices/sheet";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { longDay, monthDay } from "@/utils/dates";
import { feeTerms } from "@/utils/fees";
import { either } from "@/utils/ways";

// An invoice drawn as the customer reads it, as the drawing's sheet: who it is from, with the invoice's number and its
// days; who it is to and what it is for; its lines; the totals, with a line for each tax on what it is charged on, and
// one for each late fee standing, with the day it was added and, on one taxed, the tax on it under it, as the PDF
// prints them; how to pay and whom to ask; and at the foot, the business, the number and the page.
//
// It prints what the editor's fields say they print, each only when it has something to say: the invoice's note under
// the totals, its terms at the foot, and the note Settings puts on every invoice under them; the business's legal name
// over its address and its tax number under it; and the customer's contact, address, email and Tax ID. How to pay says
// where it can be paid online, as the invoice said when it was sent (paying), and to send a check to the address
// above, while the business has one. The rate column shows when Settings › Taxes puts each line's rate on documents
// (showRates). With no logo to print yet, the business's name heads the sheet.
//
// A sent invoice is stamped beside the parties with where it stands: due, overdue and paid in the brand kit's stamps,
// one due that payments have paid some of as Part paid in due's, and void in the plain frame. Under the total is what
// payments have paid of it as they came in, once they have, and what the customer's account credit paid, once it has,
// each on a line of its own as the drawing's sheet has them, and then what is left: the balance due, or the balance
// once nothing is left. A paid invoice says when it was paid in place of how to pay, and a void one that nothing is owed. A draft is
// not stamped: it is not the customer's yet. The customer is who it is to, as a customer kept, or as a sent invoice
// kept them when it was sent.
const props = defineProps<{
  invoice: SheetInvoice;
  business: Business;
  customer: Billed;
  showRates: boolean;
  // The note Settings › Invoices & quotes puts at the foot of every invoice.
  footNote: string;
  // How the invoice says it can be paid online: as a sent one said it, or as a draft would say it if it were sent
  // now; null when it cannot be.
  paying: SentPaying | null;
}>();
const { t, locale } = useI18n();
const words = useInvoiceWords();
const customerWords = useCustomerWords();
const tax = useTaxWords();

const inv = computed(() => props.invoice);
const amount = (minor: number): string => words.amount(minor, inv.value.currency);
const day = (d: string): string => words.day(d, props.business.date_format);

const facts = computed(() => [
  { label: t("invoices.sheet.number"), value: inv.value.number },
  { label: t("invoices.sheet.date"), value: day(inv.value.issued_on) },
  { label: t("invoices.sheet.due"), value: day(inv.value.due_on) },
  { label: t("invoices.sheet.terms"), value: words.terms(inv.value.terms_days) },
]);

// Who it is to, a line at a time: their contact, their address, their email, and their Tax ID when they have one.
const billTo = computed(() => {
  const c = props.customer;
  return [
    c.contact,
    ...customerWords.addressLines(c),
    c.email,
    c.tax_id ? t("invoices.sheet.taxId", { id: c.tax_id }) : "",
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

// payingNote is how to pay, word for word as the PDF says it: online at the portal's address, by the ways it can be,
// a card and PayPal each naming the fee it costs while it costs one, and a bank account then saying it costs nothing;
// then by check, to the address above, while the business has one (to the address alone while it has no name). Empty,
// the note is left out. An invoice sent before PayPal was named has neither PayPal nor its fee, and says what it did.
const payingNote = computed(() => {
  const said: string[] = [];
  const p = props.paying;
  if (p && p.methods.length > 0) {
    const terms = (percent = 0, fixed = 0) =>
      percent > 0 || fixed > 0 ? feeTerms(percent, fixed, inv.value.currency, locale.value) : "";
    const fee = terms(p.fee_percent, p.fee_fixed);
    const palFee = terms(p.paypal_fee_percent, p.paypal_fee_fixed);
    const ways = p.methods.map((m) => {
      if (m === "card" && fee) {
        return t("invoices.sheet.byCardFee", { fee });
      }
      if (m === "paypal" && palFee) {
        return t("invoices.sheet.byPayPalFee", { fee: palFee });
      }
      if (m === "bank_account" && (fee || palFee)) {
        return t("invoices.sheet.byBankNoFee");
      }
      return t(`invoices.sheet.way.${m}`);
    });
    said.push(t("invoices.sheet.payOnline", { site: p.site, ways: either(ways) }));
  }
  if (props.business.address) {
    said.push(
      checksTo.value ? t("invoices.sheet.byCheck", { name: checksTo.value }) : t("invoices.sheet.byCheckNoName"),
    );
  }
  return said.join(" ");
});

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
  <article class="bc-sheet" :aria-label="`${t('invoices.sheet.word')} ${inv.number}`.trim()">
    <div class="bc-sheet-top">
      <div class="bc-sheet-from">
        <p v-if="seller" class="bc-sheet-seller">{{ seller }}</p>
        <p v-if="business.legal_name && business.legal_name !== seller">{{ business.legal_name }}</p>
        <p v-if="business.address">{{ business.address }}</p>
        <p v-if="business.tax_number">{{ t("invoices.sheet.taxId", { id: business.tax_number }) }}</p>
        <p v-if="business.email">{{ business.email }}</p>
      </div>
      <div class="bc-sheet-heading">
        <div class="bc-sheet-word">{{ t("invoices.sheet.word") }}</div>
        <dl class="bc-sheet-facts">
          <template v-for="fact in facts" :key="fact.label">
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
          <b>{{ customer.name }}</b><template v-for="line in billTo" :key="line">{{ "\n" + line }}</template>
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
        <dt>{{ t("invoices.sheet.lateFee", { day: monthDay(f.added_on) }) }}</dt>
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
      <div v-if="voided">
        <b>{{ t("invoices.sheet.void") }}</b>{{ t("invoices.sheet.voidNote") }}
      </div>
      <div v-else-if="paid">
        <b>{{ t("invoices.sheet.paid") }}</b>{{
          inv.paid_on
            ? t("invoices.sheet.paidInFull", { date: longDay(inv.paid_on) })
            : t("invoices.sheet.paidInFullUndated")
        }}
      </div>
      <div v-else-if="payingNote">
        <b>{{ t("invoices.sheet.paying") }}</b>{{ payingNote }}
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
    </div>
  </article>
</template>
