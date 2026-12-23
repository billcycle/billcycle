// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";
import { createApp, defineComponent, h } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { Entry } from "@/features/activity/api";
import { entryTone, useEntryWords } from "@/features/activity/composables/useEntryWords";
import { i18n } from "@/i18n";
import { useAdminSessionStore, type Permission } from "@/stores/adminSession";

import { at, byJuniper, bySystem, care, entry, harbor, juniper } from "./entries";

// The words, as a page that uses them has them, for somebody with the permissions given; the settings pages, a
// customer's, a draft's and a payment's are the pages there are, or without drafts, the pages before the editor.
function words(permissions: Permission[] = ["records.read", "customers.read", "settings.read"], drafts = true) {
  useAdminSessionStore().me = { ...sam, permissions };
  const Blank = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      ...(drafts
        ? [
            { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
            { path: "/quotes/:number", name: "admin-quote", component: Blank },
            { path: "/quotes/:number/edit", name: "admin-quote-edit", component: Blank },
            { path: "/invoices/:number", name: "admin-invoice", component: Blank },
            { path: "/payments/:number", name: "admin-payment", component: Blank },
            { path: "/projects/:id", name: "admin-project", component: Blank },
            { path: "/time", name: "admin-time", component: Blank },
          ]
        : []),
    ],
  });
  let got: ReturnType<typeof useEntryWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useEntryWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n).use(router);
  app.mount(document.createElement("div"));
  return got!;
}

// said is an entry as a list says it: what was done, after the name of whoever did it, and the line under it.
const said = (e: Entry) => {
  const w = words();
  return [w.what(e), w.detail(e)];
};

const setting = (name: string, before: unknown = "", after: unknown = "") => ({ setting: name, before, after });

describe("an entry in words", () => {
  it.each<[string, Entry, string, string]>([
    ["a sign-in", entry(1, "staff.signed_in"), "signed in", ""],
    [
      "a sign-in with a temporary password",
      entry(1, "staff.signed_in", { details: { temporary: true } }),
      "signed in",
      "With a temporary password",
    ],
    [
      "an account locked, until when",
      entry(1, "staff.locked", { ...bySystem, details: { name: "Lee Chen", until: at(7, 15, 15) } }),
      "locked Lee Chen’s account",
      "Until 3:15 PM",
    ],
    ["a first password", entry(1, "staff.password_chosen"), "chose their password", ""],
    [
      "a password changed, signing out elsewhere",
      entry(1, "staff.password_changed", { details: { signed_out: 2 } }),
      "changed their password",
      "Signed out of 2 other places",
    ],
    [
      "a password changed, signed in nowhere else",
      entry(1, "staff.password_changed", { details: { signed_out: 0 } }),
      "changed their password",
      "",
    ],
    [
      "a password chosen with a link an Admin sent",
      entry(1, "staff.password_reset", { details: { sent_by: "Alex Rivera", signed_out: 1 } }),
      "chose a new password with a reset link",
      "Sent by Alex Rivera · Signed out of one other place",
    ],
    [
      "a reset link sent",
      entry(1, "staff.reset_sent", { details: { name: "Lee Chen", to: "lee@harborpine.example" } }),
      "emailed Lee Chen a link to choose a new password",
      "To lee@harborpine.example",
    ],
    [
      "everywhere else signed out",
      entry(1, "staff.signed_out_elsewhere", { details: { sessions: 3 } }),
      "signed out everywhere else",
      "Signed out of 3 other places",
    ],
    [
      "a profile changed",
      entry(1, "staff.profile_changed", {
        details: {
          changes: [
            { field: "name", before: "Sam Ortiz", after: "Sam Ortiz-Lee" },
            { field: "email", before: "sam@harborpine.example", after: "sam.ol@harborpine.example" },
          ],
        },
      }),
      "changed their name and email",
      "",
    ],
    [
      "a time zone chosen to see times in",
      entry(1, "staff.profile_changed", {
        details: { changes: [{ field: "time_zone", before: "", after: "America/Chicago" }] },
      }),
      "changed their time zone",
      "",
    ],
    [
      "all of a profile changed",
      entry(1, "staff.profile_changed", {
        details: {
          changes: ["name", "email", "time_zone"].map((field) => ({ field, before: "before", after: "after" })),
        },
      }),
      "changed their name, email, and time zone",
      "",
    ],
    [
      "a language chosen to read admin in",
      entry(1, "staff.profile_changed", { details: { changes: [{ field: "language", before: "", after: "de" }] } }),
      "changed their language",
      "",
    ],
    [
      "somebody added to the team",
      entry(1, "staff.added", { details: { name: "Lee Chen", username: "lchen", role: "staff" } }),
      "added Lee Chen to the team",
      "As Staff",
    ],
    [
      "the first Admin, at setup",
      entry(1, "staff.added", { details: { name: "Sam Ortiz", role: "admin", via: "setup" } }),
      "set up BillCycle",
      "As Admin",
    ],
    [
      "somebody added on the server",
      entry(1, "staff.added", { ...bySystem, details: { name: "Lee Chen", role: "staff", via: "command_line" } }),
      "added Lee Chen to the team",
      "As Staff · On the server",
    ],
    [
      "a role changed",
      entry(1, "staff.role_changed", { details: { name: "Kim Park", before: "viewer", after: "billing" } }),
      "changed Kim Park’s role from Viewer to Billing",
      "",
    ],
    [
      "somebody joining from the directory",
      entry(1, "staff.joined", {
        details: { name: "Farah Nasser", role: "admin", group: "CN=BillCycle Admins,OU=Groups,DC=example,DC=com" },
      }),
      "joined the team from the directory",
      "As Admin · From the directory group BillCycle Admins",
    ],
    [
      "a role the directory's groups gave",
      entry(1, "staff.role_from_groups", {
        ...bySystem,
        details: { name: "Farah Nasser", before: "billing", after: "admin", group: "CN=Admins,DC=example,DC=com" },
      }),
      "changed Farah Nasser’s role from Billing to Admin, as their directory groups give",
      "From the directory group Admins",
    ],
    [
      "a role the directory's groups gave somebody who had none",
      entry(1, "staff.role_from_groups", {
        ...bySystem,
        details: { name: "Farah Nasser", before: "", after: "staff" },
      }),
      "gave Farah Nasser the role Staff, as their directory groups give",
      "",
    ],
    [
      "somebody in none of the directory's groups",
      entry(1, "staff.no_group", { ...bySystem, details: { name: "Ben Ito", username: "ben" } }),
      "turned away Ben Ito, who is in none of the directory groups that give a role",
      "",
    ],
    [
      "a temporary password",
      entry(1, "staff.temporary_password_set", { details: { name: "Lee Chen", signed_out: 2 } }),
      "gave Lee Chen a temporary password",
      "Signed out of 2 other places",
    ],
    [
      "a temporary password from the server, turning the account back on",
      entry(1, "staff.temporary_password_set", {
        ...bySystem,
        details: { name: "Lee Chen", signed_out: 0, via: "command_line", turned_on: true },
      }),
      "gave Lee Chen a temporary password",
      "Turned back on · On the server",
    ],
    [
      "an account unlocked",
      entry(1, "staff.unlocked", { details: { name: "Lee Chen" } }),
      "unlocked Lee Chen’s account",
      "",
    ],
    [
      "an account turned off",
      entry(1, "staff.turned_off", { details: { name: "Lee Chen" } }),
      "turned off Lee Chen’s account",
      "",
    ],
    [
      "an account turned on",
      entry(1, "staff.turned_on", { details: { name: "Lee Chen" } }),
      "turned Lee Chen’s account back on",
      "",
    ],
    ["two-step sign-in set up", entry(1, "staff.two_step_set_up"), "set up two-step sign-in", ""],
    [
      "two-step sign-in set up on a new phone",
      entry(1, "staff.two_step_set_up", { details: { new_phone: true } }),
      "set up two-step sign-in on a new phone",
      "",
    ],
    ["new backup codes", entry(1, "staff.backup_codes_made"), "made new backup codes", ""],
    [
      "a sign-in with a backup code",
      entry(1, "staff.signed_in", { details: { two_step: "backup_code", backup_codes_left: 3 } }),
      "signed in",
      "With a backup code, 3 left",
    ],
    [
      "a sign-in with the last backup code but one",
      entry(1, "staff.signed_in", { details: { two_step: "backup_code", backup_codes_left: 1 } }),
      "signed in",
      "With a backup code, one left",
    ],
    [
      "a sign-in with the last backup code, and a temporary password",
      entry(1, "staff.signed_in", { details: { two_step: "backup_code", backup_codes_left: 0, temporary: true } }),
      "signed in",
      "With a temporary password · With a backup code, the last one",
    ],
    [
      "a sign-in with a code from the app",
      entry(1, "staff.signed_in", { details: { two_step: "code" } }),
      "signed in",
      "",
    ],
    [
      "two-step sign-in reset",
      entry(1, "staff.two_step_reset", { details: { name: "Lee Chen", signed_out: 2 } }),
      "reset Lee Chen’s two-step sign-in",
      "Signed out of 2 other places",
    ],
    [
      "two-step sign-in reset on the server",
      entry(1, "staff.two_step_reset", {
        ...bySystem,
        details: { name: "Lee Chen", signed_out: 0, via: "command_line" },
      }),
      "reset Lee Chen’s two-step sign-in",
      "On the server",
    ],
    [
      "two-step sign-in turned on, as drawn",
      entry(1, "settings.changed", { details: { section: "signin", changes: [setting("two_step", false, true)] } }),
      "turned on two-step sign-in for all staff",
      "Settings › Staff sign-in",
    ],
    [
      "two-step sign-in turned off",
      entry(1, "settings.changed", { details: { section: "signin", changes: [setting("two_step", true, false)] } }),
      "turned off two-step sign-in for all staff",
      "Settings › Staff sign-in",
    ],
    [
      "two-step sign-in turned on with another setting",
      entry(1, "settings.changed", {
        details: { section: "signin", changes: [setting("password_length", 12, 16), setting("two_step", false, true)] },
      }),
      "changed the least length of a staff password and two-step sign-in",
      "Settings › Staff sign-in",
    ],
    [
      "two settings changed",
      entry(1, "settings.changed", {
        details: { section: "general", changes: [setting("time_zone"), setting("date_format")] },
      }),
      "changed the time zone and date format",
      "Settings › General",
    ],
    [
      "three settings changed",
      entry(1, "settings.changed", {
        details: { section: "general", changes: [setting("business_name"), setting("phone"), setting("website")] },
      }),
      "changed the business name, phone number, and website",
      "Settings › General",
    ],
    [
      "more settings changed than a sentence names",
      entry(1, "settings.changed", {
        details: {
          section: "general",
          changes: ["business_name", "legal_name", "phone", "website", "time_zone"].map((name) => setting(name)),
        },
      }),
      "changed the business name, legal name, and 3 more settings",
      "Settings › General",
    ],
    [
      "a secret replaced",
      entry(1, "settings.changed", {
        details: { section: "mail", changes: [{ setting: "smtp_password", secret: "typed" }] },
      }),
      "changed the mail server’s password",
      "Settings › Sending mail",
    ],
    [
      "a setting with no words yet, in a section with none",
      entry(1, "settings.changed", { details: { section: "projects", changes: [setting("link_days")] } }),
      "changed the link_days",
      "Settings › projects",
    ],
    [
      "a test email sent",
      entry(1, "mail.tested", { details: { to: "sam@harborpine.example", sent: true } }),
      "sent a test email",
      "Sent to sam@harborpine.example",
    ],
    [
      "a test email not sent",
      entry(1, "mail.tested", { details: { to: "sam@harborpine.example", sent: false, problem: "dial tcp: refused" } }),
      "sent a test email",
      "Not sent: dial tcp: refused",
    ],
    [
      "a customer added",
      entry(1, "customers.added", { details: { name: harbor.name }, customer: harbor }),
      "added Harbor & Pine Dental",
      "",
    ],
    [
      "a customer changed, named as they are now",
      entry(1, "customers.changed", {
        details: { name: harbor.name, fields: ["name", "terms_days", "reminders", "late_fees"] },
        customer: { ...harbor, name: "Harbor & Pine Family Dental" },
      }),
      "changed Harbor & Pine Family Dental’s name, terms, reminders, and late fees",
      "",
    ],
    [
      "a customer changing their own details",
      entry(1, "customers.changed", {
        ...byJuniper,
        details: { name: juniper.name, fields: ["phone"] },
        customer: juniper,
      }),
      "changed Juniper Ridge Veterinary’s phone number",
      "",
    ],
    [
      "a customer choosing a password for the portal",
      entry(1, "portal.password_set", { ...byJuniper, customer: juniper }),
      "chose a password for Juniper Ridge Veterinary’s portal",
      "",
    ],
    [
      "a customer taking their password away",
      entry(1, "portal.password_removed", { ...byJuniper, customer: juniper }),
      "took away the password for Juniper Ridge Veterinary’s portal",
      "",
    ],
    [
      "staff inviting a customer's contact to the portal",
      entry(1, "portal.invited", {
        customer: juniper,
        details: { name: juniper.name, contact: "", to: "front@juniperridge.example" },
      }),
      "invited Juniper Ridge Veterinary’s contact to the portal",
      "To front@juniperridge.example",
    ],
    [
      "staff sending a customer's contact a sign-in link",
      entry(1, "portal.link_sent", {
        customer: juniper,
        details: { name: juniper.name, contact: "Ana Ruiz", to: "front@juniperridge.example" },
      }),
      "sent Juniper Ridge Veterinary’s contact a sign-in link",
      "To front@juniperridge.example",
    ],
    [
      "staff sending a customer's contact a link to turn on autopay",
      entry(1, "portal.autopay_link_sent", {
        customer: juniper,
        details: { name: juniper.name, contact: "Ana Ruiz", to: "front@juniperridge.example", subscription: "Hosting" },
      }),
      "sent Juniper Ridge Veterinary’s contact a link to turn on autopay",
      "To front@juniperridge.example",
    ],
    [
      "staff viewing a customer's portal as their contact sees it",
      entry(1, "portal.viewed", { customer: juniper, details: { name: juniper.name } }),
      "viewed the portal as Juniper Ridge Veterinary",
      "",
    ],
    [
      "staff viewing a customer's portal as one of their people sees it",
      entry(1, "portal.viewed", { customer: juniper, details: { name: juniper.name, person: "Jamie Cole" } }),
      "viewed the portal as Juniper Ridge Veterinary",
      "As Jamie Cole sees it",
    ],
    [
      "staff revoking every link in emails, with why",
      entry(1, "portal.links_revoked", {
        details: { reason: "A forwarded email reached the wrong person", count: 41, links: 38, sign_in_links: 3 },
      }),
      "revoked every link in emails",
      "41 links stopped working · Why: A forwarded email reached the wrong person",
    ],
    [
      "staff revoking every link in emails when one was still working",
      entry(1, "portal.links_revoked", { details: { reason: "Again", count: 1 } }),
      "revoked every link in emails",
      "One link stopped working · Why: Again",
    ],
    [
      "staff revoking every link in emails when none was still working",
      entry(1, "portal.links_revoked", { details: { count: 0 } }),
      "revoked every link in emails",
      "No link was still working",
    ],
    [
      "staff adding one of a customer's people",
      entry(1, "customers.person_added", {
        customer: juniper,
        details: { name: juniper.name, person: "Jamie Cole", role: "pays" },
      }),
      "added Jamie Cole to Juniper Ridge Veterinary’s people",
      "Pays invoices",
    ],
    [
      "staff changing what one of a customer's people is there",
      entry(1, "customers.person_changed", {
        customer: juniper,
        details: { name: juniper.name, person: "Jamie Cole", role: "quotes", fields: ["role", "emails"] },
      }),
      "changed Jamie Cole’s role and emails at Juniper Ridge Veterinary",
      "Approves quotes",
    ],
    [
      "staff taking one of a customer's people off",
      entry(1, "customers.person_removed", {
        customer: juniper,
        details: { name: juniper.name, person: "Front desk", role: "email" },
      }),
      "took Front desk off Juniper Ridge Veterinary’s people",
      "Email only",
    ],
    [
      "staff inviting one of a customer's people other than the contact",
      entry(1, "portal.invited", {
        customer: juniper,
        details: { name: juniper.name, person: "Jamie Cole", to: "jamie@cole.example" },
      }),
      "invited Jamie Cole to Juniper Ridge Veterinary’s portal",
      "To jamie@cole.example",
    ],
    [
      "staff sending one of a customer's people other than the contact a link",
      entry(1, "portal.link_sent", {
        customer: juniper,
        details: { name: juniper.name, person: "Jamie Cole", to: "jamie@cole.example" },
      }),
      "sent Jamie Cole a sign-in link to Juniper Ridge Veterinary’s portal",
      "To jamie@cole.example",
    ],
    [
      "a customer signing out of the portal everywhere else",
      entry(1, "portal.signed_out_elsewhere", { ...byJuniper, customer: juniper, details: { sessions: 2 } }),
      "signed out of Juniper Ridge Veterinary’s portal everywhere else",
      "Signed out of 2 other places",
    ],
    [
      "a customer archived, who is no longer there",
      entry(1, "customers.archived", { details: { name: harbor.name } }),
      "archived Harbor & Pine Dental",
      "",
    ],
    [
      "a customer brought back",
      entry(1, "customers.restored", { customer: harbor }),
      "brought Harbor & Pine Dental back",
      "",
    ],
    [
      "a note",
      entry(1, "customers.note_added", { details: { name: juniper.name, note: "Calls first" }, customer: juniper }),
      "wrote a note about Juniper Ridge Veterinary",
      "“Calls first”",
    ],
    [
      "a note pinned",
      entry(1, "customers.note_pinned", { details: { note: "Calls first" }, customer: juniper }),
      "pinned a note about Juniper Ridge Veterinary",
      "“Calls first”",
    ],
    [
      "a note unpinned",
      entry(1, "customers.note_unpinned", { customer: juniper }),
      "unpinned a note about Juniper Ridge Veterinary",
      "",
    ],
    [
      "a statement sent",
      entry(1, "customers.statement_sent", {
        details: { to: ["ap@juniper.example", "books@juniper.example"], from: "2026-11-01", until: "2026-12-08" },
        customer: juniper,
      }),
      "sent Juniper Ridge Veterinary a statement",
      "Nov 1 to Dec 8 · To ap@juniper.example and books@juniper.example",
    ],
    [
      "a statement sent, its days unread",
      entry(1, "customers.statement_sent", { details: { from: "soon", until: "2026-12-08" }, customer: juniper }),
      "sent Juniper Ridge Veterinary a statement",
      "",
    ],
    [
      "a state listed for sales tax",
      entry(1, "taxes.region_added", { details: { region: "VT", rate: "6" } }),
      "listed Vermont for sales tax, at 6%",
      "",
    ],
    [
      "a listed state changed",
      entry(1, "taxes.region_changed", { details: { region: "VT", fields: ["registration", "locals", "colour"] } }),
      "changed Vermont’s registration number, local rates, and colour",
      "",
    ],
    [
      "a state taken off",
      entry(1, "taxes.region_removed", { details: { region: "ME" } }),
      "took Maine off the sales tax list",
      "",
    ],
    [
      "a place in another country listed, with its taxes",
      entry(1, "taxes.region_added", {
        details: {
          country: "CA",
          region: "QC",
          taxes: [
            { name: "GST", rate: "5" },
            { name: "QST", rate: "9.975" },
          ],
        },
      }),
      "listed Quebec for tax, with GST 5% and QST 9.975%",
      "",
    ],
    [
      "a country's taxes changed",
      entry(1, "taxes.region_changed", {
        details: { country: "NO", region: "", fields: ["taxes", "registration"] },
      }),
      "changed Norway’s taxes and registration number",
      "",
    ],
    [
      "a country's taxes left to a customer with a Tax ID",
      entry(1, "taxes.region_changed", { details: { country: "NO", region: "", fields: ["reverse_charge"] } }),
      "changed Norway’s reverse charge",
      "",
    ],
    [
      "another country's rate changed",
      entry(1, "taxes.region_rate_changed", {
        details: { country: "CA", region: "QC", name: "QST", before: "9.975", after: "10" },
      }),
      "changed Quebec’s QST from 9.975% to 10%",
      "",
    ],
    [
      "a rate in the European Union put back",
      entry(1, "taxes.eu_rate_reset", { details: { country: "DE", name: "VAT", before: "7", after: "19" } }),
      "put Germany’s VAT back at its standard rate",
      "",
    ],
    [
      "a country taken off",
      entry(1, "taxes.region_removed", { details: { country: "NO", region: "" } }),
      "took Norway off the list of places taxed",
      "",
    ],
    [
      "a state the words have no name for",
      entry(1, "taxes.region_removed", { details: { region: "ZZ" } }),
      "took ZZ off the sales tax list",
      "",
    ],
    [
      "a rate added",
      entry(1, "taxes.rate_added", { details: { name: "Sales tax", rate: "6.25" } }),
      "added the tax rate “Sales tax”, at 6.25%",
      "",
    ],
    [
      "a rate changed",
      entry(1, "taxes.rate_changed", { details: { name: "Sales tax", changes: [] } }),
      "changed the tax rate “Sales tax”",
      "",
    ],
    [
      "a rate taken off",
      entry(1, "taxes.rate_removed", { details: { name: "Reduced", rate: "2.5" } }),
      "took the tax rate “Reduced” off the list",
      "",
    ],
    [
      "a custom field added",
      entry(1, "settings.field_added", {
        details: { name: "PO number", on: "invoice", kind: "text", var: "po_number" },
      }),
      "added the custom field “PO number”",
      "",
    ],
    [
      "a custom field changed, named as it was saved",
      entry(1, "settings.field_changed", {
        details: { name: "Purchase order number", on: "invoice", var: "po_number", fields: ["name"] },
      }),
      "changed the custom field “Purchase order number”",
      "",
    ],
    [
      "a custom field removed",
      entry(1, "settings.field_removed", { details: { name: "Deposit slip", on: "payment", values: 3 } }),
      "removed the custom field “Deposit slip”",
      "",
    ],
    [
      "an email template changed, named as the list names its email",
      entry(1, "settings.template_changed", { details: { template: "overdue", language: "de" } }),
      "changed the email template “Overdue reminder” in Deutsch",
      "",
    ],
    [
      "an email template reset, with a kind and a language these words do not know named by themselves",
      entry(1, "settings.template_reset", { details: { template: "postcard", language: "tlh" } }),
      "reset the email template “postcard” in tlh to BillCycle's own",
      "",
    ],
    [
      "the taxes settings changed",
      entry(1, "settings.changed", {
        details: { section: "taxes", changes: [setting("tax_by"), setting("tax_show_rates")] },
      }),
      "changed the way tax is charged and rates on documents",
      "Settings › Taxes",
    ],
    [
      "a product added, named as it is now",
      entry(1, "products.added", {
        details: { name: care.name, slug: care.slug },
        product: { ...care, name: "Care+" },
      }),
      "added the product Care+",
      "",
    ],
    [
      "a product's price changed, among other things",
      entry(1, "products.changed", {
        details: {
          ...care,
          fields: ["sku", "price", "taxable", "colour"],
          price_before: 7900,
          price_after: 8500,
          currency: "USD",
        },
        product: care,
      }),
      "changed Website care’s SKU, price, tax, and colour",
      "Was $79.00, now $85.00",
    ],
    [
      "a project started from a quote",
      entry(1, "projects.added", {
        details: { name: "Brand refresh, phase 2", billing: "hourly", quote: "QUO-2026-0089" },
      }),
      "started the project Brand refresh, phase 2",
      "From quote QUO-2026-0089",
    ],
    [
      "an internal project started",
      entry(1, "projects.added", { details: { name: "Moving billing to BillCycle", billing: "internal" } }),
      "started the project Moving billing to BillCycle",
      "",
    ],
    [
      "a project changed, a custom field among what changed",
      entry(1, "projects.changed", {
        details: { name: "Office move", fields: ["rate", "due_on", "milestones", "Cost centre"] },
      }),
      "changed Office move’s rate, due date, milestones, and Cost centre",
      "",
    ],
    [
      "a project marked done, named as it is now",
      entry(1, "projects.done", { details: { name: "Brand refresh" }, project: { id: 3, name: "Brand refresh 2027" } }),
      "marked the project Brand refresh 2027 done",
      "",
    ],
    [
      "a project reopened",
      entry(1, "projects.reopened", { details: { name: "Brand refresh" } }),
      "reopened the project Brand refresh",
      "",
    ],
    [
      "time logged on a project, named as it is now",
      entry(1, "time.logged", {
        details: { name: "Patient portal", minutes: 180, worked_on: "2026-12-04" },
        project: { id: 4, name: "Patient portal integration" },
      }),
      "logged 3 hours on Patient portal integration",
      "",
    ],
    [
      "an hour logged for somebody else, by stopping their timer",
      entry(1, "time.logged", {
        details: { name: "Office move", minutes: 60, worked_on: "2026-12-04", person: "Lee Chen", timer: true },
      }),
      "logged 1 hour on Office move",
      "For Lee Chen · From a timer",
    ],
    [
      "time logged on no project",
      entry(1, "time.logged", { details: { minutes: 90, worked_on: "2026-12-04" } }),
      "logged 1.5 hours on no project",
      "",
    ],
    [
      "time changed",
      entry(1, "time.changed", {
        details: { name: "Office move", minutes: 45, worked_on: "2026-12-03", fields: ["minutes"] },
      }),
      "changed time on Office move",
      "",
    ],
    [
      "somebody else's time changed, on no project",
      entry(1, "time.changed", { details: { minutes: 45, worked_on: "2026-12-03", person: "Lee Chen" } }),
      "changed time on no project",
      "For Lee Chen",
    ],
    [
      "time removed",
      entry(1, "time.removed", { details: { name: "Office move", minutes: 15, worked_on: "2026-12-03" } }),
      "removed 0.25 hours from Office move",
      "",
    ],
    [
      "time removed on no project, as long as the entry says",
      entry(1, "time.removed", { details: { minutes: "15", worked_on: "2026-12-03" } }),
      "removed 0 hours on no project",
      "",
    ],
    [
      "a product changed with its price left alone",
      entry(1, "products.changed", {
        details: { ...care, fields: ["name", "kind", "unit", "description"] },
        product: care,
      }),
      "changed Website care’s name, kind, unit, and description",
      "",
    ],
    [
      "a price in a currency with no cents",
      entry(1, "products.changed", {
        details: { ...care, fields: ["price"], price_before: 500, price_after: 1200, currency: "JPY" },
        product: care,
      }),
      "changed Website care’s price",
      "Was ¥500, now ¥1,200",
    ],
    [
      "a product archived, by the name it had",
      entry(1, "products.archived", { details: { name: "Domain renewal", slug: "dom-ren" } }),
      "archived the product Domain renewal",
      "",
    ],
    [
      "a product brought back",
      entry(1, "products.restored", { product: care }),
      "brought back the product Website care",
      "",
    ],
    [
      "the next invoice number raised, with the numbers it skipped as they were written",
      entry(1, "counters.raised", {
        details: {
          kind: "invoice",
          year: 2026,
          from: 436,
          to: 500,
          number: "INV-2026-0500",
          first_skipped: "INV-2026-0436",
          last_skipped: "INV-2026-0499",
        },
      }),
      "raised the next invoice number to INV-2026-0500",
      "INV-2026-0436 to INV-2026-0499 skipped on purpose",
    ],
    [
      "a raise that skipped one number",
      entry(1, "counters.raised", {
        details: {
          kind: "invoice",
          number: "INV-2026-0437",
          first_skipped: "INV-2026-0436",
          last_skipped: "INV-2026-0436",
        },
      }),
      "raised the next invoice number to INV-2026-0437",
      "INV-2026-0436 skipped on purpose",
    ],
    [
      "a raise of the credit notes' count, in words",
      entry(1, "counters.raised", { details: { kind: "credit_note", number: "CN-2026-0010" } }),
      "raised the next credit note number to CN-2026-0010",
      "",
    ],
    [
      "a raise of a count with no words yet, by its name",
      entry(1, "counters.raised", { details: { kind: "quote", number: "QUO-2026-0100" } }),
      "raised the next quote number to QUO-2026-0100",
      "",
    ],
    [
      "an import, by its file and the first two kinds it brought",
      entry(1, "data.imported", {
        details: {
          file: "billcycle-import-2026-12-04.zip",
          brought: [
            { kind: "customers", count: 8 },
            { kind: "invoices", count: 18 },
            { kind: "payments", count: 12 },
            { kind: "products", count: 6 },
          ],
          took_ms: 72_000,
        },
      }),
      "imported billcycle-import-2026-12-04.zip: 8 customers, 18 invoices and the rest",
      "",
    ],
    [
      "an import of two kinds, each counted, and of a kind with no words yet",
      entry(1, "data.imported", {
        details: {
          file: "customers.zip",
          brought: [
            { kind: "customers", count: 1 },
            { kind: "widgets", count: 3 },
          ],
        },
      }),
      "imported customers.zip: 1 customer and 3 widgets",
      "",
    ],
    [
      "an import of customers and their quotes",
      entry(1, "data.imported", {
        details: {
          file: "billcycle-import.zip",
          brought: [
            { kind: "customers", count: 8 },
            { kind: "quotes", count: 1 },
          ],
        },
      }),
      "imported billcycle-import.zip: 8 customers and 1 quote",
      "",
    ],
    [
      "an import of invoices and their credit notes",
      entry(1, "data.imported", {
        details: {
          file: "billcycle-import.zip",
          brought: [
            { kind: "invoices", count: 19 },
            { kind: "credit_notes", count: 1 },
          ],
        },
      }),
      "imported billcycle-import.zip: 19 invoices and 1 credit note",
      "",
    ],
    [
      "an import of credit notes and refunds",
      entry(1, "data.imported", {
        details: {
          file: "billcycle-import.zip",
          brought: [
            { kind: "credit_notes", count: 3 },
            { kind: "refunds", count: 1 },
          ],
        },
      }),
      "imported billcycle-import.zip: 3 credit notes and 1 refund",
      "",
    ],
    [
      "an import of quotes and subscriptions",
      entry(1, "data.imported", {
        details: {
          file: "billcycle-import.zip",
          brought: [
            { kind: "quotes", count: 5 },
            { kind: "subscriptions", count: 1 },
          ],
        },
      }),
      "imported billcycle-import.zip: 5 quotes and 1 subscription",
      "",
    ],
    [
      "an import undone, by the day it came",
      entry(1, "data.import_undone", { details: { file: "billcycle-import.zip", on: "2026-12-04", kept: [] } }),
      "undid the import of Dec 4, 2026",
      "",
    ],
    [
      "an import undone, with the counts that moved since",
      entry(1, "data.import_undone", { details: { on: "2026-12-04", kept: ["invoice", "quote", "payment"] } }),
      "undid the import of Dec 4, 2026",
      "Invoice, quote, and payment numbers go on from where they are, as they moved since",
    ],
    [
      "an export of everything, by its file",
      entry(1, "data.exported", {
        details: { kind: "everything", file: "billcycle-export-2026-12-07.zip", bytes: 2_400_000 },
      }),
      "exported everything: billcycle-export-2026-12-07.zip",
      "",
    ],
    [
      "an export for the accountant, by its period",
      entry(1, "data.exported", {
        details: {
          kind: "accountant",
          file: "billcycle-accountant-2025-11-01-to-2025-11-30.zip",
          bytes: 18_000,
          from: "2025-11-01",
          until: "2025-11-30",
        },
      }),
      "exported Nov 1, 2025 to Nov 30, 2025 for the accountant",
      "",
    ],
    [
      "an export downloaded, by its file",
      entry(1, "data.export_downloaded", {
        details: { kind: "everything", file: "billcycle-export-2026-12-07.zip" },
      }),
      "downloaded the export billcycle-export-2026-12-07.zip",
      "",
    ],
    [
      "a draft written, by what it is for and what it comes to",
      entry(1, "invoices.draft_made", {
        customer: harbor,
        details: { title: "Website care, December", total: 103_869, currency: "USD" },
      }),
      "drafted an invoice for Harbor & Pine Dental",
      "“Website care, December” · $1,038.69",
    ],
    [
      "a draft changed, by what it came to before and after",
      entry(1, "invoices.draft_changed", {
        customer: harbor,
        details: { title: "", total: 103_869, total_before: 100_800, currency: "USD" },
      }),
      "changed a draft invoice for Harbor & Pine Dental",
      "Was $1,008.00, now $1,038.69",
    ],
    [
      "a draft deleted",
      entry(1, "invoices.draft_deleted", {
        customer: harbor,
        details: { title: "Website care", total: 50_000, currency: "USD" },
      }),
      "deleted a draft invoice for Harbor & Pine Dental",
      "“Website care” · $500.00",
    ],
    [
      "an invoice sent, by what it is for, what it comes to and whom it went to",
      entry(1, "invoices.sent", {
        customer: harbor,
        details: {
          number: "INV-2026-0003",
          title: "Front desk refresh",
          total: 103_869,
          currency: "USD",
          to: ["billing@harborpine.example", "dana@harborpine.example"],
        },
      }),
      "sent invoice INV-2026-0003 to Harbor & Pine Dental",
      "“Front desk refresh” · $1,038.69 · To billing@harborpine.example and dana@harborpine.example",
    ],
    [
      "an invoice BillCycle sent as scheduled, by who scheduled it",
      entry(1, "invoices.sent", {
        ...bySystem,
        customer: harbor,
        details: {
          number: "INV-2026-0004",
          title: "",
          total: 103_869,
          currency: "USD",
          to: ["dana@harborpine.example"],
          scheduled_by: "Sam Ortiz",
        },
      }),
      "sent invoice INV-2026-0004 to Harbor & Pine Dental",
      "$1,038.69 · To dana@harborpine.example · Scheduled by Sam Ortiz",
    ],
    [
      "an invoice sent again, by whom it went to",
      entry(1, "invoices.sent_again", {
        customer: harbor,
        details: { number: "INV-2026-0003", to: ["dana@harborpine.example"] },
      }),
      "sent invoice INV-2026-0003 to Harbor & Pine Dental again",
      "To dana@harborpine.example",
    ],
    [
      "an invoice voided, by why",
      entry(1, "invoices.voided", {
        customer: harbor,
        details: { number: "INV-2026-0002", total: 50_000, currency: "USD", reason: "Billed to the wrong customer." },
      }),
      "voided invoice INV-2026-0002, to Harbor & Pine Dental",
      "$500.00 · Why: Billed to the wrong customer.",
    ],
    [
      "an invoice opened by somebody known by name, by the link they opened it with",
      entry(1, "invoices.viewed", {
        actor_kind: "customer",
        actor_name: "Dana Whitfield",
        customer: harbor,
        details: { number: "INV-2026-0003", email: "dana@harborpine.example" },
      }),
      "opened invoice INV-2026-0003 from its email",
      "By the link sent to dana@harborpine.example",
    ],
    [
      "an invoice opened by somebody known only by the address, which is not said twice",
      entry(1, "invoices.viewed", {
        actor_kind: "customer",
        actor_name: "billing@harborpine.example",
        customer: harbor,
        details: { number: "INV-2026-0003", email: "billing@harborpine.example" },
      }),
      "opened invoice INV-2026-0003 from its email",
      "",
    ],
    [
      "a fresh link asked for, by where it went",
      entry(1, "invoices.link_renewed", {
        actor_kind: "customer",
        actor_name: "Dana Whitfield",
        customer: harbor,
        details: { number: "INV-2026-0003", email: "dana@harborpine.example" },
      }),
      "asked for a fresh link to invoice INV-2026-0003",
      "Sent to dana@harborpine.example",
    ],
    [
      "a reminder before the due date, by when it went, what the invoice is for, what it comes to and to whom",
      entry(1, "invoices.reminded", {
        ...bySystem,
        customer: harbor,
        details: {
          number: "INV-2026-0003",
          title: "Front desk refresh",
          total: 103_869,
          currency: "USD",
          step: "before",
          days: 3,
          to: ["billing@harborpine.example", "dana@harborpine.example"],
        },
      }),
      "reminded Harbor & Pine Dental to pay invoice INV-2026-0003",
      "3 days before the due date · “Front desk refresh” · $1,038.69 · To billing@harborpine.example and dana@harborpine.example",
    ],
    [
      "a reminder after the due date",
      entry(1, "invoices.reminded", {
        ...bySystem,
        customer: harbor,
        details: { number: "INV-2026-0002", title: "", step: "after", days: 1, to: ["dana@harborpine.example"] },
      }),
      "reminded Harbor & Pine Dental to pay invoice INV-2026-0002",
      "1 day after the due date · To dana@harborpine.example",
    ],
    [
      "a reminder sent by hand on the due date",
      entry(1, "invoices.reminded", {
        customer: harbor,
        details: { number: "INV-2026-0002", title: "", step: "before", days: 0, to: ["dana@harborpine.example"] },
      }),
      "reminded Harbor & Pine Dental to pay invoice INV-2026-0002",
      "On the due date · To dana@harborpine.example",
    ],
    [
      "a reminder after the due date that says it was on it",
      entry(1, "invoices.reminded", {
        customer: harbor,
        details: { number: "INV-2026-0002", title: "", step: "after", days: 0, to: ["dana@harborpine.example"] },
      }),
      "reminded Harbor & Pine Dental to pay invoice INV-2026-0002",
      "To dana@harborpine.example",
    ],
    ["a reminder that records nothing more", entry(1, "invoices.reminded"), "reminded  to pay invoice ", ""],
    [
      "a late fee added, by the fee as the invoice's line prints it",
      entry(1, "invoices.late_fee_added", {
        ...bySystem,
        customer: harbor,
        details: {
          number: "INV-2026-0003",
          title: "Front desk refresh",
          total: 106_975,
          currency: "USD",
          fee_no: 1,
          amount: 2500,
          tax: 606,
          fee_total: 3106,
          rate: 1500,
          smallest: 2500,
        },
      }),
      "added a late fee to invoice INV-2026-0003 for Harbor & Pine Dental",
      "$25.00",
    ],
    [
      "a late fee taken off",
      entry(1, "invoices.late_fee_removed", {
        customer: harbor,
        details: { number: "INV-2026-0003", currency: "EUR", amount: 2500 },
      }),
      "removed a late fee from invoice INV-2026-0003 for Harbor & Pine Dental",
      "€25.00",
    ],
    [
      "a late fee that records nothing more",
      entry(1, "invoices.late_fee_added", { details: { amount: "25.00", currency: "USD" } }),
      "added a late fee to invoice  for ",
      "",
    ],
    ["an invoice entry that records nothing more", entry(1, "invoices.sent_again"), "sent invoice  to  again", ""],
    ["a viewing that records no address", entry(1, "invoices.viewed"), "opened invoice  from its email", ""],
    [
      "a fresh link that records no address",
      entry(1, "invoices.link_renewed"),
      "asked for a fresh link to invoice ",
      "",
    ],
    [
      "a payment recorded, by what it came to, how it came and the invoices it paid",
      entry(1, "payments.recorded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0001",
          customer: "Harbor & Pine Dental",
          amount: 150_000,
          currency: "USD",
          method: "check",
          reference: "3134",
          received_on: "2026-12-07",
          invoices: [
            { number: "INV-2026-0003", amount: 100_000, paid: true },
            { number: "INV-2026-0004", amount: 50_000, paid: false },
          ],
        },
      }),
      "recorded payment PAY-2026-0001 from Harbor & Pine Dental",
      "$1,500.00 by Check 3134 · To INV-2026-0003 and INV-2026-0004",
    ],
    [
      "a payment whose entry leads to no customer, by the name of the customer it recorded",
      entry(1, "payments.recorded", {
        details: {
          number: "PAY-2026-0002",
          customer: "Kestrel Law",
          amount: 45_000,
          currency: "USD",
          method: "transfer",
          reference: "",
          invoices: [{ number: "INV-2026-0001", amount: 45_000, paid: true }],
        },
      }),
      "recorded payment PAY-2026-0002 from Kestrel Law",
      "$450.00 by Bank transfer · To INV-2026-0001",
    ],
    [
      "a payment recorded for more than its invoices took, by what was kept as account credit",
      entry(1, "payments.recorded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0005",
          customer: "Harbor & Pine Dental",
          amount: 300_000,
          currency: "USD",
          method: "check",
          reference: "10482",
          invoices: [{ number: "INV-2026-0003", amount: 292_500, paid: true }],
          credit: 7_500,
        },
      }),
      "recorded payment PAY-2026-0005 from Harbor & Pine Dental",
      "$3,000.00 by Check 10482 · To INV-2026-0003 · $75.00 kept as account credit",
    ],
    [
      "a payment recorded for no invoice, all of it kept as account credit",
      entry(1, "payments.recorded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0006",
          customer: "Harbor & Pine Dental",
          amount: 50_000,
          currency: "USD",
          method: "transfer",
          reference: "",
          invoices: [],
          credit: 50_000,
        },
      }),
      "recorded payment PAY-2026-0006 from Harbor & Pine Dental",
      "$500.00 by Bank transfer · $500.00 kept as account credit",
    ],
    [
      "a payment recorded for more than its invoice, what was left over marked to give back",
      entry(1, "payments.recorded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0008",
          customer: "Harbor & Pine Dental",
          amount: 300_000,
          currency: "USD",
          method: "check",
          reference: "10482",
          invoices: [{ number: "INV-2026-0003", amount: 292_500, paid: true }],
          give_back: 7_500,
        },
      }),
      "recorded payment PAY-2026-0008 from Harbor & Pine Dental",
      "$3,000.00 by Check 10482 · To INV-2026-0003 · $75.00 marked to give back",
    ],
    [
      "a payment made online for invoices paid meanwhile, by what went to none, kept as account credit",
      entry(1, "payments.paid_online", {
        customer: harbor,
        details: {
          number: "PAY-2026-0007",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "card",
          card: "visa",
          last4: "4242",
          invoices: [],
          unapplied: 95_000,
        },
      }),
      "made payment PAY-2026-0007 online for Harbor & Pine Dental",
      "$950.00 by Visa ••4242 · $950.00 kept as account credit",
    ],
    ["a payment that records nothing more", entry(1, "payments.recorded"), "recorded payment  from ", ""],
    [
      "a payment made online, by what it came to, the card it was paid with and the invoices it paid",
      entry(1, "payments.paid_online", {
        customer: harbor,
        details: {
          number: "PAY-2026-0003",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          fee: 2_850,
          currency: "USD",
          method: "card",
          card: "visa",
          last4: "4242",
          invoices: [{ number: "INV-2026-0005", amount: 95_000, paid: true }],
        },
      }),
      "made payment PAY-2026-0003 online for Harbor & Pine Dental",
      "$950.00 by Visa ••4242 · To INV-2026-0005",
    ],
    [
      "a bank payment started, by what it came to, the bank it comes from and the invoices it is towards",
      entry(1, "payments.bank_started", {
        customer: harbor,
        details: {
          number: "PAY-2026-0004",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          clears_on: "2026-12-14",
          invoices: [{ number: "INV-2026-0006", amount: 95_000 }],
        },
      }),
      "started bank payment PAY-2026-0004 for Harbor & Pine Dental",
      "$950.00 by Ledyard Bank ••3307 · To INV-2026-0006",
    ],
    [
      "a payment staff charged to the customer's saved card, with their agreement",
      entry(1, "payments.paid_online", {
        customer: harbor,
        details: {
          number: "PAY-2026-0005",
          customer: "Harbor & Pine Dental",
          amount: 233_730,
          fee: 7_012,
          currency: "USD",
          method: "card",
          card: "visa",
          last4: "4242",
          charged: true,
          invoices: [{ number: "INV-2026-0007", amount: 233_730, paid: true }],
        },
      }),
      "charged payment PAY-2026-0005 to Harbor & Pine Dental",
      "$2,337.30 by Visa ••4242 · To INV-2026-0007",
    ],
    [
      "a bank payment staff charged to the customer's saved bank account, however it then went",
      entry(1, "payments.bank_started", {
        customer: harbor,
        details: {
          number: "PAY-2026-0006",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          charged: true,
          invoices: [{ number: "INV-2026-0008", amount: 95_000 }],
        },
      }),
      "charged payment PAY-2026-0006 to Harbor & Pine Dental",
      "$950.00 by Ledyard Bank ••3307 · To INV-2026-0008",
    ],
    [
      "a bank payment that cleared, which Stripe told of, by what it came to, its bank and the invoices it paid",
      entry(1, "payments.cleared", {
        customer: harbor,
        details: {
          number: "PAY-2026-0004",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          started_on: "2026-12-08",
          cleared_on: "2026-12-14",
          invoices: [{ number: "INV-2026-0006", amount: 95_000, paid: true }],
        },
      }),
      "said bank payment PAY-2026-0004 from Harbor & Pine Dental cleared",
      "$950.00 by Ledyard Bank ••3307 · To INV-2026-0006",
    ],
    [
      "a bank payment the bank returned, which Stripe told of, by what it came to, its bank, its invoices and why",
      entry(1, "payments.returned", {
        customer: harbor,
        details: {
          number: "PAY-2026-0004",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          invoices: [{ number: "INV-2026-0006", amount: 95_000 }],
          code: "insufficient_funds",
          reason: "The account had too little money in it.",
        },
      }),
      "said bank payment PAY-2026-0004 from Harbor & Pine Dental was returned",
      "$950.00 by Ledyard Bank ••3307 · To INV-2026-0006 · Why: The account had too little money in it.",
    ],
    [
      "a bank payment the bank returned without saying why",
      entry(1, "payments.returned", {
        customer: harbor,
        details: {
          number: "PAY-2026-0004",
          customer: "Harbor & Pine Dental",
          amount: 95_000,
          currency: "USD",
          method: "bank_account",
          bank: "Ledyard Bank",
          last4: "3307",
          invoices: [{ number: "INV-2026-0006", amount: 95_000 }],
          code: "",
          reason: "",
        },
      }),
      "said bank payment PAY-2026-0004 from Harbor & Pine Dental was returned",
      "$950.00 by Ledyard Bank ••3307 · To INV-2026-0006",
    ],
    [
      "a payment the card holder's bank disputed, which Stripe told of, by what it came to and its card",
      entry(1, "payments.disputed", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          currency: "USD",
          method: "card",
          reference: "",
          card: "mastercard",
          last4: "5100",
          provider: "stripe",
          was: "succeeded",
        },
      }),
      "said payment PAY-2026-0397 from Harbor & Pine Dental was disputed",
      "$220.00 by Mastercard ••5100",
    ],
    [
      "a dispute the card holder's bank decided for the business, by what the payment came to and its card",
      entry(1, "payments.dispute_won", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          currency: "USD",
          method: "card",
          reference: "",
          card: "mastercard",
          last4: "5100",
          provider: "stripe",
          dispute: "du_1QdL2c",
          now: "succeeded",
        },
      }),
      "said the dispute of payment PAY-2026-0397 from Harbor & Pine Dental was won",
      "$220.00 by Mastercard ••5100",
    ],
    [
      "an inquiry the card holder's bank closed with no dispute, by what the payment came to and its card",
      entry(1, "payments.inquiry_closed", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          currency: "USD",
          method: "card",
          reference: "",
          card: "mastercard",
          last4: "5100",
          provider: "stripe",
          dispute: "du_1QdL2c",
          now: "succeeded",
        },
      }),
      "said the inquiry into payment PAY-2026-0397 from Harbor & Pine Dental closed with no dispute",
      "$220.00 by Mastercard ••5100",
    ],
    [
      "a lost dispute reversed, by the money that came back, the invoices it paid again and the credit it left",
      entry(1, "payments.dispute_reversed", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          fee: 0,
          currency: "USD",
          card: "mastercard",
          last4: "5100",
          provider: "stripe",
          dispute: "du_1QdL2c",
          settled: true,
          invoices: [{ number: "INV-2026-0006", amount: 20_000, paid: true }],
          now: "succeeded",
          unapplied: 2_000,
        },
      }),
      "said the lost dispute of payment PAY-2026-0397 from Harbor & Pine Dental was reversed",
      "$220.00 came back · To INV-2026-0006 · $20.00 kept as account credit",
    ],
    [
      "a lost dispute reversed after its invoices changed, its money to record by hand",
      entry(1, "payments.dispute_reversed", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          fee: 0,
          currency: "USD",
          provider: "stripe",
          dispute: "du_1QdL2c",
          settled: false,
        },
      }),
      "said the lost dispute of payment PAY-2026-0397 from Harbor & Pine Dental was reversed",
      "$220.00 came back · To record by hand",
    ],
    [
      "a lost dispute reversed whose currency is not one, with nothing said of it",
      entry(1, "payments.dispute_reversed", {
        customer: harbor,
        details: { number: "PAY-2026-0397", amount: 22_000, currency: "usd", settled: false },
      }),
      "said the lost dispute of payment PAY-2026-0397 from Harbor & Pine Dental was reversed",
      "",
    ],
    [
      "a dispute lost for more than was left of the payment, by what was recorded lost, to check at the provider",
      entry(1, "payments.dispute_over", {
        actor_kind: "system",
        actor_name: "Stripe",
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 23_500,
          currency: "USD",
          left: 22_000,
          over: 1_500,
          provider: "stripe",
          dispute: "du_1QdL2c",
        },
      }),
      "said the dispute of payment PAY-2026-0397 from Harbor & Pine Dental was lost for more than was left of it",
      "$220.00 recorded lost, all that was left · Stripe usually gives back what was refunded before: check the " +
        "dispute there",
    ],
    [
      "a dispute lost in another currency than the payment's, by what it was lost for in its own",
      entry(1, "payments.dispute_currency", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 21_500,
          currency: "EUR",
          paid_in: "USD",
          provider: "stripe",
          dispute: "du_1QdL2c",
        },
      }),
      "said the dispute of payment PAY-2026-0397 from Harbor & Pine Dental was lost in another currency",
      "€215.00, nothing taken off it",
    ],
    [
      "money a dispute lost took back, why said as the reason's words",
      entry(1, "payments.refunded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0397",
          customer: "Harbor & Pine Dental",
          amount: 22_000,
          currency: "USD",
          reason: "dispute_lost",
          note: "",
          invoices: [{ number: "INV-2026-0006", amount: 22_000, due: true }],
          provider: "stripe",
          provider_refund: "du_1QdL2c",
        },
      }),
      "refunded payment PAY-2026-0397 to Harbor & Pine Dental",
      "$220.00 · From INV-2026-0006 · Why: Dispute lost",
    ],
    [
      "money given back from a payment, by how much, the invoices it came off and why",
      entry(1, "payments.refunded", {
        customer: harbor,
        details: {
          number: "PAY-2026-0001",
          customer: "Harbor & Pine Dental",
          amount: 50_000,
          currency: "USD",
          reason: "customer_asked",
          note: "",
          invoices: [
            { number: "INV-2026-0004", amount: 20_000, due: true },
            { number: "INV-2026-0003", amount: 30_000, due: true },
          ],
        },
      }),
      "refunded payment PAY-2026-0001 to Harbor & Pine Dental",
      "$500.00 · From INV-2026-0004 and INV-2026-0003 · Why: Customer asked",
    ],
    [
      "money given back for a reason staff wrote, which is said in its place",
      entry(1, "payments.refunded", {
        details: {
          number: "PAY-2026-0002",
          customer: "Kestrel Law",
          amount: 4_000,
          currency: "USD",
          reason: "other",
          note: "Booking widget dropped from the project",
          invoices: [{ number: "INV-2026-0001", amount: 4_000, due: true }],
        },
      }),
      "refunded payment PAY-2026-0002 to Kestrel Law",
      "$40.00 · From INV-2026-0001 · Why: Booking widget dropped from the project",
    ],
    [
      "a refund that records nothing more",
      entry(1, "payments.refunded", { details: { reason: "lost" } }),
      "refunded payment  to ",
      "",
    ],
    [
      "an autopay try the bank declined, by the invoice's number",
      entry(1, "payments.autopay_declined", {
        ...bySystem,
        customer: harbor,
        invoice: { id: 4, number: "INV-2026-0434", status: "due" },
        details: { number: "INV-2026-0434", customer: "Harbor & Pine Dental", attempt: 2, next: "2026-12-15" },
      }),
      "charged invoice INV-2026-0434 for Harbor & Pine Dental by autopay, and the bank declined it",
      "",
    ],
    [
      "autopay giving up on an invoice after its last try",
      entry(1, "payments.autopay_gave_up", { ...bySystem, customer: harbor, details: { number: "INV-2026-0434" } }),
      "stopped trying invoice INV-2026-0434 for Harbor & Pine Dental by autopay after the last try was declined",
      "",
    ],
    [
      "an autopay try PayPal declined, naming PayPal rather than a bank",
      entry(1, "payments.autopay_declined", {
        ...bySystem,
        customer: harbor,
        details: { number: "INV-2026-0434", customer: "Harbor & Pine Dental", method: "paypal", attempt: 1 },
      }),
      "charged invoice INV-2026-0434 for Harbor & Pine Dental by autopay, and PayPal declined it",
      "",
    ],
    [
      "staff asking for another card",
      entry(1, "payments.autopay_asked", { customer: harbor, details: { number: "INV-2026-0434" } }),
      "asked Harbor & Pine Dental for another card for invoice INV-2026-0434",
      "",
    ],
    [
      "staff asking for another bank account",
      entry(1, "payments.autopay_asked", {
        customer: harbor,
        details: { number: "INV-2026-0434", method: "bank_account" },
      }),
      "asked Harbor & Pine Dental for another bank account for invoice INV-2026-0434",
      "",
    ],
    [
      "staff asking for a PayPal account autopay could not charge to be updated",
      entry(1, "payments.autopay_asked", { customer: harbor, details: { number: "INV-2026-0434", method: "paypal" } }),
      "asked Harbor & Pine Dental to update PayPal for invoice INV-2026-0434",
      "",
    ],
    [
      "staff asking the customer to pay an invoice the bank wanted them to approve the payment of",
      entry(1, "payments.autopay_asked", {
        customer: harbor,
        details: { number: "INV-2026-0434", method: "card", code: "authentication_required" },
      }),
      "asked Harbor & Pine Dental to pay invoice INV-2026-0434 from its link",
      "",
    ],
    [
      "autopay paused after its last try at an invoice, naming the invoice",
      entry(1, "payments.autopay_paused", {
        ...bySystem,
        customer: harbor,
        details: { declined: true, invoice: "INV-2026-0434", method: "card", card: "visa", bank: "", last4: "0341" },
      }),
      "paused autopay for Harbor & Pine Dental after the last try at invoice INV-2026-0434 was declined",
      "Visa ••0341",
    ],
    [
      "a subscription autopay paused after its last try at one of its invoices",
      entry(1, "subscriptions.paused", {
        ...bySystem,
        customer: harbor,
        details: { name: "Managed IT", autopay: "INV-2026-0434" },
      }),
      "paused the subscription Managed IT for Harbor & Pine Dental after autopay's last try at invoice INV-2026-0434",
      "",
    ],
    [
      "account credit applied to an invoice, by how much, the payments it came from and what of it is left",
      entry(1, "payments.credit_applied", {
        customer: harbor,
        invoice: { id: 4, number: "INV-2026-0004", status: "due" },
        details: {
          number: "INV-2026-0004",
          customer: "Harbor & Pine Dental",
          amount: 70_000,
          currency: "USD",
          from: [
            { number: "PAY-2026-0002", amount: 50_000 },
            { number: "PAY-2026-0001", amount: 20_000 },
          ],
          paid: false,
          left: 5_500,
          how: "staff",
        },
      }),
      "applied account credit to invoice INV-2026-0004 for Harbor & Pine Dental",
      "$700.00 · From PAY-2026-0002 and PAY-2026-0001 · $55.00 of credit left",
    ],
    [
      "account credit applied as an invoice was sent, the last of it",
      entry(1, "payments.credit_applied", {
        ...bySystem,
        details: {
          number: "INV-2026-0005",
          customer: "Kestrel Law",
          amount: 3_000,
          currency: "USD",
          from: [{ number: "PAY-2026-0003", amount: 3_000 }, { amount: 1 }],
          paid: true,
          left: 0,
          how: "sent",
        },
      }),
      "applied account credit to invoice INV-2026-0005 for Kestrel Law",
      "$30.00 · From PAY-2026-0003 · $0.00 of credit left · Applied as the invoice was sent",
    ],
    [
      "a credit note's credit applied to an invoice as the credit note was issued",
      entry(1, "payments.credit_applied", {
        customer: harbor,
        invoice: { id: 2, number: "INV-2026-0002", status: "paid" },
        details: {
          number: "INV-2026-0002",
          customer: "Harbor & Pine Dental",
          amount: 6_000,
          currency: "USD",
          from: [{ number: "CN-2026-0002", amount: 6_000, credit_note: true }],
          paid: true,
          left: 0,
          how: "issued",
        },
      }),
      "applied account credit to invoice INV-2026-0002 for Harbor & Pine Dental",
      "$60.00 · From CN-2026-0002 · $0.00 of credit left · Applied as the credit note was issued",
    ],
    [
      "a credit note issued, to the customer it credits, by what it credits, as drawn",
      entry(1, "credit_notes.issued", {
        customer: { slug: "summit-peak-hoa", name: "Summit Peak HOA" },
        credit_note: { number: "CN-2026-0007" },
        details: {
          number: "CN-2026-0007",
          customer: "Summit Peak HOA",
          amount: 15_000,
          currency: "USD",
          reason: "Community website down Nov 12–14",
          to: ["board@summitpeak.example"],
        },
      }),
      "issued credit note CN-2026-0007 to Summit Peak HOA",
      "$150.00",
    ],
    [
      "a credit note issued that records no currency it can write money in",
      entry(1, "credit_notes.issued", {
        details: { number: "CN-2026-0007", customer: "Summit Peak HOA", amount: 15_000, currency: "dollars" },
      }),
      "issued credit note CN-2026-0007 to Summit Peak HOA",
      "",
    ],
    [
      "a credit note emailed to its customer again",
      entry(1, "credit_notes.sent", {
        credit_note: { number: "CN-2026-0007" },
        details: { number: "CN-2026-0007", customer: "Summit Peak HOA", to: ["board@summitpeak.example"] },
      }),
      "emailed credit note CN-2026-0007 to Summit Peak HOA again",
      "",
    ],
    [
      "a credit note's credit given back to its customer, by what went back",
      entry(1, "credit_notes.refunded", {
        credit_note: { number: "CN-2026-0006" },
        details: {
          number: "CN-2026-0006",
          customer: "Willow Creek Vineyard",
          amount: 21_000,
          currency: "USD",
          left: 0,
          payment: "PAY-2026-0222",
          method: "card",
          card: "mastercard",
          last4: "8812",
          online: true,
        },
      }),
      "refunded credit note CN-2026-0006 to Willow Creek Vineyard",
      "$210.00",
    ],
    [
      "a credit note voided, by what voiding took back",
      entry(1, "credit_notes.voided", {
        credit_note: { number: "CN-2026-0007" },
        details: { number: "CN-2026-0007", customer: "Summit Peak HOA", amount: 4_500, currency: "USD" },
      }),
      "voided credit note CN-2026-0007, to Summit Peak HOA",
      "$45.00",
    ],
    [
      "a credit note given back its share of an invoice voided, by how much",
      entry(1, "credit_notes.given_back", {
        credit_note: { number: "CN-2026-0007" },
        details: {
          number: "CN-2026-0007",
          invoice: "INV-2026-0042",
          invoice_id: 42,
          amount: 4_500,
          currency: "USD",
          void: false,
        },
      }),
      "gave credit note CN-2026-0007 back its share of voided invoice INV-2026-0042",
      "$45.00",
    ],
    [
      "a quote drafted, to the customer it is for, by what it is for and comes to once and every month",
      entry(1, "quotes.draft_made", {
        customer: harbor,
        quote: { number: "QUO-2026-0093", status: "draft" },
        details: {
          number: "QUO-2026-0093",
          title: "Second office",
          total: 913_895,
          monthly: 39_000,
          currency: "USD",
        },
      }),
      "drafted quote QUO-2026-0093 for Harbor & Pine Dental",
      "“Second office” · $9,138.95 once, then $390.00 a month",
    ],
    [
      "a quote changed, by what it came to before and after",
      entry(1, "quotes.draft_changed", {
        customer: harbor,
        details: {
          number: "QUO-2026-0093",
          title: "",
          total: 405_000,
          monthly: 0,
          total_before: 380_000,
          monthly_before: 15_000,
          currency: "USD",
        },
      }),
      "changed draft quote QUO-2026-0093 for Harbor & Pine Dental",
      "Was $3,800.00 once, then $150.00 a month, now $4,050.00 once",
    ],
    [
      "a quote deleted, which names it by the number it took",
      entry(1, "quotes.draft_deleted", {
        customer: harbor,
        details: { number: "QUO-2026-0094", title: "", total: 0, monthly: 0, currency: "USD" },
      }),
      "deleted draft quote QUO-2026-0094 for Harbor & Pine Dental",
      "$0.00 once",
    ],
    [
      "a quote sent, to the customer it is for, by what it is for and comes to, and what it came to before",
      entry(1, "quotes.sent_again", {
        customer: harbor,
        quote: { number: "QUO-2026-0090", status: "pending" },
        details: {
          number: "QUO-2026-0090",
          title: "Second office",
          total: 913_895,
          monthly: 39_000,
          total_before: 900_000,
          monthly_before: 39_000,
          currency: "USD",
          to: ["office@harborpine.example"],
        },
      }),
      "sent quote QUO-2026-0090 to Harbor & Pine Dental again",
      "“Second office” · Was $9,000.00 once, then $390.00 a month, now $9,138.95 once, then $390.00 a month",
    ],
    [
      "a quote viewed",
      entry(1, "quotes.viewed", { customer: harbor, details: { number: "QUO-2026-0090" } }),
      "viewed quote QUO-2026-0090",
      "",
    ],
    [
      "a quote reminded of",
      entry(1, "quotes.reminded", { customer: harbor, details: { number: "QUO-2026-0090" } }),
      "sent Harbor & Pine Dental a reminder for quote QUO-2026-0090",
      "",
    ],
    [
      "a quote extended",
      entry(1, "quotes.extended", {
        customer: harbor,
        details: { number: "QUO-2026-0086", title: "", total: 570_000, monthly: 0, currency: "USD" },
      }),
      "extended quote QUO-2026-0086 for Harbor & Pine Dental and sent it again",
      "$5,700.00 once",
    ],
    [
      "a quote sent first",
      entry(1, "quotes.sent", {
        customer: harbor,
        details: { number: "QUO-2026-0093", title: "", total: 405_000, monthly: 0, currency: "USD" },
      }),
      "sent quote QUO-2026-0093 to Harbor & Pine Dental",
      "$4,050.00 once",
    ],
    [
      "a quote's link renewed",
      entry(1, "quotes.link_renewed", { customer: harbor, details: { number: "QUO-2026-0090" } }),
      "asked for a fresh link to quote QUO-2026-0090",
      "",
    ],
    [
      "a quote approved for its customer, by who said yes, how and when",
      entry(1, "quotes.approved_for", {
        customer: harbor,
        details: {
          number: "QUO-2026-0090",
          title: "Second office",
          total: 913_895,
          monthly: 39_000,
          currency: "USD",
          by: "Dana Whitlock",
          how: "email",
          on: "2026-12-06",
        },
      }),
      "approved quote QUO-2026-0090 for Harbor & Pine Dental",
      "Approved by Dana Whitlock by email on Dec 6 · “Second office” · $9,138.95 once, then $390.00 a month",
    ],
    [
      "a quote approved for its customer, said in a way it does not know",
      entry(1, "quotes.approved_for", {
        customer: harbor,
        details: { number: "QUO-2026-0090", title: "", total: 0, monthly: 0, currency: "USD", by: "Dana", how: "fax" },
      }),
      "approved quote QUO-2026-0090 for Harbor & Pine Dental",
      "$0.00 once",
    ],
    [
      "a quote its customer approved, by the name they typed to sign it",
      entry(1, "quotes.approved", {
        customer: harbor,
        details: { number: "QUO-2026-0091", total: 913_895, monthly: 0, currency: "USD", typed: "Hannah Lee" },
      }),
      "approved quote QUO-2026-0091",
      "typed name: Hannah Lee",
    ],
    [
      "a quote its customer approved, with no name kept",
      entry(1, "quotes.approved", { customer: harbor, details: { number: "QUO-2026-0091" } }),
      "approved quote QUO-2026-0091",
      "",
    ],
    [
      "a quote its customer declined, saying why",
      entry(1, "quotes.declined", {
        customer: harbor,
        details: { number: "QUO-2026-0087", reason: "Going with our current vendor." },
      }),
      "declined quote QUO-2026-0087",
      "Why: Going with our current vendor.",
    ],
    [
      "a quote approved by the link staff copied",
      entry(1, "quotes.approved", {
        customer: harbor,
        details: { number: "QUO-2026-0091", typed: "Hannah Lee", through: "link", staff_link: true },
      }),
      "approved quote QUO-2026-0091",
      "typed name: Hannah Lee · By the link staff copied",
    ],
    [
      "a quote declined by the link staff copied",
      entry(1, "quotes.declined", {
        customer: harbor,
        details: { number: "QUO-2026-0087", reason: "Too dear.", through: "link", staff_link: true },
      }),
      "declined quote QUO-2026-0087",
      "Why: Too dear. · By the link staff copied",
    ],
    [
      "a quote its customer declined without saying why",
      entry(1, "quotes.declined", { customer: harbor, details: { number: "QUO-2026-0087", reason: "" } }),
      "declined quote QUO-2026-0087",
      "",
    ],
    [
      "a quote that records no sums it can write in money",
      entry(1, "quotes.draft_made", {
        customer: harbor,
        details: { number: "QUO-2026-0093", total: 100, monthly: "lots", currency: "USD" },
      }),
      "drafted quote QUO-2026-0093 for Harbor & Pine Dental",
      "",
    ],
    [
      "account credit applied that records no currency it can write money in",
      entry(1, "payments.credit_applied", { details: { amount: 3_000, currency: "dollars", left: 0, how: "sent" } }),
      "applied account credit to invoice  for ",
      "",
    ],
    [
      "account credit applied that records nothing but its currency",
      entry(1, "payments.credit_applied", { details: { currency: "USD", amount: "3000", from: "PAY-2026-0003" } }),
      "applied account credit to invoice  for ",
      "",
    ],
    [
      "money marked to give back kept as account credit after all, by how much",
      entry(1, "payments.kept_as_credit", {
        customer: harbor,
        details: { number: "PAY-2026-0002", customer: "Harbor & Pine Dental", amount: 7_500, currency: "USD" },
      }),
      "kept money to give back from payment PAY-2026-0002 as credit for Harbor & Pine Dental",
      "$75.00",
    ],
    [
      "money kept as account credit that records no currency it can write money in",
      entry(1, "payments.kept_as_credit", { details: { amount: 7_500, currency: "dollars" } }),
      "kept money to give back from payment  as credit for ",
      "",
    ],
    [
      "money kept as account credit that records no amount it can write",
      entry(1, "payments.kept_as_credit", { details: { amount: "75.00", currency: "USD" } }),
      "kept money to give back from payment  as credit for ",
      "",
    ],
    [
      "a card saved to pay with in place of another, by what each is",
      entry(1, "payments.method_saved", {
        customer: harbor,
        details: {
          method: "card",
          card: "visa",
          bank: "",
          last4: "4242",
          replaces: { method: "card", card: "mastercard", bank: "", last4: "4444" },
        },
      }),
      "saved a payment method for Harbor & Pine Dental",
      "Visa ••4242 · In place of Mastercard ••4444",
    ],
    [
      "a saved card taken off for another, by what each is",
      entry(1, "payments.method_removed", {
        customer: harbor,
        details: {
          method: "card",
          card: "mastercard",
          bank: "",
          last4: "4444",
          replaced_by: { method: "bank_account", card: "", bank: "TEST BANK", last4: "6789" },
        },
      }),
      "removed a payment method Harbor & Pine Dental had saved",
      "Mastercard ••4444 · Replaced by TEST BANK ••6789",
    ],
    [
      "a saved bank account removed, by its bank",
      entry(1, "payments.method_removed", {
        customer: harbor,
        details: { method: "bank_account", card: "", bank: "TEST BANK", last4: "6789", replaced_by: "nothing" },
      }),
      "removed a payment method Harbor & Pine Dental had saved",
      "TEST BANK ••6789",
    ],
    [
      "autopay turned on, by the method it charges",
      entry(1, "payments.autopay_on", {
        customer: harbor,
        details: { method: "card", card: "visa", bank: "", last4: "4242", charge_on: "issued", agreement: 3 },
      }),
      "turned on autopay for Harbor & Pine Dental",
      "Visa ••4242",
    ],
    [
      "autopay turned on with a PayPal account, by its address, as drawn",
      entry(1, "payments.autopay_on", {
        customer: harbor,
        details: { method: "paypal", card: "", bank: "", last4: "", email: "stay@blueheroninn.example" },
      }),
      "turned on autopay for Harbor & Pine Dental with their PayPal account",
      "stay@blueheroninn.example",
    ],
    [
      "autopay turned on with a support code, by who read it back",
      entry(1, "payments.autopay_on", {
        customer: harbor,
        details: {
          method: "card",
          card: "visa",
          bank: "",
          last4: "4242",
          how: "support_code",
          read_by: "Dana Whitlock",
        },
      }),
      "turned on autopay for Harbor & Pine Dental",
      "with the support code Dana Whitlock read back",
    ],
    [
      "a support code sent, to the account owner's address",
      entry(1, "payments.code_sent", {
        customer: harbor,
        details: { method: "card", card: "visa", bank: "", last4: "4242", to: "office@harborpine.example" },
      }),
      "sent a support code to Harbor & Pine Dental to turn on autopay",
      "Sent to office@harborpine.example",
    ],
    [
      "a support code sent, with no address said",
      entry(1, "payments.code_sent", { customer: harbor, details: {} }),
      "sent a support code to Harbor & Pine Dental to turn on autopay",
      "",
    ],
    [
      "a payment method asked for, at the account owner's address",
      entry(1, "payments.method_asked", { customer: harbor, details: { to: "office@harborpine.example" } }),
      "asked Harbor & Pine Dental’s contact to add a payment method",
      "Sent to office@harborpine.example",
    ],
    [
      "a reminder that a saved card is about to expire, by the card and where it went",
      entry(1, "payments.expiry_reminded", {
        customer: harbor,
        details: {
          method: "card",
          card: "visa",
          bank: "",
          last4: "1881",
          to: "office@harborpine.example",
          ends_on: "2026-12-31",
        },
      }),
      "reminded Harbor & Pine Dental’s contact that a saved card is about to expire",
      "Visa ••1881 · Sent to office@harborpine.example",
    ],
    [
      "autopay moved, by the method it charges now",
      entry(1, "payments.autopay_moved", {
        customer: harbor,
        details: { method: "bank_account", card: "", bank: "TEST BANK", last4: "6789" },
      }),
      "moved autopay to another method for Harbor & Pine Dental",
      "TEST BANK ••6789",
    ],
    [
      "autopay's day changed",
      entry(1, "payments.autopay_day", {
        customer: harbor,
        details: { method: "card", card: "visa", bank: "", last4: "4242", charge_on: "due" },
      }),
      "changed the day autopay charges Harbor & Pine Dental",
      "Visa ••4242",
    ],
    [
      "autopay turned off, by the method it charged",
      entry(1, "payments.autopay_off", { customer: harbor, details: { method_name: "Visa ••4242", agreement: 3 } }),
      "turned off autopay for Harbor & Pine Dental",
      "Visa ••4242",
    ],
    [
      "autopay turned off, with no method said",
      entry(1, "payments.autopay_off", { customer: harbor, details: {} }),
      "turned off autopay for Harbor & Pine Dental",
      "",
    ],
    [
      "autopay paused, by the method that went",
      entry(1, "payments.autopay_paused", {
        customer: harbor,
        details: { method: "card", card: "mastercard", bank: "", last4: "4444", method_name: "Mastercard ••4444" },
      }),
      "paused autopay for Harbor & Pine Dental, its method gone",
      "Mastercard ••4444",
    ],
    [
      "a subscription made, by what it bills and how often",
      entry(1, "subscriptions.made", {
        customer: harbor,
        subscription: { id: 7, name: "Website care" },
        details: { name: "Website care", amount: 95_000, currency: "USD", every_count: 1, every_unit: "months" },
      }),
      "made the subscription Website care for Harbor & Pine Dental",
      "$950.00 a month",
    ],
    [
      "a subscription a quote's approval made",
      entry(1, "subscriptions.made", {
        customer: harbor,
        details: {
          name: "Hosting",
          amount: 15_000,
          currency: "USD",
          every_count: 1,
          every_unit: "months",
          quote: "QUO-2026-0090",
        },
      }),
      "made the subscription Hosting for Harbor & Pine Dental",
      "From quote QUO-2026-0090 · $150.00 a month",
    ],
    [
      "a subscription changed, by what it billed before, named as it was when it is no more",
      entry(1, "subscriptions.changed", {
        customer: harbor,
        details: {
          name: "Managed hosting",
          amount: 120_000,
          amount_before: 90_000,
          currency: "USD",
          every_count: 3,
          every_unit: "months",
        },
      }),
      "changed the subscription Managed hosting for Harbor & Pine Dental",
      "Was $900.00, now $1,200.00 a quarter",
    ],
    [
      "a subscription changed that records no schedule it can say",
      entry(1, "subscriptions.changed", {
        customer: harbor,
        details: { name: "Backups", amount: 12_000, currency: "EUR", every_count: 2, every_unit: "fortnights" },
      }),
      "changed the subscription Backups for Harbor & Pine Dental",
      "",
    ],
    [
      "a subscription made that records no amount it can write",
      entry(1, "subscriptions.made", {
        customer: harbor,
        details: { name: "Backups", amount: "120.00", currency: "EUR", every_count: 2, every_unit: "weeks" },
      }),
      "made the subscription Backups for Harbor & Pine Dental",
      "",
    ],
    [
      "a subscription ended, by whoever ended it",
      entry(1, "subscriptions.ended", {
        customer: harbor,
        subscription: { id: 7, name: "Website care" },
        details: { name: "Website care", runs: 4 },
      }),
      "ended the subscription Website care for Harbor & Pine Dental",
      "",
    ],
    [
      "a run made by hand ahead of its day, by the day it was due",
      entry(1, "subscriptions.ran_now", {
        customer: harbor,
        subscription: { id: 7, name: "Website care" },
        details: { name: "Website care", run_on: "2027-01-01" },
      }),
      "ran the subscription Website care for Harbor & Pine Dental now",
      "The Jan 1, 2027 run",
    ],
    [
      "a scheduled subscription started by hand",
      entry(1, "subscriptions.started_now", {
        customer: harbor,
        details: { name: "Website care", run_on: "soon" },
      }),
      "started the subscription Website care for Harbor & Pine Dental now",
      "",
    ],
    [
      "a pause, by the day it lasts until",
      entry(1, "subscriptions.paused", {
        customer: harbor,
        details: { name: "Website care", until: "2027-02-15" },
      }),
      "paused the subscription Website care for Harbor & Pine Dental until Feb 15, 2027",
      "",
    ],
    [
      "a pause over, by the run that comes next",
      entry(1, "subscriptions.resumed", {
        customer: harbor,
        details: { name: "Website care", next_run_on: "2027-03-01" },
      }),
      "resumed the subscription Website care for Harbor & Pine Dental",
      "Next run Mar 1, 2027",
    ],
    [
      "a run skipped, by its day, with the next, why and that the customer was told",
      entry(1, "subscriptions.skipped", {
        customer: harbor,
        details: {
          name: "Website care",
          skipped: "2027-01-01",
          next_run_on: "2027-02-01",
          why: "Closed for renovations",
          told: true,
        },
      }),
      "skipped the Jan 1, 2027 run of Website care for Harbor & Pine Dental",
      "Next run Feb 1, 2027 · “Closed for renovations” · The customer was emailed",
    ],
    [
      "a run skipped quietly, for no reason given",
      entry(1, "subscriptions.skipped", {
        customer: harbor,
        details: { name: "Website care", skipped: "2027-01-01", next_run_on: "2027-02-01", why: "", told: false },
      }),
      "skipped the Jan 1, 2027 run of Website care for Harbor & Pine Dental",
      "Next run Feb 1, 2027",
    ],
    [
      "an end set for later, by the last day it may run on",
      entry(1, "subscriptions.end_set", {
        customer: harbor,
        details: { name: "Website care", ends_on: "2027-03-15" },
      }),
      "set the subscription Website care for Harbor & Pine Dental to end on Mar 15, 2027",
      "",
    ],
    [
      "a quote's start moved to a later run, with the run it was to start with",
      entry(1, "subscriptions.start_moved", {
        customer: harbor,
        details: { name: "Website care", number: "QUO-2026-0091", from: "2027-01-01", starts_on: "2027-03-01" },
      }),
      "moved the start of quote QUO-2026-0091 on Website care for Harbor & Pine Dental to Mar 1, 2027",
      "It was to start Jan 1, 2027",
    ],
    [
      "a cancellation in the portal, by the day it runs to, with the reason given",
      entry(1, "subscriptions.cancelled", {
        customer: harbor,
        subscription: { id: 7, name: "Website care" },
        details: { name: "Website care", ends_on: "2026-12-31", reason: "Moving to a yearly plan" },
      }),
      "cancelled the subscription Website care for Harbor & Pine Dental, which runs to Dec 31",
      "“Moving to a yearly plan”",
    ],
    [
      "a cancellation with no reason given",
      entry(1, "subscriptions.cancelled", {
        customer: harbor,
        details: { name: "Website care", ends_on: "2026-12-31", reason: "" },
      }),
      "cancelled the subscription Website care for Harbor & Pine Dental, which runs to Dec 31",
      "",
    ],
    [
      "a cancellation undone by staff, by the run it makes next, with how the customer asked",
      entry(1, "subscriptions.kept", {
        customer: harbor,
        details: { name: "Website care", next_run_on: "2027-01-01", how: "By phone, Dec 12" },
      }),
      "kept the subscription Website care for Harbor & Pine Dental going",
      "Next run Jan 1, 2027 · “By phone, Dec 12”",
    ],
    [
      "a cancellation undone in the portal",
      entry(1, "subscriptions.kept", { customer: harbor, details: { name: "Website care", next_run_on: "soon" } }),
      "kept the subscription Website care for Harbor & Pine Dental going",
      "",
    ],
    [
      "a change asked for, by its kind, the day it would start from and what more was said",
      entry(1, "subscriptions.change_asked", {
        customer: harbor,
        details: { name: "Website care", what: "add", from: "2027-01-01", more: "Two more seats" },
      }),
      "asked for a change to the subscription Website care for Harbor & Pine Dental",
      "Add seats or services · From Jan 1, 2027 · “Two more seats”",
    ],
    [
      "a change asked for of a kind it does not know, from no day, with nothing more",
      entry(1, "subscriptions.change_asked", {
        customer: harbor,
        details: { name: "Website care", what: "retire", from: "", more: "" },
      }),
      "asked for a change to the subscription Website care for Harbor & Pine Dental",
      "",
    ],
    [
      "the morning's runs, by the month they ran in and what they made",
      entry(1, "subscriptions.ran", { details: { invoices: 28, sent: 26, drafts: 2, on: "2026-12-01" } }),
      "invoiced December’s subscriptions",
      "28 invoices, 26 emailed, 2 kept as drafts",
    ],
    [
      "a run that kept one draft, and emailed none",
      entry(1, "subscriptions.ran", { details: { invoices: 1, sent: 0, drafts: 1, on: "2026-11-15" } }),
      "invoiced November’s subscriptions",
      "1 invoice, 1 kept as a draft",
    ],
    [
      "runs that recorded nothing they can say",
      entry(1, "subscriptions.ran", { details: { invoices: "many", on: "soon" } }),
      "invoiced the subscriptions due",
      "",
    ],
    [
      "an invoice a subscription's run made, by the subscription, its title said once",
      entry(1, "invoices.draft_made", {
        customer: harbor,
        details: { title: "Website care", subscription: "Website care", total: 95_000, currency: "USD" },
      }),
      "drafted an invoice for Harbor & Pine Dental",
      "From the subscription Website care · $950.00",
    ],
    [
      "an invoice a quote's approval made, by the quote",
      entry(1, "invoices.draft_made", {
        customer: harbor,
        details: { title: "Second office", quote: "QUO-2026-0090", total: 913_895, currency: "USD" },
      }),
      "drafted an invoice for Harbor & Pine Dental",
      "From quote QUO-2026-0090 · “Second office” · $9,138.95",
    ],
    ["an action with no words yet", entry(1, "invoices.paid"), "did invoices.paid", ""],
    ["an action that is not a name", entry(1, "staff"), "did staff", ""],
  ])("says %s", (_, e, what, detail) => {
    expect(said(e)).toEqual([what, detail]);
  });

  it("says the day a state's new rate starts, with its year when it is not this year's", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    try {
      const changed = (from: unknown) =>
        said(entry(1, "taxes.region_rate_changed", { details: { region: "VT", before: "6", after: "6.5", from } }));
      expect(changed("2027-01-01")).toEqual(["changed Vermont’s sales tax from 6% to 6.5%", "From Jan 1, 2027"]);
      expect(changed("2026-12-20")).toEqual(["changed Vermont’s sales tax from 6% to 6.5%", "From Dec 20"]);
      expect(changed("soon")[1]).toBe("");
      expect(changed(undefined)[1]).toBe("");
    } finally {
      vi.useRealTimers();
    }
  });

  it("says when a send later goes, or was to go, as a day and a time where the business is, and why it was not made", () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
    try {
      const details = { title: "Website care, December", total: 103_869, currency: "USD", at: "2026-12-09T08:00" };
      expect(
        said(
          entry(1, "invoices.scheduled", {
            customer: harbor,
            details: { ...details, to: ["billing@harborpine.example", "dana@harborpine.example"] },
          }),
        ),
      ).toEqual([
        "scheduled an invoice for Harbor & Pine Dental to be sent",
        "“Website care, December” · $1,038.69 · Sends Wed, Dec 9, 8:00 AM · To billing@harborpine.example and dana@harborpine.example",
      ]);
      expect(said(entry(1, "invoices.unscheduled", { customer: harbor, details: { ...details, title: "" } }))).toEqual([
        "cancelled sending an invoice for Harbor & Pine Dental",
        "$1,038.69 · Was to be sent Wed, Dec 9, 8:00 AM",
      ]);
      const problem = "Harbor & Pine Dental is archived: bring them back to send them an invoice.";
      expect(
        said(
          entry(1, "invoices.not_sent", {
            ...bySystem,
            customer: harbor,
            details: { ...details, at: "2027-01-04T08:00", problem },
          }),
        ),
      ).toEqual([
        "could not send an invoice for Harbor & Pine Dental as scheduled",
        `“Website care, December” · $1,038.69 · Was to be sent Mon, Jan 4, 2027, 8:00 AM · Why: ${problem}`,
      ]);
      // A time that is not a day and a time, and an entry that records nothing more, say what they can.
      expect(said(entry(1, "invoices.scheduled", { customer: harbor, details: { at: "tomorrow" } }))[1]).toBe("");
      expect(said(entry(1, "invoices.not_sent"))[1]).toBe("");
    } finally {
      vi.useRealTimers();
    }
  });

  it("reads details that are not what the action records as missing", () => {
    expect(said(entry(1, "staff.locked", { details: { name: 7, until: 5 } }))).toEqual(["locked ’s account", ""]);
    expect(said(entry(1, "staff.password_reset", { details: { signed_out: 1.5 } }))).toEqual([
      "chose a new password with a reset link",
      "",
    ]);
    expect(said(entry(1, "staff.reset_sent", { details: { name: "Lee Chen" } }))[1]).toBe("");
    expect(said(entry(1, "staff.added", { details: { name: "Lee Chen" } }))[1]).toBe("");
    expect(
      said(entry(1, "settings.changed", { details: { changes: [setting("phone"), "phone", ["phone"], null] } })),
    ).toEqual(["changed the phone number", ""]);
    expect(said(entry(1, "mail.tested"))[1]).toBe("");
    expect(said(entry(1, "customers.changed", { details: { fields: ["phone", 3] } }))[0]).toBe(
      "changed ’s phone number",
    );
    // An invoice's total is a whole number of minor units in a currency's code, and one before it as well.
    for (const details of [
      { total: 50_000.5, currency: "USD" },
      { total: "50000", currency: "USD" },
      { total: 50_000, currency: "dollars" },
      { total: 50_000 },
    ]) {
      expect(said(entry(1, "invoices.draft_made", { customer: harbor, details }))[1]).toBe("");
    }
    expect(
      said(entry(1, "invoices.draft_changed", { details: { total: 50_000, total_before: "1", currency: "USD" } }))[1],
    ).toBe("$500.00");
    // A price is a whole number of minor units, never less than nothing, in a currency's code.
    for (const details of [
      { price_before: 79.5, price_after: 8500, currency: "USD" },
      { price_before: 7900, price_after: -1, currency: "USD" },
      { price_before: "7900", price_after: 8500, currency: "USD" },
      { price_before: 7900, price_after: 8500, currency: "dollars" },
      { price_before: 7900, price_after: 8500 },
    ]) {
      expect(said(entry(1, "products.changed", { details: { ...details, fields: ["price"] } }))[1]).toBe("");
    }
    // A payment's amount is a whole number of minor units, never less than nothing, in a currency's code; the
    // invoices it paid are each said by a number, and one without is passed over.
    for (const details of [
      { amount: 500.5, currency: "USD" },
      { amount: -1, currency: "USD" },
      { amount: "50000", currency: "USD" },
      { amount: 50_000, currency: "dollars" },
      { amount: 50_000 },
      { invoices: "INV-2026-0001" },
      { invoices: ["INV-2026-0001", null, [], { number: 4 }, { amount: 50_000 }] },
    ]) {
      expect(said(entry(1, "payments.recorded", { details: { method: "cash", ...details } }))[1]).toBe("");
    }
    expect(
      said(entry(1, "payments.recorded", { details: { invoices: [{ number: 4 }, { number: "INV-2026-0002" }] } }))[1],
    ).toBe("To INV-2026-0002");
  });

  it("names each area, and one with no words by its name", () => {
    const w = words();
    expect(
      ["sign_ins", "settings", "quotes", "invoices", "payments", "customers", "products", "other", "billing"].map(
        w.area,
      ),
    ).toEqual(["Sign-ins", "Settings", "Quotes", "Invoices", "Payments", "Customers", "Products", "Other", "billing"]);
  });
});

describe("where an entry leads", () => {
  it("leads an entry about a customer to their page, for somebody who may see it", () => {
    const about = entry(1, "customers.added", { customer: harbor });
    expect(words().target(about)).toEqual({ name: "admin-customer", params: { slug: "harbor-pine-dental" } });
    expect(words(["records.read"]).target(about)).toBeNull();
    expect(words().target(entry(1, "staff.signed_in"))).toBeNull();
  });

  it("leads an entry about a draft to its editor, for the roles that write invoices, and otherwise to its customer", () => {
    const about = entry(1, "invoices.draft_made", {
      customer: harbor,
      invoice: { id: 4, number: "", status: "draft" },
    });
    const customer = { name: "admin-customer", params: { slug: "harbor-pine-dental" } };
    const writer: Permission[] = ["customers.read", "documents.write"];
    expect(words(writer).target(about)).toEqual({ name: "admin-invoice-draft", params: { id: "4" } });
    expect(words(["customers.read"]).target(about)).toEqual(customer);
    expect(words(writer, false).target(about)).toEqual(customer);
    // An invoice sent leads to its own page, for every role that may see customers, and a draft deleted since to its
    // customer. Where there is no invoice page, it leads to its customer too.
    const sent = { ...about, invoice: { id: 4, number: "INV-2026-0001", status: "due" } };
    const page = { name: "admin-invoice", params: { number: "INV-2026-0001" } };
    expect(words(writer).target(sent)).toEqual(page);
    expect(words(["customers.read"]).target(sent)).toEqual(page);
    expect(words(writer, false).target(sent)).toEqual(customer);
    expect(words(writer).target({ ...about, invoice: null })).toEqual(customer);
    expect(words(["records.read", "documents.write"]).target(about)).toBeNull();
  });

  it("leads an entry about a draft quote to its editor, for the roles that write quotes, and one sent to its page", () => {
    const about = entry(1, "quotes.draft_made", {
      customer: harbor,
      quote: { number: "QUO-2026-0093", status: "draft" },
    });
    const customer = { name: "admin-customer", params: { slug: "harbor-pine-dental" } };
    const writer: Permission[] = ["customers.read", "documents.write"];
    expect(words(writer).target(about)).toEqual({ name: "admin-quote-edit", params: { number: "QUO-2026-0093" } });
    expect(words(["customers.read"]).target(about)).toEqual(customer);
    expect(words(writer, false).target(about)).toEqual(customer);
    // A quote sent leads to its page, for every role that may see customers, where there is one; a draft deleted since
    // is no quote at all.
    const sent = { ...about, quote: { number: "QUO-2026-0093", status: "pending" } };
    const page = { name: "admin-quote", params: { number: "QUO-2026-0093" } };
    expect(words(writer).target(sent)).toEqual(page);
    expect(words(["customers.read"]).target(sent)).toEqual(page);
    expect(words(writer, false).target(sent)).toEqual(customer);
    expect(words(writer).target({ ...about, quote: null })).toEqual(customer);
  });

  it("leads an entry about a project to its page, the business's own too, and otherwise to its customer", () => {
    const about = entry(1, "projects.added", {
      customer: harbor,
      project: { id: 4, name: "Office move" },
      details: { name: "Office move" },
    });
    const page = { name: "admin-project", params: { id: "4" } };
    expect(words().target(about)).toEqual(page);
    expect(words().target({ ...about, customer: null })).toEqual(page);
    expect(words(["customers.read"], false).target(about)).toEqual({
      name: "admin-customer",
      params: { slug: "harbor-pine-dental" },
    });
    expect(words(["records.read"]).target(about)).toBeNull();
  });

  it("leads time to its day on Time for whoever logs time, and otherwise to its project", () => {
    const about = entry(1, "time.logged", {
      project: { id: 4, name: "Office move" },
      details: { name: "Office move", minutes: 90, worked_on: "2026-12-03" },
    });
    const day = { name: "admin-time", query: { day: "2026-12-03" } };
    const project = { name: "admin-project", params: { id: "4" } };
    const logs: Permission[] = ["customers.read", "time.log"];
    expect(words(logs).target(about)).toEqual(day);
    expect(words(logs).target({ ...about, action: "time.removed", project: null })).toEqual(day);
    expect(words(["customers.read"]).target(about)).toEqual(project);
    // A day that is not one leads where the project's entries do, and without Time's page, nowhere.
    expect(words(logs).target({ ...about, details: { worked_on: "Dec 3" } })).toEqual(project);
    expect(words(logs, false).target({ ...about, project: null })).toBeNull();
    expect(words(["records.read"]).target(about)).toBeNull();
  });

  it("leads a payment recorded or refunded to its own page, for somebody who may see customers, and otherwise to its customer", () => {
    const about = entry(1, "payments.recorded", { customer: harbor, details: { number: "PAY-2026-0001" } });
    expect(words().target(about)).toEqual({ name: "admin-payment", params: { number: "PAY-2026-0001" } });
    expect(words().target({ ...about, action: "payments.refunded" })).toEqual({
      name: "admin-payment",
      params: { number: "PAY-2026-0001" },
    });
    expect(words().target({ ...about, action: "payments.kept_as_credit" })).toEqual({
      name: "admin-payment",
      params: { number: "PAY-2026-0001" },
    });
    expect(words(["records.read"]).target(about)).toBeNull();
    // An entry that records no number, or where there is no payment page, leads to the customer it came from.
    const customer = { name: "admin-customer", params: { slug: "harbor-pine-dental" } };
    expect(words().target({ ...about, details: { number: 1 } })).toEqual(customer);
    expect(words(["customers.read"], false).target(about)).toEqual(customer);
  });

  it("leads account credit applied to an invoice to the invoice it paid, never to a payment by the invoice's number", () => {
    const about = entry(1, "payments.credit_applied", {
      customer: harbor,
      invoice: { id: 4, number: "INV-2026-0004", status: "due" },
      details: { number: "INV-2026-0004" },
    });
    expect(words().target(about)).toEqual({ name: "admin-invoice", params: { number: "INV-2026-0004" } });
    // Without the invoice, it leads to the customer it came from, and without the invoice page, there too.
    const customer = { name: "admin-customer", params: { slug: "harbor-pine-dental" } };
    expect(words().target({ ...about, invoice: null })).toEqual(customer);
    expect(words(["customers.read"], false).target(about)).toEqual(customer);
    expect(words(["records.read"]).target(about)).toBeNull();
  });

  it("leads autopay's tries at an invoice to the invoice, never to a payment by the invoice's number", () => {
    for (const action of ["payments.autopay_declined", "payments.autopay_gave_up", "payments.autopay_asked"]) {
      const about = entry(1, action, {
        customer: harbor,
        invoice: { id: 4, number: "INV-2026-0434", status: "due" },
        details: { number: "INV-2026-0434" },
      });
      expect(words().target(about)).toEqual({ name: "admin-invoice", params: { number: "INV-2026-0434" } });
    }
  });

  it("leads an entry about a product to its window over the price list, for somebody who may see it", () => {
    const about = entry(1, "products.changed", { product: care });
    expect(words().target(about)).toEqual({ name: "admin-product", params: { slug: "web-care" } });
    expect(words(["records.read"]).target(about)).toBeNull();
  });

  it("says the page a change was made on, linked for somebody who may open it", () => {
    const w = words();
    const general = entry(1, "settings.changed", { details: { section: "general" } });
    expect(w.where(general)).toEqual({ label: "Settings › General", to: { name: "admin-settings-general" } });
    expect(w.where(entry(1, "settings.changed", { details: { section: "invoicing" } }))).toEqual({
      label: "Settings › Invoices & quotes",
      to: { name: "admin-settings-invoicing" },
    });
    expect(w.where(entry(1, "settings.changed", { details: { section: "autopay" } }))).toEqual({
      label: "Settings › Autopay & retries",
      to: { name: "admin-settings-autopay" },
    });
    // A section with no page yet is said by its name.
    expect(w.where(entry(1, "settings.changed", { details: { section: "projects" } }))).toEqual({
      label: "Settings › projects",
      to: null,
    });
    expect(w.where(entry(1, "counters.raised"))).toEqual({
      label: "Settings › Invoices & quotes",
      to: { name: "admin-settings-invoicing" },
    });
    expect(w.where(entry(1, "settings.changed"))).toBeNull();
    expect(w.where(entry(1, "mail.tested"))).toEqual({
      label: "Settings › Sending mail",
      to: { name: "admin-settings-mail" },
    });
    expect(w.where(entry(1, "staff.role_changed"))).toEqual({
      label: "Settings › Team",
      to: { name: "admin-settings-team" },
    });
    expect(w.where(entry(1, "staff.two_step_reset"))).toEqual({
      label: "Settings › Team",
      to: { name: "admin-settings-team" },
    });
    expect(w.where(entry(1, "staff.two_step_reset", { ...bySystem, details: { via: "command_line" } }))).toBeNull();
    expect(w.where(entry(1, "settings.changed", { details: { section: "signin" } }))).toEqual({
      label: "Settings › Staff sign-in",
      to: { name: "admin-settings-signin" },
    });
    expect(w.where(entry(1, "taxes.region_added"))).toEqual({
      label: "Settings › Taxes",
      to: { name: "admin-settings-taxes" },
    });
    expect(w.where(entry(1, "settings.field_removed"))).toEqual({
      label: "Settings › Custom fields",
      to: { name: "admin-settings-custom-fields" },
    });
    expect(w.where(entry(1, "settings.template_reset"))).toEqual({
      label: "Settings › Email templates",
      to: { name: "admin-settings-templates" },
    });
    expect(w.where(entry(1, "settings.changed", { details: { section: "taxes" } }))).toEqual({
      label: "Settings › Taxes",
      to: { name: "admin-settings-taxes" },
    });
    // A section named with an underscore has its page named with a hyphen.
    expect(w.where(entry(1, "settings.changed", { details: { section: "late_fees" } }))).toEqual({
      label: "Settings › Late fees",
      to: { name: "admin-settings-late-fees" },
    });
    // A payment provider's connection is changed on Payments.
    for (const provider of ["stripe", "paypal"]) {
      expect(w.where(entry(1, "settings.changed", { details: { section: provider } }))).toEqual({
        label: "Settings › Payments",
        to: { name: "admin-settings-payments" },
      });
    }
    expect(w.where(entry(1, "staff.added", { details: { via: "setup" } }))).toBeNull();
    expect(
      w.where(entry(1, "staff.temporary_password_set", { ...bySystem, details: { via: "command_line" } })),
    ).toBeNull();
    expect(w.where(entry(1, "staff.signed_in"))).toBeNull();
    // The person signed in is the page's, so somebody else is a page of their own.
    expect(words(["records.read"]).where(general)).toEqual({ label: "Settings › General", to: null });
  });

  it("says where a request came from, or that it was made on the server", () => {
    const w = words();
    expect(w.from(entry(1, "staff.signed_in"))).toBe("198.51.100.17");
    expect(w.from(entry(1, "staff.added", { ...bySystem, ip_address: "", details: { via: "command_line" } }))).toBe(
      "On the server",
    );
    expect(w.from(entry(1, "staff.locked", { ...bySystem, ip_address: "" }))).toBe("");
  });
});

describe("where a subscription's entry leads", () => {
  it("leads to the subscription's page where there is one, and otherwise to its customer", () => {
    const about = entry(1, "subscriptions.changed", {
      customer: harbor,
      subscription: { id: 7, name: "Website care" },
    });
    const customer = { name: "admin-customer", params: { slug: "harbor-pine-dental" } };
    expect(words().target(about)).toEqual(customer);
    useAdminSessionStore().me = { ...sam, permissions: ["customers.read"] };
    const Blank = { template: "<p>page</p>" };
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
        { path: "/customers/:slug", name: "admin-customer", component: Blank },
      ],
    });
    let got: ReturnType<typeof useEntryWords> | null = null;
    createApp(
      defineComponent({
        setup() {
          got = useEntryWords();
          return () => h("div");
        },
      }),
    )
      .use(i18n)
      .use(router)
      .mount(document.createElement("div"));
    expect(got!.target(about)).toEqual({ name: "admin-subscription", params: { id: "7" } });
    expect(got!.target({ ...about, subscription: null })).toEqual(customer);
  });
});

describe("where a credit note's entry leads", () => {
  it("leads to the credit note's page where there is one, even from an invoice it was applied to, and otherwise on", () => {
    const about = entry(1, "credit_notes.issued", {
      customer: harbor,
      invoice: { id: 2, number: "INV-2026-0002", status: "paid" },
      credit_note: { number: "CN-2026-0002" },
      details: { number: "CN-2026-0002" },
    });
    // Without its page, it leads where the invoice's entry would.
    expect(words().target(about)).toEqual({ name: "admin-invoice", params: { number: "INV-2026-0002" } });
    useAdminSessionStore().me = { ...sam, permissions: ["customers.read"] };
    const Blank = { template: "<p>page</p>" };
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
        { path: "/customers/:slug", name: "admin-customer", component: Blank },
      ],
    });
    let got: ReturnType<typeof useEntryWords> | null = null;
    createApp(
      defineComponent({
        setup() {
          got = useEntryWords();
          return () => h("div");
        },
      }),
    )
      .use(i18n)
      .use(router)
      .mount(document.createElement("div"));
    expect(got!.target(about)).toEqual({ name: "admin-credit-note", params: { number: "CN-2026-0002" } });
    expect(got!.target({ ...about, invoice: null, credit_note: null })).toEqual({
      name: "admin-customer",
      params: { slug: "harbor-pine-dental" },
    });
  });
});

describe("the colour of an entry's dot", () => {
  it("colours two-step sign-in turned on blue, as drawn, turned off amber, set up green and reset amber", () => {
    const turned = (before: boolean, after: boolean) =>
      entry(1, "settings.changed", { details: { section: "signin", changes: [setting("two_step", before, after)] } });
    expect(entryTone(turned(false, true))).toBe("accent");
    expect(entryTone(turned(true, false))).toBe("warn");
    expect(
      entryTone(entry(1, "settings.changed", { details: { section: "signin", changes: [setting("refuse_common")] } })),
    ).toBe("");
    expect(entryTone(entry(1, "staff.two_step_set_up"))).toBe("ok");
    expect(entryTone(entry(1, "staff.two_step_reset"))).toBe("warn");
  });

  it("colours a subscription made green, one changed not at all, its runs green, as drawn, and its end amber", () => {
    expect(entryTone(entry(1, "subscriptions.made"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.changed"))).toBe("");
    expect(entryTone(entry(1, "subscriptions.ran"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.ended"))).toBe("warn");
  });

  it("colours a run made or started by hand and a pause over green, and a pause, a skip and an end set amber", () => {
    expect(entryTone(entry(1, "subscriptions.ran_now"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.started_now"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.resumed"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.paused"))).toBe("warn");
    expect(entryTone(entry(1, "subscriptions.skipped"))).toBe("warn");
    expect(entryTone(entry(1, "subscriptions.end_set"))).toBe("warn");
  });

  it("colours a cancellation amber, one kept going green, and a change asked for blue", () => {
    expect(entryTone(entry(1, "subscriptions.cancelled"))).toBe("warn");
    expect(entryTone(entry(1, "subscriptions.kept"))).toBe("ok");
    expect(entryTone(entry(1, "subscriptions.change_asked"))).toBe("accent");
  });

  it("colours a late fee added amber, as the invoice's History does, and one taken off not at all", () => {
    expect(entryTone(entry(1, "invoices.late_fee_added"))).toBe("warn");
    expect(entryTone(entry(1, "invoices.late_fee_removed"))).toBe("");
  });

  it("colours a payment recorded green, as it does whatever adds, whatever it paid", () => {
    expect(entryTone(entry(1, "payments.recorded"))).toBe("ok");
    expect(entryTone(entry(1, "payments.paid_online"))).toBe("ok");
    expect(entryTone(entry(1, "payments.bank_started"))).toBe("accent");
    expect(entryTone(entry(1, "payments.cleared"))).toBe("ok");
    expect(entryTone(entry(1, "payments.returned"))).toBe("danger");
    expect(entryTone(entry(1, "payments.refunded"))).toBe("warn");
    expect(entryTone(entry(1, "payments.disputed"))).toBe("danger");
    expect(entryTone(entry(1, "payments.dispute_won"))).toBe("ok");
    expect(entryTone(entry(1, "payments.inquiry_closed"))).toBe("ok");
    expect(entryTone(entry(1, "payments.dispute_reversed", { details: { settled: true } }))).toBe("ok");
    expect(entryTone(entry(1, "payments.dispute_reversed", { details: { settled: false } }))).toBe("warn");
    expect(entryTone(entry(1, "payments.dispute_over"))).toBe("danger");
    expect(entryTone(entry(1, "payments.dispute_currency"))).toBe("danger");
    expect(entryTone(entry(1, "payments.method_saved"))).toBe("ok");
    expect(entryTone(entry(1, "payments.method_removed"))).toBe("warn");
    expect(entryTone(entry(1, "payments.autopay_on"))).toBe("ok");
    expect(entryTone(entry(1, "payments.autopay_moved"))).toBe("accent");
    expect(entryTone(entry(1, "payments.autopay_day"))).toBe("accent");
    expect(entryTone(entry(1, "payments.autopay_off"))).toBe("warn");
    expect(entryTone(entry(1, "payments.autopay_paused"))).toBe("warn");
    expect(entryTone(entry(1, "payments.code_sent"))).toBe("accent");
    expect(entryTone(entry(1, "payments.expiry_reminded"))).toBe("warn");
    expect(entryTone(entry(1, "payments.method_asked"))).toBe("accent");
    expect(entryTone(entry(1, "payments.credit_applied"))).toBe("ok");
    expect(entryTone(entry(1, "payments.autopay_declined"))).toBe("danger");
    expect(entryTone(entry(1, "payments.autopay_asked"))).toBe("accent");
    expect(entryTone(entry(1, "payments.kept_as_credit"))).toBe("ok");
    // A credit note issued gives money back, and one emailed again is sent, as an invoice is.
    expect(entryTone(entry(1, "quotes.draft_deleted"))).toBe("warn");
    expect(entryTone(entry(1, "quotes.draft_made"))).toBe("");
    expect(entryTone(entry(1, "credit_notes.issued"))).toBe("warn");
    expect(entryTone(entry(1, "credit_notes.sent"))).toBe("accent");
    expect(entryTone(entry(1, "credit_notes.refunded"))).toBe("warn");
    expect(entryTone(entry(1, "credit_notes.voided"))).toBe("danger");
    expect(entryTone(entry(1, "credit_notes.given_back"))).toBe("warn");
    expect(entryTone(entry(1, "payments.recorded", { details: { amount: 0, invoices: [] } }))).toBe("ok");
  });
});

describe("what a change changed", () => {
  it("shows each setting before and after, and never a secret", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "mail",
        changes: [
          setting("smtp_host", "", "smtp.harborpine.example"),
          setting("smtp_port", 25, 587),
          setting("customers_choose_currency", false, true),
          setting("currencies_offered", [], ["USD", "CAD"]),
          setting("debug_for", null, { minutes: 30 }),
          setting("reply_to", [{ name: "Billing" }], undefined),
          { setting: "smtp_password", secret: "typed" },
          { setting: "smtp_username", secret: "removed" },
        ],
        cleared: ["smtp_password", 4],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Mail server", before: "—", after: "smtp.harborpine.example" },
      { what: "Mail server’s port", before: "25", after: "587" },
      { what: "Currency choice for customers", before: "Off", after: "On" },
      { what: "Currencies offered", before: "—", after: "US dollar, Canadian dollar" },
      { what: "Length of debug logging", before: "—", after: '{"minutes":30}' },
      { what: "Reply-To address", before: '{"name":"Billing"}', after: "—" },
      { what: "Mail server’s password", before: "", after: "", secret: "A new one, typed" },
      { what: "Mail server’s username", before: "", after: "", secret: "Removed" },
      { what: "Mail server’s password", before: "", after: "", secret: "Removed" },
    ]);
  });

  it("says a value that is a code or a length of time as its settings page does", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 11, 7, 17, 0));
    const changed = (pairs: [string, unknown, unknown][]) =>
      words().changes(
        entry(1, "settings.changed", {
          details: { section: "general", changes: pairs.map(([name, before, after]) => setting(name, before, after)) },
        }),
      );
    try {
      expect(
        changed([
          ["time_zone", "UTC", "America/New_York"],
          ["date_format", "month_day_year", "day_month_year"],
          ["week_start", "sunday", "monday"],
          ["language", "en", "xx"],
          ["languages_offered", "en,de,es", "en,de"],
          ["languages_offered", ["en", "zh-CN"], ""],
          ["currency", "USD", "XYZ"],
          ["currencies_offered", ["USD", "QQQ"], []],
          ["currencies_offered", "USD", "USD,CAD"],
          ["smtp_security", "starttls", "none"],
          ["log_level", "info", "debug"],
          ["debug_for", "24h", "1h"],
          ["subscriptions_at", "06:00", "00:00"],
          ["card_expiry_at", "09:00", "18:30"],
          ["smtp_timeout", "1s", "15s"],
          ["keep_trying", "24h", "72h"],
          ["smtp_timeout", "soon", ""],
          ["keep_trying", "later", "36h"],
          ["address", "88 Commercial Street\nSuite 2\n\nPortland, ME", ""],
        ]).map((c) => [c.before, c.after]),
      ).toEqual([
        ["UTC", "Eastern"],
        ["Dec 7, 2026", "7 Dec 2026"],
        ["Sunday", "Monday"],
        ["English", "xx"],
        ["English, Deutsch, Español", "English, Deutsch"],
        ["English, 简体中文", "—"],
        ["US dollar", "XYZ"],
        ["US dollar, QQQ", "—"],
        ["US dollar", "US dollar, Canadian dollar"],
        ["STARTTLS", "None (a relay on this server)"],
        ["info", "debug"],
        ["Back to info after 1 day", "Back to info after 1 hour"],
        ["6:00 AM", "12:00 AM"],
        ["9:00 AM", "6:30 PM"],
        ["1 second", "15 seconds"],
        ["24 hours", "3 days"],
        ["soon", "—"],
        ["later", "36 hours"],
        ["88 Commercial Street, Suite 2, Portland, ME", "—"],
      ]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows a profile's details and a role before and after, and nothing for any other entry", () => {
    const w = words();
    expect(
      w.changes(
        entry(1, "staff.profile_changed", {
          details: { changes: [{ field: "name", before: "Sam Ortiz", after: "Sam Ortiz-Lee" }, { field: "pronouns" }] },
        }),
      ),
    ).toEqual([
      { what: "Name", before: "Sam Ortiz", after: "Sam Ortiz-Lee" },
      { what: "Pronouns", before: "—", after: "—" },
    ]);
    // The time zone they see times in, by its everyday name where it has one, and the business's by whose it is.
    const zones = (before: string, after: string) =>
      w.changes(entry(1, "staff.profile_changed", { details: { changes: [{ field: "time_zone", before, after }] } }));
    expect(zones("", "America/Chicago")).toEqual([
      { what: "Time zone", before: "The business's time zone", after: "Central" },
    ]);
    expect(zones("Asia/Kolkata", "")).toEqual([
      { what: "Time zone", before: "Asia/Kolkata", after: "The business's time zone" },
    ]);
    // The language they read admin in, by its own name, and their browser's while they have chosen none.
    const languages = (before: string, after: string) =>
      w.changes(entry(1, "staff.profile_changed", { details: { changes: [{ field: "language", before, after }] } }));
    expect(languages("", "pl")).toEqual([{ what: "Language", before: "their browser’s", after: "Polski" }]);
    expect(languages("pt-BR", "")).toEqual([
      { what: "Language", before: "Português (Brasil)", after: "their browser’s" },
    ]);
    expect(w.changes(entry(1, "staff.role_changed", { details: { before: "viewer", after: "billing" } }))).toEqual([
      { what: "Role", before: "Viewer", after: "Billing" },
    ]);
    expect(w.changes(entry(1, "staff.role_from_groups", { details: { before: "", after: "admin" } }))).toEqual([
      { what: "Role", before: "—", after: "Admin" },
    ]);
    expect(w.changes(entry(1, "staff.signed_in"))).toEqual([]);
  });

  it("shows a state's rate and a named rate's details before and after", () => {
    const w = words();
    expect(
      w.changes(entry(1, "taxes.eu_rate_reset", { details: { country: "DE", name: "VAT", before: "7", after: "19" } })),
    ).toEqual([{ what: "Rate", before: "7%", after: "19%" }]);
    expect(
      w.changes(entry(1, "taxes.region_rate_changed", { details: { region: "VT", before: "6", after: "6.5" } })),
    ).toEqual([{ what: "Rate", before: "6%", after: "6.5%" }]);
    expect(
      w.changes(
        entry(1, "taxes.rate_changed", {
          details: {
            name: "Sales tax",
            changes: [
              { field: "name", before: "Sales tax", after: "State sales tax" },
              { field: "rate", before: "6", after: "6.25" },
              { field: "default", before: false, after: true },
              { field: "colour", before: "red", after: "" },
            ],
          },
        }),
      ),
    ).toEqual([
      { what: "Name", before: "Sales tax", after: "State sales tax" },
      { what: "Rate", before: "6%", after: "6.25%" },
      { what: "Default rate", before: "Off", after: "On" },
      { what: "colour", before: "red", after: "—" },
    ]);
    expect(w.changes(entry(1, "taxes.region_rate_changed", { details: { before: null, after: 7 } }))).toEqual([
      { what: "Rate", before: "", after: "" },
    ]);
  });

  it("shows a product's price before and after, and nothing for a change that left it alone", () => {
    const w = words();
    const changed = (details: Record<string, unknown>) => w.changes(entry(1, "products.changed", { details }));
    expect(changed({ fields: ["price"], price_before: 7900, price_after: 8500, currency: "USD" })).toEqual([
      { what: "Price", before: "$79.00", after: "$85.00" },
    ]);
    expect(changed({ fields: ["sku"] })).toEqual([]);
  });

  it("shows a draft's total before and after a change, and nothing for a change that left it alone", () => {
    const w = words();
    const changed = (details: Record<string, unknown>) => w.changes(entry(1, "invoices.draft_changed", { details }));
    expect(changed({ total: 103_869, total_before: 100_800, currency: "USD" })).toEqual([
      { what: "Total", before: "$1,008.00", after: "$1,038.69" },
    ]);
    expect(changed({ total: 103_869, currency: "USD" })).toEqual([]);
    expect(changed({ total: "103869", total_before: 100_800, currency: "USD" })).toEqual([]);
    expect(
      w.changes(entry(1, "invoices.draft_made", { details: { total: 1, total_before: 2, currency: "USD" } })),
    ).toEqual([]);
  });

  it("shows a quote's sums before and after a change, and nothing for a change that left them alone", () => {
    const w = words();
    const changed = (details: Record<string, unknown>) => w.changes(entry(1, "quotes.draft_changed", { details }));
    const sums = { total: 405_000, monthly: 39_000, currency: "USD" };
    expect(changed({ ...sums, total_before: 380_000, monthly_before: 0 })).toEqual([
      { what: "Total", before: "$3,800.00 once", after: "$4,050.00 once, then $390.00 a month" },
    ]);
    expect(changed(sums)).toEqual([]);
    expect(changed({ ...sums, total_before: 380_000 })).toEqual([]);
  });

  it("shows the next number before and after a raise, and nothing when the entry does not say", () => {
    const w = words();
    const raised = (details: Record<string, unknown>) => w.changes(entry(1, "counters.raised", { details }));
    expect(raised({ number: "INV-2026-0500", first_skipped: "INV-2026-0436" })).toEqual([
      { what: "Next number", before: "INV-2026-0436", after: "INV-2026-0500" },
    ]);
    expect(raised({ number: "INV-2026-0500" })).toEqual([]);
  });

  it("says the invoicing settings as their page does", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "invoicing",
        changes: [
          setting("invoice_format", "INV-{year}-{number}", "{year}-{number}"),
          setting("invoice_digits", 4, 5),
          setting("restart_each_year", true, false),
          setting("payment_terms", 30, 0),
          setting("invoice_note", "", "Thank you."),
          setting("paper_size", "letter", "a4"),
          setting("attach_pdf", true, false),
          setting("pdf_name", "{number} {customer}.pdf", "{number}.pdf"),
          setting("stamps", true, false),
          setting("paper_size", "legal", ""),
          setting("invoice_digits", "four", 1),
        ],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Invoice number’s form", before: "INV-{year}-{number}", after: "{year}-{number}" },
      { what: "Invoice number’s digits", before: "4 digits", after: "5 digits" },
      { what: "Yearly restart of invoice numbers", before: "On", after: "Off" },
      { what: "Payment terms for new customers", before: "Net 30", after: "Due on receipt" },
      { what: "Note on invoices", before: "—", after: "Thank you." },
      { what: "Paper size", before: "Letter", after: "A4" },
      { what: "PDF attachment", before: "On", after: "Off" },
      { what: "PDF’s file name", before: "{number} {customer}.pdf", after: "{number}.pdf" },
      { what: "Stamps on documents", before: "On", after: "Off" },
      { what: "Paper size", before: "legal", after: "—" },
      { what: "Invoice number’s digits", before: "four", after: "1 digit" },
    ]);
  });

  it("says the taxes settings as their page does", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "taxes",
        changes: [
          setting("tax_by", "location", "one_rate"),
          setting("tax_prices", "before_tax", "including_tax"),
          setting("tax_rounding", "total", "line"),
          setting("tax_show_rates", true, false),
          setting("tax_invoice_heading", false, true),
          setting("tax_counts", "paid", "issued"),
          setting("tax_ask_certificate", false, true),
          setting("tax_eu_consumers", "their_rate", "our_rate"),
          setting("tax_by", "nowhere", ""),
        ],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Way tax is charged", before: "By location", after: "One rate everywhere" },
      { what: "Way prices are given", before: "Before tax", after: "Including tax" },
      { what: "Tax rounding", before: "On the taxable total", after: "On each line" },
      { what: "Rates on documents", before: "On", after: "Off" },
      { what: "Heading of invoices that charge tax", before: "Off", after: "On" },
      { what: "Day tax counts", before: "When paid", after: "When issued" },
      { what: "Certificate asked of exempt customers", before: "Off", after: "On" },
      {
        what: "VAT rate consumers in other EU countries pay",
        before: "Their own country’s rate",
        after: "Your own country’s rate",
      },
      { what: "Way tax is charged", before: "Nowhere", after: "—" },
    ]);
  });

  it("says the autopay settings as their page does", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "autopay",
        changes: [
          setting("support_code", true, false),
          setting("charge_on", "customer", "due"),
          setting("email_before_days", 3, 1),
          setting("retry_days", "3,7,14", "2,5"),
          setting("after_last", "uncollectible", "keep_due"),
          setting("expiry_reminder", 30, 0),
          setting("expiry_reminder", 0, 60),
          setting("charge_on", "weekly", ""),
        ],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Support code for staff", before: "On", after: "Off" },
      { what: "Day autopay charges", before: "Let each customer choose", after: "Always on the due date" },
      { what: "Days before a charge for its email", before: "3 days before", after: "1 day before" },
      { what: "Retry schedule", before: "3, 7 and 14 days", after: "2 and 5 days" },
      { what: "What happens after the last try", before: "Mark it uncollectible", after: "Keep it due" },
      { what: "Reminder before a card expires", before: "30 days before", after: "Off" },
      { what: "Reminder before a card expires", before: "Off", after: "60 days before" },
      { what: "Day autopay charges", before: "Weekly", after: "—" },
    ]);
  });

  it.each([
    ["3,7", "3,7,14", "3 and 7 days", "3, 7 and 14 days", "Autopay now tries 4 times in all."],
    ["3,7,14", "5", "3, 7 and 14 days", "5 days", "Autopay now tries 2 times in all."],
    ["3", "", "3 days", "Tried once", "Autopay now tries once: a declined charge is not tried again"],
    ["", "1", "Tried once", "1 day", "Autopay now tries 2 times in all."],
  ])("says the retry schedule changed from %j to %j, and what that did", (before, after, was, now, did) => {
    const changed = entry(1, "settings.changed", {
      details: { section: "autopay", changes: [setting("retry_days", before, after)] },
    });
    expect(words().what(changed)).toBe("changed the retry schedule");
    expect(words().changes(changed)).toEqual([{ what: "Retry schedule", before: was, after: now }]);
    expect(words().did(changed)).toContain(did);
    expect(words().did(changed)).toContain("Tries already made stay as they were");
  });

  it("says nothing of what a change did where the entry does not tell", () => {
    const other = entry(1, "settings.changed", {
      details: { section: "autopay", changes: [setting("email_before_days", 3, 1)] },
    });
    expect(words().did(other)).toBe("");
    expect(words().did(entry(2, "staff.signed_in"))).toBe("");
  });

  it("says staff sign-in's settings as its page does, on its page", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "signin",
        changes: [
          setting("password_length", 12, 16),
          setting("refuse_common", true, false),
          setting("lock_tries", 5, 3),
          setting("lock_minutes", 15, 1440),
          setting("lock_minutes", 90, 60),
          setting("reset_link_lasts", "15m", "1h"),
          setting("idle_after", "1h", "4h"),
          setting("session_lasts", "12h", "24h"),
        ],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Least length of a staff password", before: "12 characters", after: "16 characters" },
      { what: "Refusal of common passwords", before: "On", after: "Off" },
      { what: "Wrong tries before a lock", before: "5", after: "3" },
      { what: "Time an account is locked", before: "15 minutes", after: "24 hours" },
      { what: "Time an account is locked", before: "90 minutes", after: "1 hour" },
      { what: "Length of reset links", before: "15 minutes", after: "1 hour" },
      { what: "Time a session may go unused", before: "1 hour", after: "4 hours" },
      { what: "Longest time a session lasts", before: "12 hours", after: "24 hours" },
    ]);
    expect(words().where(changed)).toEqual({
      label: "Settings › Staff sign-in",
      to: { name: "admin-settings-signin" },
    });
  });

  it("says the branding as its page does", () => {
    const changed = entry(1, "settings.changed", {
      details: {
        section: "branding",
        changes: [
          setting("logo", 0, 12),
          setting("logo_dark", 13, 0),
          setting("icon", 14, 0),
          setting("accent", "#2F5BFF", "#197F64"),
          setting("accent", "#197f64", "#2f5bff"),
        ],
      },
    });
    expect(words().changes(changed)).toEqual([
      { what: "Logo", before: "BillCycle's logo", after: "Uploaded file 12" },
      { what: "Logo for dark grounds", before: "Uploaded file 13", after: "None" },
      { what: "Icon", before: "Uploaded file 14", after: "BillCycle's icon" },
      { what: "Accent colour", before: "#2F5BFF, signal blue", after: "#197F64" },
      { what: "Accent colour", before: "#197f64", after: "#2F5BFF, signal blue" },
    ]);
  });
});
