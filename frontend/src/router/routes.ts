// SPDX-License-Identifier: Apache-2.0
import type { RouteRecordRaw } from "vue-router";

// Every page, at the addresses the Go server sends the interface for: every path that is not the API's or the
// server's own. Each page of the portal names what the person's role at the customer must allow to open it (can), as
// the server's routes for it do (services/portal/roles.go). Each page is imported where its route is, as a function,
// so that its code is fetched when the page is first visited and not with the rest.
export const routes: RouteRecordRaw[] = [
  // The customer's account, in the portal's frame, for their contact signed in (router/portalGuards.ts).
  {
    path: "/",
    component: () => import("@/components/PortalLayout.vue"),
    meta: { customer: true },
    children: [
      {
        path: "",
        name: "portal-home",
        component: () => import("@/features/portal-home/PortalHomeView.vue"),
        meta: { can: "invoices", title: "portalHome.title" },
      },
      {
        path: "invoices",
        name: "portal-invoices",
        component: () => import("@/features/portal-invoices/PortalInvoicesView.vue"),
        meta: { can: "invoices", title: "portalInvoices.title" },
      },
      // An invoice's page titles itself with its number, once it has it.
      {
        path: "invoices/:number",
        name: "portal-invoice",
        component: () => import("@/features/portal-invoices/PortalInvoiceView.vue"),
        meta: { can: "invoices" },
      },
      {
        path: "quotes",
        name: "portal-quotes",
        component: () => import("@/features/portal-quotes/PortalQuotesView.vue"),
        meta: { can: "quotes", title: "portalQuotes.title" },
      },
      // A quote's page titles itself with its number, once it has it.
      {
        path: "quotes/:number",
        name: "portal-quote",
        component: () => import("@/features/portal-quotes/PortalQuoteView.vue"),
        meta: { can: "quotes" },
      },
      {
        path: "pay",
        name: "portal-pay",
        component: () => import("@/features/portal-pay/PortalPayView.vue"),
        meta: { can: "pay", title: "portalPay.title" },
      },
      {
        path: "subscriptions",
        name: "portal-subscriptions",
        component: () => import("@/features/portal-subscriptions/PortalSubscriptionsView.vue"),
        meta: { can: "subscriptions", title: "portalSubscriptions.title" },
      },
      // A subscription's page titles itself with its name, once it has it.
      {
        path: "subscriptions/:id",
        name: "portal-subscription",
        component: () => import("@/features/portal-subscriptions/PortalSubscriptionView.vue"),
        meta: { can: "subscriptions" },
      },
      {
        path: "payments",
        name: "portal-payments",
        component: () => import("@/features/portal-payments/PortalPaymentsView.vue"),
        meta: { can: "payments", title: "portalPayments.title" },
      },
      {
        path: "payment-methods",
        name: "portal-methods",
        component: () => import("@/features/portal-methods/PortalMethodsView.vue"),
        meta: { can: "methods", title: "portalMethods.title" },
      },
      {
        path: "account",
        name: "portal-account",
        component: () => import("@/features/portal-account/PortalAccountView.vue"),
        meta: { can: "account", title: "portalAccount.title" },
      },
      {
        path: "people",
        name: "portal-people",
        component: () => import("@/features/portal-people/PortalPeopleView.vue"),
        meta: { can: "account", title: "portalPeople.title" },
      },
      {
        path: "signing-in",
        name: "portal-security",
        component: () => import("@/features/portal-security/PortalSecurityView.vue"),
        meta: { can: "own", title: "portalSecurity.title" },
      },
      {
        path: "emails",
        name: "portal-emails",
        component: () => import("@/features/portal-emails/PortalEmailsView.vue"),
        meta: { can: "own", title: "portalEmails.title" },
      },
    ],
  },
  // An email sent to the customer, opened from Emails as it landed, drawn as a mail app shows it, outside the portal's
  // frame, as the drawing has it. The page titles itself with the email's subject, once it has it.
  {
    path: "/emails/:id(\\d+)",
    name: "portal-email",
    component: () => import("@/features/portal-emails/PortalEmailView.vue"),
    meta: { can: "own", customer: true, title: "portalEmails.message.title" },
  },
  // The page after paying online, outside the portal's frame, as the drawing has it: what was paid, and how. It reads
  // the payment, as Payments does.
  {
    path: "/paid/:number",
    name: "portal-paid",
    component: () => import("@/features/portal-paid/PaymentDoneView.vue"),
    meta: { can: "payments", customer: true, title: "paymentDone.title" },
  },
  // Signing in to it, with a link emailed or a password, and the page a link opens, with its token after the "#".
  {
    path: "/sign-in",
    name: "portal-signin",
    component: () => import("@/features/portal-signin/PortalSignInView.vue"),
    meta: { title: "portalSignIn.title" },
  },
  {
    path: "/sign-in/link",
    name: "portal-signin-link",
    component: () => import("@/features/portal-signin/PortalLinkView.vue"),
    meta: { title: "portalSignIn.title" },
  },
  // The page View as customer opens from admin at an address of its own, with the view's ticket after the "#".
  {
    path: "/sign-in/view",
    name: "portal-signin-view",
    component: () => import("@/features/portal-signin/PortalStaffView.vue"),
    meta: { title: "staffView.opening" },
  },
  // Choosing which customer to open, for somebody who signs in for several, as a bookkeeper does, once they have signed
  // in from the sign-in page, drawn in the bare shell as signing in is.
  {
    path: "/accounts",
    name: "portal-accounts",
    component: () => import("@/features/portal-signin/PortalAccountsView.vue"),
    meta: { customer: true, title: "portalSignIn.chooseTitle" },
  },
  // An invoice opened from the link in its email, by the token in the link, without signing in.
  { path: "/i/:token", name: "invoice-link", component: () => import("@/features/links/InvoiceLinkView.vue") },
  // A quote opened from the link in its email, by the token in the link, without signing in.
  { path: "/q/:token", name: "quote-link", component: () => import("@/features/links/QuoteLinkView.vue") },
  // A payment's receipt opened from the link in its email, by the token in the link, without signing in.
  { path: "/r/:token", name: "receipt-link", component: () => import("@/features/links/ReceiptLinkView.vue") },
  // PayPal's approval page on a development server, whose PayPal payments the stand-in takes, by the order's token,
  // without signing in, as PayPal's own page is. On any other server the stand-in's API is not there, and the page says
  // the order is not found.
  {
    path: "/stand-in/paypal/:token",
    name: "dev-paypal",
    component: () => import("@/features/portal-pay/DevPayPalView.vue"),
    meta: { title: "devPayPal.title" },
  },
  {
    path: "/:pathMatch(.*)*",
    name: "not-found",
    component: () => import("@/views/NotFoundView.vue"),
    meta: { title: "notFound.title" },
  },
  // A page of the portal the person's role at the customer does not open, shown at the address asked for
  // (router/portalGuards.ts). It is reached only by name: an address typed in finds the page it names, or the one above.
  {
    path: "/:pathMatch(.*)*",
    name: "portal-no-access",
    component: () => import("@/views/PortalNoAccessView.vue"),
    meta: { customer: true, title: "noAccess.title" },
  },
];
