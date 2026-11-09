<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { fileURL } from "@/features/files/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import StaffFieldsCard from "@/features/invoices/components/StaffFieldsCard.vue";
import { partPaid, stamped } from "@/features/invoices/paid";
import { staffOnly } from "@/features/invoices/sheet";
import {
  getOutgoing,
  getQuote,
  invoiceRest,
  quotePDF,
  remindQuote,
  sendQuote,
  type Decision,
  type Quote,
} from "@/features/quotes/api";
import QuoteApproveModal from "@/features/quotes/components/QuoteApproveModal.vue";
import QuoteSendModal from "@/features/quotes/components/QuoteSendModal.vue";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import QuoteStands from "@/features/quotes/components/QuoteStands.vue";
import QuoteStartModal from "@/features/quotes/components/QuoteStartModal.vue";
import { useSecurityWords } from "@/features/portal-security/composables/useSecurityWords";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndYear, dayYearAndTime, fromToday, longDay, monthName, shortDay } from "@/utils/dates";
import { savedName } from "@/utils/methodNames";

// A quote sent, at /quotes/{number}, as the drawing's page: the quote as its customer reads it, beside what it comes
// to, what can be done with it, the customer's link and Where it stands. A draft has no page of its own: its address
// opens the editor.
//
// One waiting on its customer (pending) can be sent a reminder at once, opened in the editor to be changed and sent
// again (Edit and resend), and viewed as its customer does in the portal; the summary says how soon it runs out, and
// gives the link staff copy, which opens it as the customer's own links do and answers it, so it is given to the roles
// that send invoices and greyed out for the others, with why; and When it is approved says what approving it sets
// going, as the editor chose: the deposit invoice, or an invoice for all it bills once, or neither; its monthly lines
// added to the subscription they join, or one of their own. One run out (expired) cannot be approved, which the notice
// over it says: Extend and resend sends it again with a new last day, and Copy into a new quote starts another from it.
// Sending is for the roles that send quotes, and changing or copying one for those that write them.
//
// Approve for them records a yes the customer gave staff, which starts what approving it does, as approving it online
// does; it is for the roles that send invoices, as it sends one and sets up a subscription. One approved says over it
// who approved it, on what day and how, and the sheet says so under its totals; beside it, The approval is what was
// kept of the yes in place of Where it stands, and What it started lists the subscription the approval made or added to,
// the invoices it made and the portal invites sent since, each a link to its own page. A yes given online, from the
// emailed link or in the portal, keeps the name it was signed with, when, and the address and device it came from,
// and that it agreed to the business's terms as the quote showed them.
//
// One declined says over it who declined it, on what day, and their reason, as the drawing's; The decline takes the
// place of Where it stands, and Copy into a new quote is how its work is offered again.
//
// The business's own fields it was last sent with that a customer is shown print on the sheet, as the PDF prints them;
// those kept for staff alone are on a card of their own, last.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const business = useBusinessStore();
const toasts = useToastsStore();
const words = useQuoteWords();
const invoiceWords = useInvoiceWords();
const subscriptionWords = useSubscriptionWords();
const viewing = useViewAsCustomer();

const number = computed(() => String(route.params.number ?? ""));
const canSend = computed(() => session.can("quotes.send"));
const canWrite = computed(() => session.can("documents.write"));
const canViewAs = computed(() => session.can("customers.view_as"));
const canApprove = computed(() => session.can("invoices.send"));

// One read is among what the search box lists as opened lately, as a draft the editor opens is.
const recent = useOpened();
const quote = useLoad(async () => {
  try {
    const read = await getQuote(number.value);
    if (read.status === "draft") {
      await router.replace({ name: "admin-quote-edit", params: { number: read.number } });
      return null;
    }
    recent.note(`quote:${read.number}`);
    return read;
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "admin-not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const q = computed(() => quote.data.value);
// What it was last sent with in the business's own fields for staff alone, which the sheet does not print.
const staffFields = computed(() => staffOnly(q.value?.sent_as?.fields ?? []));
// The quote is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page or the editor takes this one's place.
watch(
  number,
  (now) => {
    if (now) {
      void quote.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => q.value?.number ?? "");

const pending = computed(() => q.value?.status === "pending");
const expired = computed(() => q.value?.status === "expired");
const declined = computed(() => q.value?.status === "declined");
const amount = (minor: number): string => words.amount(minor, q.value?.currency ?? "USD");

// The line under the figure: what it bills every month after, or that it bills nothing monthly; and the deposit it asks
// for, when it asks for one.
const monthlyLine = computed(() => {
  if (!q.value) {
    return "";
  }
  const line =
    q.value.monthly_total > 0
      ? t("quotes.view.thenMonthly", { amount: amount(q.value.monthly_total) })
      : t("quotes.view.nothingMonthly");
  return q.value.deposit > 0
    ? t("quotes.view.withDeposit", { line, percent: q.value.deposit_percent, amount: amount(q.value.deposit) })
    : line;
});

// When it is approved, a line for each part, with the drawing's icon for each: what is invoiced at once, what the
// monthly lines do, with what is billed once when the subscription bills it, and what is left to invoice later.
const whenApproved = computed(() => {
  const x = q.value;
  if (!x) {
    return [];
  }
  const out: { icon: string; text: string }[] = [];
  const deposit = x.one_time_as === "deposit" && x.deposit > 0;
  if (deposit) {
    out.push({
      icon: "receipt",
      text: t("quotes.view.whenDeposit", { amount: amount(x.deposit), percent: x.deposit_percent }),
    });
  } else if (x.one_time_as === "invoice" && x.total > 0) {
    out.push({ icon: "receipt", text: t("quotes.view.whenAll", { amount: amount(x.total) }) });
  }
  if (x.monthly_total > 0) {
    const sub = x.subscription;
    if (x.monthly_as === "add" && sub) {
      const said = { monthly: amount(x.monthly_total), name: sub.name, amount: amount(sub.monthly + x.monthly_total) };
      const m = sub.charges?.status === "on" ? sub.charges.method : null;
      out.push({
        icon: "arrow-repeat",
        text: m
          ? t("quotes.view.whenAdd", {
              ...said,
              method: savedName(m),
            })
          : t("quotes.view.whenAddEmailed", said),
      });
    } else {
      out.push({ icon: "arrow-repeat", text: t("quotes.view.whenOwn", { monthly: amount(x.monthly_total) }) });
    }
    if (x.one_time_as === "subscription" && x.total > 0) {
      const key = x.monthly_as === "add" && sub ? "quotes.view.whenNext" : "quotes.view.whenFirst";
      out.push({ icon: "receipt", text: t(key, { amount: amount(x.total) }) });
    }
  }
  if (deposit) {
    out.push({ icon: "hourglass-split", text: t("quotes.view.whenRest", { amount: amount(x.total - x.deposit) }) });
  } else if (x.one_time_as === "later" && x.total > 0) {
    out.push({ icon: "hourglass-split", text: t("quotes.view.whenLater", { amount: amount(x.total) }) });
  }
  return out;
});
// "Valid until Dec 30, in 3 weeks.", counted from the business's today.
const validLine = computed(() =>
  q.value
    ? t("quotes.view.validLine", {
        date: calendarDay(q.value.valid_until),
        when: fromToday(q.value.valid_until, q.value.today),
      })
    : "",
);

// The link as the drawing shows it: without its scheme, which a browser adds by itself, and free to break after the
// site's address, so that a long one breaks where it reads well. For a role that is not given it, where it would be.
const shownLink = computed(() => {
  const bare = (q.value?.link || `${business.facts?.site ?? ""}/q/…`).replace(/^https?:\/\//, "");
  const cut = bare.indexOf("/") + 1 || bare.length;
  return { site: bare.slice(0, cut), rest: bare.slice(cut) };
});
// What the link does, under it: as the drawing words it while Settings › Customer portal lets a quote's link approve
// and decline it, and otherwise that it opens the quote without signing in, as approving it then needs a sign-in. A
// role that is not given it reads whose it is to copy, and why.
const linkAbout = computed(() => {
  const answers = business.portal.approve_from_link;
  if (!q.value?.link) {
    return t(answers ? "quotes.view.linkBills" : "quotes.view.linkOthers");
  }
  return t(answers ? "quotes.view.linkAnswers" : "quotes.view.linkAbout");
});
// The link, copied, all of it: the clipboard is there only on a page served over HTTPS or from the computer it is
// opened on, so without it there is no Copy, and the link is there to select, with one click. Copied says so on the
// button for a moment.
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref(false);
async function copy(): Promise<void> {
  if (!q.value?.link) {
    return;
  }
  try {
    await navigator.clipboard.writeText(q.value.link);
  } catch {
    // The browser said no: the link is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}

// Send a reminder emails it to where the quote went, now, and says so.
const reminding = useAction(async () => {
  const read = await remindQuote(number.value);
  quote.data.value = read;
  toasts.success(t("quotes.view.reminded", { to: read.send_to.join(", ") }));
});

// Extend and resend: the send window, with a new last day.
const extending = ref(false);
function extended(read: Quote): void {
  quote.data.value = read;
  toasts.success(t("quotes.sending.sent", { number: read.number, to: read.send_to.join(", ") }));
}

// Approve for them: the window that records the yes.
const approvingOpen = ref(false);
function approved(read: Quote): void {
  quote.data.value = read;
  toasts.success(t("quotes.view.approvedToast", { number: read.number }));
}

// Invoice the rest: once a quote asking a deposit, or leaving its one-time part to staff, is approved, the draft of
// what it bills once, less the deposit, for those who write invoices, until it is drafted. With no deposit to take
// off, it is the one-time part. The draft opens once it is made, to be checked and sent when the work is done.
const canRest = computed(() => {
  const x = q.value;
  return (
    canWrite.value &&
    x?.status === "approved" &&
    x.total > 0 &&
    x.one_time_as !== "subscription" &&
    !(x.started?.invoices ?? []).some((i) => i.part === "one_time")
  );
});
const deposited = computed(() =>
  (q.value?.started?.invoices ?? []).some((i) => i.part === "deposit" && i.status !== "void"),
);
const resting = useAction(async () => {
  const read = await invoiceRest(number.value);
  quote.data.value = read;
  const rest = read.started?.invoices.find((i) => i.part === "one_time");
  toasts.success(t(deposited.value ? "quotes.view.restDrafted" : "quotes.view.oneTimeDrafted"));
  if (rest) {
    await router.push({ name: "admin-invoice-draft", params: { id: rest.id } });
  }
});

// Move the start: the window that moves what an approved quote started to a later run of its subscription, in More,
// for those who approve quotes, while no run has billed it.
const movingOpen = ref(false);
const canMove = computed(() => canApprove.value && (q.value?.started?.moves.length ?? 0) > 0);
function moved(read: Quote): void {
  quote.data.value = read;
  const day = read.started?.billed_from.monthly ?? "";
  toasts.success(t("quotes.view.startMovedToast", { number: read.number, day: day ? dayAndYear(day) : "" }));
}

// The answer kept: an approval, or a decline. A yes given to staff is kept as who said it, the day and how, and who
// recorded it, when; one given online, as who gave it, the name they signed with, when, from where, the address and
// device it came from, and the terms agreed to. A decline is who declined it, when, from where, and their reason.
const security = useSecurityWords();
const decision = computed(() => q.value?.decision ?? null);
const approval = computed(() => (decision.value?.answer === "approved" ? decision.value : null));
const refusal = computed(() => (decision.value?.answer === "declined" ? decision.value : null));
const online = computed(() => decision.value !== null && decision.value.through !== "staff");
// How an answer given online came, by its words: in the portal, or by a link, the one emailed or the one staff copied.
const came = (d: Decision): "link" | "copied" | "portal" =>
  d.through === "portal" ? "portal" : d.staff_link ? "copied" : "link";
// A quote approved online has a signed copy: its PDF, which prints the approval as it was given.
const signedCopy = computed(() => approval.value !== null && online.value);
const approvalRows = computed(() => {
  const d = approval.value;
  if (!d) {
    return [];
  }
  if (d.through === "staff") {
    return [
      { label: t("quotes.view.approvalBy"), value: d.by },
      { label: t("quotes.view.approvalWhen"), value: dayAndYear(d.given_on) },
      { label: t("quotes.view.approvalHow"), value: t(`quotes.approving.ways.${d.given_as}`) },
      // The email it came in, or the page they signed, downloaded by its name.
      ...(d.proof ? [{ label: t("quotes.view.approvalProof"), value: d.proof.name, href: fileURL(d.proof.id) }] : []),
      {
        label: t("quotes.view.approvalRecorded"),
        value: t("quotes.view.recordedLine", { who: d.recorded_by, when: dayYearAndTime(d.decided_at) }),
      },
    ];
  }
  return [
    { label: t("quotes.view.approvalBy"), value: d.by },
    { label: t("quotes.view.approvalTyped"), value: t("quotes.view.quoted", { words: d.typed_name }) },
    { label: t("quotes.view.approvalWhen"), value: dayYearAndTime(d.decided_at) },
    { label: t("quotes.view.approvalFrom"), value: t(`quotes.view.through.${came(d)}`) },
    ...(d.ip_address ? [{ label: t("quotes.view.approvalAddress"), value: d.ip_address, mono: true }] : []),
    ...(d.device
      ? [{ label: t("quotes.view.approvalDevice"), value: security.deviceName({ ...d, device: d.device }) }]
      : []),
    {
      label: t("quotes.view.approvalAgreed"),
      value: q.value?.sent_as?.business.name
        ? t("quotes.view.agreedTerms", { business: q.value.sent_as.business.name })
        : t("quotes.view.agreedTermsNoName"),
    },
  ];
});
const declineRows = computed(() => {
  const d = refusal.value;
  if (!d) {
    return [];
  }
  return [
    { label: t("quotes.view.declineBy"), value: d.by },
    { label: t("quotes.view.approvalWhen"), value: dayYearAndTime(d.decided_at) },
    ...(d.through !== "staff"
      ? [{ label: t("quotes.view.approvalFrom"), value: t(`quotes.view.through.${came(d)}`) }]
      : []),
    ...(d.reason
      ? [{ label: t("quotes.view.declineReason"), value: t("quotes.view.quoted", { words: d.reason }) }]
      : []),
  ];
});

// What it started, each with the drawing's icon, what it is, a line under it and its badge, and the page it opens: the
// subscription, what it bills from the quote a month and from when, for one it made; what it bills once, when the
// subscription bills it, until the run that does, by its lines, with the day and what the run bills besides; the
// invoices, by number once sent, with what each is for and when it is due, and one waiting to go being sent; and the
// invites, each badged where it stands now, as the drawing badges it: Invited (or Sent, for a sign-in link) until
// whoever it went to has signed in to the portal, then Active.
interface StartedItem {
  key: string;
  icon: string;
  title: string;
  sub: string;
  to: RouteLocationRaw;
  badge: { label: string; status?: "due" | "overdue" | "paid"; tone?: "ok" | "warn" | "accent" } | null;
}
// The one-time part by its lines: the first, and how many more ("Website setup and 2 more").
function onceName(x: Quote): string {
  const items = x.lines.filter((l) => !l.monthly && l.kind === "item");
  return items.length > 1
    ? t("quotes.view.partMore", { first: items[0]!.description, n: items.length - 1 })
    : (items[0]?.description ?? "");
}
const startedItems = computed(() => {
  const x = q.value;
  if (!x?.started) {
    return [];
  }
  const out: StartedItem[] = [];
  const sub = x.subscription;
  if (sub) {
    const each = amount(x.monthly_total);
    out.push({
      key: `subscription-${sub.id}`,
      icon: "arrow-repeat",
      title: t("quotes.view.startedSubscription", { name: sub.name }),
      sub:
        x.started.made && sub.starts_on
          ? t("quotes.view.startedMade", { amount: each, date: longDay(sub.starts_on) })
          : t("quotes.view.startedAdded", { amount: each }),
      to: { name: "admin-subscription", params: { id: sub.id } },
      badge: sub.status
        ? { label: subscriptionWords.status(sub.status), tone: subscriptionWords.tone(sub.status) }
        : null,
    });
    const part = x.started.waiting;
    if (part) {
      const first = x.started.made;
      const said = { date: dayAndYear(part.on), month: monthName(part.on), amount: amount(part.with) };
      out.push({
        key: "waiting",
        icon: "receipt",
        title: t("quotes.view.startedPart", { part: onceName(x), amount: amount(part.amount) }),
        sub:
          part.with > 0
            ? t(first ? "quotes.view.startedFirstWith" : "quotes.view.startedNextWith", said)
            : t(first ? "quotes.view.startedFirst" : "quotes.view.startedNext", said),
        to: { name: "admin-subscription", params: { id: sub.id } },
        badge: null,
      });
    }
  }
  for (const inv of x.started.invoices) {
    const deposit = inv.part === "deposit";
    const total = amount(inv.total);
    const draft = inv.status === "draft";
    // A draft a send waits for is being sent; one staff drafted waits for them, the rest to send when the work is done.
    const sending = draft && inv.scheduled;
    const rest = inv.part === "one_time" && (x.one_time_as === "deposit" || x.one_time_as === "later");
    out.push({
      key: `invoice-${inv.id}`,
      icon: "receipt",
      title: inv.number
        ? t(deposit ? "quotes.view.startedDeposit" : "quotes.view.startedInvoice", { number: inv.number })
        : t(deposit ? "quotes.view.depositInvoice" : "quotes.view.oneTimeInvoice"),
      sub: sending
        ? t("quotes.view.startedSending", { amount: total })
        : draft
          ? t(rest ? "quotes.view.startedRest" : "quotes.view.startedDraft", { amount: total })
          : inv.due_on === inv.issued_on
            ? t("quotes.view.startedOnReceipt", { amount: total })
            : t("quotes.view.startedDue", { amount: total, date: calendarDay(inv.due_on) }),
      to: inv.number
        ? { name: "admin-invoice", params: { number: inv.number } }
        : { name: "admin-invoice-draft", params: { id: inv.id } },
      badge: sending
        ? { label: invoiceWords.status("scheduled"), tone: "accent" }
        : draft
          ? { label: invoiceWords.status("draft") }
          : {
              label: partPaid(inv) ? invoiceWords.status("partial") : invoiceWords.status(inv.status),
              status: stamped(inv.status),
            },
    });
  }
  x.started.invites.forEach((inv, i) => {
    const invited = inv.kind === "invited";
    out.push({
      key: `invite-${i}`,
      icon: "person-check",
      title: t(invited ? "quotes.view.startedInvite" : "quotes.view.startedLink", { to: inv.to || inv.email }),
      sub: t("quotes.view.startedSentBy", { who: inv.by, date: shortDay(inv.sent_at) }),
      to: { name: "admin-customer", params: { slug: x.customer.slug } },
      badge: inv.active
        ? { label: t("quotes.view.active"), tone: "ok" }
        : { label: t(invited ? "quotes.view.invited" : "quotes.view.linkSent"), tone: "accent" },
    });
  });
  return out;
});
</script>

<template>
  <div v-if="quote.error.value" class="alert alert-danger" role="alert">{{ quote.error.value }}</div>
  <template v-if="q && q.sent_as">
    <PageHead :title="q.number">
      <template #title>
        <span>{{ q.number }}</span>
        <StatusBadge :status="words.stamp(q.status)">{{ words.status(q.status) }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT :keypath="q.title ? 'quotes.draftSub' : 'quotes.view.subUntitled'" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: q.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ q.customer.name }}</RouterLink
            >
          </template>
          <template #title>{{ q.title }}</template>
        </I18nT>
      </template>
      <template #actions>
        <button
          v-if="pending && canSend"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="reminding.busy.value"
          @click="reminding.run()"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("quotes.view.remind") }}
        </button>
        <a
          :href="quotePDF(q.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("quotes.pdf") }}
        </a>
        <button
          v-if="pending && canViewAs"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="viewing.busy.value"
          @click="viewing.open(q.customer.slug, `/quotes/${encodeURIComponent(q.number)}`)"
        >
          <i class="bi bi-eye" aria-hidden="true"></i>{{ t("quotes.view.viewAs") }}
        </button>
        <div v-if="canWrite || canMove" class="dropdown">
          <button
            type="button"
            class="btn btn-outline-secondary"
            data-bs-toggle="dropdown"
            aria-expanded="false"
            :title="t('quotes.more')"
            :aria-label="t('quotes.more')"
          >
            <i class="bi bi-three-dots" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end">
            <li v-if="canWrite">
              <RouterLink
                :to="{ name: 'admin-quote-new', query: { from: q.number } }"
                class="dropdown-item d-flex align-items-center gap-2"
              >
                <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
              </RouterLink>
            </li>
            <li v-if="canMove">
              <button
                type="button"
                class="dropdown-item d-flex align-items-center gap-2"
                data-test="move-start"
                @click="movingOpen = true"
              >
                <i class="bi bi-calendar-event" aria-hidden="true"></i>{{ t("quotes.view.moveStart") }}
              </button>
            </li>
          </ul>
        </div>
      </template>
    </PageHead>

    <div v-if="reminding.error.value" class="alert alert-danger" role="alert">{{ reminding.error.value }}</div>
    <div v-if="resting.error.value" class="alert alert-danger" role="alert">{{ resting.error.value }}</div>
    <div
      v-if="expired"
      class="alert alert-warning d-flex gap-2 align-items-start mb-3"
      :class="{ 'bc-alert-acts': canSend }"
      role="alert"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <I18nT keypath="quotes.view.expiredAlert" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #ranOut
          ><b>{{ t("quotes.view.ranOut", { date: longDay(q.valid_until) }) }}</b></template
        >
      </I18nT>
      <div v-if="canSend" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="extending = true">
          {{ t("quotes.view.extend") }}
        </button>
      </div>
    </div>
    <div v-if="approval" class="alert alert-success d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <I18nT v-if="online" keypath="quotes.view.approvedOnline" scope="global">
          <template #approvedBy
            ><b>{{ t("quotes.view.approvedBy", { by: approval.by }) }}</b></template
          >
          <template #date>{{ longDay(approval.given_on) }}</template>
          <template #from>{{ t(`quotes.view.from.${came(approval)}`) }}</template>
        </I18nT>
        <I18nT v-else keypath="quotes.view.approvedAlert" scope="global">
          <template #approvedBy
            ><b>{{ t("quotes.view.approvedBy", { by: approval.by }) }}</b></template
          >
          <template #date>{{ longDay(approval.given_on) }}</template>
          <template #how>{{ t(`quotes.view.given.${approval.given_as}`) }}</template>
          <template #staff>{{ approval.recorded_by }}</template>
        </I18nT>
        <template v-if="startedItems.length > 0">{{ " " + t("quotes.view.startedRight") }}</template>
      </div>
    </div>
    <div v-if="refusal" class="alert alert-secondary d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
      <I18nT
        :keypath="refusal.reason ? 'quotes.view.declinedAlertWhy' : 'quotes.view.declinedAlert'"
        tag="div"
        class="flex-grow-1 min-w-0"
        scope="global"
      >
        <template #declinedBy
          ><b>{{ t("quotes.view.declinedBy", { by: refusal.by }) }}</b></template
        >
        <template #date>{{ longDay(refusal.given_on) }}</template>
        <template #reason>{{ refusal.reason }}</template>
      </I18nT>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 order-2 order-xl-1">
        <QuoteSheet
          :quote="q"
          :business="q.sent_as.business"
          :customer="q.sent_as.customer"
          :show-rates="q.sent_as.show_rates"
          :billed="q.started ? { ...q.started.billed_from, first: q.started.made } : null"
          :fields="q.sent_as.fields"
          :customer-fields="q.sent_as.customer_fields"
          unstamped
        />
      </div>
      <div class="col-xl-4 order-1 order-xl-2 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-body">
            <div class="bc-label">{{ t("quotes.view.onceTotal") }}</div>
            <div class="bc-figure">{{ amount(q.total) }}</div>
            <p
              class="small text-body-secondary mt-1"
              :class="
                pending || (expired && (canSend || canWrite)) || (declined && canWrite) || signedCopy ? 'mb-3' : 'mb-0'
              "
            >
              {{ monthlyLine }}
            </p>
            <template v-if="pending">
              <div v-if="canSend || canApprove" class="d-grid gap-2">
                <button
                  v-if="canApprove"
                  type="button"
                  class="btn btn-primary d-inline-flex align-items-center gap-2"
                  @click="approvingOpen = true"
                >
                  <i class="bi bi-check2-circle" aria-hidden="true"></i>{{ t("quotes.view.approve") }}
                </button>
                <button
                  v-if="canSend"
                  type="button"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                  :disabled="reminding.busy.value"
                  @click="reminding.run()"
                >
                  <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("quotes.view.remind") }}
                </button>
                <RouterLink
                  v-if="canSend && canWrite"
                  :to="{ name: 'admin-quote-edit', params: { number: q.number } }"
                  role="button"
                  class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                >
                  <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("quotes.view.editResend") }}
                </RouterLink>
              </div>
              <p class="small text-body-secondary mb-0" :class="{ 'mt-2': canSend || canApprove }">{{ validLine }}</p>
              <template v-if="q.link || !canApprove">
                <hr />
                <div class="small text-body-secondary mb-1">{{ t("quotes.view.theLink") }}</div>
                <div class="bc-code" :class="{ 'text-body-secondary': !q.link }">
                  <span :class="{ 'user-select-all': q.link }">{{ shownLink.site }}<wbr />{{ shownLink.rest }}</span>
                  <button
                    v-if="canCopy"
                    type="button"
                    class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
                    :title="q.link ? t('quotes.view.copyLink') : linkAbout"
                    :aria-label="t('quotes.view.copyLink')"
                    :disabled="!q.link"
                    @click="copy"
                  >
                    <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
                    <span v-if="copied">{{ t("quotes.view.copied") }}</span>
                  </button>
                </div>
                <p class="small text-body-secondary mt-2 mb-0" data-test="link-about">
                  <i v-if="!q.link" class="bi bi-lock me-1" aria-hidden="true"></i>{{ linkAbout }}
                </p>
              </template>
            </template>
            <div v-else-if="expired && (canSend || canWrite)" class="d-grid gap-2">
              <button
                v-if="canSend"
                type="button"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
                @click="extending = true"
              >
                <i class="bi bi-send" aria-hidden="true"></i>{{ t("quotes.view.extend") }}
              </button>
              <RouterLink
                v-if="canWrite"
                :to="{ name: 'admin-quote-new', query: { from: q.number } }"
                role="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
              </RouterLink>
            </div>
            <div v-else-if="signedCopy || canRest" class="d-grid gap-2">
              <button
                v-if="canRest"
                type="button"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
                :disabled="resting.busy.value"
                data-test="invoice-rest"
                @click="resting.run()"
              >
                <i class="bi bi-receipt" aria-hidden="true"></i
                >{{ t(deposited ? "quotes.view.invoiceRest" : "quotes.view.invoiceOneTime") }}
              </button>
              <a
                v-if="signedCopy"
                :href="quotePDF(q.number)"
                target="_blank"
                rel="noopener"
                role="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                data-test="signed-copy"
              >
                <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("quotes.view.signedCopy") }}
              </a>
            </div>
            <div v-else-if="declined && canWrite" class="d-grid gap-2">
              <RouterLink
                :to="{ name: 'admin-quote-new', query: { from: q.number } }"
                role="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-copy" aria-hidden="true"></i>{{ t("quotes.copy") }}
              </RouterLink>
            </div>
          </div>
        </div>
        <div v-if="!decision" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.stands") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <QuoteStands :entries="q.stands" :status="q.status" :valid-until="q.valid_until" />
          </div>
        </div>
        <div v-else-if="approval" class="card" data-test="approval">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.approval") }}</h2>
              <p class="bc-sub">{{ online ? t("quotes.view.approvalSubSigned") : t("quotes.view.approvalSub") }}</p>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <template v-for="r in approvalRows" :key="r.label">
                <dt>{{ r.label }}</dt>
                <dd>
                  <span v-if="'mono' in r" class="font-monospace">{{ r.value }}</span><a
                    v-else-if="'href' in r"
                    :href="r.href"
                    class="text-break"
                    download
                    data-test="proof"
                    >{{ r.value }}</a
                  ><template v-else>{{ r.value }}</template>
                </dd>
              </template>
            </dl>
          </div>
        </div>
        <div v-else class="card" data-test="decline">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.decline") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <template v-for="r in declineRows" :key="r.label">
                <dt>{{ r.label }}</dt>
                <dd>{{ r.value }}</dd>
              </template>
            </dl>
          </div>
        </div>
        <div v-if="startedItems.length > 0" class="card" data-test="started">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.started") }}</h2>
            </div>
          </div>
          <div class="list-group list-group-flush">
            <RouterLink
              v-for="item in startedItems"
              :key="item.key"
              :to="item.to"
              class="list-group-item list-group-item-action d-flex align-items-center gap-3"
            >
              <span class="bc-org" aria-hidden="true"><i class="bi" :class="`bi-${item.icon}`"></i></span>
              <span class="flex-grow-1 min-w-0">
                <span class="d-block fw-semibold">{{ item.title }}</span>
                <span class="d-block small text-body-secondary">{{ item.sub }}</span>
              </span>
              <StatusBadge v-if="item.badge" :status="item.badge.status" :tone="item.badge.tone">{{
                item.badge.label
              }}</StatusBadge>
            </RouterLink>
          </div>
        </div>
        <div v-if="pending && whenApproved.length > 0" class="card" data-test="when-approved">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("quotes.view.whenApproved") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="list-unstyled d-grid gap-3 mb-0 small">
              <li v-for="w in whenApproved" :key="w.text" class="d-flex gap-2">
                <i class="bi flex-none mt-1 text-body-secondary" :class="`bi-${w.icon}`" aria-hidden="true"></i
                ><span>{{ w.text }}</span>
              </li>
            </ul>
          </div>
        </div>
        <StaffFieldsCard v-if="staffFields.length > 0" :fields="staffFields" />
      </div>
    </div>

    <QuoteApproveModal v-if="canApprove && pending" v-model:open="approvingOpen" :quote="q" @approved="approved" />
    <QuoteStartModal v-if="canMove" v-model:open="movingOpen" :quote="q" @moved="moved" />
    <QuoteSendModal
      v-if="canSend"
      v-model:open="extending"
      :number="q.number"
      extend
      :today="q.today"
      :load="() => getOutgoing(q!.number)"
      :send="(email) => sendQuote(q!.number, email)"
      @sent="extended"
    />
  </template>
</template>
