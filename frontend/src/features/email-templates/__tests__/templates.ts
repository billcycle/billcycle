// SPDX-License-Identifier: Apache-2.0
// Settings › Email templates as the drawing has them, as the API sends them, on Dec 6, the drawing's today.

import type { Edited, Listed, Sample, Template, Templates, Variable } from "@/features/email-templates/api";

// The drawing's now, in the browser's own time zone, as the tests' clock is set.
export const NOW = new Date(2026, 11, 6, 12);

// at is a moment in the browser's own time zone, so that the page writes it as the drawing does, in the API's form.
export const at = (month: number, day: number, hour: number, minute = 0): string =>
  new Date(2026, month - 1, day, hour, minute).toISOString();

// samEdited is the drawing's English template, saved by Sam Ortiz on Nov 19.
export const samEdited: Edited = { language: "en", by: "Sam Ortiz", at: at(11, 19, 10), broken: "" };

const customer = (kind: string, lastSent: string | null, edited: Edited[] = []): Listed => ({
  kind,
  customer: true,
  last_sent: lastSent,
  edited,
});
const staff = (kind: string): Listed => ({ kind, customer: false, last_sent: at(12, 4, 9), edited: [] });

// drawn is every kind BillCycle sends, in the server's order, each last sent as the drawing has it; the kinds it does
// not draw were never sent.
export function drawn(): Templates {
  return {
    items: [
      customer("invoice", at(12, 3, 15, 22)),
      customer("reminder", at(12, 6, 7)),
      customer("overdue", at(11, 30, 8), [samEdited]),
      customer("late_fee", at(11, 28, 8)),
      customer("receipt", at(12, 5, 9, 12)),
      customer("bank_started", at(12, 4, 16, 40)),
      customer("bank_returned", null),
      customer("autopay_before", null),
      customer("autopay_failed", at(12, 5, 14, 2), [samEdited]),
      customer("autopay_new_card", null),
      customer("card_expiring", null),
      customer("autopay_on", at(12, 5, 10, 43)),
      customer("support_code", at(12, 5, 10, 38)),
      customer("autopay_link", null),
      customer("method_request", null),
      customer("autopay_removed", null),
      customer("autopay_paused", null),
      customer("subscription_cancelled", at(12, 4, 19, 12)),
      customer("subscription_skipped", null),
      customer("subscription_ended", null),
      customer("subscription_amount", null),
      customer("quote", at(12, 1, 9)),
      customer("quote_reminder", null),
      customer("quote_approved", at(12, 3, 10, 5)),
      customer("credit_note", at(12, 2, 14, 30)),
      customer("portal_invite", at(12, 4, 11, 15)),
      customer("signin_link", at(12, 6, 9, 31)),
      staff("quote_decided"),
      staff("autopay_stopped"),
      staff("subscription_cancelled_staff"),
      staff("subscription_change"),
      staff("project_budget"),
      staff("password_reset"),
    ],
    languages: ["en"],
  };
}

const variable = (name: string, list = false): Variable => ({ name, about: `What ${name} holds.`, list });

// The drawn template of the overdue reminder.
export const DRAWN_SUBJECT = "Overdue: invoice was due {{invoice.due_date}}";
export const DRAWN_HTML = `<!DOCTYPE html>
<html lang="{{customer.language}}">
<body style="margin:0;padding:32px 16px">
<p>Hello {{contact.first_name}},</p>
<a href="{{invoice.pay_url}}">View and pay</a>
{{brand.powered_by}}
</body>
</html>`;

// overdue is the overdue reminder as the drawing opens it: Sam's English template, with the variables the drawing
// offers, its custom field among them, and one list to show how a list is put in.
export function overdue(more: Partial<Template> = {}): Template {
  return {
    kind: "overdue",
    customer: true,
    permission: "settings.billing",
    language: "en",
    subject: DRAWN_SUBJECT,
    html: DRAWN_HTML,
    edited: samEdited,
    required: ["invoice.pay_url", "brand.powered_by"],
    variables: [
      variable("contact.first_name"),
      variable("customer.name"),
      variable("invoice.number"),
      variable("invoice.title"),
      variable("invoice.due_date"),
      variable("invoice.balance"),
      variable("invoice.pay_url"),
      variable("late_fee.notice"),
      variable("business.name"),
      variable("business.logo_url"),
      variable("brand.accent"),
      variable("invoice.po_number"),
      variable("autopay.invoices", true),
    ],
    ...more,
  };
}

// The drawing's two sendings Preview with offers: Copperline Logistics' INV-2026-0358, then Osprey Charter Services'
// INV-2026-0281.
export const copperline: Sample = {
  id: 358,
  at: at(11, 30, 8),
  to: ["ap@copperline.example"],
  customer: "Copperline Logistics",
  number: "INV-2026-0358",
};
export const osprey: Sample = {
  id: 281,
  at: at(11, 29, 8),
  to: ["billing@osprey.example", "ops@osprey.example"],
  customer: "Osprey Charter Services",
  number: "INV-2026-0281",
};

// The preview the server writes from Copperline's.
export const PREVIEWED = { subject: "Overdue: invoice was due Nov 14", html: "<p>Hello Marcus,</p>" };
