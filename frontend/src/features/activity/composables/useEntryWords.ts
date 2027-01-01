// SPDX-License-Identifier: Apache-2.0
import { useI18n } from "vue-i18n";
import { useRouter, type RouteLocationRaw } from "vue-router";

import { useDayList } from "@/composables/useDayList";
import { useLengthWords } from "@/composables/useLengthWords";
import type { Entry } from "@/features/activity/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { groupName } from "@/features/settings/composables/useDirectoryWords";
import { APPROVE } from "@/features/payments/composables/useTriesWords";
import { units, type Unit } from "@/features/subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { languageName } from "@/i18n/languages";
import { useAdminSessionStore } from "@/stores/adminSession";
import { SIGNAL_BLUE } from "@/utils/contrast";
import { writeDate } from "@/utils/dateFormats";
import { businessToday, calendarDay, clockTime, dayAndYear, monthName, timeOfDay, wallTime } from "@/utils/dates";
import { seconds } from "@/utils/durations";
import { money } from "@/utils/money";
import { upperFirst } from "@/utils/words";
import { namedZone } from "@/utils/zones";
import { inRow } from "@/utils/lists";

// A value an entry's change table shows: what changed, and what it was before and after. A secret is never shown, so
// for one the row says only that a new one was typed or that it was removed, across both columns.
export interface Change {
  what: string;
  before: string;
  after: string;
  secret?: string;
}

// Where in BillCycle something was done, as an entry opened beside the list says it: "Settings › Team", and the page,
// for a person who may open it.
export interface Where {
  label: string;
  to: RouteLocationRaw | null;
}

// The actions an Admin takes on Settings › Team.
const TEAM = new Set([
  "staff.added",
  "staff.role_changed",
  "staff.temporary_password_set",
  "staff.unlocked",
  "staff.turned_off",
  "staff.turned_on",
  "staff.reset_sent",
  "staff.two_step_reset",
]);

// What is done to time logged, which is on a project or on none.
const TIME = new Set(["time.logged", "time.changed", "time.removed"]);

// The settings sections of the payment providers' connections, which have no page of their own: each is changed on
// Settings › Payments, in its provider's section there.
const PROVIDERS = new Set(["stripe", "paypal"]);

// The colour of an entry's dot where entries are a timeline (a customer's Activity card, the home page's): green for
// one that adds, brings back or turns on, a payment recorded or made online, a subscription made, or the day's
// runs, as drawn; amber for one that
// takes away, turns off or calls off a send, money given back, a credit note issued, which gives some back, somebody
// seeing a customer's portal who is not the customer, a reminder after the due date, or a late fee added, as the
// invoice's History has it; blue for a sign-in, an invoice, a credit note or a statement sent, or an invoice scheduled
// to be, or a way into the portal sent to the contact; and red for an invoice voided, which cannot be undone, or a send
// that could not be made.
// Anything else has no colour.
const TONES: Record<string, string> = {
  "customers.added": "ok",
  "customers.restored": "ok",
  "customers.archived": "warn",
  "customers.statement_sent": "accent",
  "products.added": "ok",
  "projects.added": "ok",
  "projects.done": "ok",
  "subscriptions.made": "ok",
  "subscriptions.ran": "ok",
  "subscriptions.ended": "warn",
  "subscriptions.ran_now": "ok",
  "subscriptions.started_now": "ok",
  "subscriptions.paused": "warn",
  "subscriptions.resumed": "ok",
  "subscriptions.skipped": "warn",
  "subscriptions.end_set": "warn",
  "subscriptions.cancelled": "warn",
  "subscriptions.kept": "ok",
  "subscriptions.change_asked": "accent",
  "products.restored": "ok",
  "products.archived": "warn",
  "staff.added": "ok",
  "staff.turned_on": "ok",
  "staff.turned_off": "warn",
  "staff.signed_in": "accent",
  "staff.joined": "ok",
  "staff.no_group": "warn",
  "staff.two_step_set_up": "ok",
  "staff.two_step_reset": "warn",
  "quotes.draft_deleted": "warn",
  "quotes.sent": "accent",
  "quotes.sent_again": "accent",
  "quotes.extended": "accent",
  "quotes.approved_for": "ok",
  "quotes.approved": "ok",
  "quotes.declined": "warn",
  "invoices.draft_deleted": "warn",
  "invoices.sent": "accent",
  "invoices.sent_again": "accent",
  "invoices.voided": "danger",
  "invoices.scheduled": "accent",
  "invoices.unscheduled": "warn",
  "invoices.not_sent": "danger",
  "invoices.late_fee_added": "warn",
  "payments.recorded": "ok",
  "payments.paid_online": "ok",
  "payments.bank_started": "accent",
  "payments.cleared": "ok",
  "payments.returned": "danger",
  "payments.refunded": "warn",
  "payments.disputed": "danger",
  "payments.dispute_won": "ok",
  "payments.inquiry_closed": "ok",
  "payments.dispute_reversed": "ok",
  "payments.dispute_over": "danger",
  "payments.dispute_currency": "danger",
  "payments.method_saved": "ok",
  "payments.method_removed": "warn",
  "payments.autopay_on": "ok",
  "payments.autopay_moved": "accent",
  "payments.autopay_day": "accent",
  "payments.autopay_off": "warn",
  "payments.autopay_paused": "warn",
  "payments.code_sent": "accent",
  "payments.expiry_reminded": "warn",
  "payments.method_asked": "accent",
  "payments.credit_applied": "ok",
  "payments.kept_as_credit": "ok",
  "payments.autopay_declined": "danger",
  "payments.autopay_gave_up": "danger",
  "payments.autopay_asked": "accent",
  "credit_notes.issued": "warn",
  "credit_notes.sent": "accent",
  "credit_notes.refunded": "warn",
  "credit_notes.voided": "danger",
  "credit_notes.given_back": "warn",
  "portal.invited": "accent",
  "portal.link_sent": "accent",
  "portal.autopay_link_sent": "accent",
  "portal.viewed": "warn",
  "portal.links_revoked": "danger",
};

// The payments' actions about an invoice rather than a payment, whose number is the invoice's.
const ABOUT_INVOICES = new Set([
  "payments.credit_applied",
  "payments.autopay_declined",
  "payments.autopay_gave_up",
  "payments.autopay_asked",
]);

// entryTone is the colour of an entry's dot, by its action; a reminder's is amber once the invoice was overdue, as on
// the invoice's History card, and a lost dispute reversed is amber while its money is left to record by hand, as on the
// payment's trail.
export function entryTone(e: { action: string; details: Record<string, unknown> }): string {
  if (e.action === "invoices.reminded") {
    return e.details.step === "after" ? "warn" : "";
  }
  // Two-step sign-in turned on for all staff is blue, as drawn, as a sign-in is; turned off, amber.
  const turned = twoStepTurned(e);
  if (turned !== null) {
    return turned ? "accent" : "warn";
  }
  if (e.action === "payments.dispute_reversed" && e.details.settled === false) {
    return "warn";
  }
  return TONES[e.action] ?? "";
}

// What an entry's details hold is whatever its action recorded, so each is read for the type it should be, and taken
// as missing when it is not.
const text = (v: unknown): string => (typeof v === "string" ? v : "");
// isDay is whether text is a day as the server writes one: "2026-12-01".
const isDay = (s: string): boolean => /^\d{4}-\d{2}-\d{2}$/.test(s);
// The detail that keeps the day an action on a subscription names in its words.
const SUBSCRIPTION_DAYS: Record<string, string> = {
  "subscriptions.paused": "until",
  "subscriptions.skipped": "skipped",
  "subscriptions.end_set": "ends_on",
  "subscriptions.cancelled": "ends_on",
  "subscriptions.start_moved": "starts_on",
};
const count = (v: unknown): number => (typeof v === "number" && Number.isInteger(v) && v > 0 ? v : 0);
const strings = (v: unknown): string[] => (Array.isArray(v) ? v.filter((x) => typeof x === "string") : []);
const whole = (v: unknown): v is number => typeof v === "number" && Number.isInteger(v) && v >= 0;
const objects = (v: unknown): Record<string, unknown>[] =>
  Array.isArray(v)
    ? v.filter((x): x is Record<string, unknown> => typeof x === "object" && x !== null && !Array.isArray(x))
    : [];
const object = (v: unknown): Record<string, unknown> | null =>
  typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : null;

// twoStepTurned is whether a change to the settings turned two-step sign-in on (true) or off (false), and nothing else
// with it; null for any other entry.
function twoStepTurned(e: { action: string; details: Record<string, unknown> }): boolean | null {
  const [only, ...more] = objects(e.details.changes);
  if (
    e.action !== "settings.changed" ||
    !only ||
    more.length > 0 ||
    text(only.setting) !== "two_step" ||
    typeof only.after !== "boolean" ||
    strings(e.details.cleared).length > 0
  ) {
    return null;
  }
  return only.after;
}

// useEntryWords says what Activity shows of an entry, from what its action recorded: what was done, written to follow
// the name of whoever did it ("changed the time zone and date format"); the quiet line under it; the area it is in;
// where it leads; and, for an entry opened beside the list, where it was done, where from, and each value before and
// after. The page and its CSV say an entry in the same words.
//
// An action with no words of its own yet is said by its name ("did invoices.sent"), and a setting, a field or a role
// with none by theirs, rather than as a key, so that the trail never loses an entry for want of its words.
export function useEntryWords() {
  const { t, te, locale } = useI18n();
  const router = useRouter();
  const session = useAdminSessionStore();
  const tax = useTaxWords();
  const customer = useCustomerWords();
  const payment = usePaymentWords();
  const subscription = useSubscriptionWords();

  const known = (key: string, otherwise: string): string => (te(key) ? t(key) : otherwise);
  const and = (words: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(words);
  const role = (v: unknown): string => known(`roles.${text(v)}`, text(v));
  const setting = (name: string): string => known(`activity.settings.${name}`, name);
  const section = (name: string): string => known(`settings.${name}`, name);
  // A tax rate as the API writes it ("6.5"), as a percentage: "6.5%".
  const rate = (v: unknown): string => (text(v) ? tax.percent(text(v)) : "");
  // An invoice's total as the entry recorded it, in its currency, and what it was before, for a change that changed
  // it; null when the entry recorded no total it can say.
  const totals = (e: Entry): { total: string; before: string } | null => {
    const d = e.details;
    const currency = text(d.currency);
    if (!Number.isInteger(d.total) || !/^[A-Z]{3}$/.test(currency)) {
      return null;
    }
    const say = (n: unknown): string => money(n as number, currency, locale.value);
    return { total: say(d.total), before: Number.isInteger(d.total_before) ? say(d.total_before) : "" };
  };
  // What a quote came to as the entry recorded it, once and, when it bills every month, then each month, in its
  // currency, and what it came to before a change that changed either; null when the entry recorded no sums it can say.
  const quoteSums = (e: Entry): { total: string; before: string } | null => {
    const d = e.details;
    const currency = text(d.currency);
    if (!whole(d.total) || !whole(d.monthly) || !/^[A-Z]{3}$/.test(currency)) {
      return null;
    }
    const say = (once: number, monthly: number): string => {
      const sums = { once: money(once, currency, locale.value), monthly: money(monthly, currency, locale.value) };
      return monthly > 0 ? t("activity.detail.quoteMonthly", sums) : t("activity.detail.quoteOnce", sums);
    };
    const before = whole(d.total_before) && whole(d.monthly_before) ? say(d.total_before, d.monthly_before) : "";
    return { total: say(d.total, d.monthly), before };
  };
  // A product's price before and after a change, in its currency, or null when the change left the price alone.
  const prices = (e: Entry): { before: string; after: string } | null => {
    const d = e.details;
    if (!whole(d.price_before) || !whole(d.price_after) || !/^[A-Z]{3}$/.test(text(d.currency))) {
      return null;
    }
    return {
      before: money(d.price_before, text(d.currency), locale.value),
      after: money(d.price_after, text(d.currency), locale.value),
    };
  };

  // keypath is the words for the entry's action, which is an area's name and a verb ("staff.signed_in"). The first
  // Admin, whom setup makes, has words of its own: they added themselves. So does a payment staff charged to the
  // customer's saved card or bank account, with their agreement, however it then went.
  function keypath(e: Entry): string {
    if (e.action === "staff.added" && e.details.via === "setup") {
      return "activity.entries.setup";
    }
    // A directory account that had no role, for being in none of the groups, is given one rather than changed.
    if (e.action === "staff.role_from_groups" && !text(e.details.before)) {
      return "activity.entries.staff.role_from_groupsNone";
    }
    if (e.action === "staff.two_step_set_up" && e.details.new_phone === true) {
      return "activity.entries.staff.two_step_set_upNewPhone";
    }
    // Two-step sign-in turned on or off, with nothing else in the same save, is said as drawn: for all staff.
    const turned = twoStepTurned(e);
    if (turned !== null) {
      return turned ? "activity.entries.settings.changedTwoStepOn" : "activity.entries.settings.changedTwoStepOff";
    }
    if ((e.action === "payments.paid_online" || e.action === "payments.bank_started") && e.details.charged === true) {
      return "activity.entries.payments.charged";
    }
    if (e.action === "subscriptions.ran" && !isDay(text(e.details.on))) {
      return "activity.entries.subscriptions.ranUndated";
    }
    // Autopay pauses the customer's autopay, and their subscription when Settings says to, after its last try at an
    // invoice is declined: each names the invoice.
    if (e.action === "payments.autopay_paused" && e.details.declined === true) {
      return "activity.entries.payments.autopay_paused_declined";
    }
    if (e.action === "subscriptions.paused" && text(e.details.autopay)) {
      return "activity.entries.subscriptions.pausedByAutopay";
    }
    // Autopay's try at a PayPal account PayPal declined, not a bank, and asking for that account to be updated, or for
    // another bank account, are named as the emails name them; and asking the customer to pay an invoice whose payment
    // the bank, or PayPal, wanted them to approve, as the email asks it.
    if (e.action === "payments.autopay_declined" && e.details.method === "paypal") {
      return "activity.entries.payments.autopay_declinedPayPal";
    }
    if (e.action === "payments.autopay_asked" && e.details.code === APPROVE) {
      return "activity.entries.payments.autopay_askedToPay";
    }
    if (e.action === "payments.autopay_asked" && e.details.method === "paypal") {
      return "activity.entries.payments.autopay_askedPayPal";
    }
    if (e.action === "payments.autopay_asked" && e.details.method === "bank_account") {
      return "activity.entries.payments.autopay_askedBank";
    }
    // Autopay turned on with a PayPal account says so, as drawn, and the quiet line gives the account's address.
    if (e.action === "payments.autopay_on" && e.details.method === "paypal") {
      return "activity.entries.payments.autopay_on_paypal";
    }
    // Time on no project says so.
    if (TIME.has(e.action) && !e.project && !text(e.details.name)) {
      return `activity.entries.${e.action}None`;
    }
    // A way in sent to one of a customer's people other than its contact names them.
    if ((e.action === "portal.invited" || e.action === "portal.link_sent") && text(e.details.person)) {
      return `activity.entries.${e.action}Person`;
    }
    // An export for the accountant is named by its period, which its file's name only repeats.
    if (e.action === "data.exported" && e.details.kind === "accountant") {
      return "activity.entries.data.exportedPeriod";
    }
    // A place taxed outside the United States is named with its taxes, a state by its sales tax alone.
    const abroad = e.action.startsWith("taxes.region_") && text(e.details.country) ? "Place" : "";
    const key = `activity.entries.${e.action}`;
    if (abroad && te(`${key}${abroad}`)) {
      return `${key}${abroad}`;
    }
    return /^[a-z_]+\.[a-z_]+$/.test(e.action) && te(key) ? key : "activity.entries.other";
  }

  // fields are what a change to a customer, to somebody's own profile, to a place listed for tax, to a product or to a
  // project changed: "name, address, and terms".
  function fields(e: Entry): string {
    if (e.action === "staff.profile_changed") {
      return and(objects(e.details.changes).map((c) => known(`activity.profile.${text(c.field)}`, text(c.field))));
    }
    if (e.action === "taxes.region_changed") {
      return and(strings(e.details.fields).map((f) => known(`activity.taxFields.${f}`, f)));
    }
    if (e.action === "products.changed") {
      return and(strings(e.details.fields).map((f) => known(`activity.productFields.${f}`, f)));
    }
    if (e.action === "projects.changed") {
      return and(strings(e.details.fields).map((f) => known(`activity.projectFields.${f}`, f)));
    }
    if (e.action === "customers.person_changed") {
      return and(strings(e.details.fields).map((f) => known(`people.fields.${f}`, f)));
    }
    return and(strings(e.details.fields).map((f) => known(`customers.fields.${f}`, f)));
  }

  // settings are the settings a change changed, three at most by name, and past that two and how many more: "business
  // name, time zone, and 3 more settings".
  function settings(e: Entry): string {
    const named = objects(e.details.changes).map((c) => setting(text(c.setting)));
    return and(named.length > 3 ? [...named.slice(0, 2), t("activity.moreSettings", named.length - 2)] : named);
  }

  // what is what was done, after the name of whoever did it. A customer, a product or a project is named as it is now,
  // which is how the page it leads to names it; a member of staff as they were. Before and after are a role, or for
  // taxes a rate. A raised count names the kind of document it numbers, and the number it was raised to as it was
  // written.
  function what(e: Entry): string {
    const taxes = e.action.startsWith("taxes.");
    return t(keypath(e), {
      name: text(e.details.name),
      customer: e.customer?.name || text(e.details.name) || text(e.details.customer),
      product: e.product?.name || text(e.details.name),
      project: e.project?.name || text(e.details.name),
      subscription: e.subscription?.name || text(e.details.name),
      fields: fields(e),
      person: text(e.details.person),
      settings: settings(e),
      before: taxes ? rate(e.details.before) : role(e.details.before),
      after: taxes ? rate(e.details.after) : role(e.details.after),
      state: tax.listed(text(e.details.country) || "US", text(e.details.region)),
      taxes: tax.charged(objects(e.details.taxes).map((x) => ({ name: text(x.name), rate: text(x.rate) }))),
      rate: rate(e.details.rate),
      kind: known(`activity.numberKinds.${text(e.details.kind)}`, text(e.details.kind)),
      // The invoice autopay paused a customer's autopay or a subscription over is kept apart from a payment's number.
      number: text(e.details.number) || text(e.details.invoice) || text(e.details.autopay),
      // The invoice an entry about a credit note names beside it.
      invoice: text(e.details.invoice),
      month: isDay(text(e.details.on)) ? monthName(text(e.details.on)) : "",
      day: subscriptionDay(e),
      // An email template's email, as the list names it, and the language of the version changed.
      template: known(`emailTemplates.kinds.${text(e.details.template)}.name`, text(e.details.template)),
      language: languageName(text(e.details.language)),
      hours: hours(e.details.minutes),
      // An import's file, by the name it was uploaded with, what it brought, and the day an undone import came.
      file: text(e.details.file),
      brought: brought(e),
      importedOn: isDay(text(e.details.on)) ? dayAndYear(text(e.details.on)) : "",
      // The first and last days of an export's period for the accountant.
      from: isDay(text(e.details.from)) ? calendarDay(text(e.details.from)) : "",
      until: isDay(text(e.details.until)) ? calendarDay(text(e.details.until)) : "",
      action: e.action,
    });
  }

  // brought is what an import brought, as its Done says it: the first two kinds by their counts, then the rest in
  // words, "8 customers, 18 invoices and the rest"; or every kind, when there are two at most.
  function brought(e: Entry): string {
    const counts = objects(e.details.brought).map((b) => {
      const kind = text(b.kind);
      const n = typeof b.count === "number" ? b.count : 0;
      return te(`activity.brought.${kind}`) ? t(`activity.brought.${kind}`, n) : `${n} ${kind}`;
    });
    return counts.length > 2 ? t("activity.brought.rest", { counts: inRow(counts.slice(0, 2)) }) : and(counts);
  }

  // hours is how long time logged was, in hours to the minute: "3 hours", "1.5 hours", "1 hour".
  function hours(minutes: unknown): string {
    const n = count(minutes);
    const said = new Intl.NumberFormat(locale.value, { maximumFractionDigits: 2 }).format(n / 60);
    return t("activity.hours", { n: said }, n === 60 ? 1 : 2);
  }

  // subscriptionDay is the day an action on a subscription names: the day a pause lasts until, the run skipped, the
  // last day an end set for later lets it run on, or the run a quote's start was moved to; "" for any other action.
  function subscriptionDay(e: Entry): string {
    const field = SUBSCRIPTION_DAYS[e.action];
    const kept = field ? text(e.details[field]) : "";
    return isDay(kept) ? calendarDay(kept) : "";
  }

  // detail is the quiet line under what was done: what else the action recorded that a reader would ask about, such
  // as whom a link went to, or "" when there is nothing more to say.
  function detail(e: Entry): string {
    const d = e.details;
    const parts: string[] = [];
    const signedOut = (n: number): void => {
      if (n > 0) {
        parts.push(t("activity.detail.signedOut", n));
      }
    };
    switch (e.action) {
      case "staff.signed_in":
        if (d.temporary === true) {
          parts.push(t("activity.detail.temporary"));
        }
        if (d.two_step === "backup_code" && whole(d.backup_codes_left)) {
          parts.push(t("activity.detail.backupCode", d.backup_codes_left));
        }
        break;
      case "staff.locked":
        if (text(d.until)) {
          parts.push(t("activity.detail.until", { time: timeOfDay(text(d.until)) }));
        }
        break;
      case "staff.password_reset":
        if (text(d.sent_by)) {
          parts.push(t("activity.detail.sentBy", { name: text(d.sent_by) }));
        }
        signedOut(count(d.signed_out));
        break;
      case "staff.password_changed":
      case "staff.temporary_password_set":
      case "staff.two_step_reset":
        signedOut(count(d.signed_out));
        break;
      case "staff.signed_out_elsewhere":
      case "portal.signed_out_elsewhere":
        signedOut(count(d.sessions));
        break;
      case "staff.reset_sent":
      case "portal.invited":
      case "portal.link_sent":
      case "portal.autopay_link_sent":
        if (text(d.to)) {
          parts.push(t("activity.detail.to", { to: text(d.to) }));
        }
        break;
      case "data.import_undone":
        // The counts that moved since the import stay where they are, so that no number given since is given again.
        if (strings(d.kept).length > 0) {
          parts.push(
            t("activity.detail.countsKept", {
              kinds: upperFirst(and(strings(d.kept).map((k) => known(`activity.numberKinds.${k}`, k)))),
            }),
          );
        }
        break;
      case "portal.viewed":
        if (text(d.person)) {
          parts.push(t("activity.detail.seenAs", { name: text(d.person) }));
        }
        break;
      case "portal.links_revoked":
        parts.push(t("activity.detail.linksRevoked", count(d.count)));
        if (text(d.reason)) {
          parts.push(t("activity.detail.why", { why: text(d.reason) }));
        }
        break;
      case "customers.person_added":
      case "customers.person_changed":
      case "customers.person_removed":
        if (te(`people.can.${text(d.role)}.title`)) {
          parts.push(t(`people.can.${text(d.role)}.title`));
        }
        break;
      case "staff.added":
      case "staff.joined":
        if (text(d.role)) {
          parts.push(t("activity.detail.role", { role: role(d.role) }));
        }
        if (text(d.group)) {
          parts.push(t("activity.detail.group", { group: groupName(text(d.group)) }));
        }
        break;
      case "staff.role_from_groups":
        if (text(d.group)) {
          parts.push(t("activity.detail.group", { group: groupName(text(d.group)) }));
        }
        break;
      case "settings.changed":
        if (text(d.section)) {
          parts.push(t("activity.detail.section", { section: section(text(d.section)) }));
        }
        break;
      case "mail.tested":
        if (d.sent === true) {
          parts.push(t("activity.detail.sent", { to: text(d.to) }));
        } else if (d.sent === false) {
          parts.push(t("activity.detail.notSent", { problem: text(d.problem) }));
        }
        break;
      case "customers.note_added":
      case "customers.note_pinned":
      case "customers.note_unpinned":
        if (text(d.note)) {
          parts.push(t("activity.detail.note", { note: text(d.note) }));
        }
        break;
      // A statement sent: the days it covers, and to whom.
      case "customers.statement_sent":
        if (isDay(text(d.from)) && isDay(text(d.until))) {
          parts.push(
            t("activity.detail.statementDays", { from: calendarDay(text(d.from)), until: calendarDay(text(d.until)) }),
          );
        }
        if (strings(d.to).length > 0) {
          parts.push(t("activity.detail.to", { to: and(strings(d.to)) }));
        }
        break;
      case "taxes.region_rate_changed":
        if (/^\d{4}-\d{2}-\d{2}$/.test(text(d.from))) {
          parts.push(t("activity.detail.startsOn", { date: calendarDay(text(d.from)) }));
        }
        break;
      // Somebody else's time names whose it is, and time a timer logged says so.
      case "time.logged":
      case "time.changed":
      case "time.removed":
        if (text(d.person)) {
          parts.push(t("activity.detail.timeFor", { name: text(d.person) }));
        }
        if (d.timer === true) {
          parts.push(t("activity.detail.fromTimer"));
        }
        break;
      case "products.changed": {
        const price = prices(e);
        if (price) {
          parts.push(t("activity.detail.price", price));
        }
        break;
      }
      // A quote its customer approved themselves says only the name they typed to sign it, as the drawing has it; one
      // they declined, why, when they said. An answer given by the link staff copied, which was emailed to nobody, says
      // so.
      case "quotes.approved":
      case "quotes.declined":
        if (text(d.typed)) {
          parts.push(t("activity.detail.typedName", { name: text(d.typed) }));
        }
        if (text(d.reason)) {
          parts.push(t("activity.detail.why", { why: text(d.reason) }));
        }
        if (d.staff_link === true) {
          parts.push(t("activity.detail.staffLink"));
        }
        break;
      // What a quote is for, and what it comes to once and every month, or what it came to before the change, or the
      // send that changed it, and after.
      case "quotes.draft_made":
      case "quotes.draft_changed":
      case "quotes.draft_deleted":
      case "quotes.sent":
      case "quotes.sent_again":
      case "quotes.extended":
      case "quotes.approved_for": {
        // Who said yes, how and on which day, for a quote approved for its customer.
        const how = text(d.how);
        if (text(d.by) && te(`activity.detail.given.${how}`) && isDay(text(d.on))) {
          parts.push(
            t("activity.detail.approvedBy", {
              by: text(d.by),
              how: t(`activity.detail.given.${how}`),
              day: calendarDay(text(d.on)),
            }),
          );
        }
        if (text(d.title)) {
          parts.push(t("activity.detail.title", { title: text(d.title) }));
        }
        const sums = quoteSums(e);
        if (sums?.before) {
          parts.push(t("activity.detail.totalChanged", { before: sums.before, after: sums.total }));
        } else if (sums) {
          parts.push(sums.total);
        }
        break;
      }
      // What the invoice is for, and what it comes to, or what it came to before the change and after; once sent, to
      // whom, and who scheduled it when BillCycle sent it later; once voided, why. One a subscription's run made says
      // which subscription, by its name then.
      case "invoices.draft_made":
      case "invoices.draft_changed":
      case "invoices.draft_deleted":
      case "invoices.sent":
      case "invoices.voided": {
        if (text(d.subscription)) {
          parts.push(t("activity.detail.fromSubscription", { name: text(d.subscription) }));
        }
        if (text(d.quote)) {
          parts.push(t("activity.detail.fromQuote", { number: text(d.quote) }));
        }
        // A run's invoice is titled by its subscription, which the line before names already.
        if (text(d.title) && text(d.title) !== text(d.subscription)) {
          parts.push(t("activity.detail.title", { title: text(d.title) }));
        }
        const sums = totals(e);
        if (sums?.before) {
          parts.push(t("activity.detail.totalChanged", { before: sums.before, after: sums.total }));
        } else if (sums) {
          parts.push(sums.total);
        }
        if (strings(d.to).length > 0) {
          parts.push(t("activity.detail.to", { to: and(strings(d.to)) }));
        }
        if (text(d.scheduled_by)) {
          parts.push(t("activity.detail.scheduledBy", { name: text(d.scheduled_by) }));
        }
        if (text(d.reason)) {
          parts.push(t("activity.detail.why", { why: text(d.reason) }));
        }
        break;
      }
      // A send later: what the invoice is for and what it comes to; the day and time it goes, or was to go; to whom,
      // and why it could not be made.
      case "invoices.scheduled":
      case "invoices.unscheduled":
      case "invoices.not_sent": {
        if (text(d.title)) {
          parts.push(t("activity.detail.title", { title: text(d.title) }));
        }
        const sums = totals(e);
        if (sums) {
          parts.push(sums.total);
        }
        if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(text(d.at))) {
          const key = e.action === "invoices.scheduled" ? "activity.detail.sends" : "activity.detail.wasToSend";
          parts.push(t(key, { when: wallTime(text(d.at)) }));
        }
        if (strings(d.to).length > 0) {
          parts.push(t("activity.detail.to", { to: and(strings(d.to)) }));
        }
        if (text(d.problem)) {
          parts.push(t("activity.detail.why", { why: text(d.problem) }));
        }
        break;
      }
      case "invoices.sent_again":
        if (strings(d.to).length > 0) {
          parts.push(t("activity.detail.to", { to: and(strings(d.to)) }));
        }
        break;
      // A reminder: when it went, as Settings › Late fees sets the days, or on the due date itself, as only one sent by
      // hand can; what the invoice is for, and what it comes to; and to whom.
      case "invoices.reminded": {
        const n = count(d.days);
        if (n || (d.days === 0 && d.step !== "after")) {
          parts.push(t(d.step === "after" ? "activity.detail.daysAfter" : "activity.detail.daysBefore", n));
        }
        if (text(d.title)) {
          parts.push(t("activity.detail.title", { title: text(d.title) }));
        }
        const sums = totals(e);
        if (sums) {
          parts.push(sums.total);
        }
        if (strings(d.to).length > 0) {
          parts.push(t("activity.detail.to", { to: and(strings(d.to)) }));
        }
        break;
      }
      // A late fee added or taken off: the fee, as the invoice's line prints it, before any tax on it.
      case "invoices.late_fee_added":
      case "invoices.late_fee_removed":
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(money(d.amount, text(d.currency), locale.value));
        }
        break;
      // Which address's link the customer opened the invoice by, or had a fresh one sent to. Someone known only by that
      // address is already named by it, so it is not said twice.
      case "invoices.viewed":
        if (text(d.email) && text(d.email) !== e.actor_name) {
          parts.push(t("activity.detail.byLink", { email: text(d.email) }));
        }
        break;
      case "invoices.link_renewed":
        if (text(d.email)) {
          parts.push(t("activity.detail.sent", { to: text(d.email) }));
        }
        break;
      // What a payment came to and how it came, by its card or its bank for one paid online, and the invoices it paid, a
      // bank payment started or cleared towards, or one the bank returned was for, with the bank's reason; and what a
      // disputed one came to, and the card it was paid with, as does one whose dispute was won, or whose inquiry closed.
      case "payments.recorded":
      case "payments.paid_online":
      case "payments.bank_started":
      case "payments.cleared":
      case "payments.returned":
      case "payments.disputed":
      case "payments.dispute_won":
      case "payments.inquiry_closed": {
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(
            t("activity.detail.paidBy", {
              amount: money(d.amount, text(d.currency), locale.value),
              how: payment.how({
                method: text(d.method),
                reference: text(d.reference),
                card: text(d.card),
                bank: text(d.bank),
                last4: text(d.last4),
              }),
            }),
          );
        }
        const paid = objects(d.invoices)
          .map((i) => text(i.number))
          .filter(Boolean);
        if (paid.length > 0) {
          parts.push(t("activity.detail.towards", { invoices: and(paid) }));
        }
        // What the invoices did not take, kept as account credit: staff say so as they record a payment, or mark it to
        // give back, and one paid online, or a bank payment that cleared, keeps what an invoice paid meanwhile could no
        // longer take.
        const kept = e.action === "payments.recorded" ? d.credit : d.unapplied;
        const credited = ["payments.recorded", "payments.paid_online", "payments.cleared"].includes(e.action);
        if (credited && whole(kept) && Number(kept) > 0 && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(t("activity.detail.keptAsCredit", { amount: money(kept, text(d.currency), locale.value) }));
        }
        const back = d.give_back;
        if (
          e.action === "payments.recorded" &&
          whole(back) &&
          Number(back) > 0 &&
          /^[A-Z]{3}$/.test(text(d.currency))
        ) {
          parts.push(t("activity.detail.markedToGiveBack", { amount: money(back, text(d.currency), locale.value) }));
        }
        if (e.action === "payments.returned" && text(d.reason)) {
          parts.push(t("activity.detail.why", { why: text(d.reason) }));
        }
        break;
      }
      // A lost dispute reversed: the money that came back, the invoices it paid again and what of it is account credit
      // again, or that it is to record by hand, its invoices having changed since.
      case "payments.dispute_reversed": {
        if (!/^[A-Z]{3}$/.test(text(d.currency))) {
          break;
        }
        if (whole(d.amount)) {
          parts.push(t("activity.detail.cameBack", { amount: money(d.amount, text(d.currency), locale.value) }));
        }
        const again = objects(d.invoices)
          .map((i) => text(i.number))
          .filter(Boolean);
        if (again.length > 0) {
          parts.push(t("activity.detail.towards", { invoices: and(again) }));
        }
        if (whole(d.unapplied) && Number(d.unapplied) > 0) {
          parts.push(t("activity.detail.keptAsCredit", { amount: money(d.unapplied, text(d.currency), locale.value) }));
        }
        if (d.settled === false) {
          parts.push(t("activity.detail.byHand"));
        }
        break;
      }
      // A dispute lost for more than was left of the payment, with what was recorded lost, all that was left, and
      // that the provider, who told of it, usually gives back what was refunded before, which staff check there; and
      // one lost in another currency than the payment's, for how much, in its own.
      case "payments.dispute_over":
        if (whole(d.left) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(t("activity.detail.recordedLost", { amount: money(d.left, text(d.currency), locale.value) }));
        }
        if (e.actor_name) {
          parts.push(t("activity.detail.checkDispute", { provider: e.actor_name }));
        }
        break;
      case "payments.dispute_currency":
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(t("activity.detail.inCurrency", { amount: money(d.amount, text(d.currency), locale.value) }));
        }
        break;
      // What went back of a payment, the invoices it came off, and why: what staff wrote, or the reason it was given.
      case "payments.refunded": {
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(money(d.amount, text(d.currency), locale.value));
        }
        const off = objects(d.invoices)
          .map((i) => text(i.number))
          .filter(Boolean);
        if (off.length > 0) {
          parts.push(t("activity.detail.from", { invoices: and(off) }));
        }
        const why = text(d.note) || known(`payments.refund.reasons.${text(d.reason)}`, "");
        if (why) {
          parts.push(t("activity.detail.why", { why }));
        }
        break;
      }
      // A saved card or bank account, and the one it took the place of, or that took its place; and the one autopay
      // charges, or charged until it went.
      case "payments.method_saved":
      case "payments.method_removed":
      case "payments.autopay_on":
      case "payments.autopay_moved":
      case "payments.autopay_day":
      case "payments.autopay_paused": {
        const way = (w: Record<string, unknown>): string =>
          payment.how({
            method: text(w.method),
            reference: "",
            card: text(w.card),
            bank: text(w.bank),
            last4: text(w.last4),
          });
        // Autopay turned on with a support code says who read it back, as the drawing has it, in place of the method.
        if (e.action === "payments.autopay_on" && text(d.how) === "support_code") {
          parts.push(t("activity.detail.byCode", { who: text(d.read_by) }));
          break;
        }
        if (e.action === "payments.autopay_on" && text(d.method) === "paypal" && text(d.email)) {
          parts.push(text(d.email));
          break;
        }
        parts.push(way(d));
        const replaces = object(d.replaces);
        const replacedBy = object(d.replaced_by);
        if (replaces) {
          parts.push(t("activity.detail.inPlaceOf", { how: way(replaces) }));
        } else if (replacedBy) {
          parts.push(t("activity.detail.replacedBy", { how: way(replacedBy) }));
        }
        break;
      }
      // A support code sent for autopay, and a payment method asked for: the account owner's address it went to.
      case "payments.code_sent":
      case "payments.method_asked":
        if (text(d.to)) {
          parts.push(t("activity.detail.sent", { to: text(d.to) }));
        }
        break;
      // A saved card about to run out, which its customer's contact was reminded of: the card, and where it went.
      case "payments.expiry_reminded":
        parts.push(
          payment.how({ method: text(d.method), reference: "", card: text(d.card), bank: "", last4: text(d.last4) }),
        );
        if (text(d.to)) {
          parts.push(t("activity.detail.sent", { to: text(d.to) }));
        }
        break;
      // Autopay turned off: the method it charged until then, as the agreement named it.
      case "payments.autopay_off":
        if (text(d.method_name)) {
          parts.push(text(d.method_name));
        }
        break;
      // Money marked to give back kept as account credit after all: how much.
      case "payments.kept_as_credit":
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(money(d.amount, text(d.currency), locale.value));
        }
        break;
      // Account credit applied to an invoice: how much, the payments and credit notes it came from, what of the
      // customer's credit is left, and whether it came off as the invoice was sent or as a credit note was issued.
      case "payments.credit_applied": {
        const currency = text(d.currency);
        if (!/^[A-Z]{3}$/.test(currency)) {
          break;
        }
        if (whole(d.amount)) {
          parts.push(money(d.amount, currency, locale.value));
        }
        const from = objects(d.from)
          .map((p) => text(p.number))
          .filter(Boolean);
        if (from.length > 0) {
          parts.push(t("activity.detail.from", { invoices: and(from) }));
        }
        if (whole(d.left)) {
          parts.push(t("activity.detail.creditLeft", { amount: money(d.left, currency, locale.value) }));
        }
        if (d.how === "sent") {
          parts.push(t("activity.detail.atSend"));
        }
        if (d.how === "issued") {
          parts.push(t("activity.detail.atIssue"));
        }
        break;
      }
      // A credit note issued: what it credits, its tax in, as drawn; refunded, what went back; voided, what voiding
      // took back; and given back its share of an invoice voided, how much.
      case "credit_notes.issued":
      case "credit_notes.refunded":
      case "credit_notes.voided":
      case "credit_notes.given_back":
        if (whole(d.amount) && /^[A-Z]{3}$/.test(text(d.currency))) {
          parts.push(money(d.amount, text(d.currency), locale.value));
        }
        break;
      // A project started from a quote names it.
      case "projects.added":
        if (text(d.quote)) {
          parts.push(t("activity.detail.fromQuote", { number: text(d.quote) }));
        }
        break;
      // What each invoice of a subscription bills and how often, and what it billed before, for a change that changed
      // it: "Was $900.00, now $950.00 a month".
      case "subscriptions.made":
      case "subscriptions.changed": {
        if (text(d.quote)) {
          parts.push(t("activity.detail.fromQuote", { number: text(d.quote) }));
        }
        const currency = text(d.currency);
        const unit = text(d.every_unit) as Unit;
        if (!whole(d.amount) || !/^[A-Z]{3}$/.test(currency) || !whole(d.every_count) || !units.includes(unit)) {
          break;
        }
        const now = subscription.amountPer(d.amount, currency, {
          every_count: d.every_count,
          every_unit: unit,
          on_day: 0,
        });
        parts.push(
          whole(d.amount_before)
            ? t("activity.detail.price", { before: money(d.amount_before, currency, locale.value), after: now })
            : now,
        );
        break;
      }
      // A run made by hand: the day it was due on. A pause over and a run skipped: the run that comes next; and for a
      // run skipped, why, as the one who skipped it said, and whether the customer was told.
      case "subscriptions.ran_now":
        if (isDay(text(d.run_on))) {
          parts.push(t("activity.detail.runOf", { day: calendarDay(text(d.run_on)) }));
        }
        break;
      case "subscriptions.resumed":
      case "subscriptions.skipped":
        if (isDay(text(d.next_run_on))) {
          parts.push(t("activity.detail.nextRun", { day: calendarDay(text(d.next_run_on)) }));
        }
        if (text(d.why)) {
          parts.push(t("activity.detail.note", { note: text(d.why) }));
        }
        if (d.told === true) {
          parts.push(t("activity.detail.customerTold"));
        }
        break;
      // A quote's start moved: the run it was to start with.
      case "subscriptions.start_moved":
        if (isDay(text(d.from))) {
          parts.push(t("activity.detail.startWas", { day: calendarDay(text(d.from)) }));
        }
        break;
      // A customer's cancellation: the reason they gave. Keeping it going: the run it makes next, and how the customer
      // asked, when staff kept it. A change asked for: its kind, what more they said, and the day it would start from.
      case "subscriptions.cancelled":
        if (text(d.reason)) {
          parts.push(t("activity.detail.note", { note: text(d.reason) }));
        }
        break;
      case "subscriptions.kept":
        if (isDay(text(d.next_run_on))) {
          parts.push(t("activity.detail.nextRun", { day: calendarDay(text(d.next_run_on)) }));
        }
        if (text(d.how)) {
          parts.push(t("activity.detail.note", { note: text(d.how) }));
        }
        break;
      case "subscriptions.change_asked":
        if (te(`subscriptions.changeKinds.${text(d.what)}`)) {
          parts.push(t(`subscriptions.changeKinds.${text(d.what)}`));
        }
        if (isDay(text(d.from))) {
          parts.push(t("activity.detail.changeFrom", { day: calendarDay(text(d.from)) }));
        }
        if (text(d.more)) {
          parts.push(t("activity.detail.note", { note: text(d.more) }));
        }
        break;
      // The day's runs: how many invoices they made, and of them how many were emailed and kept as drafts.
      case "subscriptions.ran": {
        if (!whole(d.invoices)) {
          break;
        }
        const said = [t("activity.detail.ranInvoices", count(d.invoices))];
        if (count(d.sent) > 0) {
          said.push(t("activity.detail.ranEmailed", { n: count(d.sent) }));
        }
        if (count(d.drafts) > 0) {
          said.push(t("activity.detail.ranDrafts", count(d.drafts)));
        }
        parts.push(inRow(said));
        break;
      }
      case "counters.raised": {
        const [first, last] = [text(d.first_skipped), text(d.last_skipped)];
        if (first && last) {
          parts.push(
            first === last ? t("activity.detail.skippedOne", { first }) : t("activity.detail.skipped", { first, last }),
          );
        }
        break;
      }
    }
    if (d.turned_on === true) {
      parts.push(t("activity.detail.turnedOn"));
    }
    if (d.via === "command_line") {
      parts.push(t("activity.detail.server"));
    }
    return parts.join(" · ");
  }

  // area is an area's name, as its chip and the What filter say it.
  const area = (name: string): string => known(`activity.areas.${name}`, name);

  // target is the page an entry leads to, when what it is about has one: a payment recorded or refunded, its page; an
  // invoice sent, its page; a draft invoice's or quote's editor, for the roles that write them; a subscription's or a
  // project's page; time's day; a customer's page; or a product's, which opens in its window over the price list. An
  // entry about a draft deleted leads to the customer's page. Any other entry opens beside the list.
  function target(e: Entry): RouteLocationRaw | null {
    // Time leads to the day it was logged on, in Time's Day view, for whoever logs time; for anybody else, to its
    // project, as any entry about a project does.
    const day = text(e.details.worked_on);
    if (TIME.has(e.action) && isDay(day) && session.can("time.log") && router.hasRoute("admin-time")) {
      return { name: "admin-time", query: { day } };
    }
    if (!session.can("customers.read")) {
      return null;
    }
    // A credit note's entry leads to the credit note, as drawn, even one applied to an invoice as it was issued.
    if (e.credit_note && router.hasRoute("admin-credit-note")) {
      return { name: "admin-credit-note", params: { number: e.credit_note.number } };
    }
    // A payment's entry leads to the payment, by the number it names. Account credit applied to an invoice, and
    // autopay's tries at one, are about the invoice, and the number they name is the invoice's, so they lead where an
    // invoice's entry does.
    const payment = e.action.startsWith("payments.") && !ABOUT_INVOICES.has(e.action);
    if (payment && text(e.details.number) && router.hasRoute("admin-payment")) {
      return { name: "admin-payment", params: { number: text(e.details.number) } };
    }
    if (e.invoice?.number && router.hasRoute("admin-invoice")) {
      return { name: "admin-invoice", params: { number: e.invoice.number } };
    }
    if (e.invoice?.status === "draft" && session.can("documents.write") && router.hasRoute("admin-invoice-draft")) {
      return { name: "admin-invoice-draft", params: { id: String(e.invoice.id) } };
    }
    // A quote's entry leads to its editor while it is a draft, for the roles that write quotes, and to its page once
    // it is sent.
    if (e.quote?.status === "draft" && session.can("documents.write") && router.hasRoute("admin-quote-edit")) {
      return { name: "admin-quote-edit", params: { number: e.quote.number } };
    }
    if (e.quote && e.quote.status !== "draft" && router.hasRoute("admin-quote")) {
      return { name: "admin-quote", params: { number: e.quote.number } };
    }
    if (e.subscription && router.hasRoute("admin-subscription")) {
      return { name: "admin-subscription", params: { id: String(e.subscription.id) } };
    }
    if (e.project && router.hasRoute("admin-project")) {
      return { name: "admin-project", params: { id: String(e.project.id) } };
    }
    if (e.customer) {
      return { name: "admin-customer", params: { slug: e.customer.slug } };
    }
    return e.product ? { name: "admin-product", params: { slug: e.product.slug } } : null;
  }

  // where is the page something was done on, for a change to the settings or the team made there: none for a sign-in,
  // a profile, or what was done on the server.
  function where(e: Entry): Where | null {
    const page = (name: string, words: string): Where => ({
      label: t("activity.detail.section", { section: words }),
      to: session.can("settings.read") && router.hasRoute(name) ? { name } : null,
    });
    if (e.action === "settings.changed" && text(e.details.section)) {
      // A section's page is named as its address is written, with hyphens: late_fees is admin-settings-late-fees.
      const name = PROVIDERS.has(text(e.details.section)) ? "payments" : text(e.details.section);
      return page(`admin-settings-${name.replaceAll("_", "-")}`, section(name));
    }
    if (e.action === "mail.tested") {
      return page("admin-settings-mail", section("mail"));
    }
    if (e.action.startsWith("taxes.")) {
      return page("admin-settings-taxes", section("taxes"));
    }
    if (e.action.startsWith("counters.")) {
      return page("admin-settings-invoicing", section("invoicing"));
    }
    if (e.action.startsWith("settings.field_")) {
      return page("admin-settings-custom-fields", section("custom_fields"));
    }
    if (e.action.startsWith("settings.template_")) {
      return page("admin-settings-templates", section("templates"));
    }
    if (TEAM.has(e.action) && e.actor_kind === "staff" && e.details.via !== "setup") {
      return page("admin-settings-team", section("team"));
    }
    return null;
  }

  // from is where the request came from, or that it was done on the server, or "" when neither is known.
  const from = (e: Entry): string =>
    e.ip_address || (e.details.via === "command_line" ? t("activity.detail.server") : "");

  // shown is a value as the change table shows it: a switch as On or Off, a list by its items, and nothing as a dash.
  function shown(v: unknown): string {
    if (typeof v === "boolean") {
      return t(v ? "activity.panel.on" : "activity.panel.off");
    }
    if (v === null || v === undefined || v === "" || (Array.isArray(v) && v.length === 0)) {
      return t("activity.panel.blank");
    }
    if (Array.isArray(v)) {
      return inRow(v.map((x) => (typeof x === "string" ? x : JSON.stringify(x))));
    }
    return typeof v === "object" ? JSON.stringify(v) : String(v);
  }

  // A setting whose value is a code or a length of time, in the words its settings page says it in: a time zone by its
  // name, a date format by today written that way, a language or a currency by its name, a length of time in words.
  const currency = (code: string): string => (te(`currencies.${code}`) ? t(`currencies.${code}`, 1) : code);
  const lasting = (value: string, words: (s: number) => string): string => {
    const s = seconds(value);
    return Number.isNaN(s) ? value : words(s);
  };
  // Staff sign-in's lengths, in hours at the most, as its page says them: "24 hours".
  const hoursAtMost = useLengthWords("hours");
  const said: Record<string, (code: string) => string> = {
    time_zone: (zone) => (namedZone(zone) ? known(`zones.${namedZone(zone)}`, zone) : zone),
    date_format: (format) => writeDate(format, businessToday()),
    week_start: (day) => known(`weekdays.${day}`, day),
    language: languageName,
    currency,
    smtp_security: (security) => known(`mail.securities.${security}`, security),
    log_level: (level) => known(`server.levels.${level}`, level),
    debug_for: (lasts) => known(`server.debugFor.${lasts}`, lasts),
    subscriptions_at: clockTime,
    milestones_at: clockTime,
    autopay_at: clockTime,
    reminders_at: clockTime,
    domain_check_at: clockTime,
    card_expiry_at: clockTime,
    tax_by: (by) => upperFirst(known(`taxes.said.by.${by}`, by)),
    tax_prices: (prices) => upperFirst(known(`taxes.said.prices.${prices}`, prices)),
    tax_rounding: (rounding) => upperFirst(known(`taxes.said.rounding.${rounding}`, rounding)),
    tax_eu_consumers: (rate) => upperFirst(known(`taxes.said.consumers.${rate}`, rate)),
    tax_counts: (day) => upperFirst(known(`taxes.said.counts.${day}`, day)),
    smtp_timeout: (value) => lasting(value, (s) => t("mail.seconds", { s }, s === 1 ? 1 : 2)),
    keep_trying: (value) =>
      lasting(value, (s) => (s > 86_400 && s % 86_400 === 0 ? t("mail.days", s / 86_400) : t("mail.hours", s / 3600))),
    address: (lines) => lines.split("\n").filter(Boolean).join(", "),
    paper_size: (paper) => known(`invoicing.papers.${paper}`, paper),
    charge_on: (on) => upperFirst(known(`autopaySettings.chargeOnSaid.${on}`, on)),
    after_last: (after) => upperFirst(known(`autopaySettings.afterLastSaid.${after}`, after)),
    accent: (hex) => (hex.toUpperCase() === SIGNAL_BLUE ? t("branding.said.signalBlue", { hex: SIGNAL_BLUE }) : hex),
    reset_link_lasts: hoursAtMost,
    idle_after: hoursAtMost,
    session_lasts: hoursAtMost,
  };
  // A setting whose value is a whole number said in words: digits, payment terms, and Branding's pictures, BillCycle's
  // (or none) or a file uploaded.
  const picture = (none: string) => (n: number) => (n > 0 ? t("branding.said.uploaded", { n }) : upperFirst(t(none)));
  const saidWhole: Record<string, (n: number) => string> = {
    logo: picture("branding.said.billcycleLogo"),
    logo_dark: picture("branding.said.none"),
    icon: picture("branding.said.billcycleIcon"),
    invoice_digits: (n) => t("invoicing.digits", { n }, n),
    payment_terms: (days) => customer.terms(days),
    email_before_days: (n) => t("autopaySettings.daysBefore", { n }, n),
    expiry_reminder: (n) => (n === 0 ? t("autopaySettings.remindOff") : t("autopaySettings.remindDays", { n })),
    password_length: (n) => t("signinSettings.charactersSaid", { n }, n),
    lock_minutes: (n) => hoursAtMost(`${n}m`),
  };

  // The days autopay tries a declined charge again, after the first try, as Settings › Autopay & retries says them: "3,
  // 7 and 14 days", or none.
  const dayList = useDayList();
  const retryDays = (v: unknown): string[] =>
    text(v)
      .split(",")
      .map((d) => d.trim())
      .filter(Boolean);
  function retriesSaid(v: unknown): string {
    const days = retryDays(v);
    return days.length === 0
      ? upperFirst(t("autopaySettings.noRetries"))
      : t("autopaySettings.retriesSaid", { list: dayList(days) }, days.length === 1 ? Number(days[0]) : 2);
  }

  // The codes of a setting that is a list of them, which the server records as text with commas between.
  const codes = (v: unknown): string[] =>
    (Array.isArray(v) ? v.map(text) : text(v).split(",")).map((c) => c.trim()).filter(Boolean);
  const listed: Record<string, (code: string) => string> = {
    currencies_offered: currency,
    languages_offered: languageName,
  };

  // settingValue is a setting's value as its settings page says it, and any other as it is.
  function settingValue(name: string, v: unknown): string {
    const item = listed[name];
    if (item && codes(v).length > 0) {
      return inRow(codes(v).map(item));
    }
    if (name === "retry_days" && typeof v === "string") {
      return retriesSaid(v);
    }
    const sayWhole = saidWhole[name];
    if (sayWhole && whole(v)) {
      return sayWhole(v);
    }
    const say = said[name];
    return say && text(v) ? say(text(v)) : shown(v);
  }

  // profileValue is something about somebody as Your profile says it: the time zone they see times in by its name, and
  // the business's while they have chosen none; the language they read admin in by its own name, and their browser's
  // while they have chosen none.
  function profileValue(field: string, v: unknown): string {
    if (v === "" && field === "time_zone") {
      return t("profile.businessZone");
    }
    if (v === "" && field === "language") {
      return t("activity.theirBrowsers");
    }
    return settingValue(field, v);
  }

  // changes are each value an entry changed, before and after, for an entry that changed settings, a profile, a role
  // or a tax rate; none for any other. A secret the change took away with its server (cleared) is a row of its own.
  function changes(e: Entry): Change[] {
    switch (e.action) {
      case "settings.changed": {
        const rows = objects(e.details.changes).map((c): Change => {
          const name = upperFirst(setting(text(c.setting)));
          return c.secret === "typed" || c.secret === "removed"
            ? { what: name, before: "", after: "", secret: t(`activity.panel.${c.secret}`) }
            : {
                what: name,
                before: settingValue(text(c.setting), c.before),
                after: settingValue(text(c.setting), c.after),
              };
        });
        for (const name of strings(e.details.cleared)) {
          rows.push({ what: upperFirst(setting(name)), before: "", after: "", secret: t("activity.panel.removed") });
        }
        return rows;
      }
      case "staff.profile_changed":
        return objects(e.details.changes).map((c) => ({
          what: upperFirst(known(`activity.profile.${text(c.field)}`, text(c.field))),
          before: profileValue(text(c.field), c.before),
          after: profileValue(text(c.field), c.after),
        }));
      case "staff.role_changed":
      case "staff.role_from_groups":
        return [
          { what: t("activity.panel.role"), before: shown(role(e.details.before)), after: role(e.details.after) },
        ];
      case "taxes.region_rate_changed":
      case "taxes.eu_rate_reset":
        return [{ what: t("activity.panel.rate"), before: rate(e.details.before), after: rate(e.details.after) }];
      case "products.changed": {
        const price = prices(e);
        return price ? [{ what: t("activity.panel.price"), ...price }] : [];
      }
      case "invoices.draft_changed": {
        const sums = totals(e);
        return sums?.before ? [{ what: t("activity.panel.total"), before: sums.before, after: sums.total }] : [];
      }
      case "quotes.draft_changed": {
        const sums = quoteSums(e);
        return sums?.before ? [{ what: t("activity.panel.total"), before: sums.before, after: sums.total }] : [];
      }
      // The next number before the raise, which is the first it skipped, and after it.
      case "counters.raised": {
        const [before, after] = [text(e.details.first_skipped), text(e.details.number)];
        return before && after ? [{ what: t("activity.panel.nextNumber"), before, after }] : [];
      }
      case "taxes.rate_changed":
        return objects(e.details.changes).map((c) => {
          switch (text(c.field)) {
            case "rate":
              return { what: t("activity.panel.rate"), before: rate(c.before), after: rate(c.after) };
            case "name":
              return { what: t("activity.panel.name"), before: shown(c.before), after: shown(c.after) };
            case "default":
              return { what: t("activity.panel.defaultRate"), before: shown(c.before), after: shown(c.after) };
            default:
              return { what: text(c.field), before: shown(c.before), after: shown(c.after) };
          }
        });
      default:
        return [];
    }
  }

  // did is what a change did beyond its values, where the entry says enough to tell, as the drawing says it under the
  // change: for one to the days autopay tries a declined charge again, how many tries there are now, and that the
  // invoices it is retrying take the new days, counted from their first try (models.Invoice.NextAutopayTry). "" for any
  // other entry.
  function did(e: Entry): string {
    if (e.action !== "settings.changed") {
      return "";
    }
    const retries = objects(e.details.changes).find((c) => text(c.setting) === "retry_days");
    if (!retries || typeof retries.after !== "string") {
      return "";
    }
    const n = retryDays(retries.after).length + 1;
    return n === 1 ? t("activity.panel.retriesNone") : t("activity.panel.retriesNow", { n });
  }

  return { what, detail, did, area, target, where, from, changes };
}
