// SPDX-License-Identifier: Apache-2.0
import { defineAsyncComponent } from "vue";
import type { RouteRecordRaw } from "vue-router";

// Every page of admin, at its address within admin: the router puts admin's base in front (router/admin.ts), so a page
// here is /invoices, and a link to it is written that way. Each page is imported where its route is, as a function, so
// that its code is fetched when the page is first visited. What a route says of its page is declared in meta.ts.
export const adminRoutes: RouteRecordRaw[] = [
  // Getting in, drawn in the bare shell. Setup is the only page that opens while BillCycle has no account, and opens
  // only then (router/adminGuards.ts).
  {
    path: "/setup",
    name: "admin-setup",
    component: () => import("@/features/setup/SetupView.vue"),
    meta: { title: "setup.title" },
  },
  {
    path: "/sign-in",
    name: "admin-sign-in",
    component: () => import("@/features/signin/SignInView.vue"),
    meta: { title: "signIn.title" },
  },
  {
    path: "/password",
    name: "admin-password",
    component: () => import("@/features/signin/FirstPasswordView.vue"),
    meta: { title: "firstPassword.title" },
  },
  // Setting two-step sign-in up, at the first sign-in after it was turned on: the last step of signing in.
  {
    path: "/two-step",
    name: "admin-two-step",
    component: () => import("@/features/two-step/TwoStepSetUpView.vue"),
    meta: { title: "twoStep.setUp.title" },
  },
  // Forgot your password?, and the page the link it emails opens: open to anybody, signed in or not.
  {
    path: "/forgot",
    name: "admin-forgot",
    component: () => import("@/features/signin/ForgotView.vue"),
    meta: { title: "forgot.title" },
  },
  {
    path: "/reset",
    name: "admin-reset",
    component: () => import("@/features/signin/ResetView.vue"),
    meta: { title: "reset.title" },
  },
  // An email as it landed, drawn as a mail app shows it, outside admin's frame, as the drawing has it.
  {
    path: "/emails/:id(\\d+)",
    name: "admin-email-message",
    component: () => import("@/features/emails/EmailMessageView.vue"),
    meta: { title: "emails.message.title", signedIn: true, permission: "records.read" },
  },
  // A reminder, a scheduled invoice, a subscription's run or a quote's reminder Coming up lists, opened as it will be
  // sent, on the same page as an email that went.
  {
    path: "/emails/coming-up/reminders/:number/:day",
    name: "admin-email-coming-reminder",
    component: () => import("@/features/emails/EmailMessageView.vue"),
    meta: { title: "emails.message.title", signedIn: true, permission: "records.read" },
  },
  {
    path: "/emails/coming-up/invoices/:id(\\d+)",
    name: "admin-email-coming-invoice",
    component: () => import("@/features/emails/EmailMessageView.vue"),
    meta: { title: "emails.message.title", signedIn: true, permission: "records.read" },
  },
  {
    path: "/emails/coming-up/runs/:id(\\d+)/:day",
    name: "admin-email-coming-run",
    component: () => import("@/features/emails/EmailMessageView.vue"),
    meta: { title: "emails.message.title", signedIn: true, permission: "records.read" },
  },
  {
    path: "/emails/coming-up/quotes/:number",
    name: "admin-email-coming-quote",
    component: () => import("@/features/emails/EmailMessageView.vue"),
    meta: { title: "emails.message.title", signedIn: true, permission: "records.read" },
  },
  // Everything else, in admin's frame, for somebody signed in. The frame is handed the search box, which is a feature's,
  // as the frame sits below the features; its code is fetched once the frame is drawn, so it opens at once.
  {
    path: "/",
    component: () => import("@/components/AdminLayout.vue"),
    props: { search: defineAsyncComponent(() => import("@/features/search/SearchDialog.vue")) },
    meta: { signedIn: true },
    children: [
      // Where signing in lands, for every role.
      {
        path: "",
        name: "admin-home",
        component: () => import("@/features/home/HomeView.vue"),
        meta: { title: "home.title" },
      },
      {
        path: "profile",
        name: "admin-profile",
        component: () => import("@/features/profile/ProfileView.vue"),
        meta: { title: "profile.title" },
      },
      // Setting two-step sign-in up on a new phone, in a window over the profile, at an address of its own.
      {
        path: "profile/two-step",
        name: "admin-profile-two-step",
        component: () => import("@/features/profile/ProfileView.vue"),
        meta: { title: "profile.title" },
      },
      // Customers: the list, a customer's page with a tab at an address of its own, and the form that adds one or
      // changes one. The form for a new customer is at customers/new, which is why no customer's slug is ever "new".
      {
        path: "customers",
        name: "admin-customers",
        component: () => import("@/features/customers/CustomersView.vue"),
        meta: { title: "customers.title", permission: "customers.read" },
      },
      {
        path: "customers/new",
        name: "admin-customer-new",
        component: () => import("@/features/customers/CustomerEditView.vue"),
        meta: {
          title: "customers.new",
          permission: "customers.edit",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug",
        name: "admin-customer",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/invoices",
        name: "admin-customer-invoices",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/quotes",
        name: "admin-customer-quotes",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/subscriptions",
        name: "admin-customer-subscriptions",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/payments",
        name: "admin-customer-payments",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/credit",
        name: "admin-customer-credit",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/payment-methods",
        name: "admin-customer-methods",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/people",
        name: "admin-customer-people",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/projects",
        name: "admin-customer-projects",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/notes",
        name: "admin-customer-notes",
        component: () => import("@/features/customers/CustomerView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.read",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      {
        path: "customers/:slug/edit",
        name: "admin-customer-edit",
        component: () => import("@/features/customers/CustomerEditView.vue"),
        meta: {
          title: "customers.title",
          permission: "customers.edit",
          crumbs: [{ title: "customers.title", name: "admin-customers" }],
        },
      },
      // Quotes: the list; the editor, which writes a new one at quotes/new and changes a draft, or one waiting on its
      // customer as it is sent again, at quotes/{number}/edit, a quote having its number from its first save; and a
      // quote sent, on its own page at quotes/{number}. Reading is for everybody who sees the customers; writing, for
      // the roles that write invoices.
      {
        path: "quotes",
        name: "admin-quotes",
        component: () => import("@/features/quotes/QuotesView.vue"),
        meta: { title: "quotes.title", permission: "customers.read" },
      },
      {
        path: "quotes/new",
        name: "admin-quote-new",
        component: () => import("@/features/quotes/QuoteEditView.vue"),
        meta: {
          title: "quotes.new",
          permission: "documents.write",
          crumbs: [{ title: "quotes.title", name: "admin-quotes" }],
        },
      },
      {
        path: "quotes/:number",
        name: "admin-quote",
        component: () => import("@/features/quotes/QuoteView.vue"),
        meta: {
          title: "quotes.title",
          permission: "customers.read",
          crumbs: [{ title: "quotes.title", name: "admin-quotes" }],
        },
      },
      {
        path: "quotes/:number/edit",
        name: "admin-quote-edit",
        component: () => import("@/features/quotes/QuoteEditView.vue"),
        meta: {
          title: "quotes.title",
          permission: "documents.write",
          crumbs: [{ title: "quotes.title", name: "admin-quotes" }],
        },
      },
      // Invoices: the list, and the editor, which writes a new one at invoices/new and finishes a draft at
      // invoices/drafts/{id}. A draft has no number until it is sent, so it is found by its id. Reading the list is for
      // everybody who sees the customers; writing, for the roles that write invoices.
      {
        path: "invoices",
        name: "admin-invoices",
        component: () => import("@/features/invoices/InvoicesView.vue"),
        meta: { title: "invoices.title", permission: "customers.read" },
      },
      {
        path: "invoices/new",
        name: "admin-invoice-new",
        component: () => import("@/features/invoices/InvoiceEditView.vue"),
        meta: {
          title: "invoices.newTitle",
          permission: "documents.write",
          crumbs: [{ title: "invoices.title", name: "admin-invoices" }],
        },
      },
      {
        path: "invoices/drafts/:id(\\d+)",
        name: "admin-invoice-draft",
        component: () => import("@/features/invoices/InvoiceEditView.vue"),
        meta: {
          title: "invoices.draftTitle",
          permission: "documents.write",
          crumbs: [{ title: "invoices.title", name: "admin-invoices" }],
        },
      },
      // An invoice sent, at its number, which never holds a slash. "new" is never one: every number has the counter's
      // digits in it.
      {
        path: "invoices/:number",
        name: "admin-invoice",
        component: () => import("@/features/invoices/InvoiceView.vue"),
        meta: {
          title: "invoices.title",
          permission: "customers.read",
          crumbs: [{ title: "invoices.title", name: "admin-invoices" }],
        },
      },
      // Subscriptions: the list; one subscription's page at subscriptions/{id}, as it has no number of its own; and the
      // editor, which sets a new one up at subscriptions/new and changes one at subscriptions/{id}/edit. Reading is for
      // everybody who sees the customers; setting one up, for the roles that send invoices, which a subscription does.
      {
        path: "subscriptions",
        name: "admin-subscriptions",
        component: () => import("@/features/subscriptions/SubscriptionsView.vue"),
        meta: { title: "subscriptions.title", permission: "customers.read" },
      },
      {
        path: "subscriptions/new",
        name: "admin-subscription-new",
        component: () => import("@/features/subscriptions/SubscriptionEditView.vue"),
        meta: {
          title: "subscriptions.newTitle",
          permission: "invoices.send",
          crumbs: [{ title: "subscriptions.title", name: "admin-subscriptions" }],
        },
      },
      {
        path: "subscriptions/:id(\\d+)",
        name: "admin-subscription",
        component: () => import("@/features/subscriptions/SubscriptionView.vue"),
        meta: {
          title: "subscriptions.title",
          permission: "customers.read",
          crumbs: [{ title: "subscriptions.title", name: "admin-subscriptions" }],
        },
      },
      {
        path: "subscriptions/:id(\\d+)/edit",
        name: "admin-subscription-edit",
        component: () => import("@/features/subscriptions/SubscriptionEditView.vue"),
        meta: {
          title: "subscriptions.title",
          permission: "invoices.send",
          crumbs: [{ title: "subscriptions.title", name: "admin-subscriptions" }],
        },
      },
      // Credit notes: the list, with Account credit at ?show=credit; New credit note at credit-notes/new; and one credit
      // note at its number, which is never "new": every number has the counter's digits in it. Reading is for everybody
      // who sees the customers; issuing one, for the roles that void invoices, as a credit note takes back part of one.
      {
        path: "credit-notes",
        name: "admin-credit-notes",
        component: () => import("@/features/credit-notes/CreditNotesView.vue"),
        meta: { title: "creditNotes.title", permission: "customers.read" },
      },
      {
        path: "credit-notes/new",
        name: "admin-credit-note-new",
        component: () => import("@/features/credit-notes/CreditNoteNewView.vue"),
        meta: {
          title: "creditNotes.new",
          permission: "invoices.void",
          crumbs: [{ title: "creditNotes.title", name: "admin-credit-notes" }],
        },
      },
      {
        path: "credit-notes/:number",
        name: "admin-credit-note",
        component: () => import("@/features/credit-notes/CreditNoteView.vue"),
        meta: {
          title: "creditNotes.title",
          permission: "customers.read",
          crumbs: [{ title: "creditNotes.title", name: "admin-credit-notes" }],
        },
      },
      // Payments: the money that came in, recording a check, a transfer or cash at payments/new, and one payment at its
      // number, which never holds a slash and is never "new": every number has the counter's digits in it. Reading is
      // for everybody who sees the customers; recording, for the roles that record payments.
      {
        path: "payments",
        name: "admin-payments",
        component: () => import("@/features/payments/PaymentsView.vue"),
        meta: { title: "payments.title", permission: "customers.read" },
      },
      {
        path: "payments/new",
        name: "admin-payment-new",
        component: () => import("@/features/payments/PaymentNewView.vue"),
        meta: {
          title: "payments.new.title",
          permission: "payments.record",
          crumbs: [{ title: "payments.title", name: "admin-payments" }],
        },
      },
      {
        path: "payments/:number",
        name: "admin-payment",
        component: () => import("@/features/payments/PaymentView.vue"),
        meta: {
          title: "payments.title",
          permission: "customers.read",
          crumbs: [{ title: "payments.title", name: "admin-payments" }],
        },
      },
      // One of autopay's tries the bank declined, which Payments' Failed tab lists: by its invoice's number and its own
      // there, ATT-2 being 2. Its bar leads back to the Failed tab, which the page puts there itself (usePageTrail), as a
      // route's crumbs carry no query.
      {
        path: "payments/tries/:invoice/:attempt(\\d+)",
        name: "admin-payment-try",
        component: () => import("@/features/payments/TryView.vue"),
        meta: { title: "payments.title", permission: "customers.read" },
      },
      // Projects: the list, with New project in a window over it at projects/new; and one project's page at
      // projects/{id}, as a project has no number of its own. Reading is for everybody who sees the customers;
      // starting one, for the roles that manage projects.
      {
        path: "projects",
        name: "admin-projects",
        component: () => import("@/features/projects/ProjectsView.vue"),
        meta: { title: "projects.title", permission: "customers.read" },
      },
      {
        path: "projects/new",
        name: "admin-project-new",
        component: () => import("@/features/projects/ProjectsView.vue"),
        meta: { title: "projects.title", permission: "projects.manage" },
      },
      {
        path: "projects/:id(\\d+)",
        name: "admin-project",
        component: () => import("@/features/projects/ProjectView.vue"),
        meta: {
          title: "projects.title",
          permission: "customers.read",
          crumbs: [{ title: "projects.title", name: "admin-projects" }],
        },
      },
      // Time: the team's week, another week at ?week= and one day of it at ?day=, with Add time in a window over it at
      // ?add=1. Everybody who logs time sees everybody's.
      {
        path: "time",
        name: "admin-time",
        component: () => import("@/features/time/TimeView.vue"),
        meta: { title: "time.title", permission: "time.log" },
      },
      // Products: the price list, with each product in a window over it at an address of its own, and a new one at
      // products/new, which is why no product's slug is ever "new". Reading the list is for everybody who sees the
      // customers; adding one, for the roles that change products.
      {
        path: "products",
        name: "admin-products",
        component: () => import("@/features/products/ProductsView.vue"),
        meta: { title: "products.title", permission: "customers.read" },
      },
      {
        path: "products/new",
        name: "admin-product-new",
        component: () => import("@/features/products/ProductsView.vue"),
        meta: { title: "products.title", permission: "products.edit" },
      },
      {
        path: "products/:slug",
        name: "admin-product",
        component: () => import("@/features/products/ProductsView.vue"),
        meta: { title: "products.title", permission: "customers.read", stays: true },
      },
      // Reports: a tab to each report at an address of its own, for whoever reads the records; Reports alone opens the
      // first, Revenue.
      { path: "reports", redirect: { name: "admin-reports", params: { report: "revenue" } } },
      {
        path: "reports/:report(revenue|aging|mrr|methods|tax|fees|time)",
        name: "admin-reports",
        component: () => import("@/features/reports/ReportsView.vue"),
        meta: { title: "reports.title", permission: "records.read", stays: true },
      },
      {
        path: "emails",
        name: "admin-emails",
        component: () => import("@/features/emails/EmailsView.vue"),
        meta: { title: "emails.title", permission: "records.read" },
      },
      // Payment events: what the payment provider told BillCycle, and what BillCycle did with it. An event opened beside
      // the list is at its own address, by the provider's ID for it, which the page reads from the same route, so that
      // opening one keeps the list as it is.
      {
        path: "payment-events/:event?",
        name: "admin-payment-events",
        component: () => import("@/features/payment-events/PaymentEventsView.vue"),
        meta: { title: "paymentEvents.title", permission: "records.read", stays: true },
      },
      {
        path: "activity",
        name: "admin-activity",
        component: () => import("@/features/activity/ActivityView.vue"),
        meta: { title: "activity.title", permission: "records.read" },
      },
      // Settings opens at its first section the person can see.
      { path: "settings", name: "admin-settings", redirect: { name: "admin-settings-general" } },
      {
        path: "settings/general",
        name: "admin-settings-general",
        component: () => import("@/features/settings/GeneralView.vue"),
        meta: {
          title: "settings.general",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/branding",
        name: "admin-settings-branding",
        component: () => import("@/features/settings/BrandingView.vue"),
        meta: {
          title: "settings.branding",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/invoicing",
        name: "admin-settings-invoicing",
        component: () => import("@/features/settings/InvoicingView.vue"),
        meta: {
          title: "settings.invoicing",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/taxes",
        name: "admin-settings-taxes",
        component: () => import("@/features/taxes/TaxesView.vue"),
        meta: {
          title: "settings.taxes",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/payments",
        name: "admin-settings-payments",
        component: () => import("@/features/settings/PaymentsView.vue"),
        meta: {
          title: "settings.payments",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/autopay",
        name: "admin-settings-autopay",
        component: () => import("@/features/settings/AutopayView.vue"),
        meta: {
          title: "settings.autopay",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/late-fees",
        name: "admin-settings-late-fees",
        component: () => import("@/features/settings/LateFeesView.vue"),
        meta: {
          title: "settings.late_fees",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/custom-fields",
        name: "admin-settings-custom-fields",
        component: () => import("@/features/custom-fields/CustomFieldsView.vue"),
        meta: {
          title: "settings.custom_fields",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/portal",
        name: "admin-settings-portal",
        component: () => import("@/features/settings/PortalView.vue"),
        meta: {
          title: "settings.portal",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/templates",
        name: "admin-settings-templates",
        component: () => import("@/features/email-templates/EmailTemplatesView.vue"),
        meta: {
          title: "settings.templates",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      // One kind of email's template, by the kind's name: the bar says Email templates over it, as over the list, and
      // the tab the kind's own name.
      {
        path: "settings/templates/:kind",
        name: "admin-settings-template",
        component: () => import("@/features/email-templates/EmailTemplateView.vue"),
        meta: {
          title: "settings.templates",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/mail",
        name: "admin-settings-mail",
        component: () => import("@/features/settings/MailView.vue"),
        meta: {
          title: "settings.mail",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/signin",
        name: "admin-settings-signin",
        component: () => import("@/features/settings/StaffSignInView.vue"),
        meta: {
          title: "settings.signin",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/team",
        name: "admin-settings-team",
        component: () => import("@/features/team/TeamView.vue"),
        meta: {
          title: "settings.team",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/roles",
        name: "admin-settings-roles",
        component: () => import("@/features/team/RolesView.vue"),
        meta: {
          title: "settings.roles",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/server",
        name: "admin-settings-server",
        component: () => import("@/features/settings/ServerView.vue"),
        meta: {
          title: "settings.server",
          permission: "settings.read",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      // Import & export, and the steps of an import file and of a CSV file, each at an address of its own: only those who
      // may change the server's settings (settings.server), which are Admins, as an import writes everything at once.
      {
        path: "settings/data",
        name: "admin-settings-data",
        component: () => import("@/features/data/DataView.vue"),
        meta: {
          title: "settings.data",
          permission: "settings.server",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/data/import",
        name: "admin-settings-data-import",
        component: () => import("@/features/data/ImportView.vue"),
        meta: {
          title: "settings.data",
          permission: "settings.server",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
      {
        path: "settings/data/csv",
        name: "admin-settings-data-csv",
        component: () => import("@/features/data/CsvView.vue"),
        meta: {
          title: "settings.data",
          permission: "settings.server",
          crumbs: [{ title: "settings.title", name: "admin-settings" }],
        },
      },
    ],
  },
  // Every system page is drawn in the bare shell, so admin's is the site's own page, in admin's words.
  {
    path: "/:pathMatch(.*)*",
    name: "admin-not-found",
    component: () => import("@/views/NotFoundView.vue"),
    props: { admin: true },
    meta: { title: "notFound.title" },
  },
  // A page the person's role does not open, shown at the address asked for (router/adminGuards.ts). It is reached only
  // by name: an address typed in finds the page it names, or the one above.
  {
    path: "/:pathMatch(.*)*",
    name: "admin-no-access",
    component: () => import("@/views/NoAccessView.vue"),
    meta: { title: "noAccess.title" },
  },
];
