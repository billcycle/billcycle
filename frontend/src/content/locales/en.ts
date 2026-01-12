// SPDX-License-Identifier: Apache-2.0
// The words of the interface in English, which every other language is translated from and which a missing word falls
// back to. Each is reached by its key (t("theme.label")) and never written into a component, so that a language is a
// file beside this one. The keys are grouped by where the words are read.

export const en = {
  app: {
    tagline: "Billing from quote to paid: invoices, payments, subscriptions and a portal for your customers.",
    skipToContent: "Skip to the content",
  },
  theme: {
    label: "Colour",
    light: "Light",
    dark: "Dark",
    auto: "System",
  },
  toasts: {
    dismiss: "Dismiss",
  },
  modal: {
    close: "Close",
    cancel: "Cancel",
  },
  errors: {
    unreachable: "Couldn't reach the server. Check your connection and try again.",
    unexpected: "Something went wrong on this page.",
    reloadMayHelp: "Reloading the page may help.",
  },
  notFound: {
    title: "Page not found",
    body: "The address may be mistyped, or the page may have moved. An invoice or quote from an email opens from the link in that email.",
    // Admin's: the people who run the business open invoices in admin, not from an email.
    bodyAdmin: "The address may be mistyped, or the page may have moved.",
    toAccount: "Go to your account",
    toAdminHome: "Go to the home page",
  },
};
