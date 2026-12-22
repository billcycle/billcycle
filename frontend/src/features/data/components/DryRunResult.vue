<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Open, Problem, Result, Warning } from "@/features/data/api";
import { inOrder } from "@/features/data/steps";
import { languageName } from "@/i18n/languages";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { calendarDay } from "@/utils/dates";
import { inRow, sentences } from "@/utils/lists";
import { money } from "@/utils/money";

// What a dry run came to, as the drawing's step has it: ready, with the totals that match the file's, what would come
// across, kind by kind, and what is worth knowing before importing; or the problems that stop the import, each where it
// is in the file. Reading the file can stop at problems too, which are listed the same way.
//
// A CSV file's dry run, whose kind holds names, is drawn in the same shapes. A CSV file says no totals, so the alert
// says it is ready alone; the cards count what the file adds, then the rows whose records BillCycle holds already: those
// it updates, those that hold what their row says already, and those it skips, each once there are some.
//
// Each thing worth knowing comes from the server as a code with its values, and is said here as the import command says
// it, but for the importer's own work, said to them: what the people not on Team did comes across as theirs.
const props = withDefaults(defineProps<{ result: Result; holds?: string }>(), { holds: "" });
const { t, te, locale } = useI18n();
const session = useAdminSessionStore();
const business = useBusinessStore();

const problems = computed(() => props.result.problems.length + props.result.more_problems);

// problemLine is where a problem is in the file and what it is, as the server's own list writes it: "invoices.jsonl,
// line 12, inv-0012: …", or the problem alone, as a sentence, where it is in no one place.
function problemLine(p: Problem): string {
  const at = [p.file, p.line > 0 ? t("imports.problems.line", { n: p.line }) : "", p.id].filter(Boolean);
  return at.length > 0 ? `${inRow(at)}: ${p.text}` : p.text.charAt(0).toUpperCase() + p.text.slice(1);
}

// totals is what the open invoices come to, in each currency, which match the file's.
const totals = computed(() => matched(props.result.open));
function matched(open: Open[]): string {
  if (open.length === 0) {
    return t("imports.dryRun.matchNothing");
  }
  const parts = open.map((o, i) =>
    i === 0
      ? t("imports.dryRun.outstanding", { amount: money(o.outstanding, o.currency, locale.value), n: o.count }, o.count)
      : t("imports.dryRun.outstandingMore", { amount: money(o.outstanding, o.currency, locale.value), n: o.count }),
  );
  return t("imports.dryRun.match", { list: and(parts) });
}
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);

// The cards: what would come across, kind by kind, by what each becomes: the first six, in the page's order, as drawn.
// What comes of the rest is in the table before, and Done says it with "and the rest".
const becomes = (kind: string): string => (te(`imports.becomes.${kind}`) ? t(`imports.becomes.${kind}`) : kind);
const cards = computed(() => {
  const r = props.result;
  if (!props.holds) {
    return inOrder(r.brought)
      .slice(0, 6)
      .map((b) => ({ kind: b.kind, label: becomes(b.kind), count: whole(b.count) }));
  }
  const added = r.brought.find((b) => b.kind === props.holds)?.count ?? 0;
  return [
    { kind: props.holds, label: t(`imports.csv.cards.${props.holds}`), count: whole(added) },
    ...inOrder(r.brought)
      .filter((b) => b.kind !== props.holds)
      .map((b) => ({ kind: b.kind, label: becomes(b.kind), count: whole(b.count) })),
    ...(["updated", "unchanged", "skipped"] as const)
      .filter((k) => r[k] > 0)
      .map((k) => ({ kind: k, label: t(`imports.csv.cards.${k}`), count: whole(r[k]) })),
  ];
});

// A line worth knowing is said in parts: words, or words that name a settings page, which link to it (Settings › Taxes
// as "Taxes", and Settings › Invoices & quotes), and are put together around the link.
type Part = { text: string } | { keypath: string; plural?: number; slots: Record<string, string>; link: Link };
type Link = "taxes" | "invoicing";
const LINKS: Record<Link, string> = { taxes: "admin-settings-taxes", invoicing: "admin-settings-invoicing" };

const lines = computed<Part[][]>(() => props.result.warnings.flatMap((w) => said(w)));

function whole(x: number): string {
  return x.toLocaleString(locale.value);
}
const text = (words: string): Part[] => [{ text: words }];

// said is what w says: a line, or a line for each of its examples, with one for the rest of them.
function said(w: Warning): Part[][] {
  const v = w.values;
  const n = w.count;
  const each = (say: (e: Record<string, string>) => string, more: string): Part[][] => [
    ...w.examples.map((e) => text(say(e))),
    ...(w.more > 0 ? [text(t(`imports.worth.${more}`, { n: whole(w.more) }, w.more))] : []),
  ];
  switch (w.code) {
    case "opt_outs":
      return [text(t("imports.worth.opt_outs"))];
    case "autopay_off":
      return [text(t(v.subscriptions ? "imports.worth.autopay_offCharging" : "imports.worth.autopay_off"))];
    case "subscriptions":
      return [text(subscriptions(w))];
    case "subscriptions_ended":
      return each(
        (e) => t("imports.worth.subscriptions_ended", { ...e, last: calendarDay(e.last ?? "") }),
        "subscriptions_endedMore",
      );
    // Those in a language BillCycle does not write in are written to in the one for new customers, which is named.
    case "other_language": {
      const language = languageName(business.facts?.language || "en");
      return [text(t("imports.worth.otherLanguage", { n: whole(n), language }, n))];
    }
    case "languages":
    case "tax_exempt":
    case "quote_reminders":
    case "milestones_passed":
    case "invitations":
      return [text(t(`imports.worth.${w.code}`, { n: whole(n) }, n))];
    case "person_names":
      return each((e) => t("imports.worth.person_names", { ...e }), "person_namesMore");
    case "unlinked": {
      const link = [
        "invoice_payments",
        "invoice_credit_notes",
        "invoice_products",
        "quote_products",
        "subscription_products",
        "subscription_quotes",
        "invoice_subscriptions",
        "invoice_quotes",
        "payment_refunds",
        "payment_credit_notes",
        "custom_values",
        "project_products",
        "project_quotes",
        "invoice_projects",
      ].includes(v.link ?? "")
        ? v.link
        : "other";
      return [text(t(`imports.worth.unlinked.${link}`, { n: whole(n) }, n))];
    }
    case "taxes_kept":
      return [
        [
          {
            keypath: v.by === "one_rate" ? "imports.worth.taxesOneRate" : "imports.worth.taxesKept",
            slots: {},
            link: "taxes",
          },
        ],
      ];
    case "business":
      return [
        text(
          v.business
            ? t("imports.worth.business", { business: v.address ? `${v.business}, ${v.address}` : v.business })
            : t("imports.worth.businessNone"),
        ),
      ];
    case "void":
      return each((e) => t(e.reason ? "imports.worth.void" : "imports.worth.voidPlain", { ...e }), "voidMore");
    case "item_amounts":
      return each((e) => {
        const currency = e.currency ?? "";
        return t("imports.worth.item_amounts", {
          line: e.line,
          number: e.number,
          amount: money(Number(e.amount), currency, locale.value),
          quantity: e.quantity,
          price: money(Number(e.unit_price), currency, locale.value),
        });
      }, "item_amountsMore");
    case "payments_numbered":
      return [text(t("imports.worth.payments_numbered", { n: whole(n), first: v.first, last: v.last }, n))];
    case "provider_payments":
      return [text(t("imports.worth.provider_payments", { n: whole(n), methods: methods(v) }, n))];
    case "next_number":
      return [nextNumber(v)];
    case "no_number_fits":
      return [
        [
          {
            keypath: "imports.worth.no_number_fits",
            slots: { kind: kind(v.kind), next: v.next ?? "" },
            link: "invoicing",
          },
        ],
      ];
    case "users": {
      const names = w.examples.map((e) => e.username ?? "");
      if (w.more > 0) {
        names.push(t("imports.worth.usersMore", { n: whole(w.more) }));
      }
      return [text(t("imports.worth.users", { names: and(names), name: session.me?.name ?? "" }, n))];
    }
    case "earlier_links":
      return [text(earlierLinks(w))];
    case "quotes_uninvoiced": {
      const numbers = w.examples.map((e) => e.number ?? "");
      if (w.more > 0) {
        numbers.push(t("imports.worth.quotes_uninvoicedMore", { n: whole(w.more) }));
      }
      return [text(t("imports.worth.quotes_uninvoiced", { numbers: and(numbers) }, n))];
    }
    // What only a CSV file's dry run says: which way round its dates were read, with one of its own as the example; the
    // invoices it says are paid, which wait for their payments, and the drafts it numbers; its lines that say nothing of
    // what they are for; the payments that leave money over, as account credit, and those made some other way; and the
    // subscriptions that keep their prices when the file changes a product's.
    case "dates":
      return [
        text(
          t(v.first === "day" ? "imports.worth.datesDay" : "imports.worth.datesMonth", {
            example: v.example ?? "",
            day: calendarDay(v.day ?? ""),
          }),
        ),
      ];
    case "awaiting_payments":
    case "draft_numbers": {
      const numbers = w.examples.map((e) => e.number ?? "");
      if (w.more > 0) {
        numbers.push(t("imports.worth.numbersMore", { n: whole(w.more) }));
      }
      return [text(t(`imports.worth.${w.code}`, { numbers: and(numbers) }, n))];
    }
    case "lines_named":
    case "prices_kept":
      return [text(t(`imports.worth.${w.code}`, { n: whole(n) }, n))];
    case "credit_left":
      return each(
        (e) =>
          t("imports.worth.credit_left", {
            line: e.line,
            customer: e.customer,
            amount: money(Number(e.amount), e.currency ?? "", locale.value),
          }),
        "credit_leftMore",
      );
    case "other_methods":
      return each((e) => t("imports.worth.other_methods", { ...e }), "other_methodsMore");
    default:
      return [text(t("imports.worth.other", { code: w.code, n: whole(n) }))];
  }
}

// How often subscriptions run, in the order the line on them says it.
const SCHEDULES = ["monthly", "quarterly", "yearly", "weekly", "other"];

// subscriptions is what w says of the subscriptions: how many there are and how often they run, then the runs that had
// passed, which run later instead, ten at most by name, or that none had.
function subscriptions(w: Warning): string {
  const v = w.values;
  const parts = SCHEDULES.filter((s) => Number(v[s] ?? 0) > 0).map((s, i) => {
    const n = Number(v[s]);
    const how = t(`imports.worth.schedules.${s}`, n);
    if (w.count === 1) {
      return how;
    }
    return t(i === 0 ? "imports.worth.subscriptionsRun" : "imports.worth.subscriptionsAlso", { n: whole(n), how }, n);
  });
  const line = t("imports.worth.subscriptions", { n: whole(w.count), how: parts[0] ?? "", list: and(parts) }, w.count);
  const moved = Number(v.moved ?? 0);
  if (moved === 0) {
    return sentences([line, t("imports.worth.subscriptionsOnTime", w.count)]);
  }
  const runs = w.examples.map((e) =>
    t("imports.worth.subscriptionsMovedOne", {
      customer: e.customer,
      to: calendarDay(e.to ?? ""),
      from: calendarDay(e.from ?? ""),
    }),
  );
  if (w.more > 0) {
    runs.push(t("imports.worth.subscriptionsMovedMore", { n: whole(w.more) }));
  }
  return sentences([line, t("imports.worth.subscriptionsMoved", { n: whole(moved), list: and(runs) }, moved)]);
}

// earlierLinks is what w says of the earlier links: how many invoices and quotes keep theirs.
function earlierLinks(w: Warning): string {
  const parts = (["invoices", "quotes"] as const)
    .map((kind) => ({ kind, n: Number(w.values[kind] ?? 0) }))
    .filter(({ n }) => n > 0)
    .map(({ kind, n }) => t(`imports.worth.earlier.${kind}`, { n: whole(n) }, n));
  return t("imports.worth.earlier_links", { list: and(parts) }, w.count);
}

// The ways the payments made through a provider were made: "card or PayPal".
function methods(v: Record<string, string>): string {
  const ways = ["card", "bank_account", "paypal"].filter((m) => v[m]).map((m) => t(`imports.worth.methods.${m}`));
  return new Intl.ListFormat(locale.value, { type: "disjunction" }).format(ways);
}

const kind = (k = ""): string => (te(`imports.worth.numbered.${k}`) ? t(`imports.worth.numbered.${k}`) : k);

// The line on where a count goes on from, and after it the numbers that did not fit the form, when some did not.
function nextNumber(v: Record<string, string>): Part[] {
  const line = text(t("imports.worth.next_number", { kind: kind(v.kind), last: v.last, next: v.next }));
  const misfits = Number(v.misfits ?? 0);
  if (!misfits) {
    return line;
  }
  return [
    ...line,
    {
      keypath: "imports.worth.misfits",
      plural: misfits,
      slots: { n: whole(misfits), first: v.first_misfit ?? "", last: v.last_misfit ?? "" },
      link: "invoicing",
    },
  ];
}
</script>

<template>
  <template v-if="problems > 0">
    <div class="bc-set-pad pt-3">
      <div class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ t("imports.problems.stop", { n: problems.toLocaleString(locale) }, problems) }}</b>
        </div>
      </div>
    </div>
    <div class="bc-set-pad pb-3">
      <ul class="small ps-3 mb-0" data-test="problems">
        <li v-for="(p, i) in result.problems" :key="i" class="mb-1">{{ problemLine(p) }}</li>
        <li v-if="result.more_problems > 0">
          {{ t("imports.problems.more", { n: result.more_problems.toLocaleString(locale) }, result.more_problems) }}
        </li>
      </ul>
    </div>
  </template>
  <template v-else>
    <div class="bc-set-pad pt-3">
      <div class="alert alert-success d-flex gap-2 align-items-start mb-3" role="alert">
        <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ t("imports.dryRun.ready") }}</b>{{ holds ? "" : ` ${totals}` }}
        </div>
      </div>
    </div>
    <div class="bc-set-pad">
      <div class="row g-3">
        <div v-for="c in cards" :key="c.kind" class="col-6 col-md-4" :data-kind="c.kind">
          <div class="border rounded-3 p-3 h-100">
            <div class="small text-body-secondary">{{ c.label }}</div>
            <div class="fs-5 fw-bold bc-num">{{ c.count }}</div>
          </div>
        </div>
      </div>
    </div>
    <div v-if="lines.length > 0" class="bc-set-pad py-3">
      <h3 class="h6 fw-semibold">{{ t("imports.dryRun.worth") }}</h3>
      <ul class="small ps-3 mb-0" data-test="worth">
        <li v-for="(l, i) in lines" :key="i" :class="{ 'mb-1': i < lines.length - 1 }">
          <template v-for="(part, j) in l" :key="j">
            <template v-if="j > 0">{{ " " }}</template>
            <I18nT v-if="'keypath' in part" :keypath="part.keypath" :plural="part.plural" scope="global">
              <template v-for="(value, slot) in part.slots" :key="slot" #[slot]>{{ value }}</template>
              <template #[part.link]>
                <RouterLink :to="{ name: LINKS[part.link] }">{{ t(`imports.worth.links.${part.link}`) }}</RouterLink>
              </template>
            </I18nT>
            <template v-else>{{ part.text }}</template>
          </template>
        </li>
      </ul>
    </div>
    <div v-else class="pb-3"></div>
  </template>
</template>
