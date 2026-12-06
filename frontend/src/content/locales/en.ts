// SPDX-License-Identifier: Apache-2.0
// The words of the interface in English, which every other language is translated from and which a missing word falls
// back to. Each is reached by its key (t("theme.label")) and never written into a component, so that a language is a
// file beside this one. The keys are grouped by where the words are read.
//
// vue-i18n reads {, }, | and @ as its own: an address is written name{'@'}example.com, and a word with a plural is its
// forms between bars, picked by the count given.

export const en = {
  app: {
    skipToContent: "Skip to the content",
    // At the foot of what carries a business's own logo, as the picture of the words is named.
    poweredBy: "Powered by BillCycle",
    // The same words as a link, read out in place of the picture, saying where it leads.
    poweredByLink: "Powered by BillCycle, on GitHub (opens in a new tab)",
  },
  theme: {
    label: "Colour",
    // The one button that opens the three, named for the mode in use.
    current: "Colour: {mode}",
    light: "Light",
    dark: "Dark",
    auto: "System",
  },
  toasts: {
    dismiss: "Dismiss",
    // Under a notice that something was saved, where the page stays for what was typed as it was being saved.
    typedSince: "What you changed since is not saved yet.",
  },
  modal: {
    close: "Close",
    cancel: "Cancel",
  },
  errors: {
    unreachable: "Couldn't reach the server. Check your connection and try again.",
    internal: "Something went wrong on the server. Try again in a moment.",
    unexpected: "Something went wrong on this page.",
    reloadMayHelp: "Reloading the page may help.",
  },
  notFound: {
    title: "Page not found",
    body: "The address may be mistyped, or the page may have moved. An invoice or quote from an email opens from the link in that email.",
    // Admin's: the people who run the business open invoices in admin, not from an email.
    bodyAdmin: "The address may be mistyped, or the page may have moved.",
    toAccount: "Go to your account",
    signIn: "Sign in",
    toAdminHome: "Go to the home page",
  },
  // A page of admin the person's role does not open. Each role says what it allows, and what it does not
  // (services/staff/roles.go).
  noAccess: {
    title: "You can't open this page",
    // "You're signed in as Pat Moss. Staff can see customers, …"
    signedInAs: "You're signed in as {name}. {role}",
    roles: {
      admin: "Admins can open every page.",
      billing:
        "Billing can bill customers and take payments, but not change the team, sending mail, the payment providers or the server.",
      staff: "Staff can see customers, write quotes and log time, but not see records or settings.",
      viewer: "Viewers can look at customers, records and settings, but not change anything.",
    },
    askAnAdmin: "An Admin can change your role.",
  },
  // A page of the portal the person's role at the customer does not open, under noAccess's title: what their sign-in
  // lets them do and what it does not, as the server's refusal says it (services/portal/roles.go), and who decides it.
  portalNoAccess: {
    // "You're signed in as Jamie Cole for Harbor & Pine Dental. Your sign-in lets you see and pay invoices, but not
    // change payment methods.", the name bold.
    signedInAs: "You're signed in as {name} for {customer}. Your sign-in lets you {allows}, but not {refused}.",
    allows: {
      owner: "do everything here",
      pays: "see and pay invoices",
      quotes: "see invoices and quotes, and approve or decline quotes",
    },
    refused: {
      invoices: "see invoices",
      pay: "pay invoices",
      pay_saved: "pay with a saved payment method",
      payments: "see payments and receipts",
      subscriptions: "see subscriptions",
      quotes: "see or answer quotes",
      methods: "change payment methods",
      account: "change the company's details, its people or its subscriptions",
      own: "change how you sign in",
    },
    // Who decides, the customer's contact, and how to ask: "Dana Whitlock decides what each person can do. Ask Dana, or
    // write to billing@fjord.example."
    decides: "{name} decides what each person can do.",
    askOrWrite: "Ask {first}, or write to {email}.",
    ask: "Ask {first}.",
    write: "Write to {email} to ask.",
    toInvoices: "Go to invoices",
  },
  // An invoice opened from the link in its email, without signing in, and the page a link that has run out opens.
  links: {
    bar: "Opened from your email link",
    // The tab's title: "Invoice INV-2026-0142".
    title: "Invoice {number}",
    amountDue: "Amount due",
    overdue: "Overdue",
    nothingOwed: "Nothing owed",
    due: "Due {date}",
    wasDue: "Was due {date}, {n} days ago. | Was due {date}, {n} day ago. | Was due {date}, {n} days ago.",
    // After it, with a late fee standing: "A late fee of $25.00 was added on Nov 28."; with several, what they come to
    // and the day of the last.
    feeAdded: "A late fee of {amount} was added on {day}.",
    feesAdded: "Late fees of {amount} were added, the last on {day}.",
    voided: "This invoice was voided, so nothing is owed on it.",
    // Paid in full: stamped, thanked, with what it came to and the day it was paid: "$2,337.30, paid in full on
    // December 6, 2026."
    paidStamp: "Paid",
    paidThanks: "Paid. Thank you.",
    paidLine: "{amount}, paid in full on {date}.",
    paidPdf: "Download invoice",
    // Paid by one card: "$2,337.30 by Visa ••4242 on December 6, 2026.", with its receipt; and once it was paid on
    // the page, where the receipt went: "A receipt is on its way to office@harborpine.example."
    paidByCard: "{amount} by {card} on {date}.",
    // Paid from a PayPal account, which is not named: anybody the link was forwarded to reads this. "$2,337.30 with
    // PayPal on December 6, 2026."
    paidByPayPal: "{amount} with PayPal on {date}.",
    receiptTo: "A receipt is on its way to {to}.",
    paidReceipt: "Download receipt",
    // A part of it paid on the page, which still owes the rest: "Thank you. $500.00 is paid by Visa ••4242."
    partPaid: "Thank you. {amount} is paid by {card}.",
    // A bank payment made on the page, which takes days to clear, the first sentence in bold: "Payment on its way. Your
    // bank payment has started, and should clear by Thursday, December 10. …"
    bankStarted: {
      title: "Payment on its way.",
      rest: "Your bank payment has started, and should clear by {day}. The receipt comes when it clears; if the bank turns it down, we email you.",
    },
    // Pay, in the box that says what is owed, and under it the ways it can be paid, each saying what it costs while a
    // card or PayPal costs more: "Card (+3% fee), PayPal (+3.5% fee) or US bank account (no fee)."
    pay: "Pay {amount}",
    // In place of Pay while Settings › Customer portal keeps links from paying but the portal takes the payment.
    signInToPay: "Sign in to pay",
    ways: "{ways}.",
    wayCard: "Card (+{fee} fee)",
    wayCardPlain: "Card",
    wayPayPal: "PayPal (+{fee} fee)",
    wayPayPalPlain: "PayPal",
    wayBank: "US bank account (no fee)",
    wayBankPlain: "US bank account",
    // Paying it, in place of that box, as the portal's Pay page does: "Paying INV-2026-0406", the amount, all of it to
    // start, the ways, and what that comes to.
    paying: {
      title: "Paying {number}",
      amount: "Amount",
      balance: "The balance is {balance}. You can pay part of it.",
      balanceLeast: "The balance is {balance}. You can pay part of it, at least {least}.",
      more: "That is more than the balance, {amount}.",
      invoice: "Invoice",
      youPay: "You pay",
      // Under PayPal's button, while PayPal costs more: "PayPal processing fee, 3.5%: $81.81, so $2,419.11 in all".
      payPalFee: "PayPal processing fee, {fee}: {amount}, so {total} in all",
      // Between PayPal's button and the card form, by the ways the form offers.
      or: {
        both: "or pay by card or bank account",
        card: "or pay by card",
        bank_account: "or pay from a bank account",
      },
      // Under Pay, while a card or PayPal costs more: "A card adds 3% and PayPal 3.5%. A US bank account has no fee."
      cardAdds: "A card adds {fee}.",
      cardAndPayPalAdd: "A card adds {fee} and PayPal {paypal}.",
      payPalAdds: "PayPal adds {fee}.",
      bankNoFee: "A US bank account has no fee.",
    },
    safe: "This link opens this invoice only, so it is safe to forward to whoever pays.",
    // After it: "To see your account, sign in.", the last words leading to the customers' sign-in.
    account: "To see your account, {signIn}.",
    accountSignIn: "sign in",
    pdf: "Download PDF",
    // A link that has run out: which invoice it opened, when it stopped, and where a fresh one would go, masked.
    expired: "This link has expired",
    // How long links in emails work follows Settings › Customer portal: "90 days", "1 year".
    stopped: "The link to invoice {number} stopped working on {date}. Links in emails work for {length}.",
    still: "The invoice is still there. We can email a fresh link to {address}, the address it was sent to.",
    // A link staff copied, which was sent to nobody: nobody can be emailed a fresh one.
    stillAsk: "The invoice is still there. Ask whoever gave you this link for a fresh one.",
    renew: "Email me a new link",
    signInAll: "Sign in to see all your invoices",
    renewed: "Check your email",
    renewedBody: "A fresh link to invoice {number} is on its way to {address}. It works for {length}.",
    // A quote's link: the quote as it was sent, beside what it comes to once and then every month, and the last day it
    // can be approved: "Dec 30 · in 3 weeks". Questions go to the business, by reply or by its phone when it has one.
    quote: {
      // The tab's title: "Quote QUO-2026-0090".
      title: "Quote {number}",
      onceTotal: "One-time total",
      thenMonthly: "then {amount} a month",
      // Under the one-time total of a quote with nothing monthly, for whoever is asked to approve it, as the portal's
      // quote page says it too. Staff's own page says "Nothing monthly" instead.
      onePayment: "one payment",
      validUntil: "Valid until",
      validOn: "{date} · {when}",
      questions: "Questions? Reply to the quote email.",
      questionsCall: "Questions? Reply to the quote email, or call {phone}.",
      safe: "This link opens this quote only.",
      // In place of Approve and Decline while Settings › Customer portal keeps links from answering but the portal
      // takes the answer.
      signInToApprove: "Sign in to approve",
      // A quote that ran out: "It was valid until December 3, 2026, 3 days ago.", and Ask for a new quote, an email to
      // the business with the quote's number in its subject.
      expired: "Expired",
      ranOut: "It was valid until {date}, {when}.",
      ranOutWhy:
        "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one, and {business} will send it.",
      // The same, from a business with no name.
      ranOutWhyNoName:
        "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one.",
      ask: "Ask for a new quote",
      askSubject: "A new quote in place of {number}",
      // A link that has run out, as an invoice's says it.
      stopped: "The link to quote {number} stopped working on {date}. Links in emails work for {length}.",
      still: "The quote is still there. We can email a fresh link to {address}, the address it was sent to.",
      stillAsk: "The quote is still there. Ask whoever gave you this link for a fresh one.",
      signInAll: "Sign in to see all your quotes",
      renewedBody: "A fresh link to quote {number} is on its way to {address}. It works for {length}.",
    },
    // A receipt's link, which opens the receipt's PDF in the browser.
    receipt: {
      // The tab's title: "Receipt RCT-2026-0415".
      title: "Receipt {number}",
      opening: "Opening receipt {number}…",
      open: "Open the receipt",
      stopped: "The link to receipt {number} stopped working on {date}. Links in emails work for {length}.",
      still: "The receipt is still there. Sign in to see your account, or ask whoever sent it for it again.",
      signIn: "Sign in",
    },
  },

  // ---- admin's frame: the rail, the bar and the account menu
  admin: {
    home: "BillCycle home",
    menu: "Menu",
    nav: "Main",
    // The rail's groups of places, and the places in them. Home is above every group.
    homePage: "Home",
    billing: "Billing",
    customers: "Customers",
    quotes: "Quotes",
    invoices: "Invoices",
    subscriptions: "Subscriptions",
    creditNotes: "Credit notes",
    payments: "Payments",
    work: "Work",
    projects: "Projects",
    time: "Time",
    products: "Products",
    records: "Records",
    reports: "Reports",
    emails: "Emails",
    paymentEvents: "Payment events",
    activity: "Activity",
    // The count beside Invoices, as a screen reader hears it: "3 overdue"; beside Emails: "2 not delivered"; and beside
    // Payment events: "1 failed".
    overdue: "{n} overdue",
    notDelivered: "{n} not delivered",
    autopayFailing: "Autopay failing for {n}",
    // Beside Quotes: how many wait on customers, "3 waiting".
    quotesWaiting: "{n} waiting",
    eventsFailed: "{n} failed",
    // The bar's New button, and its menu of what can be made, each with the key that makes it while the menu is open.
    new: "New",
    create: "Create",
    makes: {
      invoice: "Invoice",
      quote: "Quote",
      subscription: "Subscription",
      customer: "Customer",
      creditNote: "Credit note",
      payment: "Payment",
      timeEntry: "Time entry",
    },
    breadcrumb: "Breadcrumb",
    settings: "Settings",
    // The portal's front page, as customers see it, in a tab of its own; a screen reader hears that it opens one.
    openPortal: "Open the portal",
    newTab: "(opens in a new tab)",
    profile: "Your profile",
    signOut: "Sign out",
  },
  // Admin's search box, which the field in the bar, ⌘K (Ctrl K off Apple's devices) and / open on every page of admin.
  // The bar's field and the box's name what it searches, as drawn, the bar's more briefly, leaving subscriptions unsaid.
  search: {
    // What a screen reader hears the box, its field and the bar's button called.
    label: "Search",
    bar: "Search customers, invoices, quotes…",
    field: "Search customers, invoices, quotes, payments…",
    // The keys that open it, as the bar's field shows them on Apple's devices and on the others.
    keysApple: "⌘K",
    keysOther: "Ctrl K",
    results: "Results",
    // The box's foot, and the key that closes it.
    esc: "esc",
    move: "to move",
    open: "to open",
    covers: "Names, emails, numbers, amounts and payment references",
    // With nothing typed: what was opened lately, what can be made, and where somebody is needed.
    opened: "Opened lately",
    create: "Create",
    new: {
      invoice: "New invoice",
      quote: "New quote",
      subscription: "New subscription",
      customer: "New customer",
      payment: "Record a payment",
    },
    goTo: "Go to",
    overdue: "Overdue invoices",
    overdueSub: "{invoices} · {amounts}",
    invoiceCount: "{n} invoice | {n} invoices",
    clearing: "Bank payments clearing",
    clearingSub: "{payments} · {amounts}",
    paymentCount: "{n} payment | {n} payments",
    // The subscriptions autopay is failing for, by the customer of the one it tries next, or how many there are:
    // "Atlas Fabrication · next try Dec 9".
    failing: "Autopay failing",
    failingSub: "{who} · next try {day}",
    failingCount: "{n} subscription | {n} subscriptions",
    // With something typed: each group, with how many there are in all after its name when it shows fewer, and a line
    // to the rest; then what can be done for the first customer found.
    customers: "Customers",
    invoices: "Invoices",
    payments: "Payments",
    more: "{group} · {n}",
    allCustomers: "All {n} customers matching “{q}”",
    allInvoices: "All {n} invoices matching “{q}”",
    quotes: "Quotes",
    allQuotes: "All {n} quotes matching “{q}”",
    // Under a quote found, after whose it is: "$4,050.00 once, then $150.00 a month", or "$4,050.00 once".
    quoteSub: "{once} once, then {monthly} a month",
    quoteOnce: "{once} once",
    allPayments: "All {n} payments matching “{q}”",
    subscriptions: "Subscriptions",
    allSubscriptions: "All {n} subscriptions matching “{q}”",
    // Under a subscription found, after whose it is and what it bills: "next Jan 1, 2027", or for one cancelled,
    // "ends Dec 31".
    next: "next {day}",
    ends: "ends {day}",
    // A payment found, by its number and what it came to, and the invoices it paid when it paid any:
    // "PAY-2026-0414 · $1,156.25 for INV-2026-0401 and INV-2026-0402".
    payment: "{number} · {amount}",
    paymentFor: "{number} · {amount} for {invoices}",
    // Under a bank payment still clearing, in place of how and when it came: "clearing since Dec 4".
    clearingSince: "clearing since {day}",
    // A try of autopay's the bank declined, found by its invoice's number, with how it was tried, when, and what the
    // bank said: "Autopay try 2 for INV-2026-0434", "Visa ••5100 · Dec 5 · Declined. Your card has insufficient funds."
    tryFor: "Autopay try {n} for {invoice}",
    declined: "Declined. {reason}",
    declinedBare: "Declined",
    // An invoice autopay is retrying, in place of its due day, with its next try when it was found by what was typed.
    retrying: "autopay retrying",
    retryingNext: "autopay retrying, next try {day}",
    allInvoicesFor: "All {n} invoices for {name}",
    doSomething: "Do something",
    // For the one invoice found when the bank declined autopay's try at it: the next try, made now, with the card or
    // bank account it charges and what it charges ("Visa ••4242 · $1,287.80 with the card fee"); and an email asking
    // the customer's contact for another card.
    tryCardAgain: "Try the card again now",
    tryBankAgain: "Try the bank account again now",
    tryPayPalAgain: "Try the PayPal account again now",
    tryAgainSub: "{method} · {amount}",
    tryAgainFee: "{method} · {amount} with the card fee",
    tryAgainPayPalFee: "{method} · {amount} with the PayPal fee",
    askCard: "Ask {contact} for a new card",
    askCardSub: "Emails a link to update the card in the portal",
    // The same for a bank account, and for a PayPal account, named as the emails name it: "Ask Dana to update PayPal
    // (dana@harborpine.example)".
    askBank: "Ask {contact} for another bank account",
    askBankSub: "Emails a link to update the bank account in the portal",
    askPayPal: "Ask {contact} to update {what}",
    askPayPalSub: "Emails a link to choose another method in the portal",
    // After the bank, or PayPal, wanted the customer to approve the payment, which autopay can't, the invoice is theirs
    // to pay: "Ask Dana to pay this invoice".
    askToPay: "Ask {contact} to pay this invoice",
    askToPaySub: "Emails its link, to pay it and approve the payment there",
    newInvoiceFor: "New invoice for {name}",
    paymentFrom: "Record a payment from {name}",
    viewAs: "View the portal as {name}",
    owed: "{amount} owed",
    due: "due {day}",
    paid: "paid {day}",
    archived: "Archived",
    // When nothing is found, and the customer whose name is nearest what was typed.
    nothing: "Nothing matches “{q}”",
    hint: "Try part of a name or an email, a number such as 0434, or an amount such as 1,250.",
    didYouMean: "Did you mean",
  },
  // The four roles, by the names the API gives them (services/staff/roles.go).
  roles: {
    admin: "Admin",
    billing: "Billing",
    staff: "Staff",
    viewer: "Viewer",
  },
  // What each of a customer's people can do there, by the names the API gives them (services/portal/roles.go): its title
  // and what it allows, as the People tab, its dialog, the portal and Activity say them; what it does, after a name
  // ("Jamie Cole, who pays invoices"); and what of a person a change changed ("role and emails").
  people: {
    can: {
      owner: {
        title: "Account owner",
        about: "Everything: pays, approves quotes, and manages payment methods, autopay, details and people.",
      },
      pays: { title: "Pays invoices", about: "Sees and pays invoices, and sees payments and receipts." },
      quotes: { title: "Approves quotes", about: "Sees invoices and quotes, and approves or declines quotes." },
      email: { title: "Email only", about: "Gets copies by email, and cannot sign in." },
    },
    does: {
      owner: "owns the account",
      pays: "pays invoices",
      quotes: "approves quotes",
      email: "gets copies by email",
    },
    fields: {
      name: "name",
      firm: "firm",
      title: "title",
      role: "role",
      emails: "emails",
    },
  },
  // A browser a session is in, as the API tells them apart by its user agent.
  devices: {
    computer: "Computer",
    phone: "Phone",
    tablet: "Tablet",
  },
  // The same, as "This computer", for the browser the page is open in.
  thisDevice: {
    computer: "This computer",
    phone: "This phone",
    tablet: "This tablet",
  },
  // The same, after "on your": "You were signed out on your phone."
  yourDevice: {
    computer: "computer",
    phone: "phone",
    tablet: "tablet",
  },

  // ---- signing in to admin, and choosing a first password
  signIn: {
    title: "Staff sign-in",
    // Under the heading: whose billing this is.
    whose: "{name} billing",
    username: "Username",
    usernamePlaceholder: "Your username",
    password: "Password",
    submit: "Sign in",
    wrongLead: "That username and password do not match.",
    wrongRest: "Check both and try again.",
    // The lock, as Settings › Staff sign-in sets it and the answer says it: "After 5 wrong tries in a row, the account
    // is locked for 15 minutes."
    wrongHelp: "After {tries} wrong tries in a row, the account is locked for {length}.",
    lockedLead: "This account is locked for now.",
    lockedWhy: "It was locked after {tries} wrong passwords in a row.",
    lockedRest: "It unlocks by itself at {time}, or an Admin can unlock it now in Settings › Team.",
    forgot: "Forgot your password?",
    // Under the card, for a customer at staff's door: "Paying an invoice? Customers sign in here."
    customers: "Paying an invoice? {link}.",
    customersLink: "Customers sign in here",
  },
  // Forgot your password?: the answer is the same whether or not there is such an account.
  forgot: {
    title: "Forgot your password?",
    lead: "Type your username, and BillCycle emails a link to choose a new password.",
    send: "Email me a reset link",
    again: "Send it again",
    sentLead: "If {username} has a password kept in BillCycle, a reset link is on its way",
    sentRest: "to the email address on that account. It works once, within {length}.",
    // While the directory is on, whatever was typed.
    sentDirectory:
      "If you sign in with your work network account, change your password where you change it for your computer: BillCycle never keeps it.",
    back: "Back to sign-in",
  },
  // The page a reset link opens.
  reset: {
    title: "Choose a new password",
    lead: "Your old password works until you save this one. Saving signs you out everywhere you are signed in.",
    until: "This link works until {time}.",
    submit: "Save my new password",
    expiredTitle: "This link no longer works",
    expiredMore:
      "A reset link works once, and not after the password has changed. Ask for a new one, and use the newest link you are sent.",
    newLink: "Email me a new link",
    doneTitle: "Your new password is saved",
    doneMore: "You are signed out everywhere you were signed in. Sign in with your new password.",
    signIn: "Sign in",
  },
  // A temporary password that was used once already, or was not used within its day.
  expired: {
    title: "This temporary password has expired",
    // How long one works, as the server's answer says it: "within 24 hours".
    setBy: "{name} set it for {email} on {day}. A temporary password works once, within {length}.",
    // Set on the server (billcycle admins password), by nobody the page can name.
    setOnServer: "It was set for {email} on {day}. A temporary password works once, within {length}.",
    askThem: "Ask {name}, or another Admin, to set a new one in Settings › Team.",
    askAnAdmin: "Ask an Admin to set a new one in Settings › Team.",
    orLink: "Or have a reset link emailed to you, to choose your own.",
    sendLink: "Email me a reset link",
    sentLead: "A reset link is on its way to {email}.",
    sentRest: "It works once, within {length}.",
    again: "Send it again",
    back: "Back to sign-in",
  },
  // The customers' sign-in, on the site: a link emailed to them, or a password of their own. Asking for a link answers
  // alike whether one was sent or not, so the page says nothing of who is a customer.
  portalSignIn: {
    title: "Sign in",
    // Under the title: whose invoices, and paying them while customers can pay online (a way to pay goes through a
    // provider that takes payments, and Settings › Customer portal lets them pay); only seeing them while they cannot.
    lead: "to see your invoices from {business}.",
    leadNoName: "to see your invoices.",
    leadPay: "to see and pay your invoices from {business}.",
    leadPayNoName: "to see and pay your invoices.",
    email: "Email",
    emailPlaceholder: "you{'@'}company.example",
    password: "Password",
    sendLink: "Email me a sign-in link",
    sendNewLink: "Email me a new link",
    // Between two ways in.
    or: "or",
    withPassword: "Sign in with a password",
    forgot: "Forgot it? Email me a sign-in link",
    // Ticked, the device stays signed in as long as the business keeps one; unticked, until the browser closes.
    remember: "Keep me signed in on this device",
    submit: "Sign in",
    linkInstead: "Email me a sign-in link instead",
    fromEmail: "Have an email with an invoice or a quote? Its link opens it without signing in.",
    sentTitle: "Check your email",
    // "If office@harborpine.example has an account with Fjord Works, a sign-in link is on its way. …", the address bold,
    // and how long it works as the server said it: "15 minutes", "1 hour".
    sentBody:
      "If {email} has an account with {business}, a sign-in link is on its way. It works once, within {length}, on any device.",
    sentBodyNoName:
      "If {email} has an account, a sign-in link is on its way. It works once, within {length}, on any device.",
    sentMore: "Nothing after a few minutes? Look in your spam folder, or send it again.",
    sendAgain: "Send it again",
    sentAgain: "Another link is on its way.",
    otherEmail: "Use a different email",
    expiredLead: "That sign-in link has expired.",
    expiredRest: "A link works once, within {length} of being sent. Send yourself a new one.",
    invitationExpiredLead: "That invitation has expired.",
    invitationExpiredRest: "An invitation works once, within 7 days of being sent. Send yourself a sign-in link.",
    wrongLead: "That email and password do not match.",
    wrongRest: "Check both, or email yourself a sign-in link.",
    lockedLead: "The password is locked for now.",
    lockedRest:
      "Five wrong passwords were typed in a row. It unlocks by itself at {time}, and an emailed link works now.",
    closedLead: "This account is closed.",
    closedRest: "It can no longer be signed in to. Get in touch if that is a mistake.",
    // The page a sign-in link opens, while it asks whom the link is for, and while it signs in.
    openingLink: "Opening your link…",
    signingIn: "Signing you in…",
    // Whom the link is for, over Sign in, unless this browser is theirs or asked for the link: the address it was sent
    // to and the customer it opens in bold; and who is signed in here meanwhile, or whom staff view the portal as, by
    // name and address, with the way to stay as they are.
    signInAs: "Sign in as {name}",
    linkOpens: "This link was sent to {email} and opens {customer}.",
    linkChooses: "This link was sent to {email}. You choose which customer to open next.",
    linkNotYou: "Not you? Close this page: nobody is signed in until you press Sign in.",
    signedInNow: "You are signed in as {who}.",
    viewingNow: "You are viewing the portal as {who}.",
    linkEndsThat: "Signing in with this link ends that on this device.",
    stayAs: "Stay as {name}",
    // When the link cannot be used for another reason.
    linkProblem: "This sign-in link could not be used",
    back: "Back to sign-in",
    // Choose an account, for somebody who signs in for several customers, as a bookkeeper does: who is signed in, the
    // name bold, with their firm when they have one; the customers they sign in for; and where they switch later. One
    // whose role does not pay at every one of them (Approves quotes) signs in for them rather than pays for them.
    chooseTitle: "Choose an account",
    signedInAs: "Signed in as {name}.",
    signedInAsOf: "Signed in as {name}, {firm}.",
    youPayFor: "You pay for these customers of {business}.",
    youPayForNoName: "You pay for these customers.",
    youSignInFor: "You sign in for these customers of {business}.",
    youSignInForNoName: "You sign in for these customers.",
    switchLater: "Switch between them at any time from the account card.",
    eachOwn: "Each customer added you on its own, and sees only its own account.",
    notYou: "Not you? {signOut}",
  },
  // The page View as customer opens where admin has an address of its own, for the moment the portal takes to open, and
  // when it cannot be, over what the server said.
  staffView: {
    opening: "Opening the portal…",
    problem: "The portal could not be opened",
  },
  // The portal's frame: its bar, the account card and the places down the side.
  portal: {
    home: "Billing home",
    billingFor: "Billing for {name}",
    nav: "Your account",
    overview: "Overview",
    invoices: "Invoices",
    quotes: "Quotes",
    subscriptions: "Subscriptions",
    payments: "Payments",
    methods: "Payment methods",
    account: "Company details",
    people: "People",
    security: "Signing in",
    emails: "Emails",
    // Beside Invoices in the places, as a screen reader hears the count: "2 to pay".
    toPay: "{n} to pay",
    // Beside Quotes, as a screen reader hears how many wait for the customer: "1 waiting".
    quotesWaiting: "{n} waiting",
    // The bar over a document opened from an email, to go from it to the account.
    signIn: "Sign in",
    signOut: "Sign out",
    // The one line a page shows where a control is that Settings › Customer portal has turned off, the business's email
    // a link: "To pay, write to billing@fjord.example: Fjord Works takes payment for you."
    turnedOff: {
      pay: "To pay, write to {email}: {business} takes payment for you.",
      approve: "To approve or decline, write to {email}: {business} records your answer for you.",
      save_methods: "Payment methods are not saved here. To change how you pay, write to {email}.",
      autopay: "To turn autopay on or off, write to {email}: {business} does it for you.",
      company_details: "To change these details, write to {email}: {business} changes them for you.",
      people: "To add or remove someone, or change what they get, write to {email}: {business} does it for you.",
      cancel: "To cancel, write to {email}: {business} cancels it for you.",
      // On the link in a document's email, while neither the link nor the portal may approve, or pay.
      approve_from_link: "To approve or decline, write to {email}: {business} records your answer for you.",
      pay_from_link: "To pay by check or bank transfer, write to {email}: {business} says where to send it.",
    },
    // The amber strip over the bar while staff view the portal as the customer's contact sees it, the first sentence in
    // bold: "Viewing as Harbor & Pine Dental. You see what Dana Whitlock sees. …"
    viewing: {
      title: "Viewing as {customer}.",
      rest: "You see what {who} sees. Paying, approving and changing details are off while you look, and the visit is logged.",
      stop: "Stop viewing",
    },
    accountSince: "Account since {month}",
    // The account card's head for somebody who signs in for several customers: under the customer's name, the button
    // that lists them.
    switchAccount: "Switch account",
    // Where a customer stands, under its name in Choose an account and the switcher: "$340.00 due · 1 overdue",
    // "$650.00, a bank payment clearing", "$4,294.80 due" or "Nothing to pay". What is owed in several currencies is
    // said in each: "$120.00 and €80.00 due".
    standing: {
      nothing: "Nothing to pay",
      overdue: "{amount} due · {n} overdue",
      clearing: "{amount}, a bank payment clearing",
      due: "{amount} due",
    },
    balanceDue: "Balance due",
    // What is owed in currencies other than the customer's own, after the figure: "plus €800.00 and CA$650.00".
    alsoOwed: "plus {amounts}",
    openCount: "{n} invoices | {n} invoice | {n} invoices",
    nextDue: "{invoices} · next due {day}",
    overdueSince: "{invoices} · {n} overdue since {day}",
    nothingToPay: "Nothing to pay. Thank you.",
    balanceYear: "Your balance over the last year",
    // What a step of the balance's chart says when it is pointed at.
    stepTitle: "{day}: balance {amount}",
    // The invoices to pay, as the overview and the invoices page list them.
    invoice: "Invoice",
    for: "For",
    due: "Due",
    amount: "Amount",
    // Under the due day of an invoice a bank payment is clearing towards, while it is not late.
    clearing: "Payment clearing",
    // What the box of an invoice a bank payment is clearing towards says of it, on the invoice's page and the page its
    // link opens: "A bank payment of $2,337.30 is clearing. Until the bank answers, nothing more is due.", or, with
    // more still to pay, "A bank payment of $1,000.00 is clearing. The rest, $1,337.30, is still due."
    clearingAll: "A bank payment of {amount} is clearing. Until the bank answers, nothing more is due.",
    clearingPart: "A bank payment of {amount} is clearing. The rest, {rest}, is still due.",
    // A customer not sent an invoice yet, on the overview and the invoices page.
    noInvoices: "No invoices yet",
    noInvoicesBody: "They show here as {business} sends them, and arrive by email too.",
    noInvoicesBodyNoName: "They show here as they are sent, and arrive by email too.",
    // On the invoices page, once a subscription's first invoice is coming: "Your first invoice comes on January 1, 2027:
    // $679.00, for Website care and the setup from your quote. It arrives by email too.", with Pay it automatically,
    // which opens Turning autopay on, while autopay is off.
    firstComes: "Your first invoice comes on {day}: {amount}, for {name}. It arrives by email too.",
    firstComesSetup:
      "Your first invoice comes on {day}: {amount}, for {name} and the setup from your quote. It arrives by email too.",
    payItAutomatically: "Pay it automatically",
    tryAgain: "Try again",
    // Paying online: the account card's button, and each invoice's at the end of its row, heard with the invoice's
    // number ("Pay INV-2026-0406"), under a column heard as Pay.
    payNow: "Pay now",
    pay: "Pay",
    payColumn: "Pay",
    // The account card's autopay line: "Autopay on · Visa ••4242", and under it "Next charge $978.50 on Jan 1, 2027,
    // with the 3% card fee"; "Autopay off", and "Turn it on to pay your subscription automatically.", Turn it on a link;
    // or while it waits for a method (not drawn), "Autopay paused", and "Choose a card or bank account for it to pay
    // your subscription again."
    autopayOn: "Autopay on · {method}",
    nextCharge: "Next charge {amount} on {day}",
    nextChargeFee: "Next charge {amount} on {day}, with the {fee} card fee",
    // PayPal's, as drawn: "Next charge $269.10 on Jan 1, 2027, with the 3.5% PayPal fee".
    nextChargePayPalFee: "Next charge {amount} on {day}, with the {fee} PayPal fee",
    autopayOff: "Autopay off",
    turnItOn: "Turn it on",
    turnOnToPay: "{turnOn} to pay your subscription automatically. | {turnOn} to pay your subscriptions automatically.",
    autopayPaused: "Autopay paused",
    chooseOne: "Choose a card or bank account",
    chooseOnePayPal: "Choose a card, bank account or PayPal account",
    // While the one autopay charged is saved still, but autopay is kept from it: "Choose another method for it to pay
    // your subscription again."
    chooseAnother: "Choose another method",
    chooseToPay: "{choose} for it to pay your subscription again. | {choose} for it to pay your subscriptions again.",
    // Once every subscription autopay paid is cancelled, in place of the next charge: "No more charges: it ends Dec 31",
    // or of several, the day the last ends.
    noMoreCharges:
      "No more charges: the last ends {day} | No more charges: it ends {day} | No more charges: the last ends {day}",
  },
  portalHome: {
    title: "Overview",
    hello: "Hello, {name}",
    helloNoName: "Hello",
    welcome: "Welcome, {name}",
    welcomeNoName: "Welcome",
    billsYou: "{customer} · {business} bills you here",
    // To a person who pays the customer's invoices, as a bookkeeper does: for whom, and their firm, under the greeting;
    // and with one sign-in for several customers, that it pays for each, and where to switch between them.
    payingFor: "Paying for {customer}",
    payingForFirm: "Paying for {customer} · {firm}",
    oneSignIn:
      "You pay for {n} customers of {business} with this one sign-in, and each sees only its own account. Switch between them from the account card.",
    oneSignInNoName:
      "You pay for {n} customers with this one sign-in, and each sees only its own account. Switch between them from the account card.",
    // Their To pay offers what can be paid online, all at once: "Pay all, $4,294.80".
    payAll: "Pay all, {amount}",
    chartTitle: "Your balance over the last twelve months",
    upAndDown: "Up when an invoice is sent, down when it is paid.",
    nextDue: "The next is due {day}.",
    overdueSince: "Overdue since {day}.",
    allPaid: "All paid up: thank you.",
    // The quotes waiting for the customer, each with Review, heard with its number: "QUO-2026-0090 · $9,138.95 once,
    // then $390.00 a month · valid until Dec 30".
    waiting: "Waiting for you",
    waitingLine: "{number} · {once} once, then {monthly} a month · valid until {date}",
    waitingLineOnce: "{number} · {once} once · valid until {date}",
    review: "Review",
    toPay: "To pay",
    allInvoices: "All invoices",
    noneToPay: "No invoices to pay.",
    // The last three payments, each with the day and how it came: "Dec 1, 2026 · Check 2901", or "Dec 1, 2026 ·
    // autopay" for one autopay made, and its receipt, heard with its number.
    recentPayments: "Recent payments",
    allPayments: "All payments",
    paidHow: "{day} · {how}",
    byAutopay: "autopay",
    receipt: "Receipt",
    // Beside them, the subscription, or each of several, with Manage: under its name, what each invoice bills before
    // tax and how often, and the day of the next (its first before it starts), or the day it ends once cancelled:
    // "$950.00 every month · next Jan 1, 2027".
    subscription: "Subscription",
    subscriptions: "Subscriptions",
    manage: "Manage",
    subNext: "{amount} {every} · next {day}",
    subFirst: "{amount} {every} · first {day}",
    subEnds: "{amount} {every} · ends {day}",
    subAlone: "{amount} {every}",
    // A new customer whose first invoice is coming: when, what it bills, and the steps that make it easy, each with
    // the way to it or Done: "Website care, $79.00 a month, and the $600.00 setup from the quote you approved on Dec 3.
    // Four things make it easy:".
    firstComes: "Your first invoice comes on {day}",
    firstBills: "{name}, {each}.",
    firstBillsSetup: "{name}, {each}, and the {setup} setup from your quote.",
    firstBillsQuote: "{name}, {each}, and the {setup} setup from the quote you approved on {day}.",
    // How many things make a first invoice easy, as many as Settings › Customer portal leaves customers to do.
    steps: "Four things make it easy:",
    stepsThree: "Three things make it easy:",
    stepsTwo: "Two things make it easy:",
    stepsOne: "One thing makes it easy:",
    // The progress bar, heard as its name, and under it: "1 of 4 done".
    gettingSet: "Getting set up",
    stepsDone: "{done} of {n} done",
    stepDone: "Done",
    methodStep: "Add a payment method",
    methodStepSub: "A card or bank account, kept by Stripe. Nothing is charged now.",
    // While a PayPal account can be saved too.
    methodStepSubPayPal: "A card or bank account, kept by Stripe, or a PayPal account. Nothing is charged now.",
    methodStepGo: "Add",
    autopayStep: "Pay your subscription automatically",
    // "Website care, $79.00 a month from January 1, 2027."
    autopayStepSub: "{name}, {each} from {day}.",
    autopayStepGo: "Turn on",
    detailsStep: "Check your company details",
    detailsStepSub: "The name and address on your invoices.",
    detailsStepGo: "Check",
    peopleStep: "Add people",
    peopleStepSub: "Anyone else who should get invoices, or approve quotes.",
    peopleStepGo: "Add",
    // Beside the invoices, the quotes that made their subscriptions: "QUO-2026-0091 · approved Dec 3 by Hannah Lee".
    quotes: "Quotes",
    quoteApproved: "{number} · approved {day} by {name}",
  },
  // Every invoice the customer has had: the ones to pay, the soonest due first, and a statement of the account.
  portalInvoices: {
    title: "Invoices",
    // "$4,294.80 to pay · the next is due December 18, 2026"
    sub: "{amount} to pay · the next is due {day}",
    subOverdue: "{amount} to pay · overdue since {day}",
    // Under the head when nothing is left to pay.
    allPaid: "All paid up: thank you.",
    statement: "Statement",
    find: "Find an invoice or amount",
    // Show chooses which of the lists the page shows, and When the year the paid ones were paid in.
    show: "Show",
    openAndPaid: "Open and paid",
    when: "When",
    anyTime: "Any time",
    toPay: "To pay",
    // "2 invoices · $4,294.80"
    count: "{n} invoices · {amount} | {n} invoice · {amount} | {n} invoices · {amount}",
    noMatch: "No invoice to pay matches “{query}”.",
    noneToPay: "No invoices to pay.",
    // Over the invoices to pay, paying all that can be paid online: "Pay all, $4,294.80".
    payAll: "Pay all, {amount}",
    // The paid invoices and what they came to, in the year When chose or at any time: "12 invoices this year ·
    // $11,400.00", "3 invoices in 2025 · $2,850.00".
    paid: "Paid",
    paidThisYear:
      "{n} invoices this year · {amount} | {n} invoice this year · {amount} | {n} invoices this year · {amount}",
    paidIn: "{n} invoices in {year} · {amount} | {n} invoice in {year} · {amount} | {n} invoices in {year} · {amount}",
    paidAny: "{n} invoices · {amount} | {n} invoice · {amount} | {n} invoices · {amount}",
    // The column of the day each was paid, with how under it: by the payment's way, or account credit, or autopay, or,
    // for one that took more than one payment, how many: "2 payments".
    paidOn: "Paid",
    inPayments: "{n} payments",
    fromCredit: "Account credit",
    byAutopay: "By autopay",
    // The link at the end of each row that saves its PDF, heard with the invoice's number ("PDF INV-2026-0407"), under a
    // column heard as PDF.
    pdf: "PDF",
    pdfColumn: "PDF",
    paidNoMatch: "No paid invoice matches “{query}”.",
    paidNone: "No invoices paid yet.",
    paidNoneThisYear: "No invoices paid this year.",
    paidNoneIn: "No invoices paid in {year}.",
  },
  portalQuotes: {
    title: "Quotes",
    // Under the head: "Approve or decline the quotes Fjord Works sends you."
    sub: "Approve or decline the quotes {business} sends you.",
    subNoName: "Approve or decline the quotes sent to you.",
    waiting: "Waiting for you",
    noneWaiting: "No quotes waiting for you.",
    // Under a waiting quote's title: "QUO-2026-0090 · sent Nov 30 · valid until December 30, 2026, in 3 weeks".
    about: "{number} · sent {sent} · valid until {until}, {when}",
    once: "One-time",
    monthly: "Then every month",
    // The deposit approving it invoices: "Deposit on approval, 25%".
    deposit: "Deposit on approval, {percent}%",
    // Opens the quote, heard with its number ("Review and approve QUO-2026-0090"), as is the link that saves its PDF.
    review: "Review and approve",
    pdf: "PDF",
    // Under the quotes waiting, everybody whose role approves quotes, then for an account owner the way to People:
    // "Dana Whitlock and Dr. Nora Fields can approve quotes for Harbor & Pine Dental. Change who".
    canApprove: "{names} can approve quotes for {customer}.",
    changeWho: "Change who",
    earlier: "Earlier quotes",
    earlierSub: "Kept here with their PDFs, whatever was decided.",
    quote: "Quote",
    sent: "Sent",
    status: "Status",
    // Under what an earlier quote was for: "then $150.00 a month".
    thenMonthly: "then {amount} a month",
  },
  // The development stand-in's card field, drawn as Stripe's is.
  devCard: {
    number: "Card number",
    brands: "Visa, Mastercard, American Express, Discover",
    expiry: "Expiry",
    expiryPlaceholder: "MM / YY",
    cvc: "Security code",
    cvcPlaceholder: "CVC",
    zip: "ZIP code",
    numberWrong: "Your card number is incomplete or not right.",
    expiryWrong: "Type the expiry as MM / YY.",
    expired: "Your card has expired.",
    cvcWrong: "Your card's security code is incomplete.",
    zipWrong: "Your ZIP code is incomplete.",
  },
  // The development stand-in's bank account field, which takes the numbers Stripe's has the customer sign in for.
  devBankAccount: {
    routing: "Routing number",
    account: "Account number",
    routingWrong: "Your routing number is incomplete or not right.",
    accountWrong: "Your account number is incomplete or not right.",
  },
  // Stripe's fields, under Stripe, round what Stripe draws itself: each by the way it takes, a card or a US bank
  // account.
  stripeField: {
    opening: {
      card: "Opening the card field…",
      bank_account: "Opening the bank account field…",
    },
    unreachable: {
      card: "The card field couldn't be loaded from Stripe. Check your connection, and that nothing in your browser blocks js.stripe.com, then try again.",
      bank_account:
        "The bank account field couldn't be loaded from Stripe. Check your connection, and that nothing in your browser blocks js.stripe.com, then try again.",
    },
    notReady: {
      card: "The card field is still opening. Try again in a moment.",
      bank_account: "The bank account field is still opening. Try again in a moment.",
    },
    unchecked: {
      card: "Your card couldn't be checked. Try again.",
      bank_account: "Your bank account couldn't be checked. Try again.",
    },
  },
  // Paying invoices online, from the portal.
  portalPay: {
    title: "Pay invoices",
    back: "Invoices",
    // "2 invoices · $4,294.80 due"
    sub: "No invoices · {amount} due | 1 invoice · {amount} due | {n} invoices · {amount} due",
    what: "What you're paying",
    payThis: "Pay {number}",
    // "due Dec 18"
    due: "due {day}",
    all: "All of it, {amount}",
    part: "Part of it",
    partAmount: "Amount to pay",
    partPlaceholder: "0.00",
    partHelp: "At least {amount}. A part payment goes to the invoice due first.",
    partUnread: "Type an amount, such as 250.00.",
    partLeast: "Pay at least {amount}.",
    partMore: "That is more than the invoices ticked come to, {amount}.",
    how: "How you pay",
    methods: {
      card: "Card",
      paypal: "PayPal",
      bank_account: "US bank account",
    },
    // PayPal as a way to pay, among the saved ones and the field: "PayPal · Pay from your PayPal account ·
    // +3.5% fee". Its button opens PayPal's own page, and the line under the ways says so.
    paypal: {
      sub: "Pay from your PayPal account",
      // PayPal's own row while a PayPal account is saved, which has a row of its own.
      another: "Another PayPal account",
      anotherSub: "Pay from it on PayPal's own page",
      opens:
        "PayPal's button opens PayPal, where you sign in and confirm. Then you come back here. Paying doesn't save your PayPal account.",
      // While a PayPal account can be saved and none is, with Payment methods a link.
      opensSave:
        "PayPal's button opens PayPal, where you sign in and confirm. Then you come back here. Paying doesn't save your PayPal account: to have autopay use it, add it in {methods}.",
    },
    // The field's row while nothing is saved, beside PayPal's: a card or a bank account, typed in.
    field: {
      both: "Card or bank account",
      card: "Card",
      bank_account: "US bank account",
    },
    // Back from PayPal's page without having paid there.
    leftPayPal: "You left PayPal before paying. Nothing was charged.",
    // "+3% fee"
    feeTag: "+{fee} fee",
    // "2.9% + $0.30"
    feeBoth: "{percent} + {fixed}",
    noFee: "No fee",
    // Over the bank account's field: Stripe's has the customer sign in to their bank, and the development stand-in's
    // takes the numbers.
    bankSignIn: "Sign in to your bank through Stripe.",
    bankTyped: "Type your routing and account numbers.",
    bankClears: "A bank payment takes about four business days to clear. The invoice shows it as clearing until then.",
    secure: "Card and bank details go straight to Stripe. {business} never sees them.",
    // Each NoName is the same before the business has a name.
    secureNoName: "Card and bank details go straight to Stripe. Staff never see them.",
    // Under the field, with Payment methods a link: "Paying doesn't save this card. To keep one for next time, add it in
    // Payment methods, or when you turn on autopay."
    notSavedCard:
      "Paying doesn't save this card. To keep one for next time, add it in {methods}, or when you turn on autopay.",
    notSavedBank:
      "Paying doesn't save this bank account. To keep one for next time, add it in {methods}, or when you turn on autopay.",
    // The same for a person whose role does not save payment methods, which the account's owners do.
    notSavedCardOnly: "Paying doesn't save this card.",
    notSavedBankOnly: "Paying doesn't save this bank account.",
    // A card or bank account the customer saved, as a way to pay, under its name: "Expires 04/28 · saved".
    savedCard: "Expires {expiry} · saved",
    savedBank: "US bank account · saved",
    // A saved PayPal account, under "PayPal": "stay{'@'}blueheroninn.example · saved".
    savedPayPal: "{email} · saved",
    // The same of the one autopay charges: "Expires 04/28 · saved, and autopay uses it".
    autopayCard: "Expires {expiry} · saved, and autopay uses it",
    autopayBank: "US bank account · saved, and autopay uses it",
    autopayPayPal: "{email} · saved, and autopay uses it",
    // The way to pay with one not saved, typed into the field, and what it costs: "A card adds the 3% fee; a bank
    // account has none".
    another: {
      both: "Another card or bank account",
      card: "Another card",
      bank_account: "Another bank account",
    },
    anotherFee: "A card adds the {fee} fee; a bank account has none",
    anotherCardFee: "A card adds the {fee} fee",
    // Before the rest of the summary's note, paying with one saved: "Charged to Visa ••4242 now."
    chargedTo: "Charged to {method} now.",
    chargedToPayPal: "Charged to your PayPal account now.",
    // Under the summary, paying with one saved, as no field says where its details went.
    paidThrough: {
      card: "Paid through Stripe. {business} never sees your card number.",
      bank_account: "Paid through Stripe. {business} never sees your account number.",
      paypal: "Paid through PayPal. {business} never sees your PayPal password.",
    },
    paidThroughNoName: {
      card: "Paid through Stripe. Staff never see your card number.",
      bank_account: "Paid through Stripe. Staff never see your account number.",
      paypal: "Paid through PayPal. Staff never see your PayPal password.",
    },
    summary: "Summary",
    youPay: "You pay",
    // "Card processing fee, 3%", and PayPal's: "PayPal processing fee, 3.5%"
    feeLine: "Card processing fee, {fee}",
    payPalFeeLine: "PayPal processing fee, {fee}",
    bankLine: "Bank account",
    noFeeLine: "No fee",
    total: "Total",
    pay: "Pay {amount}",
    bankSaves: "A bank account has no fee: it would save you {amount} here.",
    // Under PayPal's button, before what a bank account would save: "PayPal charges $4,445.12."
    payPalCharges: "PayPal charges {amount}.",
    bankClearsInvoices:
      "A bank payment takes about four business days to clear. Your invoices show it as clearing until then.",
    notOnline: "{business} doesn't take payments online yet. Your invoices say how else to pay.",
    notOnlineNoName: "Payments aren't taken online yet. Your invoices say how else to pay.",
    nothing: "Nothing to pay",
    nothingSub: "Every invoice is paid. Thank you.",
    // Every invoice open takes no way to pay online, over notHere.
    nothingOnline: "Nothing to pay online",
    // The invoices left out, as staff turned every way to pay online off for them, each number leading to its invoice:
    // "INV-2026-0406 is paid by check or bank transfer, not online."
    notHere:
      "{numbers} is paid by check or bank transfer, not online. | {numbers} are paid by check or bank transfer, not online.",
    // Which of the invoices ticked one of the ways, or a part, is turned off for: "INV-2026-0406 and INV-2026-0410
    // can't be paid by card or PayPal."
    notBy: "{numbers} can't be paid by {ways}.",
    notInPart: "{numbers} can't be paid in part.",
    // Ticked together, no way pays them all, the first sentence in bold, with notBy between.
    notTogether: "These invoices can't be paid together.",
    oneAtATime: "Tick one at a time to pay it.",
    // Pay, while the payment is made.
    paying: "Paying…",
    // A payment the provider is still working on, which needs nothing more of the customer.
    processing:
      "Your bank is still working on this payment. Nothing more is needed: the receipt comes by email once it goes through.",
    processingPayPal:
      "PayPal is still finishing this payment. Nothing more is needed: the receipt comes by email once it goes through.",
    // A card the bank declined, said plainly, the first sentence in bold: "Your card was declined. Your bank said there
    // isn't enough money on it, and nothing was charged. Try another card, or a bank account, which has no fee." What
    // the bank said is by the payment provider's code, and a code these words do not know is said as a plain decline,
    // as Stripe asks for a card reported lost or stolen. Then what to try: another card, and a bank account where one is
    // offered.
    declined: {
      title: "Your card was declined.",
      notApprovedTitle: "The payment wasn't approved.",
      cardDetailsTitle: "Those card details can't be used.",
      said: {
        card_declined: "Nothing was charged.",
        insufficient_funds: "Your bank said there isn't enough money on it, and nothing was charged.",
        expired_card: "Your bank said it has expired, and nothing was charged.",
        incorrect_cvc: "Your bank said the security code is wrong, and nothing was charged.",
        payment_intent_authentication_failure: "Your bank didn't approve it, and nothing was charged.",
        not_approved: "Nothing was charged.",
        card_details: "Nothing was charged.",
      },
      tryCard: "Try another card.",
      tryBank: "Try another card, or a bank account.",
      tryBankNoFee: "Try another card, or a bank account, which has no fee.",
      typeAgain: "Type them in again, or try another card.",
      approveAgain: "Pay again to approve it, or try another card.",
      // A payment from a bank account that was not made, by the provider's answer: details it could not use, or
      // anything else. Then what to try: the account again, or another, and a card where one is offered.
      bankDetailsTitle: "Those bank details can't be used.",
      bankTitle: "The payment from your bank account wasn't made.",
      bankAgain: "Try your bank account again.",
      bankAgainOrCard: "Try your bank account again, or pay by card.",
      tryAccount: "Try another bank account.",
      tryAccountOrCard: "Try another bank account, or pay by card.",
      // PayPal declining the payment as it is captured: "PayPal declined the payment. Nothing was charged. Pay with
      // PayPal again to choose another way to pay in PayPal, or pay by card or bank account.", by the other ways
      // offered.
      payPalTitle: "PayPal declined the payment.",
      payPalAgain: {
        none: "Pay with PayPal again to choose another way to pay in PayPal.",
        both: "Pay with PayPal again to choose another way to pay in PayPal, or pay by card or bank account.",
        card: "Pay with PayPal again to choose another way to pay in PayPal, or pay by card.",
        bank_account: "Pay with PayPal again to choose another way to pay in PayPal, or pay from a bank account.",
      },
    },
  },
  // PayPal's own button, as PayPal draws it: its wordmark, which is PayPal's and never translated, and what it does,
  // for a screen reader.
  payPal: {
    button: "Pay with PayPal",
    wordmark: {
      pay: "Pay",
      pal: "Pal",
    },
  },
  // PayPal's approval page on a development server, whose payments the stand-in takes: the page PayPal draws to have a
  // payment approved, drawn by BillCycle as there is no PayPal to draw it. Each answer sends the payer back, as
  // PayPal's would.
  devPayPal: {
    title: "Pay with PayPal",
    // "Fjord Works asks for $4,445.12, for Invoices INV-2026-0406, INV-2026-0435."
    asks: "{business} asks for {amount}, for {description}.",
    // Each NoName is the same before the business has a name.
    asksNoName: "You are asked for {amount}, for {description}.",
    // The account it is paid from: the stand-in's own, unless another is typed.
    payer: "PayPal account",
    payerPlaceholder: "payer{'@'}paypal.example",
    payerHelp: "An address that starts with action{'@'} is asked to approve again once back.",
    approve: "Approve",
    decline: "Decline",
    pending: "Leave pending",
    cancel: "Cancel",
    note: "This stands in for PayPal's own page on a development server. No real money moves.",
    // An order answered already, whose payer can only go back.
    answered: "This payment has been answered already.",
    back: "Go back",
    // A PayPal account being saved, as PayPal's vault asks for it: "Fjord Works asks to charge this PayPal account when
    // you pay. Nothing is charged now."
    saveTitle: "Save with PayPal",
    asksSave: "{business} asks to charge this PayPal account when you pay. Nothing is charged now.",
    asksSaveNoName: "You are asked to let this PayPal account be charged when you pay. Nothing is charged now.",
    payerHelpSave:
      "An address that starts with declined{'@'} is declined when it pays, and one that starts with action{'@'} is asked to approve its payments again.",
    answeredSave: "This PayPal account has been answered already.",
  },
  // The customer's bank on a development server, whose payments the stand-in takes: the window a real bank opens over
  // the Pay page to have a payment approved, drawn by BillCycle as there is no bank to draw it.
  devBank: {
    title: "Approve this payment",
    // "Fjord Works asks for $4,423.64."
    asks: "{business} asks for {amount}.",
    // Each NoName is the same before the business has a name.
    asksNoName: "You are asked for {amount}.",
    note: "This stands in for your bank's own window on a development server. No real money moves.",
    approve: "Approve",
    refuse: "Refuse",
    // The same window over Payment methods, for a card being saved: "Fjord Works asks to keep your card on file. …"
    titleSaving: "Approve this card",
    asksSaving: "{business} asks to keep your card on file. Nothing is charged now.",
    asksSavingNoName: "You are asked to keep your card on file. Nothing is charged now.",
  },
  // The cards and bank accounts the customer saved, to pay with again: kept by the payment provider, and shown by their
  // brand or bank and last four digits.
  portalMethods: {
    title: "Payment methods",
    lead: "The cards and bank accounts you pay with.",
    // Each PayPal is the same while a PayPal account can be saved, or one is.
    leadPayPal: "The cards, bank accounts and PayPal accounts you pay with.",
    saved: "Saved",
    savedSub: "Cards and bank accounts are kept by Stripe. {business} sees only the brand and last four digits.",
    // Each NoName is the same before the business has a name.
    savedSubNoName: "Cards and bank accounts are kept by Stripe. Staff see only the brand and last four digits.",
    savedSubPayPal:
      "Cards and bank accounts are kept by Stripe, PayPal accounts by PayPal. {business} sees only the brand and last four digits, or the PayPal address.",
    savedSubPayPalNoName:
      "Cards and bank accounts are kept by Stripe, PayPal accounts by PayPal. Staff see only the brand and last four digits, or the PayPal address.",
    // Under a saved card's name, "Expires 04/28 · saved Dec 12"; an expired card's, and a bank account's; and under
    // "PayPal", a PayPal account's address: "stay{'@'}blueheroninn.example · saved Dec 3".
    cardLine: "Expires {expiry} · saved {day}",
    expiredLine: "Expired {expiry} · saved {day}",
    bankLine: "US bank account · saved {day}",
    payPalLine: "{email} · saved {day}",
    // The one autopay charges says what it pays in place of when it was saved: "Expires 04/28 · pays Website care".
    cardPays: "Expires {expiry} · pays {pays}",
    expiredPays: "Expired {expiry} · pays {pays}",
    bankPays: "US bank account · pays {pays}",
    paysLine: "Pays {pays}",
    // Under the address of the PayPal account autopay charges, what it pays and its next charge, with PayPal's fee:
    // "Pays Website & booking · next $269.10 on Jan 1, 2027, with the 3.5% fee".
    payPalPays: "Pays {pays} · next {amount} on {day}",
    payPalPaysFee: "Pays {pays} · next {amount} on {day}, with the {fee} fee",
    expired: "Expired",
    // A card that runs out at the end of this month or the next.
    expiresSoon: "Expires soon",
    autopay: "Autopay",
    // Over the list, when the card autopay charges runs out before autopay next charges it: "Visa ••1881 expires at the
    // end of December 2026." in bold, then the charge at stake, "Autopay charges it next on January 1, 2027: $190.55
    // for Website & lead forms, with the card fee. Replace it before then, or that charge will fail."
    endsFirst: "{method} expires at the end of {month}.",
    endsFirstMore:
      "Autopay charges it next on {day}: {amount} for {subscription}. Replace it before then, or that charge will fail.",
    endsFirstFee:
      "Autopay charges it next on {day}: {amount} for {subscription}, with the card fee. Replace it before then, or that charge will fail.",
    replaceCard: "Replace card",
    // Over the one autopay charges, whose Remove is off.
    autopayUses: {
      card: "Autopay uses this card. Move autopay to another method first.",
      bank_account: "Autopay uses this bank account. Move autopay to another method first.",
      paypal: "Autopay uses this PayPal account. Move autopay to another method first.",
    },
    replace: "Replace",
    remove: "Remove",
    // Replace and Remove as a screen reader hears them, beside each of several: "Remove Visa ••4242".
    removeThis: "Remove {method}",
    savedLine: "Saved {day}",
    addCard: "Add a card",
    addBank: "Add a bank account",
    addPayPal: "Add a PayPal account",
    nothing: "Nothing saved yet",
    nothingSub:
      "Each invoice waits for you to pay it. Save a card or bank account, and pay with it next time without typing it in again.",
    nothingSubPayPal:
      "Each invoice waits for you to pay it. Save a card, bank account or PayPal account, and pay with it next time without giving its details again.",
    // The same while autopay is offered and has a subscription to pay, as the drawing's: "Each invoice waits for you to
    // pay it. Save a way to pay, and autopay can pay your subscription's invoices by itself."
    nothingSubAutopay:
      "Each invoice waits for you to pay it. Save a way to pay, and autopay can pay your subscriptions' invoices by itself. | Each invoice waits for you to pay it. Save a way to pay, and autopay can pay your subscription's invoices by itself. | Each invoice waits for you to pay it. Save a way to pay, and autopay can pay your subscriptions' invoices by itself.",
    notOnline: "{business} doesn't take cards or bank accounts online yet, so none can be saved.",
    notOnlineNoName: "Cards and bank accounts aren't taken online yet, so none can be saved.",
    // While card fees were paid this year and no bank account is saved, with Add one a link: "You have paid $128.84 in
    // card fees this year, 3% of each card payment. A bank account has no fee."
    skipFee: "Skip the card fee with a bank account",
    skipFeeSays: "You have paid {fees} in card fees this year, {fee} of each card payment. A bank account has no fee.",
    // The same while autopay charges a card or a PayPal account, and may charge a bank account.
    skipFeeSaysAutopay:
      "You have paid {fees} in card fees this year, {fee} of each card payment. A bank account has no fee, and autopay can use it instead.",
    // The same for PayPal's fee, while it came to more than the card's: "You have paid $284.33 in PayPal fees this
    // year, 3.5% of each PayPal payment. A bank account has no fee."
    skipPayPalFee: "Skip the PayPal fee with a bank account",
    skipPayPalFeeSays:
      "You have paid {fees} in PayPal fees this year, {fee} of each PayPal payment. A bank account has no fee.",
    skipPayPalFeeSaysAutopay:
      "You have paid {fees} in PayPal fees this year, {fee} of each PayPal payment. A bank account has no fee, and autopay can use it instead.",
    addOne: "Add one",
    goodToKnow: "Good to know",
    notes: {
      secure:
        "Card and bank details go straight to Stripe, which keeps what you save. {business} never sees a full card number.",
      secureNoName:
        "Card and bank details go straight to Stripe, which keeps what you save. Staff never see a full card number.",
      securePayPal:
        "Card and bank details go straight to Stripe, and your PayPal sign-in to PayPal; each keeps what you save. {business} never sees a full card number or your PayPal password.",
      securePayPalNoName:
        "Card and bank details go straight to Stripe, and your PayPal sign-in to PayPal; each keeps what you save. Staff never see a full card number or your PayPal password.",
      where:
        "A card or bank account is saved here, or when you turn on autopay. Paying an invoice doesn't save what you pay with.",
      wherePayPal:
        "A card, bank account or PayPal account is saved here, or when you turn on autopay. Paying an invoice doesn't save what you pay with.",
      autopay: "Autopay uses one method at a time. If you move it, the next charge uses the new one.",
      bank: "A bank account is checked once with your bank, and then has no fee.",
      bankChecked: "A bank account is checked once with your bank.",
      // How a PayPal account is saved, with the fee added to each payment with it, "3.5%", while there is one: the
      // business's fee, as Settings › Payments words it, not PayPal's.
      payPal:
        "A PayPal account is saved through PayPal, where you agree that {business} may charge it. Removing {business} in your PayPal settings stops it too.",
      payPalFee:
        "A PayPal account is saved through PayPal, where you agree that {business} may charge it. A {fee} processing fee is added to each PayPal payment. Removing {business} in your PayPal settings stops it too.",
      payPalNoName:
        "A PayPal account is saved through PayPal, where you agree that it may be charged. Removing the business in your PayPal settings stops it too.",
      payPalFeeNoName:
        "A PayPal account is saved through PayPal, where you agree that it may be charged. A {fee} processing fee is added to each PayPal payment. Removing the business in your PayPal settings stops it too.",
      remove: "Removing a method stops it being charged. If autopay uses it, move autopay first.",
    },
    // The window one is saved in, and in which one takes the place of another: "Replace Visa ••4242".
    replaceTitle: "Replace {method}",
    replaceSays: "Once the new one is saved, {method} is removed.",
    ways: "What to save",
    saveCard: "Save card",
    saveBank: "Save bank account",
    // The save button, while it saves.
    savingNow: "Saving…",
    cancel: "Cancel",
    nothingCharged: {
      card: "Nothing is charged now. Stripe checks the card with your bank.",
      bank_account: "Nothing is charged now. Stripe checks the account with your bank.",
    },
    // The window a PayPal account is saved from: what PayPal's page asks, PayPal's button as a screen reader hears it,
    // and where the customer comes back to. One back from PayPal's page without saving is told so.
    payPalOpens:
      "PayPal opens. Sign in there, and agree that {business} may charge your PayPal account. Nothing is charged now.",
    payPalOpensNoName:
      "PayPal opens. Sign in there, and agree that your PayPal account may be charged. Nothing is charged now.",
    saveWithPayPal: "Save with PayPal",
    payPalBack: "Then you come back here. PayPal keeps the account; {business} sees only its address.",
    payPalBackNoName: "Then you come back here. PayPal keeps the account; staff see only its address.",
    leftPayPal: "You left PayPal before saving. Nothing was saved.",
    // What is said once it is done: "Visa ••4242 is saved.", "Your PayPal account is saved."
    savedToast: "{method} is saved.",
    yourPayPal: "Your PayPal account",
    replacedToast: "{method} is saved, in place of {old}.",
    // After either, for one saved for autopay; and for one that replaced autopay's without it.
    autopayToast: "Autopay charges it from now on.",
    autopayWaits: "Autopay waits until you choose a card or bank account for it.",
    // The switch in the window, which saves it for autopay to charge, and the line under it: "Autopay uses Visa ••4242
    // now, and moves to this card.", or while autopay is off, "Pays each invoice of Website care by itself, from
    // January 1, 2027."
    useForAutopay: "Use it for autopay",
    moves: {
      card: "Autopay uses {method} now, and moves to this card.",
      bank_account: "Autopay uses {method} now, and moves to this bank account.",
      paypal: "Autopay uses {method} now, and moves to this PayPal account.",
    },
    paysFrom: "Pays each invoice of {subscriptions} by itself, from {day}.",
    paysEach: "Pays each invoice of {subscriptions} by itself.",
    yourSubscriptions: "your subscriptions",
    removedToast: "{method} is removed.",
    // A card or bank account not saved, said plainly in the window, the first sentence in bold: "Your card was declined.
    // Nothing was saved. Try another card." What the bank said is by the payment provider's code, and a code these
    // words do not know is said as a plain decline.
    declined: {
      title: "Your card was declined.",
      notApprovedTitle: "The card wasn't approved.",
      cardDetailsTitle: "Those card details can't be used.",
      bankTitle: "Your bank account wasn't saved.",
      bankDetailsTitle: "Those bank details can't be used.",
      said: {
        card_declined: "Nothing was saved.",
        expired_card: "Your bank said it has expired, and nothing was saved.",
        incorrect_cvc: "Your bank said the security code is wrong, and nothing was saved.",
        payment_intent_authentication_failure: "Your bank didn't approve it, and nothing was saved.",
        setup_intent_authentication_failure: "Your bank didn't approve it, and nothing was saved.",
        bank_not_verified: "Your bank couldn't confirm the account at once, and nothing was saved.",
      },
      tryCard: "Try another card.",
      typeAgain: "Type them in again, or try another card.",
      approveAgain: "Save it again to approve it, or try another card.",
      tryAccount: "Try again, or another bank account.",
      // A PayPal account PayPal would not save, whatever its code, then what to try, by the other ways offered.
      payPalTitle: "PayPal didn't save your PayPal account.",
      payPalAgain: {
        none: "Nothing was saved. Try again with PayPal.",
        card: "Nothing was saved. Try again with PayPal, or add a card.",
        bank_account: "Nothing was saved. Try again with PayPal, or add a bank account.",
        both: "Nothing was saved. Try again with PayPal, or add a card or bank account.",
      },
    },
  },
  // Every payment the customer has made, with its receipt, and what they paid this year.
  portalPayments: {
    title: "Payments",
    sub: "What you have paid, and the receipt for each.",
    // The figure: what they paid this year, card fees in, and in how many payments: "12 payments".
    paidThisYear: "Paid this year",
    count: "{n} payments | {n} payment | {n} payments",
    // How many of them autopay made, "12 of 12", with the card or bank account it charges under it, or that it is
    // paused for want of one, as the account card says, or off.
    byAutopay: "By autopay",
    autopayOf: "{n} of {of}",
    autopayPaused: "Autopay paused",
    autopayOff: "Autopay is off",
    // What their card fees came to, with a link to adding a bank account, which adds none.
    cardFees: "Card fees",
    bankHasNone: "A bank account has none",
    list: "Payments",
    listSub: "Newest first, each with its receipt.",
    statement: "Statement",
    // The list's columns, the last a link that saves the receipt, heard with its number: "Receipt RCT-2026-0398".
    date: "Date",
    receipt: "Receipt",
    paidWith: "Paid with",
    amount: "Amount",
    download: "Download",
    // Under the receipt's number, the invoices it paid: "for INV-2026-0407".
    forInvoices: "for {numbers}",
    // Under how a check, a transfer or cash came, which staff recorded: "Recorded by Fjord Works"; and under one
    // autopay made.
    recordedBy: "Recorded by {business}",
    autopay: "Autopay",
    // Under what was paid in all, the card fee in it: "with $28.50 card fee", or PayPal's: "with $81.81 PayPal fee".
    withFee: "with {fee} card fee",
    withPayPalFee: "with {fee} PayPal fee",
    none: "No payments yet. Each one you make shows here, with its receipt.",
    // The Credit card above the payments: the account credit the customer has, where it came from, and what using it
    // on the invoice it can go on would do, which the button does.
    credit: "Credit",
    creditLabel: "Account credit",
    // Under the figure, the payment it was left over from, by its receipt and the day it came in, or each payment's
    // receipt when there are several: "Left over from your payment RCT-2026-0412, December 2, 2026."; a credit note
    // that gave it, by its number, the day it was issued and why, as drawn; or, with credit notes among several, each
    // by its number: "From RCT-2026-0412 and credit note CN-2026-0007."
    creditFromOne: "Left over from your payment {receipt}, {day}.",
    creditFromSeveral: "Left over from your payments {receipts}.",
    creditFromNote: "From credit note {number}, {day}: {reason}.",
    creditFromMixed: "From {from}.",
    creditNoteNamed: "credit note {number}",
    // Beside Use it, each credit note that gave the credit, as its PDF: "Credit note", or by its number among several.
    creditNote: "Credit note",
    creditNoteNumbered: "Credit note {number}",
    // What using it would do: pay the invoice in full with some left for a later one, as the drawing words it, pay it
    // in full exactly, or pay part of it: "Use it on INV-2026-0432, due December 16, 2026: it pays $100.00 of the
    // $120.00 owed. Or keep it for later."
    creditPaysWithRest:
      "Use it on {number}, due {day}: {pays} of it pays that in full, and {rest} stays for a later invoice. Or keep it all for later.",
    creditPaysAll: "Use it on {number}, due {day}: it pays that in full. Or keep it for later.",
    creditPaysPart: "Use it on {number}, due {day}: it pays {pays} of the {owed} owed. Or keep it for later.",
    // With no invoice that can take any now.
    creditNext: "It comes off your next invoice on its own.",
    useOn: "Use it on {number}",
    // Once used: "INV-2026-0432 is paid in full from your account credit.", or "$100.00 of your account credit went to
    // INV-2026-0432."
    creditUsedAll: "{number} is paid in full from your account credit.",
    creditUsedPart: "{amount} of your account credit went to {number}.",
  },
  // The page after paying online, at /paid/{number}: what was paid, how, and where the receipt went.
  paymentDone: {
    title: "Payment received",
    // Under the title: every invoice it went to paid in full, or still owing after a part payment.
    paid: "Thank you. Your invoice is paid. | Thank you. Your invoice is paid. | Thank you. Your invoices are paid.",
    part: "Thank you. It went towards your invoice. | Thank you. It went towards your invoice. | Thank you. It went towards your invoices.",
    // Under what was charged: "Charged to Visa ••4242 · December 6, 2026, 10:21 AM"; or from a PayPal account:
    // "Paid with PayPal, office@harborpine.example · December 6, 2026, 10:21 AM".
    charged: "Charged to {card} · {when}",
    paidWithPayPal: "Paid with PayPal, {payer} · {when}",
    paidWithPayPalNoPayer: "Paid with PayPal · {when}",
    // The fee's line and the total's are the Pay page's words, as the summary there said them before paying.
    // "Receipt RCT-2026-0415 is on its way to office@harborpine.example."
    receiptTo: "Receipt {receipt} is on its way to {to}.",
    download: "Download receipt",
    back: "Back to your account",
    // A bank payment, which only starts here, and clears in some days.
    onItsWay: "Payment on its way",
    started: "Your bank payment has started.",
    // Under what was paid from a bank account: "From Bar Harbor Bank ••3412 · December 6, 2026, 10:21 AM".
    from: "From {bank} · {when}",
    // Its fee's line: "Bank payment … No fee".
    bankLine: "Bank payment",
    // While it clears, by the invoices it went to: "… This one should clear by Thursday, December 10. …"
    clears:
      "A bank payment takes about four business days. This one should clear by {day}. Until then your invoice shows it as clearing, and nothing more is due. The receipt comes when it clears; if the bank turns it down, we email you. | A bank payment takes about four business days. This one should clear by {day}. Until then your invoices show it as clearing, and nothing more is due. The receipt comes when it clears; if the bank turns it down, we email you.",
  },
  // The customer's subscriptions: what each bills them for and how often, the invoice it makes next, and what its
  // invoices paid this year; and a subscription's own page, with its next invoice line by line and the latest it sent.
  portalSubscriptions: {
    title: "Subscriptions",
    // Under a subscription a quote waiting on them would add to: "If you approve QUO-2026-0090, $390.00 a month is
    // added when the new work starts, making this $1,340.00 a month."
    waiting:
      "If you approve {number}, {monthly} a month is added when the new work starts, making this {total} a month.",
    reviewQuote: "Review the quote",
    // Under the title: "What Fjord Works bills you for every month", or "… on a schedule" while any runs otherwise.
    sub: "What {business} bills you for every month",
    subNoName: "What you are billed for every month",
    subSchedule: "What {business} bills you for on a schedule",
    subScheduleNoName: "What you are billed for on a schedule",
    // Under each one's name, the parts joined by a dot: "$950.00 every month, on the 1st · since March 1, 2024", "…
    // starts January 1, 2027", "… ends June 30, 2027", and for one that has ended, "… started March 1, 2024".
    amountEvery: "{amount} {every}",
    since: "since {day}",
    starts: "starts {day}",
    started: "started {day}",
    ends: "ends {day}",
    manage: "Manage",
    nextInvoice: "Next invoice",
    firstInvoice: "First invoice",
    // A line of the next invoice billed once with it, a quote's one-time part: "Website setup, from the quote".
    fromQuote: "{line}, from the quote",
    // What a subscription a quote made is made of, the quote's lines, with the quote's PDF: under them, "From quote
    // QUO-2026-0091, approved by Hannah Lee on December 3, 2026.", and under a line billed every month, what it comes
    // to a month: "$79.00 a month".
    whatsIn: "What's in it",
    quotePDF: "Quote",
    fromQuoteBy: "From quote {number}, approved by {name} on {day}.",
    aMonth: "{amount} a month",
    // Under the next invoice's day on the list: "$950.00, in 3 weeks"; over its figure on the page: "January 1, 2027,
    // in 3 weeks".
    nextAmount: "{amount}, {when}",
    nextOn: "{day}, {when}",
    noMore: "No more invoices",
    // One whose runs wait, as they do while its customer pays in another currency than it bills in.
    noneForNow: "None for now",
    // Under No more invoices: "INV-2026-0412, for December 2026, was the last."
    theLast: "{number}, for {month}, was the last.",
    // Each card's Autopay column: "On", over the method it charges, "Visa ••4242"; "Off"; or "Paused", while it waits
    // for a method (not drawn), over why: its card or bank account gone, its last try at an invoice declined, "The last
    // try at INV-2026-0434 was declined", or the method it charged one it may charge no longer.
    autopay: "Autopay",
    autopayOn: "On",
    autopayOff: "Off",
    autopayOffSub: "Each invoice waits for you",
    autopayPaused: "Paused",
    autopayPausedSub: "Its card or bank account is gone",
    autopayPausedSubDeclined: "The last try at {number} was declined",
    autopayPausedSubLeftOut: {
      bank_account: "It no longer charges bank accounts",
      paypal: "It no longer charges PayPal accounts",
      currency: "Its method can't pay in your currency",
    },
    paidThisYear: "Paid this year",
    // Under what was paid, how many invoices, and how many of them autopay paid, as drawn: "12 invoices, all by autopay",
    // or "12 invoices, 9 by autopay"; with none by autopay, how many alone.
    paidCount: "{n} invoices | {n} invoice | {n} invoices",
    paidAllAutopay: "{n} invoices, all by autopay | {n} invoice, by autopay | {n} invoices, all by autopay",
    paidSomeAutopay: "{n} invoices, {m} by autopay",
    // How autopay works, under the subscriptions while autopay pays any of them, in the drawing's four lines. When it
    // charges, for one subscription billed on a day every month: "Each month's invoice is emailed on the 1st, and
    // autopay pays it with Visa ••4242 that day, or on its due date if you choose."; for more, or one billed otherwise,
    // each invoice; with no choice while the day is the one the business fixes for everyone. Then the email before each
    // charge, while one is sent. What happens when a charge fails, by the retry days: "If a charge fails, it is tried
    // again 3, 7 and 14 days later, and you are emailed each time." The card fee, while there is one: "A card adds the
    // 3% card fee, $28.50 a month here. A bank account has none. Add a bank account". And turning it off.
    how: {
      title: "How autopay works",
      monthly: "Each month's invoice is emailed on the {day}, and autopay pays it with {method} {when}{or}.",
      each: "Each invoice is emailed the day it is issued, and autopay pays it with {method} {when}{or}.",
      thatDay: "that day",
      onDue: "on its due date",
      onDueLater: "on its due date, {days} later",
      orDue: ", or on its due date if you choose",
      orIssued: ", or the day it is issued if you choose",
      before: {
        d1: "You get an email a day before each charge.",
        d3: "You get an email three days before each charge.",
        d7: "You get an email a week before each charge.",
      },
      beforeDays: "You get an email {n} days before each charge.",
      retried: "If a charge fails, it is tried again {days} later, and you are emailed each time.",
      retriedQuiet: "If a charge fails, it is tried again {days} later.",
      // The retry days as a list: "3, 7 and 14 days".
      days: "{list} days | {list} day | {list} days",
      // With one try only, what is left to the customer.
      once: "If a charge fails, you are emailed, and the invoice waits for you to pay it.",
      onceQuiet: "If a charge fails, the invoice waits for you to pay it.",
      fee: "A card adds the {terms} card fee, {amount} {per} here.",
      feeAlone: "A card adds the {terms} card fee.",
      // Paying with a PayPal account (not drawn): "Your PayPal account adds the 3.5% PayPal fee, $33.25 a month here."
      payPalFee: "Your PayPal account adds the {terms} PayPal fee, {amount} {per} here.",
      payPalFeeAlone: "Your PayPal account adds the {terms} PayPal fee.",
      noBankFee: "A bank account has none.",
      addBank: "Add a bank account",
      // Paying with a bank account (not drawn).
      bankFee: "Your bank account adds no fee, where a card adds the {terms} card fee.",
      off: "Turn autopay off at any time. Each invoice then waits for you to pay it.",
    },
    // A customer billed on no schedule.
    none: "No subscriptions",
    noneBody: "When {business} bills you on a schedule, it shows here.",
    noneBodyNoName: "When you are billed on a schedule, it shows here.",
    // A subscription's page.
    back: "Subscriptions",
    invoices: "Invoices",
    // Under Invoices: "The last 6 of 12 this year", or with no more this year than it lists, "4 this year".
    lastOf: "The last {shown} of {n} this year",
    thisYear: "{n} this year",
    allInvoices: "All invoices",
    invoice: "Invoice",
    month: "Month",
    paid: "Paid",
    amount: "Amount",
    noInvoices: "No invoices yet",
    // "The first comes on January 1, 2027, then every month, on the 1st."
    firstComes: "The first comes on {day}, then {every}.",
    // One the customer cancelled: its next invoice, that there are no more, by the day it ends, as the list says it and
    // as the page does, with the last it sent and the next it does not: "December 2026, paid on Dec 1 with
    // INV-2026-0401, is the last. The January invoice of $950.00 is not sent."
    endsOn: "Ends {day}",
    lastPaid: "{month}, paid on {day} with {number}, is the last.",
    lastDue: "{month}, {number}, is the last, due {day}.",
    notSent: "The {month} invoice of {amount} is not sent.",
    // Over its page, as drawn: "You cancelled this subscription today at 10:40 AM. It runs to December 31, 2026, the end
    // of the month you have paid for, then ends. Nothing more is invoiced or charged, and Fjord Works has been told.
    // Changed your mind? Keep it, any time until then." While its last invoice is not paid yet, the period is the one
    // billed for.
    cancelledToday: "You cancelled this subscription today at {time}.",
    cancelledYesterday: "You cancelled this subscription yesterday at {time}.",
    cancelledOn: "You cancelled this subscription on {day} at {time}.",
    runsPaid: "It runs to {ends}, the end of the {period} you have paid for, then ends.",
    runsBilled: "It runs to {ends}, the end of the {period} you have been billed for, then ends.",
    told: "Nothing more is invoiced or charged, and {business} has been told. Changed your mind? Keep it, any time until then.",
    toldNoName: "Nothing more is invoiced or charged. Changed your mind? Keep it, any time until then.",
    // While autopay is still to charge an invoice it sent (not drawn), which it charges all the same.
    toldOwed:
      "Nothing more is invoiced, and autopay charges only what is owed. {business} has been told. Changed your mind? Keep it, any time until then.",
    toldOwedNoName:
      "Nothing more is invoiced, and autopay charges only what is owed. Changed your mind? Keep it, any time until then.",
    keep: "Keep my subscription",
    kept: "Your subscription carries on as before.",
    // Under its invoices while it can be cancelled.
    cancelAny: "Cancel at any time",
    cancelAnyPaid:
      "If you cancel now, it runs to {ends}, the end of the {period} you have paid for, then ends. Nothing more is invoiced or charged.",
    cancelAnyBilled:
      "If you cancel now, it runs to {ends}, the end of the {period} you have been billed for, then ends. Nothing more is invoiced or charged.",
    // While autopay is still to charge an invoice it sent (not drawn).
    cancelAnyPaidOwed:
      "If you cancel now, it runs to {ends}, the end of the {period} you have paid for, then ends. Nothing more is invoiced, and autopay charges only what is owed.",
    cancelAnyBilledOwed:
      "If you cancel now, it runs to {ends}, the end of the {period} you have been billed for, then ends. Nothing more is invoiced, and autopay charges only what is owed.",
    cancel: "Cancel subscription",
    // The window that asks first, as drawn: what cancelling does, and why, which may be left out.
    cancelTitle: "Cancel {name}?",
    cancelRunsPaid: "It runs to the end of the {period} you have paid for, then ends.",
    cancelRunsBilled: "It runs to the end of the {period} you have been billed for, then ends.",
    carriesOn: "Your services carry on until {day}.",
    noMoreInvoices: "No more invoices: the {month} invoice of {amount}, due to be sent on {day}, is not sent.",
    noMoreCharges: "No more charges: autopay stops charging {method} for it.",
    // While autopay is still to charge an invoice it sent (not drawn), in place of no more charges, in the same form:
    // "One last charge: autopay charges $978.50 to Visa ••4242 on Dec 16 for INV-2026-0412, with the 3% card fee, then
    // stops charging it for this subscription."
    lastCharge:
      "One last charge: autopay charges {amount} to {method} on {day} for {number}, then stops charging it for this subscription.",
    lastChargeFee:
      "One last charge: autopay charges {amount} to {method} on {day} for {number}, with the {fee} card fee, then stops charging it for this subscription.",
    lastChargePayPalFee:
      "One last charge: autopay charges {amount} to {method} on {day} for {number}, with the {fee} PayPal fee, then stops charging it for this subscription.",
    youAreTold: "{business} is told, and you get an email saying so. You can keep it, any time until {day}.",
    youAreToldNoName: "You get an email saying so, and can keep it, any time until {day}.",
    why: "Why are you cancelling?",
    optional: "(optional)",
    whyPlaceholder: "The price, a change at your company, or something else",
    whyHelp: "It helps {business} do better.",
    cancelIt: "Cancel my subscription",
    cancelled: "Subscription cancelled. You'll get an email saying so.",
    // Asking for a change, as drawn: what, what more, and from when, which may be left out.
    askChange: "Ask for a change",
    changeFor:
      "For {name}, now {amount}. {business} replies by email, usually within a business day, and nothing changes until you agree to it.",
    changeForNoName:
      "For {name}, now {amount}. You get a reply by email, usually within a business day, and nothing changes until you agree to it.",
    changeWhat: "What would you like?",
    changeKinds: {
      add: "Add seats or services",
      remove: "Remove seats or services",
      pause: "Pause it for a while",
      other: "Something else",
    },
    changeEndHelp: "To end it, use Cancel subscription on this page.",
    changeMore: "Tell us more",
    changeMorePlaceholder: "Two more seats from January, say",
    changeFrom: "From when?",
    changeCancel: "Cancel",
    changeSend: "Send request",
    changeSent: "Request sent. {business} replies by email.",
    changeSentNoName: "Request sent. You get a reply by email.",
  },
  // A customer's autopay in the portal, as the drawing's portal-subscription has it: the Autopay card beside the next
  // invoice, Turning autopay on, and Turn off autopay, which asks first.
  portalAutopay: {
    title: "Autopay",
    on: "Autopay is on",
    // "Visa ••4242 pays each invoice of this subscription."
    onSub: "{method} pays each invoice of this subscription.",
    off: "Autopay is off",
    offSub: "Each invoice waits for you to pay it.",
    // Paused when the method it charged went, or its last try at an invoice was declined: not drawn.
    paused: "Autopay is waiting for a method",
    pausedSub: "The card or bank account it charged is gone. Choose another, and autopay goes on paying each invoice.",
    // The same while autopay may charge a PayPal account, which may be the one that went: taken off in PayPal's own
    // settings.
    pausedSubPayPal:
      "The card, bank account or PayPal account it charged is gone. Choose another, and autopay goes on paying each invoice.",
    // Paused after its last try at an invoice was declined: "The last try at INV-2026-0434 was declined. Choose
    // another method, and autopay goes on paying each invoice."
    pausedSubDeclined:
      "The last try at {number} was declined. Choose another method, and autopay goes on paying each invoice.",
    // Paused while the business keeps autopay from the bank account or the PayPal account it charged, which stays saved:
    // not drawn. "Fjord Works no longer charges bank accounts by autopay. Choose another method, and autopay goes on
    // paying each invoice." Each NoName is the same before the business has a name.
    pausedSubLeftOut: {
      bank_account:
        "{business} no longer charges bank accounts by autopay. Choose another method, and autopay goes on paying each invoice.",
      paypal:
        "{business} no longer charges PayPal accounts by autopay. Choose another method, and autopay goes on paying each invoice.",
    },
    pausedSubLeftOutNoName: {
      bank_account:
        "Autopay no longer charges bank accounts. Choose another method, and autopay goes on paying each invoice.",
      paypal:
        "Autopay no longer charges PayPal accounts. Choose another method, and autopay goes on paying each invoice.",
    },
    // Paused once the method it charged can't pay the currency the customer is billed in now.
    pausedSubCurrency:
      "The method it charged can't pay invoices in your currency. Choose another, and autopay goes on paying each invoice.",
    // A subscription staff took off autopay: not drawn.
    excluded: "Autopay is off for this subscription",
    excludedSub:
      "{business} emails each invoice of this subscription for you to pay. Autopay pays your other subscriptions with {method}.",
    excludedSubNone: "{business} emails each invoice of this subscription for you to pay.",
    // Each NoName is the same before the business has a name.
    excludedSubNoName:
      "Each invoice of this subscription is emailed for you to pay. Autopay pays your other subscriptions with {method}.",
    excludedSubNoneNoName: "Each invoice of this subscription is emailed for you to pay.",
    // A subscription that has ended.
    done: "Autopay has nothing more to pay",
    doneSub: "{method} is not charged for this subscription again. It stays saved in {methods}.",
    // One that has ended, or that the customer cancelled, while autopay is still to charge an invoice it sent (not
    // drawn), in place of nothing more to pay: "Autopay still pays what is owed", and "It will charge $978.50 to Visa
    // ••4242 on Dec 16, for INV-2026-0412, with the 3% card fee. This subscription sends no more invoices."
    owed: "Autopay still pays what is owed",
    owedSub: "It will charge {amount} to {method} on {day}, for {number}. This subscription sends no more invoices.",
    owedSubFee:
      "It will charge {amount} to {method} on {day}, for {number}, with the {fee} card fee. This subscription sends no more invoices.",
    owedSubPayPalFee:
      "It will charge {amount} to {method} on {day}, for {number}, with the {fee} PayPal fee. This subscription sends no more invoices.",
    when: "When it charges",
    issued: "The day each invoice is issued",
    // "Its due date, 30 days later"; for invoices due on receipt, the same day.
    due: "Its due date, {days} later",
    dueSame: "Its due date, the day it is issued",
    // With no invoice coming, whose terms would say how much later.
    dueAlone: "Its due date",
    days: "{n} day | {n} days",
    next: "next {day}",
    first: "first {day}",
    // When an Admin fixes the day for everyone, in place of the choice.
    fixed: {
      issued: "{business} charges every invoice on the day it is issued.",
      due: "{business} charges every invoice on its due date.",
    },
    fixedNoName: {
      issued: "Every invoice is charged on the day it is issued.",
      due: "Every invoice is charged on its due date.",
    },
    agreed: "What you agreed to",
    agree: "What you agree to",
    another: "Use another method",
    turnOff: "Turn off autopay",
    turnOn: "Turn on autopay",
    choose: "Choose a method",
    // The next invoice's line: "Autopay will charge $978.50 to Visa ••4242 the day it is issued, with the 3% card fee.",
    // or "on Jan 16, its due date".
    willCharge: {
      issued: "Autopay will charge {amount} to {method} the day it is issued.",
      due: "Autopay will charge {amount} to {method} on {day}, its due date.",
    },
    willChargeFee: {
      issued: "Autopay will charge {amount} to {method} the day it is issued, with the {fee} card fee.",
      due: "Autopay will charge {amount} to {method} on {day}, its due date, with the {fee} card fee.",
    },
    // A PayPal account: "Autopay will charge $983.25 to PayPal the day it is issued, with the 3.5% PayPal fee."
    willChargePayPalFee: {
      issued: "Autopay will charge {amount} to {method} the day it is issued, with the {fee} PayPal fee.",
      due: "Autopay will charge {amount} to {method} on {day}, its due date, with the {fee} PayPal fee.",
    },
    dayChanged: {
      issued: "Autopay now charges each invoice the day it is issued.",
      due: "Autopay now charges each invoice on its due date.",
    },
    // Turning autopay on: "Pay Website care automatically".
    turnOnTitle: "Pay {name} automatically",
    paysFirst: "Each invoice of this subscription is paid by itself, starting with the first: {amount}.",
    paysNext: "Each invoice of this subscription is paid by itself, starting with the next: {amount}.",
    // With a quote's setup billed with it: "…starting with the first: $679.00, with the setup from the quote. After
    // that, $79.00 a month."
    paysFirstSetup:
      "Each invoice of this subscription is paid by itself, starting with the first: {amount}, with the setup from the quote. After that, {each}.",
    paysNextSetup:
      "Each invoice of this subscription is paid by itself, starting with the next: {amount}, with the setup from the quote. After that, {each}.",
    pays: "Each invoice of this subscription is paid by itself.",
    payWith: "Pay with",
    // The way to pay with one not saved yet, typed into Stripe's field: "Card or bank account", or beside one saved
    // already, "A new card or bank account"; under it, who keeps it and what it costs.
    newWays: "Card or bank account",
    newCards: "Card",
    newMethod: "A new card or bank account",
    newCard: "A new card",
    newSub: "Saved by Stripe",
    newSubFee: "Saved by Stripe. A card adds the {fee} fee; a bank account has none",
    newSubCardFee: "Saved by Stripe. A card adds the {fee} fee",
    // The way to save a PayPal account for autopay, on PayPal's own page, and under it who keeps it and what it costs:
    // "Saved by PayPal, which asks you to agree. Adds the 3.5% fee".
    newPayPal: "PayPal",
    newPayPalSub: "Saved by PayPal, which asks you to agree",
    newPayPalSubFee: "Saved by PayPal, which asks you to agree. Adds the {fee} fee",
    ways: "How to pay",
    savedFor: "Saved for autopay. Nothing is charged now.",
    nothingCharged: "Nothing is charged now.",
    turningOn: "Turning on…",
    turnedOn: "Autopay is on. {method} pays each invoice of this subscription.",
    cancel: "Cancel",
    // Turning it off asks first: not drawn.
    offTitle: "Turn off autopay?",
    offSays:
      "{method} stops paying your subscription invoices. Each invoice then waits for you to pay it. {method} stays saved in Payment methods.",
    offSaysNone: "Each invoice then waits for you to pay it.",
    keep: "Keep autopay",
    turningOff: "Turning off…",
    turnedOff: "Autopay is off. Each invoice waits for you to pay it.",
  },
  // One invoice as the customer sees it: what is owed and by when, the invoice as it was sent, and the others open.
  portalInvoice: {
    // The tab's title: "Invoice INV-2026-0406".
    title: "Invoice {number}",
    back: "Invoices",
    // "Workstation replacements · sent Nov 18, 2026"; one a subscription's run made is named by the run's month too:
    // "Managed IT & website care, January 2027".
    sub: "{title} · sent {day}",
    subUntitled: "Sent {day}",
    titleMonth: "{title}, {month}",
    amountDue: "Amount due",
    overdue: "Overdue",
    // Once payments have paid some of it, what is left; and once paid in full, what it came to, over the day it was paid.
    balanceDue: "Balance due",
    // Beside the figure while late fees stand and nothing is paid: "Invoice … $1,450.00", "Late fee, added Nov 28 …
    // $25.00", then the balance due.
    invoice: "Invoice",
    lateFee: "Late fee, added {day}",
    // Under the box while it is overdue: "If it is still unpaid on December 28, 2026, another late fee of $25.00 is
    // added. Questions about it? Call (802) 555-0142." Before any fee, the first: "… a late fee of $25.00 is added."
    nextFee: "If it is still unpaid on {day}, another late fee of {amount} is added.",
    firstFee: "If it is still unpaid on {day}, a late fee of {amount} is added.",
    feeQuestions: "Questions about it? Call {phone}.",
    paid: "Paid",
    // Under what is left: "$147.50 of $295.00 paid · was due November 16, 2026", with a bar of what is paid.
    partDue: "{paid} of {total} paid · due {day}",
    partLate: "{paid} of {total} paid · was due {day}",
    paidPart: "Paid so far",
    // "Due December 18, 2026, in 12 days"; late, the days are counted: "Was due November 14, 2026, 22 days ago".
    due: "Due {day}, {when}",
    wasDue: "Was due {day}, {n} days ago | Was due {day}, {n} day ago | Was due {day}, {n} days ago",
    pdf: "Download PDF",
    // Paid in full by one payment, under the day it was paid, how: "December 1, 2026, by check", "December 1, 2026, by
    // autopay", "December 3, 2026, with PayPal", or "December 12, 2026, from account credit"; a way not named here
    // leaves the day alone. Beside it, how it was paid and the receipt, which the button saves; account credit has no
    // receipt of its own.
    paidBy: {
      check: "{day}, by check",
      transfer: "{day}, by bank transfer",
      cash: "{day}, in cash",
      card: "{day}, by card",
      paypal: "{day}, with PayPal",
      credit: "{day}, from account credit",
      autopay: "{day}, by autopay",
    },
    // Under the box of one autopay paid, as drawn: "Autopay paid it the day it was sent, and the receipt went to
    // office@harborpine.example. Manage autopay". Paid on its due date, or on another day, after a try was declined, it
    // says so; with no receipt sent, it says nothing of one.
    autopaidSent: "Autopay paid it the day it was sent, and the receipt went to {to}.",
    autopaidDue: "Autopay paid it on its due date, and the receipt went to {to}.",
    autopaidLater: "Autopay paid it, and the receipt went to {to}.",
    autopaidSentAlone: "Autopay paid it the day it was sent.",
    autopaidDueAlone: "Autopay paid it on its due date.",
    autopaidLaterAlone: "Autopay paid it.",
    manageAutopay: "Manage autopay",
    paidWith: "Paid with",
    accountCredit: "Account credit",
    receipt: "Receipt",
    downloadReceipt: "Download receipt",
    // Paid by card, how it was charged, as the receipt says it: "Charged to … Visa ••4242", "Card fee, 3% … $28.50",
    // "Charged in all … $978.50"; the fee only for a payment that paid this invoice alone. A fee kept without its terms,
    // as an import may have brought one, by its name alone: "Card fee … $28.50".
    chargedTo: "Charged to",
    cardFee: "Card fee, {terms}",
    cardFeePlain: "Card fee",
    chargedInAll: "Charged in all",
    // Paid with PayPal, the same of PayPal's fee: "PayPal fee, 3.5% … $21.00", "Paid in all … $621.00".
    payPalFee: "PayPal fee, {terms}",
    payPalFeePlain: "PayPal fee",
    paidInAll: "Paid in all",
    // Each payment so far, when more than one paid it or some is left: "Paid Nov 20, Check 2901", or, for what account
    // credit paid, the day it was applied: "Paid Dec 12, from account credit".
    paidOn: "Paid {day}, {how}",
    paidFromCredit: "Paid {day}, from account credit",
    // Pay, saying what is owed of it: "Pay $2,337.30".
    pay: "Pay {amount}",
    // Owed and not paid yet, what it comes to by each way, while one costs more than another: "By card, with the 3%
    // fee", "By PayPal, with the 3.5% fee", "By bank account, no fee".
    byFee: {
      card: "By card, with the {fee} fee",
      paypal: "By PayPal, with the {fee} fee",
    },
    byNoFee: {
      card: "By card, no fee",
      paypal: "By PayPal, no fee",
      bank_account: "By bank account, no fee",
    },
    // Part paid, under the box, while parts may be paid online.
    partLeast: "Pay the rest at once, or in parts of at least {amount}.",
    // Under the box of one made by hand, owed while the customer's autopay is on.
    autopayOnly: "Autopay pays your subscription invoices only, so this one waits for you to pay it.",
    alsoOpen: "Also open",
    // Over the other invoices open once this one is paid.
    stillToPay: "Still to pay",
    // The one button over them, paying every invoice that can be paid online: one other once this is paid, both, or
    // all of them with how many.
    payOne: "Pay {amount}",
    payBoth: "Pay both, {amount}",
    payAll: "Pay all {n}, {amount}",
    // "Patient portal integration, November · due Jan 2, 2027"
    alsoDue: "{title} · due {day}",
    alsoDueUntitled: "Due {day}",
  },
  // The customer's company as invoices print it, the addresses invoices go to, and what they are written to and billed in.
  portalQuote: {
    // The tab's title: "Quote QUO-2026-0090".
    title: "Quote {number}",
    back: "Quotes",
    // "Second office: network, phones and website · sent Nov 30, 2026"
    sub: "{title} · sent {day}",
    subUntitled: "Sent {day}",
    onceTotal: "One-time total",
    thenMonthly: "then {amount} a month",
    // Under the one-time total of a quote with nothing monthly, as its link says it.
    onePayment: "one payment",
    validUntil: "Valid until",
    // "Dec 30 · in 3 weeks"
    validOn: "{date} · {when}",
    pdf: "Download PDF",
    // A quote that ran out, as its link says it: "It was valid until December 3, 2026, 3 days ago.", and Ask for a new
    // quote, an email to the business with the quote's number in its subject.
    expired: "Expired",
    ranOut: "It was valid until {date}, {when}.",
    ranOutWhy:
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one, and {business} will send it.",
    // The same, from a business with no name.
    ranOutWhyNoName:
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one.",
    ask: "Ask for a new quote",
    askSubject: "A new quote in place of {number}",
  },
  // Answering a quote, on its link and in the portal: approving it, signed with the name typed and the terms agreed to,
  // or declining it, saying why if they like; what approving it starts, and once approved what it started; and the
  // quote once it is answered.
  quoteAnswer: {
    approve: "Approve",
    decline: "Decline",
    // The deposit approving it invoices, in the box: "Deposit on approval, 25%".
    depositOnApproval: "Deposit on approval, {percent}%",
    // Approving: "Approving QUO-2026-0090" over the link's box, "Approve QUO-2026-0090" over the portal's window.
    approving: "Approving {number}",
    approveTitle: "Approve {number}",
    onceTotal: "One-time total",
    everyMonth: "Then every month",
    depositNow: "Deposit now, {percent}%",
    starts: "What approving starts",
    started: "What it started",
    terms: "Terms",
    sign: "Type your full name to sign",
    signName: "Your full name",
    signHelp: "Your name, the time and your IP address are kept with the quote.",
    agree: "I approve this quote and accept the terms",
    approveQuote: "Approve quote",
    cancel: "Cancel",
    // What approving starts, a line for each part: "A deposit invoice for $2,284.74, 25% of the one-time total, due on
    // receipt." "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month.
    // Autopay pays it with Visa ••4242." "The rest, $6,854.21, invoiced when the work is done." Once approved, an
    // invoice is on its way: "… is on its way to office@harborpine.example and 2 others."
    startsDeposit: "A deposit invoice for {amount}, {percent}% of the one-time total, due on receipt.",
    startedDeposit: "A deposit invoice for {amount}, {percent}% of the one-time total, is on its way to {to}.",
    startsAll: "An invoice for the one-time total, {amount}, sent at once.",
    startedAll: "An invoice for the one-time total, {amount}, is on its way to {to}.",
    adds: "{monthly} a month added to your {name} subscription, making it {amount} a month.",
    autopay: "Autopay pays it with {method}.",
    startsOwn: "{monthly} a month as a new subscription, from {date}.",
    startedOwn: "{monthly} a month as your new {name} subscription, from {date}.",
    rest: "The rest, {amount}, invoiced when the work is done.",
    later: "The one-time total, {amount}, invoiced when the work is done.",
    // A one-time part billed with the subscription, after the line on it.
    withFirst: "The one-time total, {amount}, billed with its first invoice.",
    withNext: "The one-time total, {amount}, billed with its next invoice.",
    toOthers: "{to} and {n} others | {to} and {n} other | {to} and {n} others",
    // A quote in another currency than the customer's now cannot be approved until it is sent again in theirs.
    otherCurrency:
      "This quote is in {quote}, and you are billed in {billed} now. Ask {business} to send it again in {billed}.",
    // Each NoName is the same from a business with no name.
    otherCurrencyNoName:
      "This quote is in {quote}, and you are billed in {billed} now. Ask for it to be sent again in {billed}.",
    // Declining, in its window: "Decline QUO-2026-0090?"
    declineTitle: "Decline {number}?",
    declineTold: "{business} is told, and the quote stays here, marked declined.",
    declineToldNoName: "Staff are told, and the quote stays here, marked declined.",
    why: "Why are you declining it?",
    optional: "(optional)",
    whyPlaceholder: "The price, the timing, or something else",
    whyHelp: "It helps {business} send a better quote.",
    declineQuote: "Decline quote",
    // A quote approved, on its link: "Dana Whitlock approved it on December 6, 2026 at 10:14 AM. Fjord Works has been
    // told." One approved for them, by staff, says how it was given instead: "… approved it on December 6, 2026, by
    // phone."
    approvedThanks: "Approved. Thank you.",
    approvedBy: "{by} approved it on {date} at {time}. {business} has been told.",
    approvedByNoName: "{by} approved it on {date} at {time}. Staff have been told.",
    approvedGiven: "{by} approved it on {date}, {how}.",
    downloadApproved: "Download the approved quote",
    // A quote declined: "Dr. Ian Murray declined it on November 19, 2026, and Fjord Works was told."
    declinedTitle: "This quote was declined",
    declinedBy: "{by} declined it on {date}, and {business} was told.",
    declinedByNoName: "{by} declined it on {date}, and staff were told.",
    reasonGiven: "The reason given",
    reason: "“{reason}”",
    changedMind: "Changed your mind, or need something different? Ask for a new quote.",
    changedMindCall: "Changed your mind, or need something different? Ask for a new quote, or call {phone}.",
    // A quote answered, in the portal's box, under how it stands: "by Dana Whitlock", "December 6, 2026 at 10:14 AM,
    // signed “Dana Whitlock”"; one approved for them by staff: "December 6, 2026, by phone".
    by: "by {by}",
    signedAt: "{date} at {time}, signed “{name}”",
    answeredAt: "{date} at {time}",
    givenOn: "{date}, {how}",
    given: { phone: "by phone", email: "by email", in_person: "in person", paper: "on paper" },
    deposit: "Deposit, {percent}%",
    seeInvoices: "See invoices",
    // After the answer: "Approved. Fjord Works has been told, and the deposit invoice is on its way."
    approvedToast: "Approved. {business} has been told.",
    approvedToastDeposit: "Approved. {business} has been told, and the deposit invoice is on its way.",
    approvedToastInvoice: "Approved. {business} has been told, and the invoice is on its way.",
    declinedToast: "{number} is declined. {business} has been told.",
    approvedToastNoName: "Approved. Staff have been told.",
    approvedToastDepositNoName: "Approved. Staff have been told, and the deposit invoice is on its way.",
    approvedToastInvoiceNoName: "Approved. Staff have been told, and the invoice is on its way.",
    declinedToastNoName: "{number} is declined. Staff have been told.",
  },
  portalAccount: {
    title: "Company details",
    sub: "The name and address on your invoices, and where they are sent.",
    company: "Company",
    name: "Company name",
    address: "Address",
    line2: "Address line 2",
    city: "City",
    // Outside the US, the state is a region and the ZIP code a postcode, as the customer form has them.
    state: "State",
    province: "Province",
    region: "Region",
    zip: "ZIP code",
    postcode: "Postcode",
    taxId: "Tax ID",
    taxIdPlaceholder: "12-3456789",
    taxIdHelp: "Printed on your invoices.",
    phone: "Phone",
    optional: "(optional)",
    onInvoices: "On your invoices",
    told: "A change shows on invoices sent after it; invoices already sent keep what they said. {business} is told of each change.",
    toldNoName:
      "A change shows on invoices sent after it; invoices already sent keep what they said. Staff are told of each change.",
    // The card's foot: "1 change not saved yet", or once saved "Saved today at 10:32 AM".
    unsaved: "{n} changes not saved yet | {n} change not saved yet | {n} changes not saved yet",
    noChanges: "No changes",
    savedAt: "Saved today at {time}",
    discard: "Discard",
    save: "Save changes",
    // After a save: "Saved. Invoices from now on show your tax ID, and Fjord Works has been told." One change is named
    // (savedWhat), several are "your changes", and a phone number, which invoices do not print, is only told.
    saved: "Saved. Invoices from now on show {what}, and {business} has been told.",
    savedNoName: "Saved. Invoices from now on show {what}, and staff have been told.",
    savedTold: "Saved, and {business} has been told.",
    savedToldNoName: "Saved, and staff have been told.",
    savedWhat: {
      name: "your company's new name",
      address: "your new address",
      tax_id: "your tax ID",
      changes: "your changes",
    },
    invoicesAndEmails: "Invoices and emails",
    // People is the way to the People page.
    invoicesSub:
      "Every invoice goes to each address here. {people} sets what else each person gets, such as receipts and reminders.",
    people: "People",
    // Under an address, the person it belongs to, with their title there written to follow a comma: "Dana Whitlock,
    // office manager".
    whose: "{name}, {title}",
    remove: "Remove",
    // Remove, as a screen reader hears it: "Remove office@harborpine.example, and stop sending invoices there". It
    // begins with the button's own word, which is what somebody who speaks to their computer says to press it.
    removeAbout: "Remove {email}, and stop sending invoices there",
    addLabel: "Add an address",
    addPlaceholder: "name{'@'}company.example",
    add: "Add",
    added: "Invoices go to {email} too from now on.",
    removed: "Invoices no longer go to {email}.",
    language: "Language",
    languageHelp: "Your invoices, quotes, receipts and emails are written in it.",
    currency: "Currency",
    // With one currency for everyone: "Fjord Works bills everyone in US dollars."
    currencyOne: "{business} bills everyone in {currency}.",
    currencyOneNoName: "Everyone is billed in {currency}.",
    // After it, what pays in another currency, of the ways the customer can pay online now.
    convertsCardPayPal:
      "A card or PayPal account in another currency still pays; your bank or PayPal converts it, at its own rate.",
    convertsCard: "A card in another currency still pays; your bank converts it, at its own rate.",
    convertsPayPal: "A PayPal account in another currency still pays; PayPal converts it, at its own rate.",
    // When customers choose, until the first invoice, with its day once a subscription's is coming: "Choose before your
    // first invoice, on January 1, 2027; after that it stays."
    currencyChoose:
      "You are billed and pay in it, at prices {business} sets in it; nothing is converted. Choose before your first invoice; after that it stays.",
    currencyChooseNoName:
      "You are billed and pay in it, at prices set in it; nothing is converted. Choose before your first invoice; after that it stays.",
    currencyChooseOn:
      "You are billed and pay in it, at prices {business} sets in it; nothing is converted. Choose before your first invoice, on {day}; after that it stays.",
    currencyChooseOnNoName:
      "You are billed and pay in it, at prices set in it; nothing is converted. Choose before your first invoice, on {day}; after that it stays.",
    currencyFixed: "Your invoices and payments are in it, so it stays.",
    currencyChosen: "You are billed in {currency} from now on.",
  },
  // The portal's People: who signs in for the company, what each can do and what each gets by email, which its account
  // owners change. A person's roles and the emails they can get are the words staff's People tab uses (people.can,
  // customers.people).
  portalPeople: {
    title: "People",
    sub: "Who can sign in for your company, and what each gets by email.",
    // The list's title: "4 people at Harbor & Pine Dental".
    count: "{n} people at {customer} | {n} person at {customer} | {n} people at {customer}",
    add: "Add someone",
    person: "Person",
    can: "Can",
    gets: "Gets by email",
    lastSignedIn: "Last signed in",
    // After the name of the person signed in.
    you: "(you)",
    // Under somebody who signs in for other customers of the business with the same sign-in, after their firm: "Cole
    // Bookkeeping · one sign-in for every customer that adds them", or alone, for one with no firm.
    oneSignIn: "{firm} · one sign-in for every customer that adds them",
    oneSignInAlone: "One sign-in for every customer that adds them",
    // Under the list, for each of them: "Jamie Cole pays for other customers of Fjord Works too, and switches between
    // them with the same sign-in. Harbor & Pine Dental sees only its own account, and Jamie sees here only what Pays
    // invoices allows." One who does anything else at one of them signs in for them.
    alsoPays: "{name} pays for other customers of {business} too, and switches between them with the same sign-in.",
    alsoPaysNoName: "{name} pays for other customers too, and switches between them with the same sign-in.",
    alsoSigns:
      "{name} signs in for other customers of {business} too, and switches between them with the same sign-in.",
    alsoSignsNoName: "{name} signs in for other customers too, and switches between them with the same sign-in.",
    seesOnly: "{customer} sees only its own account, and {first} sees here only what {role} allows.",
    notYet: "Not yet",
    cannot: "Can't sign in",
    edit: "Edit",
    roles: "What each can do",
    // The window, to add somebody or change them: Edit names them.
    addTitle: "Add someone",
    editTitle: "Edit {name}",
    name: "Name",
    namePlaceholder: "Full name",
    email: "Email",
    emailPlaceholder: "name{'@'}company.example",
    // Under a name or an address that stays as it is.
    nameFixed: "{name} belongs to other customers of {business} too, so keeps the name they have there.",
    nameFixedNoName: "{name} belongs to other customers too, so keeps the name they have there.",
    emailFixed: "An address stays as it was added. Add someone else for a new one.",
    canLegend: "What they can do",
    getsLegend: "What they get by email",
    // Under a new person who can sign in, what happens once they are added.
    invites:
      "They get an email to sign in, with no password to set up. If they already sign in for another customer of {business}, as a bookkeeper might, your account is added to that sign-in. {business} is told too.",
    invitesNoName:
      "They get an email to sign in, with no password to set up. If they already sign in for another customer, as a bookkeeper might, your account is added to that sign-in. Staff are told too.",
    sendInvitation: "Send invitation",
    addOnly: "Add",
    save: "Save",
    remove: "Remove",
    added: "Added {name}.",
    invited: "Added {name}. An invitation to sign in is on its way to {email}.",
    saved: "Saved {name}.",
    removed: "{name} is no longer one of your people.",
  },
  // The portal's Signing in: the link emailed, which always works; a password beside it, added, changed and taken away;
  // and the devices the contact is signed in on.
  portalSecurity: {
    title: "Signing in",
    sub: "How you sign in, and where you are signed in now.",
    how: "How you sign in",
    link: "A link we email you",
    linkSub: "To {email}. Each link works once, within {length}.",
    on: "On",
    password: "A password",
    passwordNone: "Optional, for when email is slow to arrive. The link keeps working too.",
    passwordSet: "Set {when}. Either way works.",
    // A password brought in from before BillCycle, with no day it was chosen.
    passwordKept: "Either way works.",
    // While Settings › Customer portal takes no passwords; one chosen before is kept.
    passwordOff: "Passwords are turned off for now. Sign in with the link we email you.",
    passwordOffKept:
      "Passwords are turned off for now, and yours is kept for when they are back. Sign in with the link we email you.",
    add: "Add a password",
    change: "Change",
    remove: "Remove",
    // The form's title, adding a password or changing the one there is.
    adding: "Add a password",
    changing: "Change your password",
    newPassword: "New password",
    again: "Type it again",
    mismatch: "The two copies do not match.",
    save: "Save password",
    cancel: "Cancel",
    saved: "Password saved. Sign in with it, or with a link by email.",
    removed: "Password removed. Sign in with a link by email.",
    where: "Where you're signed in",
    // A device ticked "Keep me signed in on this device" stays so as long as Settings › Customer portal says: "30 days".
    whereSub: "Each stays signed in for {length} on a device you marked as your own.",
    signOutOthers: "Sign out everywhere else",
    thisDevice: "This device",
    // Under each device: where it signed in from, which is its address, and when.
    signedIn: "{place} · signed in {when}",
    lastUsed: "{place} · last used {when}",
    signOut: "Sign out",
    // Sign out, as a screen reader hears it beside the device it signs out of.
    signOutOf: "Sign out of {device}",
    // When, as the page writes it: "today at 9:02 AM", "yesterday at 4:05 PM", or "Dec 4, 7:12 PM".
    todayAt: "today at {time}",
    yesterdayAt: "yesterday at {time}",
    // A device by its browser and system: "Safari on an iPhone". aBrowser stands for a browser that does not say.
    agent: "{browser} on {system}",
    aBrowser: "A browser",
    systems: {
      mac: "a Mac",
      iphone: "an iPhone",
      ipad: "an iPad",
      android: "Android",
      windows: "Windows",
      chromeos: "ChromeOS",
      linux: "Linux",
    },
  },
  // The portal's Emails: what the contact gets by email, turned on and off here, and the emails sent to their company,
  // each opening as it landed.
  portalEmails: {
    title: "Emails",
    sub: "What you get by email, and what has been sent.",
    mine: "What you get",
    mineSub: "Sent to {email}.",
    invoices: "Invoices",
    invoicesSub: "Each new invoice, with a link to view it.",
    // The same while invoices can be paid online, which the link does.
    invoicesSubPay: "Each new invoice, with a link to view and pay it.",
    // After invoicesSub while theirs is the only address invoices go to, which keeps the switch on.
    invoicesOnly: "Always sent while no other address gets them.",
    quotes: "Quotes",
    quotesSub: "Each new quote, with a link to review it.",
    receipts: "Receipts",
    receiptsSub: "When a payment goes through, or a bank payment clears.",
    reminders: "Reminders",
    remindersSub: "A few days before an invoice is due, and when it is overdue.",
    autopay: "Autopay",
    // How long before each charge the account owner is emailed, as Settings › Autopay & retries offers it, then any
    // other number of days.
    autopayBefore: {
      d1: "A day before each charge",
      d3: "Three days before each charge",
      d7: "A week before each charge",
    },
    autopayBeforeDays: "{n} days before each charge",
    autopayBoth: "{before}, and if a charge fails.",
    autopayBeforeOnly: "{before}.",
    autopayFailedOnly: "If a charge fails.",
    // With neither email on, the owner still gets their copy of the agreement when autopay starts or changes.
    autopayNeither: "When it is turned on or changed.",
    supportCodes: "Support codes",
    supportCodesSub:
      "When you ask {business} to turn on autopay for you: a 6-digit code to read back, good for {minutes} minutes.",
    // The same, before the business has a name.
    supportCodesSubNoName:
      "When you ask for autopay to be turned on for you: a 6-digit code to read back, good for {minutes} minutes.",
    // After what Autopay and Support codes send: neither is the contact's to turn off.
    toOwner: "Always sent to the account owner.",
    signIn: "Sign-in links",
    signInSub: "When you ask for one.",
    always: "Always sent.",
    sent: "Sent to {customer}",
    sentSub: "The last 10. Open one to see it as it was sent.",
    noneSent: "Nothing has been sent to {customer} yet.",
    // Beside What you get, for an account owner, what each of the customer's other people gets, which People changes.
    everyone: "Everyone else",
    change: "Change",
    nobodyElse: "Nobody else at {customer} gets emails yet.",
    when: "Sent",
    email: "Email",
    to: "To",
    // The column of badges, as a screen reader hears its head.
    status: "Status",
    // Under the first address an email went to: "and 2 others".
    others: "and {n} others | and {n} other | and {n} others",
    // Where an email stands: waiting to go, taken by the mail server, or refused by it.
    statuses: {
      queued: "Sending",
      sent: "Sent",
      failed: "Not delivered",
    },
    // An email opened as it landed.
    message: {
      title: "The email",
      from: "From",
      to: "To",
      subject: "Subject",
      date: "Date",
      link: "Link",
      notKept: "Its button works from the email itself, not here.",
      openInvoice: "Open {number}",
      openQuote: "Open {number}",
    },
  },
  firstPassword: {
    title: "Choose your password",
    leadSetBy:
      "{name} set a temporary password for you. Choose your own to go on. The temporary one stops working when you do.",
    leadOnServer:
      "You signed in with a temporary password. Choose your own to go on. The temporary one stops working when you do.",
    newPassword: "New password",
    again: "Type it again",
    strength: "Password strength",
    tooShort: "Too short",
    checking: "Checking",
    notAllowed: "Not allowed",
    strong: "Strong",
    ruleLength: "At least {n} characters",
    ruleLengthSoFar: "At least {n} characters: {count} so far",
    ruleTemporary: "Not your temporary password",
    ruleCommon: "Not a common password",
    ruleEmail: "Not your email address",
    mismatch: "The two copies do not match.",
    submit: "Save and go on",
    notYou: "Not you?",
    signOut: "Sign out",
  },
  // Two-step sign-in: the code typed after the password, and setting it up, at sign-in or on a new phone.
  twoStep: {
    // The second step of signing in.
    code: {
      title: "Type your code",
      lead: "The 6-digit code from your authenticator app. It changes every 30 seconds.",
      label: "6-digit code",
      backupTitle: "Type a backup code",
      backupLead: "One of the backup codes you kept when you set up two-step sign-in. Each works once.",
      backupLabel: "Backup code",
      verify: "Verify",
      useBackup: "Use a backup code",
      useApp: "Use the code from your app",
      notYou: "Not you?",
      startAgain: "Start again",
      // Under the form: "Two-step sign-in has been on for all staff since Nov 20. Lost your phone? …"
      since: "Two-step sign-in has been on for all staff since {day}.",
      on: "Two-step sign-in is on for all staff.",
      lost: "Lost your phone? A backup code works once, or an Admin can reset your two-step sign-in.",
      wrongLead: "That code is not right.",
      wrongRest: "Check your authenticator app and try again.",
      wrongBackupLead: "That is not one of your backup codes.",
      wrongBackupRest: "Or it has been used. Check it and try again.",
      // A lock reached by wrong codes, wrong passwords, or both.
      lockedWhy: "It was locked after {tries} wrong tries in a row.",
      // Said once in with a backup code: how many are left.
      backupUsed: "Signed in with a backup code.",
      backupLeft:
        "That was your last one: make new ones on your profile. | One is left, and works once. | {n} are left, each works once.",
    },
    // Setting it up: at the first sign-in after it was turned on, on a page of its own; and from the profile, on a new
    // phone, or by somebody signed in since before it was turned on.
    setUp: {
      title: "Set up two-step sign-in",
      // The page at sign-in. {name} turned it on.
      leadBy:
        "{name} turned on two-step sign-in for all staff. Set it up to go on: from now on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
      lead: "Two-step sign-in is on for all staff. Set it up to go on: from now on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
      // The window on the profile.
      newPhoneTitle: "Set up two-step sign-in on a new phone",
      newPhoneLead:
        "Your old phone keeps working until you finish. Then only the new phone's codes, and the new backup codes, work.",
      nowLead:
        "From then on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
      scan: "Scan this with the authenticator app on your phone",
      scanNewPhone: "Scan this with the authenticator app on your new phone",
      qr: "QR code for your authenticator app",
      cannotScan: "Cannot scan it? Type this key in the app:",
      copyKey: "Copy the key",
      anyApp: "Any authenticator app works. It shows a new 6-digit code every 30 seconds.",
      type: "Type the code the app shows",
      codeLabel: "The 6-digit code",
      codePlaceholder: "123 456",
      proves: "This proves the app is set up. A code works for 30 seconds.",
      keep: "Keep your backup codes",
      keepHelp: "Each works once, in place of a code, if your phone is lost. They are shown only now.",
      keepHelpNewPhone:
        "Each works once, in place of a code, if your phone is lost. They are shown only now, and your old ones stop working when you finish.",
      // A set-up begun over an hour ago, or in another browser.
      startAgain: "Start again",
      reading: "Making your key",
      finish: "Finish",
      done: "Two-step sign-in is set up.",
      doneNewPhone: "Two-step sign-in is set up on your new phone.",
      doneDetail: "Your old backup codes stopped working.",
      notYou: "Not you?",
      signOut: "Sign out",
    },
    // Backup codes, shown once, to keep: downloaded, printed or copied.
    codes: {
      label: "Your backup codes",
      download: "Download",
      print: "Print",
      copy: "Copy",
      copied: "Copied",
      // The file downloaded, and the page printed: whose codes they are, and what they are for.
      heading: "Backup codes for {username}",
      where: "Two-step sign-in to {business}",
      about: "Each works once, in place of a code from your authenticator app.",
      file: "backup-codes-{username}.txt",
    },
  },
  // Asking for the password again, for a change that needs it typed lately: "in the last 15 minutes", as the session's
  // rules say it.
  recent: {
    title: "Type your password again",
    body: "This change asks for your password, as it was not typed in the last {length}.",
    password: "Password",
    submit: "Go on",
  },
  // Steps through a task, such as setup: what a screen reader hears after a step that is done.
  steps: {
    done: ", done",
  },
  // Charts: what a bar says when it is pointed at, "Dec: Billed $4,000.00".
  charts: {
    bar: "{at}: {name} {amount}",
    // A point on a line, pointed at: "Mar: $1,950.00".
    point: "{at}: {amount}",
  },
  // Days in a list, as the drawing writes them: "3, 7 and 14", with no comma before the last, where the language's own
  // list puts one. Every day but the last goes between the commas, then the last.
  dayList: {
    many: "{list} and {last}",
    between: ", ",
  },
  // A file chosen to upload (components/FileDrop.vue), and an SVG drawn as a PNG before it is (utils/rasterize.ts).
  files: {
    drop: "Drop {what} here, or",
    choose: "choose a file",
    uploading: "Uploading…",
    unreadable: "The file could not be read.",
    notSVG: "The file is not an SVG that can be read. Try it again as a PNG.",
    undrawn: "The SVG could not be drawn as a picture. Try it again as a PNG.",
  },
  // Setting BillCycle up on its first start: the first Admin, the business, payments and sending mail, then what was
  // set.
  setup: {
    title: "Set up BillCycle",
    lead: "Four short steps. All of it can be changed later in Settings.",
    openUntil: "Open until {time}",
    steps: {
      account: "Account",
      business: "Business",
      payments: "Payments",
      mail: "Mail",
      done: "Done",
    },
    back: "Back",
    next: "Continue",
    skip: "Skip for now",
    optional: "(optional)",
    // The database, which the server's environment gives it; its engine is named as Settings › Server names it.
    connected: "The database is connected.",
    // "MariaDB, billcycle on db.fjordworks.lan, and empty until now."
    databaseOn: "{engine}, {name} on {host}, and empty until now.",
    databaseFile: "{engine}, {name}, and empty until now.",
    databaseWhy: "It comes from the server's environment, so it is changed there, not here.",
    // The first account.
    account: "Your account",
    accountLead:
      "This first account is an Admin. Admins can do everything, including adding staff and changing settings.",
    name: "Your name",
    username: "Username",
    usernameHelp: "You sign in with this and your password.",
    email: "Email",
    emailHelp: "Where a reset link goes, if you forget your password.",
    password: "Password",
    // The business.
    business: "Your business",
    businessLead: "Who the invoices are from. Shown on every invoice, receipt and email.",
    businessName: "Business name",
    legalName: "Legal name",
    address: "Address",
    billingEmail: "Billing email",
    phone: "Phone",
    timeZone: "Time zone",
    currency: "Currency",
    // "US dollar (USD)"
    currencyNamed: "{name} ({code})",
    businessNameNeeded: "Type the business's name. It is on every invoice, receipt and email.",
    currencyHelp: "Every customer is billed in it. Settings › General can let customers choose theirs later.",
    // The logo, Settings › Branding's: "Drop your logo here, or choose a file."
    logo: "Logo",
    yourLogo: "your logo",
    logoHint: "SVG or PNG. It goes on invoices, emails and the portal.",
    logoAlt: "Your logo",
    // Payments: Stripe's keys and PayPal's, and the fee a payment through each carries.
    payments: "Payments",
    paymentsLead:
      "Customers pay online through Stripe or PayPal. Set up either, both, or neither for now. Invoices, subscriptions and retries are BillCycle's own.",
    stripeWhat: "Cards and US bank accounts. Stripe keeps them, and moves the money.",
    optionalChip: "Optional",
    // What Stripe answered of the keys, beside Check with Stripe: "Fjord Works LLC, live mode"
    answered: "{name}, {mode} mode",
    answeredRestricted: "A restricted key, {mode} mode",
    secretHelp:
      "The secret key, or a restricted key with permissions you have tried in test mode: PaymentIntents, SetupIntents, PaymentMethods, Customers, Charges and Payment Method Domains, each Write, and Events, Disputes, Balance and Webhook Endpoints, each Read. It is sealed when saved, and never shown again.",
    secretSaved: "Saved and sealed. Type another to replace it.",
    fee: "Card processing fee",
    feeHelp: "Added to each card payment. A bank account has no fee. 0 for none.",
    feeWrong: "Type a percent, such as 3 or 2.9, or 0 for none.",
    paypalWhat: "PayPal accounts: each payment approved at PayPal, or an account saved for autopay.",
    // What PayPal answered of the keys, beside Check with PayPal: "Fjord Works LLC, live", or with no name, as PayPal
    // may not give one, "An unnamed account, live".
    paypalAnswered: "{name}, {mode}",
    paypalUnnamed: "An unnamed account, {mode}",
    paypalFee: "PayPal processing fee",
    paypalFeeHelp: "Added to each PayPal payment. 0 for none.",
    paymentsLater:
      "Neither yet? Skip this. Customers can still see their invoices, and staff can record checks and transfers. Each provider's payment events are set up later, in Settings › Payments.",
    // Sending mail.
    mail: "Sending mail",
    mailLead: "Invoices, receipts and sign-in links are sent from here.",
    server: "Mail server",
    port: "Port",
    // "587 · STARTTLS"
    portNamed: "{port} · {security}",
    securities: {
      starttls: "STARTTLS",
      tls: "TLS",
      none: "none",
    },
    mailUsername: "Username",
    mailPassword: "Password",
    sealed: "Sealed when saved.",
    sendAs: "Send as",
    sendAsWrong: "Type an address, or a name and an address in <>.",
    testTo: "Send a test to",
    sendTest: "Send test",
    tested: "The mail server took the test at {time}. Look for it at {to}.",
    logged:
      "Written to the server's log at {time}, as MAIL_SENDER=log is set: email is written to the log rather than sent.",
    notTested: "The test did not go through.",
    // Done.
    ready: "BillCycle is ready",
    readyLead: "Setup is closed, and this page will not open again. All of it can be changed in Settings.",
    database: "Database",
    databaseFromOn: "{engine}, {name} on {host}, from the server's environment",
    databaseFromFile: "{engine}, {name}, from the server's environment",
    admin: "Admin",
    // "Alex Rivera, signs in as alex"
    adminWho: "{name}, signs in as {username}",
    paymentsSkipped:
      "Not set up yet: customers pay online once Stripe or PayPal is connected, under Settings › Payments.",
    // PayPal's line, beside Stripe's as Home says it: "PayPal connected, live mode".
    paypalConnected: "PayPal connected, {mode} mode",
    paypalKeys: "PayPal’s keys are saved: add its payment events to finish",
    bothKeys: "Stripe’s and PayPal’s keys are saved: add their payment events to finish",
    // "Stripe connected, live mode; PayPal’s keys are saved: add its payment events to finish"
    both: "{stripe}; {paypal}",
    mailSkipped: "Not set up yet: email waits until it is, under Settings › Sending mail.",
    whenReady: "When you're ready",
    import: "Import from another system",
    importDetail: "Customers, invoices, quotes and payments, with their numbers",
    team: "Add your team",
    teamDetail: "Each with a temporary password, or from the directory",
    directory: "Turn on directory sign-in",
    directoryDetail: "AD or LDAP, with groups for roles",
    open: "Open",
    openBillCycle: "Open BillCycle",
    // Once the thirty minutes are up, with no Admin made.
    closed: "Setup has closed",
    closedWhy:
      "The setup page opens for 30 minutes after BillCycle first starts on an empty database. Those 30 minutes are up, and no Admin was made.",
    closedEither: "To set it up now, either:",
    closedRestart: "restart BillCycle. While the database is still empty, the page opens again for 30 minutes; or",
    closedCommand: "run this on the server, which asks the same questions:",
    copy: "Copy",
    copied: "Copied",
  },

  // ---- admin's home, on the first day: what is left to set up, the figures at nothing, and how each card fills
  home: {
    // The tab's title and the bar's; the page's own heading is the welcome on the first day, and once anything has been
    // billed, a hello to whoever is signed in, by their first name.
    title: "Home",
    welcome: "Welcome to BillCycle",
    hello: "Hello, {name}",
    // Under the heading while setup is left to do, with the business's name once it has one.
    subSetup: "{name} · set up in a few minutes",
    subSetupNoName: "Set up in a few minutes",
    setup: {
      title: "Set up BillCycle",
      body: "What's left can wait until you're ready, and all of it can be changed in Settings.",
      progress: "Setup",
      count: "{done} of {total} done",
      doneStep: "Done",
      business: "Your business",
      // "Fjord Works · US dollars · Eastern time"
      businessDone: "{name} · {currency} · {zone}",
      businessTodo: "Its name, contact details, time zone and currency",
      businessGo: "Fill in",
      zoneTime: "{zone} time",
      payments: "Take payments online",
      // Each provider as it stands, the one connected first: "Stripe connected, live mode · PayPal can be added too".
      paymentsDone: "Stripe connected, {mode} mode",
      payPalDone: "PayPal connected, {mode} mode",
      live: "live",
      test: "test",
      sandbox: "sandbox",
      stripeToo: "Stripe can be added too",
      payPalToo: "PayPal can be added too",
      paymentsDev: "The development stand-ins take them for Stripe and PayPal, and move no money",
      paymentsTodo: "Connect Stripe for cards and US bank accounts, or PayPal",
      paymentsGo: "Connect",
      paymentsKeys: "Stripe’s keys are saved: add its payment events to finish",
      paymentsFinish: "Finish",
      mail: "Sending mail",
      mailDone: "From {from}",
      mailTested: "From {from}, test sent",
      mailTodo: "Your mail server, and the address email is from",
      mailGo: "Set up",
      // Done once there is a customer, imported or added by hand: "40 customers".
      customers: "Bring your customers",
      customersDone: "{n} customers | {n} customer | {n} customers",
      customersTodo: "Import them from another system, or add the first by hand",
      customersGo: "Import",
      team: "Add your team",
      teamDone: "{count} people can sign in",
      teamTodo: "Each with a temporary password, or from the directory",
      teamGo: "Add",
    },
    // The four figures, at nothing before anything is billed.
    outstanding: "Outstanding",
    overdue: "Overdue",
    collected: "Collected, last 30 days",
    recurring: "Monthly recurring",
    noInvoices: "No invoices yet",
    nothingOverdue: "Nothing overdue",
    noPayments: "No payments yet",
    noSubscriptions: "No subscriptions yet",
    billed: "Billed and collected",
    billedEmpty: "Invoices you send, and the ones subscriptions send for you, show here with what they bring in.",
    recordPayment: "Record payment",
    newInvoice: "New invoice",
    importElsewhere: "Import from another system",
    attention: "Needs attention",
    attentionNone: "Nothing needs you",
    attentionEmpty: "Failed charges, overdue invoices and bounced emails land here.",
    // Under the figures once anything has been billed: "12 open invoices", "4 invoices, oldest 64 days"; and a line for
    // each other currency a figure leaves out, as it is never converted: "+ CA$1,200.00".
    openInvoices: "No open invoices | {n} open invoice | {n} open invoices",
    overdueSub: "{invoices}, oldest {days}",
    invoices: "{n} invoices | {n} invoice | {n} invoices",
    days: "{n} days | {n} day | {n} days",
    // Under what was collected over the last 30 days: "34 payments".
    payments: "No payments | {n} payment | {n} payments",
    plus: "+ {amount}",
    // Under monthly recurring: how many subscriptions are active, and how many of those autopay charges, with their
    // share: "37 active · 19 on autopay (51%)"; or that none is active.
    recurringSub: "{active} active · {autopay} on autopay ({share})",
    noneActive: "No subscriptions active",
    // Next runs: the next days subscriptions run on, each "1 invoice · $45.00 · 1 charged automatically", or "sent to
    // pay" when autopay charges none of them.
    runs: "Next runs",
    runsSub: "The invoices subscriptions issue and charge on their own",
    subscriptions: "Subscriptions",
    runLine: "{invoices} · {amounts} · {how}",
    chargedAutomatically: "{n} charged automatically",
    sentToPay: "sent to pay",
    // What each month of this year billed and collected: "2026, by month · December so far", with "In US dollars" while
    // anything is owed, was billed or came in in another currency, which the figures leave out.
    billedBars: "Billed",
    collectedBars: "Collected",
    byMonth: "{year}, by month · {month} so far",
    inCurrency: "In {currency}",
    billedLabel: "Billed and collected by month, {year}",
    // The button to the reports, where the same is added up in full.
    reports: "Reports",
    // What is owed by how long past its due date: "$61,212.50 in 15 invoices", and the button to the report of it.
    aging: "Outstanding by age",
    agingSub: "{amount} in {invoices}",
    agingReport: "Aging report",
    ages: {
      notDue: "Not yet due",
      days30: "1–30 days",
      days60: "31–60 days",
      days90: "61–90 days",
      over90: "Over 90 days",
    },
    // A part of the bar, pointed at: "31–60 days: $4,400.00".
    ageTitle: "{age}: {amount}",
    // Needs attention once anything has been billed: an invoice more than 30 days overdue, a scheduled send that could
    // not be made, a payment disputed in the last three weeks ("disputed today", "disputed Dec 3"), a subscription its
    // customer cancelled ("Online store hosting · $125.00 a month · it ends Dec 31 · December's invoice still to pay"),
    // a bank payment clearing ("$650.00 from Ledyard Bank ••3307, started Dec 4"), a payment event that ran out of
    // tries, an email that failed, each with the one button that deals with it, five of each kind and a line for the
    // rest; and when there is nothing, what was looked at.
    attentionClear: "Nothing needs you today",
    attentionClearAll: "No failed charges, nothing far overdue, every email delivered, and no payment event waiting.",
    attentionClearInvoices: "No failed charges, and nothing is far overdue.",
    // After either, as drawn, while any subscription is to run.
    attentionRuns: "{clear} BillCycle runs the next invoices on its own.",
    // Autopay that could not charge an invoice, first of all: one it is retrying ("INV-2026-0434 · $1,250.00 · declined
    // twice, next try Dec 9"), or one it gave up on after the last try, kept due or marked uncollectible, while autopay
    // is paused for the customer until they choose another card or bank account.
    autopayFailed: "Autopay failed for {customer}",
    autopayNext: "declined {times}, next try {day}",
    autopayDeclined: "declined {times}",
    autopayGaveUp: "Autopay's last try failed for {customer}",
    autopayUncollectible: "declined {times}, marked uncollectible",
    autopayPaused: "autopay paused",
    moreAutopay: "{n} more failed charges | {n} more failed charge | {n} more failed charges",
    farOverdue: "{customer} is {days} days overdue",
    farOverdueDetail: "{number} · {amount} · {reminders}",
    reminders: "no reminders sent | {n} reminder sent | {n} reminders sent",
    moreOverdue: "{n} more invoices far overdue | {n} more invoice far overdue | {n} more invoices far overdue",
    // A late fee the morning added in the last two weeks, while its invoice is owed: "INV-2026-0358 · $25.00 on Nov 28 ·
    // 22 days overdue".
    lateFee: "Late fee added for {customer}",
    lateFeeDetail: "{number} · {amount} on {day} · {overdue}",
    daysOverdue: "{n} days overdue | {n} day overdue | {n} days overdue",
    moreLateFees: "{n} more late fees added | {n} more late fee added | {n} more late fees added",
    notSent: "{customer}'s invoice was not sent as scheduled",
    moreNotSent: "{n} more not sent as scheduled",
    disputed: "{customer} disputed a payment",
    disputedDetail: "{number} · {amount} · disputed {when}",
    moreDisputed: "{n} more payments disputed | {n} more payment disputed | {n} more payments disputed",
    // A payment whose dispute was lost in the last three weeks, what the dispute took gone back to the card holder, by
    // the day the loss was recorded on: "PAY-2026-0397 · $226.60 · lost Dec 9".
    disputeLost: "A disputed payment went back to {customer}",
    disputeLostDetail: "{number} · {amount} · lost {when}",
    moreDisputesLost: "{n} more disputes lost | {n} more dispute lost | {n} more disputes lost",
    // What a dispute's end told staff to look into over the same weeks: a lost dispute decided for the business after
    // all, its money back on the payment and its invoices, or left to record by hand as they changed since,
    // "PAY-2026-0397 · $226.60 back · today"; a dispute lost for more than was left of the payment, after a refund,
    // with what was recorded lost, which staff check at the provider, as it usually gives back what was refunded
    // before: "PAY-2026-0380 · $1,407.72 recorded lost, all that was left · Stripe usually gives back what was refunded
    // before: check the dispute there · Dec 5"; and one lost in another currency than the payment's, which took nothing
    // off it.
    disputeReversed: "A dispute lost to {customer} was reversed",
    disputeReversedDetail: "{number} · {amount} back · {when}",
    disputeReversedByHandDetail: "{number} · {amount} back, to record by hand · {when}",
    disputeOver: "A dispute lost to {customer} was for more than was left",
    disputeOverDetail:
      "{number} · {amount} recorded lost, all that was left · {provider} usually gives back what was refunded before: check the dispute there · {when}",
    disputeCurrency: "A dispute lost to {customer} was in another currency",
    disputeCurrencyDetail: "{number} · {amount}, nothing taken off it · {when}",
    moreDisputeNotes: "{n} more disputes to look into | {n} more dispute to look into | {n} more disputes to look into",
    cancelled: "{customer} cancelled their subscription",
    cancelledEnds: "it ends {day}",
    cancelledOwed: "{month}'s invoice still to pay",
    moreCancelled:
      "{n} more subscriptions cancelled | {n} more subscription cancelled | {n} more subscriptions cancelled",
    clearing: "Bank payment clearing for {customer}",
    clearingDetail: "{amount} from {bank}, started {when}",
    // The bank of a payment clearing, when the provider did not name it.
    someBank: "a bank account",
    moreClearing: "{n} more bank payments clearing | {n} more bank payment clearing | {n} more bank payments clearing",
    eventFailed: "A payment event failed to process",
    moreEvents: "{n} more payment events failed | {n} more payment event failed | {n} more payment events failed",
    emailFailed: "{kind} could not be delivered",
    moreEmails: "{n} more emails not delivered | {n} more email not delivered | {n} more emails not delivered",
    open: "Open",
    fix: "Fix",
    replay: "Replay",
    see: "See",
    seeAll: "See all",
    // The latest entries on Activity, for whoever may read it.
    activity: "Activity",
    allActivity: "All activity",
    activityNone: "Nothing has happened yet.",
  },

  // ---- customers: the list, one customer's page, and the form that adds or changes one
  customers: {
    title: "Customers",
    // "39 customers", under the title, then "· 9 owe $6,112.50" while anybody owes.
    count: "{n} customers | {n} customer | {n} customers",
    owe: "nobody owes anything | {n} owes {amount} | {n} owe {amount}",
    // Then "· 19 on autopay" while autopay charges anybody's subscriptions.
    onAutopay: "{n} on autopay",
    new: "New customer",
    // Export: the list as it stands, every page of it, as a CSV of the list's columns and each customer's main facts.
    export: "Export",
    // With the Portal filter at Never signed in, for those who change customers: every customer on the list invited at
    // once, asked first with how many ("Invite 34 customers to the portal?"), and said once they are.
    inviteAll: {
      button: "Invite them to the portal",
      title: "Invite {n} customer to the portal? | Invite {n} customers to the portal?",
      body: "Their billing contact gets an email with a link to sign in: {n} email goes now. | Each one's billing contact gets an email with a link to sign in: {n} emails go now.",
      send: "Send {n} invitation | Send {n} invitations",
      cancel: "Cancel",
      sent: "{n} invitation to the portal is on its way. | {n} invitations to the portal are on their way.",
    },
    csv: {
      file: "customers-{day}.csv",
      name: "Customer",
      contact: "Contact",
      email: "Email",
      phone: "Phone",
      address1: "Address",
      address2: "Address line 2",
      city: "City",
      region: "State or region",
      postcode: "Postcode",
      country: "Country",
      currency: "Currency",
      terms: "Terms (days)",
      since: "Customer since",
      subscription: "Subscription",
      autopay: "Autopay",
      portal: "Portal",
      balance: "Balance",
      overdue: "Overdue",
      credit: "Credit",
      // A subscription as the list says it: "$950.00 a month · Managed IT", "$950.00 a month · Cancelled, ends Dec 31".
      subscriptionLine: "{amount} {per} · {state}",
      // How far the contact has come into the portal, by the day: "Visited 2026-12-04", "Invited 2026-12-01".
      visited: "Visited {day}",
      invited: "Invited {day}",
    },
    tabs: "Customers",
    all: "All",
    owing: "Owing",
    overdue: "Overdue",
    autopayTab: "On autopay",
    archived: "Archived",
    // The Subscription column: "$950.00 a month" over its name, or how it stands: "Cancelled, ends Dec 31", "Starts Jan
    // 1, 2027", "Paused until Jan 1, 2027", "Ended Jul 31"; then " · 2 more" when they have others that have not ended.
    subscriptionColumn: "Subscription",
    noSubscription: "None",
    subCancelled: "Cancelled, ends {day}",
    subStarts: "Starts {day}",
    subPausedUntil: "Paused until {day}",
    subPaused: "Paused",
    subEnded: "Ended {day}",
    subEndedNoDay: "Ended",
    subMore: "{what} · {n} more",
    // The Autopay column and filter: the card or bank account autopay charges, Paused while it waits for another, or
    // Off; under a card that runs out soon, "Card expires this month".
    autopayColumn: "Autopay",
    autopayAny: "Autopay on or off",
    autopayOn: "On autopay",
    autopayOff: "Not on autopay",
    autopayNone: "Off",
    autopayPaused: "Paused",
    expiresThisMonth: "Card expires this month",
    expiresNextMonth: "Card expires next month",
    // In red under the card or bank account while autopay retries an invoice of the customer's: how many times the
    // bank declined it, "once", "twice" or "3 times", and the day of the next try, or with none left, how many alone.
    autopayFailing: "Declined {times} · next try {day}",
    autopayFailingLast: "Declined {times}",
    find: "Find a customer, contact or email",
    sort: "Sort",
    byName: "Sort by name",
    byBalance: "Sort by balance",
    newest: "Newest first",
    customer: "Customer",
    balance: "Balance",
    // Under a customer's balance: "$250.00 overdue", and in green, the account credit they have: "$75.00 credit".
    overdueLine: "{amount} overdue",
    creditLine: "{amount} credit",
    // The Owing tab's foot: "9 customers owe", over the total.
    footOwe: "{n} customers owe | {n} customer owes | {n} customers owe",
    none: "No customers yet",
    noneMore: "Add the first, with a name and an email; the rest can come later.",
    // For those who may import, the import beside New customer.
    noneImport: "Add the first, or bring them across from another system with their invoices, payments and balances.",
    importElsewhere: "Import from another system",
    noOwing: "Nobody owes anything.",
    noOverdue: "Nobody is overdue.",
    noAutopay:
      "Nobody is on autopay. Autopay starts when a customer turns it on in the portal, or reads staff a support code.",
    noArchived:
      "No customer is archived. Archived customers keep their history, drop out of the lists, and can be brought back.",
    noMatch: "No customer matches “{q}”.",
    noFilterMatch: "Nothing here matches. Try other filters.",
    // Under a search: "2 customers of 39 match “dental”, by name, contact, email or phone".
    matched:
      "{n} customers of {total} match “{q}”, by name, contact, email or phone | {n} customer of {total} matches “{q}”, by name, contact, email or phone | {n} customers of {total} match “{q}”, by name, contact, email or phone",
    // One customer's page.
    sections: "Sections",
    overview: "Overview",
    invoices: "Invoices",
    subscriptions: "Subscriptions",
    payments: "Payments",
    paymentMethods: "Payment methods",
    creditTab: "Credit",
    peopleTab: "People",
    projectsTab: "Projects",
    notes: "Notes",
    newInvoice: "New invoice",
    recordPayment: "Record a payment",
    statement: "Statement",
    // The window that emails a customer their statement, from the Overview's balance, for a role that sends invoices; the
    // Overview says Statement to any other, and opens it.
    statements: {
      button: "Send a statement",
      title: "Send a statement to {name}",
      to: "To",
      toHelp: "Every address {name}’s invoices go to. Take one off for this statement, or add another.",
      toAdd: "Add a recipient",
      subject: "Subject",
      message: "Message",
      from: "Starts on",
      // Beside the day it starts, which opens the statement as it would be sent.
      see: "See the PDF",
      // Under the day it starts: "It runs to today, Dec 8."
      fromHelp: "It runs to today, {day}.",
      note: "The PDF is attached: every invoice and payment in that period, and what is still open. Emails keeps it as it was sent.",
      cancel: "Cancel",
      send: "Send statement",
      // After it is sent: "Sent the statement to billing@kestrel.example."
      sent: "Sent the statement to {to}.",
    },
    // The window that sends several customers their statements at once, from the Aging report.
    statementsAtOnce: {
      button: "Send statements",
      title: "Send statements",
      about:
        "Each customer you choose is emailed their own statement as a PDF, at every address their invoices go to. The email itself is under Settings › Email templates.",
      from: "Starts on",
      // Under the day they start: "Each runs to today, Dec 8."
      fromHelp: "Each runs to today, {day}.",
      customer: "Customer",
      overdue: "Overdue",
      balance: "Balance",
      none: "Nobody owes anything.",
      chooseAll: "Choose every customer",
      choose: "Choose {name}",
      archived: "Archived",
      sentToday: "Sent one today",
      // Leads to a customer's statement as it would be sent, in a tab of its own.
      see: "See {name}’s statement",
      nothing: "—",
      cancel: "Cancel",
      send: "Send statements | Send {n} statement | Send {n} statements",
      // Once they are sent, in a toast: "Sent 12 statements." and "Passed over: 1 sent one today already."
      sent: "No statements sent. | Sent {n} statement. | Sent {n} statements.",
      passedOver: "Passed over: {n} sent one today already.",
    },
    // The Overview's balance: "Balance due", the figure, then "3 open invoices · next due Jan 7 · $1,200.00 overdue".
    balanceDue: "Balance due",
    openInvoices: "No open invoices | {n} open invoice | {n} open invoices",
    nextDue: "next due {day}",
    nothingLate: "nothing overdue",
    // Under the figure, what is owed in each other currency: "+ CA$20.00".
    plus: "+ {amount}",
    balanceChart: "The balance over the last twelve months",
    balanceCaption: "The last twelve months: up when an invoice goes out, down when it is paid.",
    // The Overview's open invoices, the soonest due first; on a phone, under each number: "Due Jan 7, in 29 days".
    openTitle: "Open invoices",
    allInvoices: "All invoices",
    dueWhen: "Due {day}, {when}",
    // Under the Invoices tab's title: "$9,450.00 billed · $3,607.50 open".
    billedAndOpen: "{billed} billed · {open} open",
    // The Invoices tab: "3 invoices this year" over every invoice they have, the latest dated first.
    invoicesYear: "{n} invoices this year | {n} invoice this year | {n} invoices this year",
    noInvoices: "No invoices yet",
    noInvoicesMore: "Invoices written to {name} are listed here, drafts and sent alike.",
    // The Quotes tab: "4 quotes" and "1 approved, 1 waiting" over every quote written to them, the latest first.
    quotes: "Quotes",
    quotesCount: "{n} quotes | {n} quote | {n} quotes",
    quotesSub: "{approved} approved, {waiting} waiting",
    // The Overview's quote waiting on them: "QUO-2026-0090 · $9,138.95 once, then $390.00 a month", and "Viewed Dec 1 ·
    // valid until Dec 30".
    waitingOn: "Waiting on them",
    waitingSums: "{number} · {once} once, then {monthly} a month",
    waitingOnce: "{number} · {once} once",
    // With the deposit it asks for: "QUO-2026-0090 · $9,138.95 once, then $390.00 a month · 25% deposit".
    waitingDeposit: "{sums} · {percent}% deposit",
    waitingViewed: "Viewed {date} · valid until {until}",
    waitingUnseen: "Not viewed yet · valid until {until}",
    waitingOpen: "Open",
    newQuote: "New quote",
    noQuotes: "No quotes yet",
    noQuotesMore: "Quotes written to {name} are listed here, drafts and sent alike.",
    // The Overview's latest payments: "Dec 1, 2026 · PAY-2026-0398 · recorded by Sam Ortiz", or "· paid online", or
    // "· autopay"; beside the amount of one paid online, small, the processing fee on top: "+ $28.50 card fee", or
    // PayPal's: "+ $21.00 PayPal fee".
    recentPayments: "Recent payments",
    allPayments: "All payments",
    paymentLine: "{day} · {number} · {how}",
    recordedBy: "recorded by {who}",
    paidOnline: "paid online",
    chargedBy: "charged by {who}",
    byAutopay: "autopay",
    plusFee: "+ {fee} card fee",
    plusPayPalFee: "+ {fee} PayPal fee",
    // The Payments tab: "$11,400.00 paid this year" and "12 payments this year, all by autopay · $14.20 in processing
    // fees" over every payment from them, the latest first.
    paidThisYear: "{amount} paid this year",
    paymentsYear: "No payments this year | {n} payment this year | {n} payments this year",
    // How this year's payments came, after their count, as the drawing says it: every one by autopay, or some online
    // and some recorded by hand. Neither is said of payments that all came another one way.
    paymentsAutopay: "{count}, by autopay | {count}, all by autopay",
    paymentsMixed: "{count}, online and recorded",
    // The processing fees customers paid on top of this year's payments, after the rest, while there were some.
    paymentsFees: "{line} · {fees} in processing fees",
    noPayments: "No payments yet",
    noPaymentsMore: "Payments from {name} are listed here, with what each paid.",
    // The Credit tab: the customer's account credit, each payment or credit note that holds some, with the day it came
    // in or was issued, why a credit note was given, and how much of it is left, and what they come to; or, while they
    // have none, where credit comes from, as drawn while they have no credit notes either. Their credit notes, when
    // they have any, follow in a card of their own.
    accountCredit: {
      title: "Credit",
      sub: "It comes off their next invoice on its own, or can be applied to an open one from its page.",
      from: "From",
      on: "Date",
      credit: "Credit",
      total: "Account credit",
      none: "No account credit",
      noneMore:
        "{name} has no credit and no credit notes. Credit comes from a credit note or an overpayment, and comes off the next invoice on its own.",
      noneButNotes:
        "{name} has no credit. Credit comes from a credit note or an overpayment, and comes off the next invoice on its own.",
    },
    // The Payment methods tab: what the customer saved in the portal, each by its name, a card with its expiry, who
    // saved it and the payment provider that keeps it: "Expires 08/28 · saved by Dana Whitlock in the portal · kept by
    // Stripe". Staff never add one; a role that may charge them may remove one.
    methods: {
      sub: "Only the customer adds a card or bank account, in the portal. Paying an invoice never saves one.",
      // While the customer may save a PayPal account, or has.
      subPayPal:
        "Only the customer adds a card, bank account or PayPal account, in the portal. Paying an invoice never saves one.",
      cardLine: "Expires {expiry} · saved by {who} in the portal · kept by {provider}",
      expiredLine: "Expired {expiry} · saved by {who} in the portal · kept by {provider}",
      bankLine: "US bank account · saved by {who} in the portal · kept by {provider}",
      savedLine: "Saved by {who} in the portal · kept by {provider}",
      // A PayPal account, by its address: "stay{'@'}blueheroninn.example · saved by Martha Quinn in the portal · kept
      // by PayPal".
      payPalLine: "{email} · saved by {who} in the portal · kept by {provider}",
      expired: "Expired",
      none: "Nothing saved yet.",
      // Ask for a method, as drawn, which emails the customer's account owner to add one in the portal, and its toast.
      ask: "Ask for a method",
      asked: "An email asking for a payment method is on its way to {to}.",
      remove: "Remove",
      // Remove as a screen reader hears it, beside each of several: "Remove Visa ••4242".
      removeThis: "Remove {method}",
      removed: "{method} is removed.",
      // Removing the one autopay charges leaves autopay waiting: "Visa ••4242 is removed. Autopay waits until Dana chooses
      // another card or bank account."
      removedAutopay: "{method} is removed. Autopay waits until {who} chooses another card or bank account.",
      // While the customer may save a PayPal account, or has.
      removedAutopayPayPal:
        "{method} is removed. Autopay waits until {who} chooses another card, bank account or PayPal account.",
      // The payment provider, by its name in a sentence.
      providers: {
        stripe: "Stripe",
        dev: "the stand-in",
        paypal: "PayPal",
        dev_paypal: "the PayPal stand-in",
      },
    },
    // Their autopay. On the Overview while it is on or paused, as drawn: how it was turned on, Manage (the Payment
    // methods tab), the card, bank account or PayPal account it charges with who saved it, what it pays, the next
    // charge: "$978.50, Jan 1, 2027 · with the card fee", and this year's charges: "12 charges, none failed". In
    // Details: "Autopay charges :: On the issue date, Dana's choice".
    autopay: {
      title: "Autopay",
      onPortal: "On, turned on in the portal",
      onCode: "On, turned on with a support code",
      paused: "Paused, waiting for another method",
      manage: "Manage",
      cardLine: "Expires {expiry} · saved by {who}",
      bankLine: "US bank account · saved by {who}",
      savedLine: "Saved by {who}",
      // A PayPal account, by its address: "stay{'@'}blueheroninn.example · saved by Martha Quinn".
      payPalLine: "{email} · saved by {who}",
      waits: "The method it charged is gone. It waits for {who} to choose another in the portal.",
      // Paused after its last try at an invoice was declined, not drawn: "The last try at INV-2026-0434 was declined.
      // It waits for Dana to choose another method in the portal."
      waitsDeclined:
        "The last try at {number} was declined. It waits for {who} to choose another method in the portal.",
      // Paused while the method it charged is saved still, but autopay is kept from it, not drawn: why, to begin a
      // sentence with, in each place that says it. "Settings › Autopay & retries doesn't let autopay charge bank
      // accounts. It waits for Dana to choose another method in the portal."
      leftOut: {
        bank_account: "Settings › Autopay & retries doesn't let autopay charge bank accounts",
        paypal: "Settings › Payments doesn't let autopay charge PayPal accounts",
        currency: "The method it charged can't pay in the currency they are billed in",
      },
      waitsLeftOut: "{why}. It waits for {who} to choose another method in the portal.",
      pays: "Pays",
      paysNone: "None of their subscriptions",
      noSubscriptions: "No subscription yet",
      nextCharge: "Next charge",
      nextOn: "{amount}, {day}",
      nextOnFee: "{amount}, {day} {fee}",
      withFee: "· with the card fee",
      withPayPalFee: "· with the PayPal fee",
      noneToCome: "None to come",
      // This year's charges, declined ones among them, and how many of those failed: "12 charges, none failed",
      // "14 charges, 2 failed"; none at all yet (not drawn), "No charges yet".
      thisYear: "This year",
      yearCharges: "No charges yet | {n} charge, none failed | {n} charges, none failed",
      yearFailed: "{n} charges, {failed} failed | {n} charge, {failed} failed | {n} charges, {failed} failed",
      charges: "Autopay charges",
      // The Payment methods tab: each method chipped by whether autopay charges it, and the Autopay card: on, paused or
      // off, with Turn autopay off for a role that may charge saved methods.
      paysChip: "Pays by autopay",
      savedChip: "Saved, not on autopay",
      isOn: "Autopay is on",
      isPaused: "Autopay is paused",
      isOff: "Autopay is off",
      // "Managed IT & website care is charged to Visa ••4242 on the issue date, Dana's choice."
      chargedOne: "{subscriptions} is charged to {method} {day}.",
      chargedMany: "{subscriptions} are charged to {method} {day}.",
      chargedNone: "It charges {method} {day}, and none of their subscriptions is set to charge itself.",
      agreedPortal: "{contact} turned it on and agreed to the authorization in the portal.",
      // With a code, the agreement names the member of staff who took it, and the contact read it back.
      agreedCode: "{staff} turned it on with the support code {contact} read back.",
      staffOff: "Staff can turn it off. Turning it back on takes {who}, in the portal.",
      // While Settings let staff turn autopay on with a support code.
      staffOffCode:
        "Staff can turn it off. Turning it back on takes {who}, in the portal, or a support code {who} reads back to staff.",
      pausedBody:
        "The method it charged is gone, so it waits for {who} to choose another in the portal. Until then, each invoice is emailed to pay.",
      // Paused after its last try at an invoice was declined.
      pausedBodyDeclined:
        "The last try at {number} was declined, so it waits for {who} to choose another method in the portal. Until then, each invoice is emailed to pay.",
      // Paused while autopay is kept from the method it charged (leftOut).
      pausedBodyLeftOut:
        "{why}, so it waits for {who} to choose another method in the portal. Until then, each invoice is emailed to pay.",
      // "Website hosting, $45.00 a month, is emailed to frontdesk@juniperridge.example to pay."
      offOne: "{subscription}, {amount}, is emailed to {to} to pay.",
      offMany: "Their {n} subscriptions are emailed to {to} to pay.",
      offTurnOn: "{who} can turn autopay on in the portal.",
      turnOff: "Turn autopay off",
      // Turning it off, which a window asks first.
      offTitle: "Turn autopay off for {name}?",
      offBody:
        "Nothing is charged by itself from now on: each invoice is emailed to pay. Nobody is emailed that it is off, and the saved {method} stays.",
      offBodyWaiting:
        "Nothing is charged by itself from now on: each invoice is emailed to pay. Nobody is emailed that it is off.",
      offAgain: "Turning it back on takes {who}, in the portal.",
      cancel: "Cancel",
      turnedOff: "Autopay is off for {name}.",
      // The form's Autopay, in Billing: on or paused, with Turn off for a role that may charge saved methods, or off;
      // and the side card's line, the method it charges or where it stands.
      form: "Autopay",
      formOn: "On · {method}",
      formOnBody: "{contact} turned it on in the portal. It charges {day}. {back}",
      formOnCode: "{contact} turned it on with a support code. It charges {day}. {back}",
      // How it is turned back on: by the customer, and with a support code while Settings let staff.
      formBack: "Staff can turn it off; turning it back on takes the customer.",
      formBackCode: "Staff can turn it off; turning it back on takes the customer, or a support code they read back.",
      formPaused: "Paused · waiting for another method",
      formPausedBody:
        "The method it charged is gone, so it waits for {who} to choose another in the portal. Staff can turn it off.",
      // Paused after its last try at an invoice was declined.
      formPausedBodyDeclined:
        "The last try at {number} was declined, so it waits for {who} to choose another method in the portal. Staff can turn it off.",
      // Paused while autopay is kept from the method it charged (leftOut).
      formPausedBodyLeftOut:
        "{why}, so it waits for {who} to choose another method in the portal. Staff can turn it off.",
      formOff: "Off until the customer turns it on in the portal, with a card or bank account they save there.",
      formOffCode:
        "Off until the customer turns it on in the portal, with a card or bank account they save there, or until staff turn it on with a support code the customer reads back.",
      // The same while they can save a PayPal account for it, as drawn.
      formOffPayPal:
        "Off until the customer turns it on in the portal, with a card, bank account or PayPal account they save there.",
      formOffCodePayPal:
        "Off until the customer turns it on in the portal, with a card, bank account or PayPal account they save there, or until staff turn it on with a support code the customer reads back.",
      formTurnOff: "Turn off",
      sideOff: "Off",
      sidePaused: "Paused",
    },
    // Turning autopay on with a support code: the Autopay card's off state on the Payment methods tab, the window that
    // sends the code, the one it is entered in, and the toast once autopay is on.
    code: {
      // Under the off state's first paragraph, for a role that may turn autopay on while Settings let staff.
      how: "When they ask you to, by phone or in person, turn it on with a support code: BillCycle emails the account owner a 6-digit code, they read it back to you, and you enter it.",
      // Nothing saved autopay can charge, so a code would have nothing to turn it on with.
      needsMethod:
        "To turn it on with a support code, they first save a card or bank account in the portal that autopay can charge.",
      // While the customer may save a PayPal account.
      needsMethodPayPal:
        "To turn it on with a support code, they first save a card, bank account or PayPal account in the portal that autopay can charge.",
      turnOn: "Turn on with a support code",
      sendTitle: "Turn on autopay with a support code",
      // "For when Dr. Elena Park asks you to turn autopay on. The code BillCycle emails, read back to you, is Dr. Park's
      // agreement; without it, autopay stays off."
      intro:
        "For when {contact} asks you to turn autopay on. The code BillCycle emails, read back to you, is {whose} agreement; without it, autopay stays off.",
      emails:
        "BillCycle emails a 6-digit code to {to}, the account owner's address. It works for 30 minutes. It goes only to that address, never to one typed here.",
      reads: "{who} reads the code back to you from the email “Your support code”.",
      enters:
        "You enter it, and autopay is on. {who} is emailed that it is on, and can turn it off in the portal at any time.",
      // The facts: what it pays, with what, what is charged and when, and the first charge.
      pays: "Pays",
      with: "With",
      charged: "Charged",
      when: "When",
      first: "First charge",
      // "Website hosting, $45.00 a month"
      paysOne: "{name}, {amount}",
      paysNone: "No subscription yet",
      withSaved: "{method}, saved in the portal",
      chargedFee: "{amount}, with the card fee",
      chargedPayPalFee: "{amount}, with the PayPal fee",
      their: "their",
      noneDue: "None to come",
      logs: "Activity logs who turned it on, when, and that the code was used.",
      cancel: "Cancel",
      send: "Send the code",
      enterTitle: "Enter the support code",
      // "Sent to frontdesk@juniperridge.example at 10:38 AM. It works until 11:08 AM."
      sent: "Sent to {to} at {at}. It works until {until}.",
      sendNew: "Send a new code",
      label: "Support code",
      help: "The 6 digits {who} reads back to you.",
      tries: "A wrong code says so, and can be tried again, 5 times in all.",
      stops:
        "After 5 wrong tries, or after 30 minutes, the code stops working: send a new one, and the old one never works again.",
      nothing: "Nothing changes until the right code is entered.",
      turnOnAutopay: "Turn on autopay",
      // A new code sent from the window, which ends the one before.
      resent: "A new code is on its way to {to}.",
      // The toast, its first sentence in bold, with the email's subject as BillCycle words it: "Autopay is on for
      // Juniper Ridge Veterinary. Dr. Elena Park was emailed “Autopay is on for your subscription”."
      done: "Autopay is on for {name}.",
      doneMore: "{contact} was emailed “Autopay is on for your subscription”.",
    },
    // In the line under the name: "customer since Dec 2026".
    since: "customer since {date}",
    // Their portal as their contact sees it, read-only, under a strip that says so.
    viewAs: "View as customer",
    edit: "Edit",
    archivedOn: "Archived on {date}.",
    archivedMore: "{name} is off the lists, with everything kept.",
    bringBack: "Bring back",
    activity: "Activity",
    activityAll: "All",
    activityEvery: "All activity",
    activitySub: "What happened, newest first",
    activityNone: "Nothing has happened yet.",
    details: "Details",
    contact: "Contact",
    // Under the contact's name, as drawn: their role among the customer's people, and once they have signed in, that
    // they sign in to the portal. Until then the role alone, as the Portal row says how far they have come.
    contactSignsIn: "{role} · signs in to the portal",
    address: "Address",
    phone: "Phone",
    taxId: "Tax ID",
    terms: "Terms",
    currency: "Currency",
    language: "Language",
    sendTo: "Invoices go to",
    // Under a customer's sales tax on their page: where it comes from.
    taxFromAddressLine: "From the address, on taxable products",
    taxReversedLine: "They account for it themselves, by their Tax ID",
    // Under the Tax ID of a customer in the European Union it keeps from the reverse charge.
    taxIdNotVat: "Not a VAT number of {country}, so VAT is charged.",
    taxOneRateLine: "The business’s rate, on taxable products",
    // A fact with nothing in it.
    nothing: "—",
    dueOnReceipt: "Due on receipt",
    net: "Net {n}",
    // "US dollar (USD)"
    currencyNamed: "{name} ({code})",
    notesSub: "For staff only",
    newNote: "New note",
    notePlaceholder: "A note for staff. Customers never see notes.",
    addNote: "Add note",
    pinned: "Pinned",
    // Pinning a note, and letting go of it: the button's word, and what it does in full.
    pin: "Pin",
    pinAbout: "Pin to the top",
    unpin: "Unpin",
    unpinAbout: "Let it go from the top",
    noNotes: "No notes yet.",
    // What happened with a customer, on their page, with whoever did it as {who}.
    entries: {
      added: "{who} added the customer",
      changed: "{who} changed the {fields}",
      archived: "{who} archived the customer",
      restored: "{who} brought the customer back",
      note_added: "{who} wrote a note: “{note}”",
      note_pinned: "{who} pinned a note: “{note}”",
      note_unpinned: "{who} unpinned a note: “{note}”",
      statement_sent: "{who} sent a statement",
      // One of their people, by name: "Sam Ortiz added Jamie Cole, who pays invoices".
      person_added: "{who} added {person}, who {does}",
      person_changed: "{who} changed {person}’s {fields}",
      person_removed: "{who} took {person} off their people",
      // A draft invoice, by what it comes to, and by what it is for when it says; once sent, by its number, and by
      // what it is for when it says.
      invoices: {
        draft_made: "{who} drafted an invoice for {total}",
        // A draft made from a project's time: "Alex Rivera invoiced 14.5 h of project time".
        draft_made_time: "{who} invoiced {hours} of project time",
        draft_changed: "{who} changed a draft invoice for {total}",
        draft_deleted: "{who} deleted a draft invoice for {total}",
        sent: "{who} sent {number}",
        sent_again: "{who} sent {number} again",
        voided: "{who} voided {number}",
        viewed: "{who} viewed {number}",
        link_renewed: "{who} asked for a fresh link to {number}",
        // A draft set to be sent later, by when it goes: "Sam Ortiz scheduled an invoice for $1,200.00 to be sent Wed,
        // Dec 9, 8:00 AM".
        scheduled: "{who} scheduled an invoice for {total} to be sent {when}",
        unscheduled: "{who} cancelled sending an invoice for {total}",
        not_sent: "{who} could not send an invoice for {total} as scheduled",
        reminded: "{who} sent a reminder for {number}",
        // A late fee BillCycle added to an overdue invoice by its rule, and one staff removed: "BillCycle added a late
        // fee to INV-2026-0388".
        late_fee_added: "{who} added a late fee to {number}",
        late_fee_removed: "{who} removed a late fee from {number}",
      },
      invoicesTitled: {
        draft_made: "{who} drafted “{title}”, an invoice for {total}",
        draft_changed: "{who} changed “{title}”, a draft invoice for {total}",
        draft_deleted: "{who} deleted “{title}”, a draft invoice for {total}",
        sent: "{who} sent {number}, {title}",
        voided: "{who} voided {number}, {title}",
        scheduled: "{who} scheduled “{title}”, an invoice for {total}, to be sent {when}",
        unscheduled: "{who} cancelled sending “{title}”, an invoice for {total}",
        not_sent: "{who} could not send “{title}”, an invoice for {total}, as scheduled",
        reminded: "{who} sent a reminder for {number}, {title}",
      },
      // How the contact gets into the portal: what they chose, and the ways in staff sent them, with where each went.
      portal: {
        password_set: "{who} chose a password for the portal",
        password_removed: "{who} took away their portal password",
        signed_out_elsewhere: "{who} signed out of the portal everywhere else",
        invited: "{who} invited the contact to the portal, at {to}",
        link_sent: "{who} sent the contact a sign-in link, at {to}",
        // The same, to one of their people other than the contact, by name.
        invitedPerson: "{who} invited {person} to the portal, at {to}",
        link_sentPerson: "{who} sent {person} a sign-in link, at {to}",
        autopay_link_sent: "{who} sent the contact a link to turn on autopay for {subscription}, at {to}",
        viewed: "{who} viewed the portal as the customer",
        // Since a look may be as any of the customer's people who can sign in: "Sam Ortiz viewed the portal as Jamie
        // Cole".
        viewedAs: "{who} viewed the portal as {person}",
      },
      // A quote, by its number: "Alex Rivera sent quote QUO-2026-0090", as drawn; while it is a draft, made, changed and
      // thrown away.
      quotes: {
        draft_made: "{who} drafted quote {number}",
        draft_changed: "{who} changed draft quote {number}",
        draft_deleted: "{who} deleted draft quote {number}",
        sent: "{who} sent quote {number}",
        sent_again: "{who} sent quote {number} again",
        extended: "{who} extended quote {number} and sent it again",
        viewed: "{who} viewed quote {number}",
        reminded: "{who} sent a reminder for quote {number}",
        link_renewed: "{who} asked for a fresh link to quote {number}",
        // A yes they gave staff, by phone, by email, in person or on paper, recorded with Approve for them.
        approved_for: "{who} approved quote {number} for them",
        // A yes or a no they gave themselves, from the emailed link or in the portal.
        approved: "{who} approved quote {number}",
        declined: "{who} declined quote {number}",
      },
      // A payment, by its number, what it came to and how it came: "Sam Ortiz recorded payment PAY-2026-0414,
      // $1,156.25 by Check 3134", or "Dana Whitlock made payment PAY-2026-0415 online, $950.00 by Visa ••4242"; a bank
      // payment started, which pays nothing until it clears: "Dana Whitlock started bank payment PAY-2026-0416,
      // $950.00 by Ledyard Bank ••3307", and the provider's word that it cleared, or that the bank returned it; money
      // given back from one: "Sam Ortiz refunded $50.00 of payment PAY-2026-0414", or "Stripe refunded …" for money
      // given back in Stripe's own dashboard; and one the card holder's bank disputed, which the provider told of, or
      // one paid with PayPal whose payer disputed it with PayPal, which PayPal told of.
      payments: {
        recorded: "{who} recorded payment {number}, {amount} by {how}",
        paid_online: "{who} made payment {number} online, {amount} by {how}",
        bank_started: "{who} started bank payment {number}, {amount} by {how}",
        // One staff charged to the customer's saved card or bank account, with their agreement: "Sam Ortiz charged
        // payment PAY-2026-0412, $2,337.30 by Visa ••4242".
        charged: "{who} charged payment {number}, {amount} by {how}",
        cleared: "{who} said bank payment {number} cleared, {amount} by {how}",
        returned: "{who} said the bank returned payment {number}, {amount} by {how}",
        refunded: "{who} refunded {amount} of payment {number}",
        disputed: "{who} said the card holder's bank disputed payment {number}, {amount} by {how}",
        disputedPayPal: "{who} said the payer disputed payment {number}, {amount} by {how}",
        // A dispute the card holder's bank decided for the business: "Stripe said the dispute of payment PAY-2026-0415,
        // $950.00 by Visa ••4242, was won"; and the money one decided for the card holder took back: "Stripe said the
        // dispute of payment PAY-2026-0415 was lost, and $950.00 of it went back".
        dispute_won: "{who} said the dispute of payment {number}, {amount} by {how}, was won",
        refundedDisputeLost: "{who} said the dispute of payment {number} was lost, and {amount} of it went back",
        // An inquiry the card holder's bank closed without a chargeback; a lost dispute decided for the business after
        // all, its money back; one lost for more than was left of the payment, with what was recorded lost, which staff
        // check at the provider; and one lost in another currency than the payment's, which took nothing off it:
        // "Stripe said the lost dispute of payment PAY-2026-0415 was reversed, and $950.00 came back".
        inquiry_closed: "{who} said the inquiry into payment {number}, {amount} by {how}, closed with no dispute",
        dispute_reversed: "{who} said the lost dispute of payment {number} was reversed, and {amount} came back",
        dispute_over:
          "{who} said the dispute of payment {number} was lost for {amount}, more than was left of it, and {left} was recorded lost: check the dispute at {provider}, which usually gives back what was refunded before",
        dispute_currency: "{who} said the dispute of payment {number} was lost for {amount}, in another currency",
        // A card or a bank account saved to pay with, and one taken off: "Maya Brooks saved Visa ••4242 to pay with".
        method_saved: "{who} saved {how} to pay with",
        method_removed: "{who} removed the saved {how}",
        // Autopay turned on with a saved method, moved to another, its charge day changed, turned off, and paused
        // when the method it charged went: "Dana Whitlock turned on autopay with Visa ••4242".
        autopay_on: "{who} turned on autopay with {how}",
        // With a PayPal account, as drawn: "Martha Quinn turned on autopay with their PayPal account".
        autopay_on_paypal: "{who} turned on autopay with their PayPal account",
        autopay_moved: "{who} moved autopay to {how}",
        autopay_day: "{who} changed the day autopay charges {how}",
        autopay_off: "{who} turned off autopay",
        autopay_paused: "{who} took away {how}, so autopay waits for another method",
        // A support code emailed to the account owner to read back, for staff to turn autopay on with: "Sam Ortiz
        // sent a support code to frontdesk@juniperridge.example to turn on autopay".
        code_sent: "{who} sent a support code to {to} to turn on autopay",
        // The email that asks for the new card before a saved one runs out, which BillCycle sends: "BillCycle
        // reminded the contact that Visa ••1881 is about to expire, at office@granitepeak.example".
        expiry_reminded: "{who} reminded the contact that {how} is about to expire, at {to}",
        // Ask for a method, from the customer's Payment methods tab: "Sam Ortiz asked the contact to add a payment
        // method, at frontdesk{'@'}juniperridge.example".
        method_asked: "{who} asked the contact to add a payment method, at {to}",
        // Account credit applied to an invoice, by staff or as it was sent: "Sam Ortiz applied $120.00 of account
        // credit to invoice INV-2026-0432".
        credit_applied: "{who} applied {amount} of account credit to invoice {number}",
        // Money marked to give back kept as account credit after all: "Sam Ortiz kept $75.00 of payment PAY-2026-0415
        // as account credit".
        kept_as_credit: "{who} kept {amount} of payment {number} as account credit",
        // Autopay's tries at an invoice, by its number: one the bank declined, by BillCycle or by staff who tried it
        // now; the last declined, after which autopay stops trying, and autopay paused with it; and staff asking the
        // customer for another card.
        autopay_declined: "{who} charged {number} by autopay, and the bank declined it",
        autopay_gave_up: "{who} stopped trying {number} by autopay after the last try was declined",
        autopay_paused_declined: "{who} paused autopay after the last try at {number} was declined",
        autopay_asked: "{who} asked the customer for another card for {number}",
        // A PayPal account PayPal declined, and asking for another bank account, or for the PayPal account to be
        // updated, as the emails name them.
        autopay_declinedPayPal: "{who} charged {number} by autopay, and PayPal declined it",
        autopay_askedBank: "{who} asked the customer for another bank account for {number}",
        autopay_askedPayPal: "{who} asked the customer to update PayPal for {number}",
        // Asking the customer to pay an invoice the bank, or PayPal, wanted them to approve the payment of, from its
        // link, as autopay tries it no more.
        autopay_askedToPay: "{who} asked the customer to pay {number} from its link",
      },
      // A subscription of theirs, named as the entry recorded it: "Sam Ortiz made the subscription Managed IT". A day
      // is the one the action names: the day a pause lasts until, the run skipped, the last day it runs on, or the run
      // a quote's start was moved to.
      subscriptions: {
        made: "{who} made the subscription {subscription}",
        changed: "{who} changed the subscription {subscription}",
        ended: "{who} ended the subscription {subscription}",
        ran_now: "{who} ran the subscription {subscription} now",
        started_now: "{who} started the subscription {subscription} now",
        paused: "{who} paused the subscription {subscription} until {day}",
        // Paused after autopay's last try at one of its invoices was declined.
        pausedByAutopay: "{who} paused the subscription {subscription} after autopay's last try at {number}",
        resumed: "{who} resumed the subscription {subscription}",
        skipped: "{who} skipped the {day} run of {subscription}",
        end_set: "{who} set the subscription {subscription} to end on {day}",
        start_moved: "{who} moved the start of quote {number} on {subscription} to {day}",
        cancelled: "{who} cancelled the subscription {subscription}, which runs to {day}",
        kept: "{who} kept the subscription {subscription} going",
        change_asked: "{who} asked for a change to the subscription {subscription}",
      },
      // A credit note of theirs, by its number: "Sam Ortiz issued credit note CN-2026-0007"; an invoice voided gives a
      // credit note back its share, said with the invoice's number.
      credit_notes: {
        issued: "{who} issued credit note {number}",
        sent: "{who} emailed credit note {number} again",
        refunded: "{who} refunded credit note {number}",
        voided: "{who} voided credit note {number}",
        given_back: "{who} gave credit note {number} back its share of voided invoice {invoice}",
      },
      // An action these words do not know yet, by its name.
      other: "{who}: {action}",
    },
    // The fields a change names, as "the {fields}": "the address and terms".
    fields: {
      name: "name",
      contact: "contact",
      email: "email",
      send_to: "invoice recipients",
      phone: "phone number",
      tax_id: "tax ID",
      address: "address",
      terms_days: "terms",
      currency: "currency",
      language: "language",
      tax_exempt: "sales tax",
      exemption_certificate: "exemption certificate",
      reminders: "reminders",
      late_fees: "late fees",
      fees: "processing fee",
      quotes: "quote emails",
      receipts: "receipt emails",
    },
    // The form.
    newSub: "Name and email are all it needs; the rest can come later.",
    editTitle: "Edit {name}",
    editSub: "Customer since {date}",
    cancel: "Cancel",
    saveNew: "Save customer",
    saveChanges: "Save changes",
    optional: "(optional)",
    name: "Company name",
    namePlaceholder: "The business, or the person, you bill",
    contactPlaceholder: "Who you deal with there",
    email: "Email",
    emailPlaceholder: "billing{'@'}company.example",
    emailHelp: "The contact's address: sign-in links and notices go here.",
    // In its place for somebody whose role gives no sign-ins, once the customer is billed or its contact signs in.
    emailHeld:
      "Only Admins and Billing can change it now: whoever has the new address could sign in as an account owner.",
    sendToLabel: "Send invoices to",
    sendToFirst: "The email above, or others",
    sendToAdd: "Add a recipient",
    sendToHelp: "Every address here gets each invoice, reminder and receipt.",
    takeOff: "Take off {address}",
    phonePlaceholder: "(802) 555-0100",
    taxIdPlaceholder: "Printed on invoices when given",
    addressHelp: "Its state and town set the sales tax.",
    addressHelpAbroad: "Its country and region set the tax.",
    line2: "Address line 2",
    city: "City",
    // A US address's state and code, a Canadian one's province, and anywhere else's.
    state: "State",
    province: "Province",
    zip: "ZIP code",
    region: "State or region",
    postcode: "Postcode",
    country: "Country",
    noCountry: "Not given",
    billing: "Billing",
    termsLabel: "Payment terms",
    termsHelp: "Sets the due date of each invoice.",
    currencyOne: "{business} bills everyone in {currency}, as {settings} has it.",
    currencyOneNoName: "Everyone is billed in {currency}, as {settings} has it.",
    settingsGeneral: "Settings › General",
    currencyChoose:
      "Their invoices, quotes and payments are in it. The customer can choose another in the portal until their first invoice or payment; nothing is converted.",
    // Once anything is billed or paid in it: "Fixed: Harbor & Pine Dental has invoices in it. Nothing is ever converted."
    currencyFixedInvoices: "Fixed: {name} has invoices in it. Nothing is ever converted.",
    currencyFixedPayments: "Fixed: {name} has payments in it. Nothing is ever converted.",
    languageHelp: "Their documents, emails and portal are written in it.",
    // The form's sales tax: what the address pays as it is typed, or exempt, with the certificate.
    taxFromAddress: "From the customer’s address",
    taxFromAddressIs: "From the customer’s address: {words}",
    taxOneRateIs: "The business’s rate: {words}",
    taxRatesOf: "The rates of {place}, on taxable products, as {settings} sets them.",
    taxReversed: "They account for it themselves, by their Tax ID, as {settings} says.",
    taxWorkedOut: "Worked out from the address, as {settings} sets the rates.",
    taxOnceFilled: "Worked out from the address once it is filled in, as {settings} sets the rates.",
    taxOneRateHelp: "Every customer’s taxable products take it, as {settings} sets it.",
    settingsTaxes: "Settings › Taxes",
    exempt: "Exempt",
    exemptHelp: "Asks for the exemption certificate, which is kept with the customer.",
    exemptHelpNoAsk: "Charged no tax on any line, wherever they are.",
    certificate: "Certificate number",
    certificatePlaceholder: "As the certificate gives it",
    expires: "Expires",
    expiresHelp: "The last day it holds. Left empty, it does not run out.",
    // A copy of the certificate, which they may not have: the box's words until a file is chosen, then its name.
    copy: "Copy of the certificate",
    attachCopy: "Attach a PDF or a picture of it",
    // On their page, for a copy kept without the certificate's number.
    copyOnFile: "Certificate on file",
    // The switch that waives the processing fees, while Settings › Payments adds any, as drawn: "Add the processing fee
    // when they pay online: 3% by card, 3.5% by PayPal". On their page, the waiver.
    processingFee: {
      add: "Add the processing fee when they pay online: {fees}",
      card: "{terms} by card",
      paypal: "{terms} by PayPal",
      both: "{card}, {paypal}",
      help: "Turn off to waive it for this customer. A bank payment never has one.",
      row: "Processing fee",
      waived: "Waived",
    },
    // The form's Reminders card, and when they go as Settings › Late fees sets them, by the days after the due date:
    // "Before the due date, and 3, 7 and 14 days after it, as Settings › Late fees sets them."
    remindersCard: "Reminders",
    remindersSub: "They follow the settings, and can be turned off for this customer alone.",
    sendReminders: "Send payment reminders",
    remindersBoth:
      "Before the due date, and {after} day after it, as {settings} sets them. | Before the due date, and {after} days after it, as {settings} sets them.",
    remindersBefore: "Before the due date, as {settings} sets them.",
    remindersAfter:
      "{after} day after the due date, as {settings} sets them. | {after} days after the due date, as {settings} sets them.",
    remindersNone: "None go at the moment: {settings} has them turned off.",
    settingsLateFees: "Settings › Late fees",
    // The card while Settings › Late fees adds late fees, and its second switch, with the rule under it: "1.5% a month,
    // at least $25.00, from 14 days after the due date, at most 3 times, as Settings › Late fees sets them."
    remindersFeesCard: "Reminders and late fees",
    remindersFeesSub: "Both follow the settings. Either can be turned off for this customer alone.",
    addLateFees: "Add late fees",
    lateFeesHelp: "{rule}, from {after} after the due date, {most}, as {settings} sets them.",
    // On their page: whether they are in reminders.
    remindersRow: "Reminders",
    remindersOn: "On",
    remindersOff: "Off",
    // Under it, while Settings adds late fees: whether theirs take any.
    lateFeesRow: "Late fees",
    lateFeesOn: "On",
    lateFeesOff: "Off",
    // How far the contact has come into the portal: on their page, as the list's column says it, and under the contact
    // on their form ("billing@harborpine.example · signs in with an emailed link · last visit Dec 4").
    portal: {
      row: "Portal",
      visited: "Last visit {day}",
      invited: "Invited {day}, not signed in yet",
      never: "Never signed in",
      column: "Portal",
      listVisited: "Visited {day}",
      listInvited: "Invited",
      // The list's filter.
      any: "Any portal use",
      filterVisited: "Visited",
      filterInvited: "Invited",
      filterNever: "Never signed in",
      // The form's card: on a new customer, the invitation's switch; on one saved, their contact.
      card: "Customer portal",
      invite: "Invite the contact to the portal when saved",
      inviteNamed: "Invite {name} to the portal when saved",
      inviteHelp: "Emails a link to sign in. They see their invoices, quotes and payments. A password is optional.",
      // While Settings › Customer portal takes no passwords.
      inviteHelpLink: "Emails a link to sign in. They see their invoices, quotes and payments.",
      // While Settings › Customer portal lets them save a way to pay, and one can be saved in the customer's currency,
      // named by saves.
      inviteHelpSave:
        "Emails a link to sign in. They see their invoices, quotes and payments, and can save {ways}. A password is optional.",
      inviteHelpSaveLink:
        "Emails a link to sign in. They see their invoices, quotes and payments, and can save {ways}.",
      // While it lets them turn on autopay as well, and autopay charges a way they can save, which saves names then.
      inviteHelpAutopay:
        "Emails a link to sign in. They see their invoices, quotes and payments, and can save {ways} and turn on autopay. A password is optional.",
      inviteHelpAutopayLink:
        "Emails a link to sign in. They see their invoices, quotes and payments, and can save {ways} and turn on autopay.",
      // The ways the help names: a card whenever one can be saved, as the drawing says it, or else the others that can.
      saves: {
        card: "a card",
        bank: "a bank account",
        paypal: "a PayPal account",
        bankOrPayPal: "a bank account or a PayPal account",
      },
      link: "signs in with an emailed link",
      passwordOrLink: "signs in with a password or an emailed link",
      formVisited: "last visit {day}",
      formInvited: "invited {day}, not signed in yet",
      formNever: "not invited yet",
      sendLink: "Send a sign-in link",
      sent: "A sign-in link is on its way to {email}. It works once, within {length}.",
      // Under the contact, where the rest of the customer's people are: "Who else signs in, and what each gets, is on
      // the People tab.", the tab's name a link to it.
      others: "Who else signs in, and what each gets, is on the {tab} tab.",
      othersTab: "People",
    },
    // The People tab: who signs in to the portal for the customer, what each can do and gets by email, and their last
    // visit, with Add a person; and the window that adds one, or changes what somebody is there.
    people: {
      title: "People",
      sub: "Who signs in to the portal for {name}, and what each gets. The portal's People page keeps the same list.",
      add: "Add a person",
      person: "Person",
      can: "Can",
      gets: "Gets by email",
      lastVisit: "Last visit",
      // Under each name, their address and what they are there: "Outside bookkeeper, Cole Bookkeeping".
      titleAtFirm: "{title}, {firm}",
      // What they get by email, in a list that starts with a capital: "Invoices, receipts, quotes and reminders".
      emails: {
        invoices: "invoices",
        receipts: "receipts",
        quotes: "quotes",
        reminders: "reminders",
      },
      getsNothing: "Nothing",
      notYet: "Not yet",
      cannot: "Can't sign in",
      // Under somebody who signs in for other customers with the same sign-in, as a bookkeeper does: "Also pays for
      // Bluebird Bakery and Ember & Oak Bistro, with the same sign-in · What Jamie sees". One who pays for none of them
      // signs in for them.
      alsoPays: "Also pays for {names}, with the same sign-in",
      alsoSigns: "Also signs in for {names}, with the same sign-in",
      sees: "What {name} sees",
      sendLink: "Send a sign-in link",
      edit: "Edit",
      // The window, to add somebody or change them: Edit names them.
      addTitle: "Add a person",
      editTitle: "Edit {name}",
      name: "Name",
      namePlaceholder: "Full name",
      email: "Email",
      emailPlaceholder: "name{'@'}company.example",
      emailFixed: "An address stays as it was added. Add another person for a new one.",
      personTitle: "Title",
      firm: "Firm",
      optional: "(optional)",
      canLegend: "What they can do",
      // Under the roles, for somebody whose own role gives no sign-ins: the ones greyed out, for a new person and for
      // one there already.
      signInsHeld: "Only Admins and Billing can give somebody a sign-in to the portal.",
      raisesHeld: "Only Admins and Billing can let {name} do more in the portal than now.",
      getsLegend: "What they get by email",
      checks: {
        invoices: "Invoices",
        receipts: "Receipts",
        quotes: "Quotes",
        reminders: "Reminders",
      },
      // Under a new person who can sign in, what happens once they are added.
      invites:
        "They get an email to sign in, with no password to set up. If they already sign in for another customer, as a bookkeeper might, {name} is added to that sign-in.",
      sendInvitation: "Send invitation",
      addOnly: "Add",
      save: "Save",
      remove: "Remove",
      added: "Added {name}.",
      invited: "Added {name}. An invitation to sign in is on its way to {email}.",
      saved: "Saved {name}.",
      removed: "Took {name} off {customer}’s people.",
    },
    whenYouSave: "When you save",
    whenAdded: "The customer is added, with nothing billed yet.",
    whenInvited: "With the invite on, the contact is emailed a link to sign in.",
    whenBilled: "Bill them with a quote, an invoice or a subscription, from their page.",
    // The side card's line of their subscription, said as the list's Subscription column says it: "$950.00 a month",
    // with how it stands under it when it is not billing as usual, or they have others.
    sideSubscription: "Subscription",
    customerSince: "Customer since",
    // Over Archive customer. What can be undone is the archive: the subscriptions it ends stay ended when they are
    // brought back.
    archiveAbout:
      "Archiving keeps their invoices and payments, takes them off the lists, and ends their subscriptions. It can be undone.",
    archive: "Archive customer",
    // Under it, greyed out, for somebody whose role sends no invoices, while the customer has a subscription.
    archiveHeld: "Only Admins and Billing can archive a customer with a subscription, as archiving ends it for good.",
    archivedAbout: "Archived on {date}. Bringing them back puts them on the lists again.",
    // A name or an email another customer has.
    already: "{name} is already a customer.",
    alreadyMore: {
      name: "{who} added it on {date}, with the same name. Open it instead, or change the name and the email if this is someone else.",
      email:
        "{who} added it on {date}, with the same email. Open it instead, or change the name and the email if this is someone else.",
      both: "{who} added it on {date}, with the same name and email. Open it instead, or change the name and the email if this is someone else.",
    },
    openIt: "Open it",
    nameTaken: "A customer has this name.",
    emailTaken: "Used by {name}.",
    added: "Added {name}.",
    saved: "Saved {name}.",
    archivedToast: "{name} is archived.",
    archivedToastMore: "It can be brought back from its page.",
    restored: "{name} is back on the lists.",
  },
  // Products: the price list, and the window a product is added and changed in over it.
  products: {
    title: "Products",
    // Under the title: "12 products and services · their prices fill in invoice and quote lines".
    count:
      "{n} products and services · their prices fill in invoice and quote lines | {n} product or service · its price fills in invoice and quote lines | {n} products and services · their prices fill in invoice and quote lines",
    new: "New product",
    // Beside New product, for Admins: a CSV file of products, imported under Settings › Import & export.
    importCsv: "Import CSV",
    find: "Find a product or SKU",
    kind: "Kind",
    allKinds: "All kinds",
    showArchived: "Show archived",
    // The kinds, as the filter, the list and the form name them, by the names the API gives them.
    kinds: {
      recurring: "Recurring",
      time: "Time",
      product: "Product",
      service: "Service",
    },
    // The list.
    product: "Product",
    tax: "Tax",
    price: "Price",
    taxable: "Taxable",
    notTaxable: "Not taxable",
    // Under a price: "per month".
    per: "per {unit}",
    archived: "Archived",
    none: "No products yet",
    noneMore: "Add what you sell, with its price, and invoice lines fill in from it.",
    noMatch: "No product matches “{q}”.",
    noneHere: "No product here. Try other filters.",
    // Under a search: "2 products of 12 match “care”, by name or SKU".
    matched:
      "{n} products of {total} match “{q}”, by name or SKU | {n} product of {total} matches “{q}”, by name or SKU | {n} products of {total} match “{q}”, by name or SKU",
    // The window a product is added and changed in.
    editTitle: "Edit {name}",
    name: "Name",
    sku: "SKU",
    unit: "Unit",
    unitHelp: "Printed after the quantity: 1 {unit}",
    unitHelpBlank: "Printed after the quantity, such as 1 hour",
    // Under a price being changed: "Was $79.00".
    was: "Was {price}",
    priceNeeded: "A product needs a price: type 0 for one that costs nothing.",
    priceUnread: "Type the price as a number, such as {example}.",
    // Where a taxable product's rate comes from, as Settings › Taxes charges tax.
    taxHelp: {
      location: "The rate comes from where the customer is, as {settings} sets it.",
      one_rate: "Taxed at the business’s rate, as {settings} sets it.",
    },
    settingsTaxes: "Settings › Taxes",
    description: "Description",
    optional: "(optional)",
    descriptionHelp: "Printed under the line on invoices and quotes.",
    // Asked while a price is being changed, of the subscriptions that bill the product at the price it had: "Also
    // change the 3 subscriptions that bill Website care".
    alsoSubscriptions:
      "Also change the subscription that bills {name} | Also change the {n} subscriptions that bill {name}",
    alsoHelp:
      "Unticked, it keeps {was}, and only new lines use {price}. Ticked, it changes from its next run, and its customer is emailed first. | Unticked, they keep {was}, and only new lines use {price}. Ticked, each changes from its next run, and the customer is emailed first.",
    // An archived product, open in the window.
    archivedOn: "Archived on {date}: it is off the price list, and the invoices it is on keep their lines.",
    // The way to the product that has a name or a SKU typed.
    openOther: "Open {name}",
    archive: "Archive",
    bringBack: "Bring back",
    cancel: "Cancel",
    close: "Close",
    save: "Save product",
    added: "Added {name}.",
    saved: "Saved {name}.",
    archivedToast: "{name} is archived.",
    archivedToastMore: "Show archived lists it, to bring it back.",
    restored: "{name} is back on the price list.",
  },

  // ---- projects: the work done for customers, and the business's own
  projects: {
    title: "Projects",
    // Under the title: "5 projects · 4 active".
    count: "{n} projects · {active} active | {n} project · {active} active | {n} projects · {active} active",
    new: "New project",
    tabs: "Projects by where they stand",
    all: "All",
    // Where a project stands, as the tabs, the badges and the API name it.
    statuses: {
      active: "Active",
      done: "Done",
    },
    // The figures over the list: the time of projects by the hour not invoiced, "$1,156.25", with "9.25 h · all of it on
    // a draft", "$1,031.25 of it on a draft" or "none of it on a draft" under it.
    timeNotInvoiced: "Time not invoiced",
    timeSub: "{hours} · {drafted}",
    allOnDraft: "all of it on a draft",
    someOnDraft: "{amount} of it on a draft",
    noneOnDraft: "none of it on a draft",
    toInvoice: "Milestones to invoice",
    // Under it: "Next on Jan 15".
    nextOn: "Next on {day}",
    noneScheduled: "None scheduled",
    activeProjects: "Active projects",
    internalCount: "{n} internal, not billed",
    // The team's hours this week: "46.75 h", and under it "32.75 h billable (70%)"; and the button to Time.
    loggedThisWeek: "Logged this week",
    weekBillable: "{billable} billable ({pct}%)",
    time: "Time",
    find: "Find a project or customer",
    customer: "Customer",
    allCustomers: "All customers",
    lead: "Lead",
    anyoneLeading: "Anyone leading",
    // The list.
    project: "Project",
    billing: "Billing",
    hoursColumn: "Hours",
    toInvoiceColumn: "To invoice",
    due: "Due",
    status: "Status",
    // Under a project that is the business's own, in place of a customer's name.
    internal: "Internal",
    // After the customer's name on a phone, where the status folds away.
    isDone: "· done",
    nothing: "—",
    // How a project is billed: "By the hour, $125.00", "Fixed price, $12,000.00".
    billings: {
      hourly: "By the hour, {rate}",
      fixed: "Fixed price, {price}",
      internal: "Internal, not billed",
    },
    // Under what a fixed price has still to invoice: "2 milestones"; under a project by the hour's, "On a draft", "9.25
    // h not invoiced" or "All invoiced".
    milestonesLeft: "{n} milestones | {n} milestone | {n} milestones",
    onADraft: "On a draft",
    hoursNotInvoiced: "{hours} not invoiced",
    allInvoiced: "All invoiced",
    // A time in hours: "24 h", "7.5 h".
    hours: "{n} h",
    // The hours used of a budget: "9.25 of 24 h", and once past it, "· 2 h over"; a project with none says so.
    hoursOf: "{logged} of {budget}",
    over: "· {hours} over",
    noBudget: "No budget",
    // The bar of the hours used, as a screen reader hears it.
    budgetUsed: "Hours used of the budget",
    none: "No projects yet",
    noneMore: "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone.",
    // For those who may import, the import beside New project.
    noneImport:
      "A project gathers the time logged for a customer, so it can be invoiced by the hour or by milestone. Projects and tasks from another system come across when you import.",
    importElsewhere: "Import from another system",
    noMatch: "No project matches “{q}”.",
    noneHere: "No project here. Try other filters.",
    added: "Started {name}.",
    // The window a project is started and changed in.
    window: {
      editTitle: "Edit {name}",
      customer: "Customer",
      chooseCustomer: "Choose a customer",
      name: "Name",
      billedHow: "How it is billed",
      billings: {
        hourly: "By the hour",
        fixed: "Fixed price, in milestones",
        internal: "Internal, not billed",
      },
      // By the hour, with the rate typed: "By the hour, at $125.00".
      hourlyAt: "By the hour, at {rate}",
      helps: {
        hourly: "Logged time is invoiced from the project, all of it or what you choose.",
        fixed: "Each milestone becomes a draft invoice on its date. Time is tracked against the budget.",
        internal: "For your own work. Its time counts as not billable.",
      },
      rate: "Rate",
      anHour: "an hour",
      // Under a rate a quote gave, while it is unchanged: "From Web development".
      rateFrom: "From {product}",
      rateUnread: "Type the rate as a number, such as {example}.",
      budget: "Budget",
      hoursUnit: "hours",
      // Under a budget a quote gave, while it is unchanged: "The hours on QUO-2026-0089".
      budgetFrom: "The hours on {number}",
      budgetUnread: "Type the budget in hours, such as 40 or 7.5.",
      due: "Due",
      optional: "(optional)",
      lead: "Lead",
      leadHelp: "Told when the hours pass 80% of the budget.",
      nobody: "Nobody",
      quote: "From a quote",
      noQuote: "None",
      quoteOption: "{number} · {title}",
      quotePending: "Waiting for approval. Its lines become the first tasks.",
      quoteApproved: "Approved. Its lines become the first tasks.",
      // A fixed price's milestones, a row each.
      milestones: "Milestones",
      milestone: "Milestone",
      amount: "Amount",
      on: "Invoiced on",
      orOnce: "Or once",
      waitsPlaceholder: "When it launches",
      milestoneName: "Milestone {n}",
      milestoneAmount: "Milestone {n}’s amount",
      milestoneOn: "The day milestone {n} is invoiced on",
      milestoneWaits: "What milestone {n} waits for",
      removeMilestone: "Remove milestone {n}",
      addMilestone: "Add a milestone",
      total: "Total",
      milestonesHelp: "Each is invoiced on its day, or once what it waits for has happened.",
      amountUnread: "Type the amount as a number, such as {example}.",
      markDone: "Mark as done",
      reopen: "Reopen",
      cancel: "Cancel",
      create: "Create project",
      save: "Save project",
    },
    // One project's page.
    page: {
      // Under its name: "Kestrel Law · By the hour, $125.00 · led by Priya Nair".
      sub: "{customer} · {billing}",
      subLed: "{customer} · {billing} · led by {lead}",
      internalSub: "Internal · not billed",
      internalSubLed: "Internal · not billed · led by {lead}",
      edit: "Edit project",
      logTime: "Log time",
      internalLead: "An internal project.",
      internalMore: "Its time is never invoiced, and the reports count it as not billable.",
      // The figures.
      price: "Price",
      // Under a fixed price: what of it is on an invoice sent, "$3,000.00 invoiced (25%)".
      priceInvoiced: "{amount} invoiced ({pct}%)",
      // A project by the hour's time not on an invoice sent: on no invoice, "Not invoiced yet", or once all of it is
      // on a draft, "On a draft invoice", each with "9.25 h at $125.00" under it; and what its invoices sent billed,
      // "Invoiced", with "Nothing sent yet", or "14.5 h on 2 invoices".
      notInvoiced: "Not invoiced yet",
      onDraft: "On a draft invoice",
      hoursAt: "{hours} at {rate}",
      invoiced: "Invoiced",
      nothingSent: "Nothing sent yet",
      invoicedOn: "{hours} on {n} invoices | {hours} on {n} invoice | {hours} on {n} invoices",
      // The notice while time is on a draft: "All 9.25 h are on a draft invoice for $1,156.25, made Dec 5. Sending it
      // marks the time invoiced."; when only some of it is, "4 h are on a draft invoice"; on several drafts, "on 2
      // draft invoices for $1,656.25".
      allOnDraft:
        "All {hours} are on draft invoices | All {hours} are on a draft invoice | All {hours} are on draft invoices",
      someOnDraft: "{hours} are on draft invoices | {hours} are on a draft invoice | {hours} are on draft invoices",
      draftFor: "for {amount}, made {day}. Sending it marks the time invoiced.",
      draftsFor: "for {amount} in all, {n} drafts. Sending them marks the time invoiced.",
      openDraft: "Open the draft",
      // The buttons that invoice: a project by the hour's time, a fixed price's next milestone, and one milestone.
      invoiceTime: "Invoice unbilled time",
      invoiceMilestone: "Invoice a milestone",
      invoiceNow: "Invoice now",
      // The last column of the milestones, as a screen reader hears it.
      act: "Invoice",
      drafted: "Made a draft of the time. Nothing is sent until you send it.",
      milestoneDrafted: "Made a draft for {name}. Nothing is sent until you send it.",
      // The Invoices card: "Draft invoice", with "No number yet · made Dec 5 · 9.25 h" under it; one sent by its
      // number, with "Issued Nov 30 · 14.5 h".
      invoices: "Invoices",
      draftInvoice: "Draft invoice",
      noNumber: "No number yet · made {day}",
      issued: "Issued {day}",
      noInvoices: "Nothing invoiced yet. Invoice the time to make a draft.",
      stillToInvoice: "Still to invoice",
      // Under it: "2 milestones, next Jan 15".
      leftNext: "{n} milestones, next {day} | {n} milestone, next {day} | {n} milestones, next {day}",
      due: "Due",
      // The hours used of the budget: "9.25 of 24 h", "39% of the budget".
      hours: "Hours",
      ofBudget: "{pct}% of the budget",
      // What a fixed price comes to an hour of the time logged on it, and would if it took all of its budget: "$133.33
      // if it takes all 90 h".
      perHour: "Price per hour so far",
      perHourAll: "{rate} if it takes all {budget}",
      // An internal project's time, all of it and this week's, and whoever logged it: "Alex Rivera, Priya Nair".
      logged: "Logged",
      thisWeek: "{hours} this week",
      people: "People",
      // The time logged on it: a project by the hour lists all of it, "5 entries, all billable, at $125.00 an hour"; a
      // fixed price and an internal project, this week's, "16.5 h this week · 71 h in all".
      time: "Time",
      timeAll:
        "{n} entries, all billable, at {rate} an hour | {n} entry, billable, at {rate} an hour | {n} entries, all billable, at {rate} an hour",
      timeSome: "{n} entries, {billable} of them billable, at {rate} an hour",
      timeNone: "{n} entries, none billable | {n} entry, not billable | {n} entries, none billable",
      noTime: "No time logged yet.",
      timeWeek: "Time this week",
      timeWeekFixed: "{week} this week · {all} in all. Tracked against the budget, not invoiced by the hour.",
      timeWeekInternal: "{week} this week · {before} before it",
      noTimeWeek: "No time logged this week.",
      date: "Date",
      who: "Who",
      task: "Task",
      noTask: "No task",
      billingColumn: "Billing",
      // Whether time is invoiced: by the hour, not yet, on a draft, billed once the invoice is sent, or paid; a fixed
      // price's is in its price; and an internal project's, or time switched off, is not billable.
      unbilled: "Unbilled",
      onADraft: "On a draft",
      billed: "Billed",
      inThePrice: "In the price",
      notBillable: "Not billable",
      // Under an internal project's Tasks: each task's hours this week, then the time before it.
      tasksWeek: "Hours this week, by task",
      beforeWeek: "Before this week",
      // The Budget card: "71 h logged", "19 h left", or once past it, "2 h over".
      budgetLogged: "{hours} logged",
      budgetLeft: "{hours} left",
      budgetOver: "{hours} over",
      milestones: "Milestones",
      milestonesSub:
        "A scheduled milestone becomes a draft invoice on its date. One that waits for an event is invoiced by hand.",
      milestone: "Milestone",
      amount: "Amount",
      when: "When",
      status: "Status",
      // Where a milestone stands, and an invoice on the Invoices card.
      statuses: {
        scheduled: "Scheduled",
        pending: "Pending",
        drafted: "On a draft",
        invoiced: "Billed",
        paid: "Paid",
        draft: "Draft",
        due: "Due",
        overdue: "Overdue",
      },
      total: "Total",
      tasks: "Tasks",
      // Under it: "1 of 2 done".
      tasksDone: "{done} of {n} done",
      add: "Add",
      noTasks: "No tasks yet.",
      // The mark beside a task, as a screen reader hears it.
      doneMark: "{name} done",
      isDone: "Done",
      notDone: "Not done",
      details: "Details",
      editDetails: "Edit",
      customer: "Customer",
      noneInternal: "None, internal",
      billing: "Billing",
      notBilled: "Not billed",
      budget: "Budget",
      none: "None",
      lead: "Lead",
      nobody: "Nobody",
      started: "Started",
      saved: "Saved {name}.",
      doneToast: "{name} is done.",
      reopened: "{name} is under way again.",
      taskAdded: "Added {name}.",
      taskSaved: "Saved {name}.",
      taskRemoved: "Removed {name}.",
    },
    // What a project's customer owes past due, over its page and in Invoice unbilled time: "Copperline Logistics has
    // $2,400.00 overdue on INV-2026-0371, 21 days late. Worth settling before the next milestone is invoiced."
    overdue: {
      lead: "{customer} has {amount} overdue",
      on: "on {number}, {days} days late. | on {number}, {days} day late. | on {number}, {days} days late.",
      onMany:
        "on {invoices} invoices, the oldest {number}, {days} days late. | on {invoices} invoices, the oldest {number}, {days} day late. | on {invoices} invoices, the oldest {number}, {days} days late.",
      beforeMilestone: "Worth settling before the next milestone is invoiced.",
      beforeTime: "Worth settling before more time is invoiced.",
      open: "Open",
    },
    // Invoice unbilled time: the time to put on a draft, and how its lines read.
    invoicing: {
      title: "Invoice unbilled time",
      intro: "Choose the time to put on a new draft invoice for {customer}. Nothing is sent until you send the draft.",
      // From the invoice editor's Time from a project.
      introAdding: "Choose the time to put on this draft for {customer}. Nothing is sent until you send the draft.",
      project: "Project",
      chooseAll: "Choose all",
      // Beside an entry, as a screen reader hears it: "Choose Mon, Dec 7".
      choose: "Choose {day}",
      nothing: "All of the time is on an invoice already.",
      lines: "Lines on the invoice",
      how: {
        all: "One line for all of it",
        task: "One line for each task",
        entry: "One line for each entry",
      },
      reading: "How the line reads",
      // The first line: "9.25 × $125.00 = $1,156.25", and under it the details the line is written with, as the server
      // writes them: "Office move, Dec 1–Dec 8 (time from the project)", "Office move (time from the project)", "Dec 8 ·
      // Sam Ortiz"; with more lines after it, "and 2 more lines".
      reads: "{quantity} × {rate} = {amount}",
      detailsAll: "{project}, {days} (time from the project)",
      detailsTask: "{project} (time from the project)",
      detailsEntry: "{day} · {who}",
      more: "and {n} more lines | and {n} more line | and {n} more lines",
      noneChosen: "Choose the time to invoice.",
      cancel: "Cancel",
      make: "Make a draft for {amount}",
      add: "Add {amount} to the draft",
    },
    // A customer's Projects tab.
    customerTab: {
      title: "Projects",
      all: "All projects",
      // Under a project: "By the hour at $125.00 · led by Priya Nair · due Feb 26".
      hourly: "By the hour at {rate}",
      fixed: "Fixed price, {price}",
      ledBy: "led by {name}",
      due: "due {day}",
      // Under its bar: "38.5 h logged of 60 h", or with no budget, "12 h logged"; and beside it, for a project by the
      // hour, "38.5 h invoiced · 0 h not yet".
      loggedOf: "{logged} logged of {budget}",
      loggedNone: "{logged} logged",
      invoiced: "{invoiced} invoiced · {notYet} not yet",
      invoiceTime: "Invoice unbilled time",
      none: "No projects",
      noneMore: "{name} has no project. The projects started for them are listed here.",
    },
    // The window a task is added and changed in.
    task: {
      addTitle: "Add a task",
      editTitle: "Edit {name}",
      name: "Name",
      remove: "Remove",
      cancel: "Cancel",
      add: "Add task",
      save: "Save task",
    },
  },

  // Time: the team's week, a day of it, the timers running and what is ready to invoice; and the window time is added,
  // changed and a timer started in.
  time: {
    title: "Time",
    // Under the title: "Week of Nov 30 – Dec 6, 2026"; with nothing logged, "Week of Nov 30 – Dec 6 · nothing logged
    // yet".
    weekOf: "Week of {from} – {to}, {year}",
    weekOfNone: "Week of {from} – {to} · nothing logged yet",
    // The week's buttons, as a screen reader hears the group and its arrows.
    weeks: "Week",
    lastWeek: "Last week",
    thisWeek: "This week",
    nextWeek: "Next week",
    addTime: "Add time",
    startTimer: "Start timer",
    // On Start timer while the person's own runs.
    yoursRuns: "Your timer is running: stop it to start another.",
    // The timers running.
    running: "Running now",
    runningSub:
      "Its time joins the week when it is stopped. Admins and Billing can stop anyone's timer; staff stop their own.",
    // Under a timer: "Priya Nair · Insurance card upload · started 7:30 AM · billable".
    started: "started {time}",
    billable: "billable",
    notBillable: "not billable",
    // Its clock, as a screen reader hears it: "Running for 1:42:16".
    runningFor: "Running for {time}",
    stop: "Stop",
    noProject: "No project",
    // The week.
    week: "The week",
    // Under it: "46.75 h logged · 32.75 h billable (70%)".
    weekSub: "{logged} logged · {billable} billable ({pct}%)",
    show: "Show",
    weekView: "Week",
    dayView: "Day",
    projectAndTask: "Project and task",
    total: "Total",
    // Beside a person's name: "18.5 h · 14 h billable".
    personSub: "{logged} · {billable} billable",
    // A row's second line, its task or its note, and when its time is not billable: "Data import · not billable".
    notBillableLine: "{line} · not billable",
    // A day with no time, in its cell.
    nothing: "·",
    // Today's cell with a timer running in it.
    timerRunning: "Timer running",
    // The bars by project, and what their colours say.
    byProject: "This week by project",
    byProjectThen: "That week by project",
    billableKey: "Billable",
    notBillableKey: "Not billable",
    // Ready to invoice: "Kestrel Law · 9.25 h not invoiced", with Invoice; "Kestrel Law · 9.25 h on a draft", with Open
    // draft; "Copperline Logistics · Design milestone, Dec 15", with Open.
    ready: "Ready to invoice",
    readySub: "Time and milestones not on a sent invoice",
    projects: "Projects",
    notInvoiced: "{customer} · {hours} not invoiced",
    onDraft: "{customer} · {hours} on a draft",
    milestoneOn: "{customer} · {milestone} milestone, {day}",
    invoice: "Invoice",
    openDraft: "Open draft",
    open: "Open",
    nothingReady: "Nothing is ready to invoice.",
    // A week with nothing logged.
    none: "Nothing logged this week",
    noneThen: "Nothing logged that week",
    noneMore: "Start a timer, or add time by hand. Time logged on a project can be invoiced from the project.",
    // The Day view: the days of the week to choose from, as a screen reader hears the group; under the day, "7.5 h
    // logged · 6 h billable".
    days: "Day",
    daySub: "{logged} logged · {billable} billable",
    dayNone: "Nothing logged on this day.",
    who: "Who",
    hours: "Hours",
    edit: "Edit",
    remove: "Remove",
    // What a screen reader hears of each entry's buttons: "Edit Lee Chen’s 1.5 h".
    editOne: "Edit {name}’s {hours}",
    removeOne: "Remove {name}’s {hours}",
    // What is said once time is kept: "Logged 1.5 h.", or for somebody else, "Logged 1.5 h for Lee Chen."
    logged: "Logged {hours}.",
    loggedFor: "Logged {hours} for {name}.",
    saved: "Saved {name}’s {hours}.",
    removed: "Removed {name}’s {hours}.",
    timerStarted: "Your timer is running.",
    // A timer stopped: "Logged 0.75 h from Priya Nair’s timer."
    timerStopped: "Logged {hours} from {name}’s timer.",
    // The window time is added and changed in, and a timer started in.
    window: {
      addTitle: "Add time",
      editTitle: "Edit time",
      timerTitle: "Start timer",
      who: "Who",
      whoHelp: "Admins and Billing can add time for anyone.",
      date: "Date",
      project: "Project",
      noProject: "No project",
      // A project to choose: "Office move, network and phones · Kestrel Law", or the business's own, "… · internal".
      option: "{name} · {customer}",
      internal: "internal",
      task: "Task",
      milestone: "Milestone",
      hours: "Hours",
      unit: "h",
      hoursHelp: "Or a start and end, such as 1:00–2:30",
      hoursUnread: "Type the hours, such as 1.5 or 1:30, or a start and end, such as 1:00–2:30.",
      note: "Note",
      optional: "(optional)",
      billable: "Billable",
      // Under Billable, as the project has it: "Invoiced at $125.00 an hour, the project's rate."
      billableAt: "Invoiced at {rate} an hour, the project's rate.",
      inThePrice: "In the price: a fixed price's time counts against its budget.",
      internalNot: "An internal project's time is never billable.",
      noProjectNot: "Time on no project is not billable.",
      cancel: "Cancel",
      addAnother: "Add another",
      add: "Add time",
      save: "Save",
      start: "Start timer",
    },
  },

  // ---- quotes: the list of them
  quotes: {
    title: "Quotes",
    new: "New quote",
    // Under the title: "93 quotes this year · 46 approved".
    sub: "{quotes} this year · {approved} approved",
    count: "{n} quote | {n} quotes",
    tabs: "Sections",
    all: "All",
    drafts: "Drafts",
    // The tabs of quotes sent, by where they stand.
    pendingTab: "Pending",
    approvedTab: "Approved",
    declinedTab: "Declined",
    expiredTab: "Expired",
    // The figures over the list: what waits on customers ("3 quotes · and $485.00 a month", without the monthly part
    // while nothing waiting is billed monthly); what was approved this year; the approval rate, of the quotes approved,
    // declined or run out this year; and the drafts, with the newest of them.
    waiting: "Waiting on customers",
    waitingSub: "{quotes} · and {monthly} a month",
    approvedYear: "Approved this year",
    approvedSub: "{quotes}, one-time totals",
    rate: "Approval rate",
    rateSub: "{approved} approved of {decided} decided",
    noneDecided: "None decided yet",
    draftsTile: "Drafts",
    newest: "{number} · {customer}",
    // Over the Pending tab, while any are: "3 quotes waiting: $21,178.95 once and $485.00 a month."
    waitingNotice: "{quotes} waiting: {once} once and {monthly} a month.",
    waitingNoticeOnce: "{quotes} waiting: {once} once.",
    // The notice in full: what waits, then when customers are reminded, and where the days a quote is good for are set.
    waitingReminder: "{waiting} Customers get a reminder a week before a quote runs out, as {link} has it.",
    waitingReminderLink: "Settings › Invoices & quotes",
    find: "Find a quote, customer or amount",
    customer: "Customer",
    allCustomers: "All customers",
    when: "When",
    // The periods a list covers, by the day each quote is dated, by the names the API gives them.
    periods: {
      "this-year": "This year",
      "last-90-days": "Last 90 days",
      "last-year": "Last year",
      "any-time": "Any time",
    },
    // The list's columns. A draft has not been sent, so it has no day sent, and a quote that bills nothing monthly
    // shows a dash there.
    quote: "Quote",
    sent: "Sent",
    validUntil: "Valid until",
    once: "One-time",
    monthly: "Monthly",
    status: "Status",
    nothing: "—",
    // Under a quote waiting on its customer, whether they have viewed it since it was last sent: "Viewed Dec 1"; on a
    // phone, after the customer: "Harbor & Pine Dental · viewed Dec 1".
    viewedOn: "Viewed {date}",
    notViewed: "Not viewed yet",
    phoneViewed: "{customer} · viewed {date}",
    phoneNotViewed: "{customer} · not viewed yet",
    // Where a quote stands, by the status the API gives.
    statuses: {
      draft: "Draft",
      pending: "Pending",
      approved: "Approved",
      declined: "Declined",
      expired: "Expired",
    },
    none: "No quotes yet",
    noneMore:
      "A quote can mix one-time work and monthly services, ask for a deposit, and start the subscription when the customer approves it.",
    noMatch: "Nothing here matches. Try other filters.",
    // Under a search: "2 quotes match “portal”, by number, title, customer or amount".
    matched:
      "{n} quotes match “{q}”, by number, title, customer or amount | {n} quote matches “{q}”, by number, title, customer or amount | {n} quotes match “{q}”, by number, title, customer or amount",
    // The editor a quote is written in, at New quote and at a draft's own address. A new quote takes its number when it
    // is first saved: "It takes the number QUO-2026-0094 when saved."; a draft's head names its customer and what it is
    // for.
    newSub: "It takes the number {number} when saved.",
    draftSub: "{customer} · {title}",
    views: "Edit or preview",
    edit: "Edit",
    preview: "Preview",
    saveDraft: "Save draft",
    saved: "Draft saved.",
    send: "Send",
    // More, on a draft: its PDF, a new quote filled in from it, and deleting it, which leaves its number unused.
    more: "More",
    pdf: "PDF",
    copy: "Copy into a new quote",
    deleteDraft: "Delete draft",
    deleteTitle: "Delete {number}?",
    deleteBody: "Its number is not given to another quote. Activity keeps a line saying it was deleted.",
    keep: "Keep it",
    deleted: "Deleted {number}.",
    customerAndDates: "Customer and dates",
    customerLabel: "Customer",
    chooseCustomer: "Choose a customer",
    sendTo: "Send to",
    sendToAdd: "Add a recipient",
    sendToWaits: "Filled in with the customer",
    titleLabel: "Title",
    titlePlaceholder: "What it is for, printed on the quote",
    quoteDate: "Quote date",
    number: "Number",
    numberHelp: "Given when it is saved",
    preparedBy: "Prepared by",
    lines: "Lines",
    linesSub: "Mark each line one-time or every month, and taxable or not. Monthly lines are never in the deposit.",
    // The totals under the lines: what is billed once, with its tax, then what is billed every month, before tax, and
    // the deposit approving it invoices, a share of the one-time total: "Deposit on approval, 50%".
    onceSubtotal: "One-time subtotal",
    onceTotal: "One-time total",
    thenMonthly: "Then every month",
    depositRow: "Deposit on approval, {percent}%",
    // When they approve: what approving the quote sets going. Until a customer is chosen, what it will ask.
    approveTitle: "When they approve",
    approveSub: "What approving sets going, on its own",
    approveFirst:
      "Choose a customer, then say what approving does: invoice the one-time part now or ask for a deposit, and add the monthly lines to their subscription or start one.",
    // The one-time part: "Send the deposit invoice, $2,025.00", said once a percent is typed, with when it goes, named
    // after the contact who approves ("the moment Ava approves") or, with no contact, "the moment they approve".
    onceGroup: "The one-time part, {amount}",
    onceDeposit: "Send the deposit invoice, {amount}",
    onceDepositBare: "Send the deposit invoice",
    onceDepositHelp:
      "It is drafted now and goes out the moment {who} approves. The other {rest} is invoiced when the work is done.",
    onceDepositHelpThey:
      "It is drafted now and goes out the moment they approve. The other {rest} is invoiced when the work is done.",
    onceAll: "Invoice all {amount} at once",
    onceLater: "Nothing yet; I will invoice it",
    // Offered while it bills something every month: with the first invoice of the subscription it starts, or the next
    // of the one it is added to.
    onceFirst: "Bill it with the subscription's first invoice",
    onceNext: "Bill it with the subscription's next invoice",
    // The monthly part: each of the customer's subscriptions it can join, by what it becomes ("Add it to Website &
    // online store, which becomes $470.00 a month"), and how its invoices are paid, which stays as it is.
    monthlyGroup: "The monthly part, {amount} a month",
    monthlyAdd: "Add it to {name}, which becomes {amount} a month",
    monthlyAddAutopay: "From its first run after approval. Charged to {method} by autopay, as now.",
    monthlyAddEmailed: "From its first run after approval. Emailed to pay, as now.",
    monthlyOwn: "Start a subscription of its own",
    // The switch for the signed copy, named after the contact who approves, as the deposit's help is.
    signedCopy: "Email {who} a signed copy when they approve",
    signedCopyThem: "Email them a signed copy when they approve",
    // The Deposit card: the switch, the percent, and what it comes to: "$2,025.00 of $4,050.00".
    depositTitle: "Deposit",
    depositAsk: "Ask for a deposit",
    depositPercent: "Deposit, percent",
    depositPlaceholder: "25",
    depositOf: "{amount} of {total}",
    depositOfTotal: "of the one-time total",
    depositAbout: "Invoiced the moment they approve, due on receipt.",
    // The Approving card: how a customer approves, until the last day the quote can be, and where the terms they agree
    // to are worded.
    answeringTitle: "Approving",
    answeringHow:
      "They approve with their name typed and the terms ticked, from the email link or the portal, until {date}.",
    answeringHowAlways: "They approve with their name typed and the terms ticked, from the email link or the portal.",
    answeringTerms:
      "The wording of the terms is in {link}. Staff can also record an approval given by phone or on paper.",
    answeringTermsLink: "Settings › Invoices & quotes",
    note: "Note to the customer",
    optional: "(optional)",
    notePlaceholder: "Printed under the lines",
    // Preview, and beside it what sending will do: "Goes to shop@northwindcycles.example", the language and currency
    // as the invoice editor says them, "$4,050.00 once, then $150.00 a month", and "Valid until January 4, 2027".
    previewWaits: "Choose a customer to see the quote as they will.",
    ready: "Ready to send",
    readyTo: "Goes to {to}",
    readyAmounts: "{once} once, then {monthly} a month",
    readyOnce: "{once} once",
    readyValid: "Valid until {date}",
    // "A 50% deposit, $2,025.00, invoiced on approval".
    readyDeposit: "A {percent}% deposit, {amount}, invoiced on approval",
    whatTheySee: "What they see",
    whatTheySeeBody:
      "The preview is the quote as {contact} will see it: the one-time lines and the monthly ones apart. The PDF prints the same.",
    whatTheySeeDeposit:
      "The preview is the quote as {contact} will see it: the one-time lines and the monthly ones apart, and the deposit under the total. The PDF prints the same.",
    // The sheet: a quote as the customer reads it, in their language. What a line billed every month comes to is for
    // a month: "$150.00/mo".
    sheet: {
      word: "Quote",
      number: "Quote",
      date: "Date",
      validUntil: "Valid until",
      preparedFor: "Prepared for",
      once: "One-time",
      monthly: "Every month",
      perMonth: "{amount}/mo",
      // Under a line of a quote approved, when the subscription bills it: "Monthly, from Jan 1, 2027"; under one billed
      // once with the subscription, "Billed with the first invoice, Jan 1", or the next of one the quote grew.
      monthlyFrom: "Monthly, from {date}",
      billedFirst: "Billed with the first invoice, {date}",
      billedNext: "Billed with the next invoice, {date}",
      total: "One-time total",
      thenMonthly: "Then every month",
      // The deposit approving it invoices, under the totals: "Deposit on approval, 25%".
      deposit: "Deposit on approval, {percent}%",
      // The foot of each page: "Fjord Works · Quote QUO-2026-0093 · Page 1 of 1".
      foot: "{seller} · Quote {number} · Page {page} of {pages}",
      // The same before the business has a name: "Quote QUO-2026-0093 · Page 1 of 1".
      footNoName: "Quote {number} · Page {page} of {pages}",
      // A quote that ran out, as the PDF says it: "On December 3, 2026. Ask at billing@fjord.example for a new quote."
      expired: "Expired",
      expiredAsk: "On {day}. Ask at {email} for a new quote.",
      expiredOn: "On {day}.",
      // A quote declined says the same of the day it was declined.
      declined: "Declined",
      // A quote waiting: how to answer it, and what approving it sets going first.
      approving: "Approving",
      approvingHow: "Approve or decline online with the link in your email, or in your account at {site}.",
      approvingLink: "Approve or decline online with the link in your email.",
      // The same while Settings › Customer portal takes no answer from a link, and while it takes none in the portal
      // either.
      approvingAccount: "Approve or decline online in your account at {site}.",
      approvingAsk: "To approve or decline, write to {email}.",
      startsDeposit: "Approving starts the work and sends the deposit invoice.",
      startsInvoice: "Approving starts the work and sends the invoice.",
      starts: "Approving starts the work.",
      // A quote approved: "Hannah Lee approved it on December 3, 2026. Thank you."
      approved: "Approved",
      approvedBy: "{by} approved it on {day}. Thank you.",
    },
    // A quote sent, on its own page. Under the number, the customer and what it is for, as a draft's head says them,
    // or the customer alone.
    view: {
      subUntitled: "{customer}",
      remind: "Send a reminder",
      // After Send a reminder: "Sent a reminder to office@harborpine.example."
      reminded: "Sent a reminder to {to}.",
      viewAs: "View as customer",
      // Over a quote that ran out: "Ran out on December 3, 2026 without an answer. …"
      ranOut: "Ran out on {date}",
      expiredAlert:
        "{ranOut} without an answer. It cannot be approved now; extend it to send it again with a new date.",
      extend: "Extend and resend",
      onceTotal: "One-time total",
      // Under the one-time total: "then $390.00 a month", or that it bills nothing monthly.
      thenMonthly: "then {amount} a month",
      nothingMonthly: "Nothing monthly",
      // With the deposit it asks for: "then $390.00 a month · 25% deposit, $2,284.74".
      withDeposit: "{line} · {percent}% deposit, {amount}",
      editResend: "Edit and resend",
      // "Valid until Dec 30, in 3 weeks."
      validLine: "Valid until {date}, {when}.",
      theLink: "The customer’s link",
      copyLink: "Copy link",
      copied: "Copied",
      linkAbout: "Opens this quote only, without signing in. Safe to forward.",
      // While Settings › Customer portal lets a quote's link answer it.
      linkAnswers: "Opens this quote only, to read, approve or decline. Safe to forward.",
      // For a role that may not send invoices, which is not given the link: whose it is to copy, and why, while a
      // quote's link may answer it.
      linkBills: "Admins and Billing can copy it: approving the quote with it bills the customer.",
      linkOthers: "Admins and Billing can copy it.",
      stands: "Where it stands",
      // When it is approved: what approving it sets going, a line for each part. "The deposit invoice, $2,284.74 (25%),
      // is sent at once, due on receipt." "$390.00 a month is added to Managed IT & website care, which becomes
      // $1,340.00 a month, charged to Visa ••4242 by autopay." "The other $6,854.21 is invoiced when the work is done."
      whenApproved: "When it is approved",
      whenDeposit: "The deposit invoice, {amount} ({percent}%), is sent at once, due on receipt.",
      whenRest: "The other {amount} is invoiced when the work is done.",
      whenAll: "An invoice for all {amount} is sent at once.",
      whenLater: "The one-time part, {amount}, waits for you to invoice it.",
      whenAdd: "{monthly} a month is added to {name}, which becomes {amount} a month, charged to {method} by autopay.",
      whenAddEmailed: "{monthly} a month is added to {name}, which becomes {amount} a month.",
      whenOwn: "{monthly} a month starts a subscription of its own, on the 1st after approval.",
      // A one-time part billed with the subscription, after the line on it: "The one-time part, $600.00, is billed with
      // its first invoice."
      whenFirst: "The one-time part, {amount}, is billed with its first invoice.",
      whenNext: "The one-time part, {amount}, is billed with its next invoice.",
      // Approve for them, for a yes the customer gave staff.
      approve: "Approve for them",
      // Over a quote approved: "Approved by Dana Whitlock on December 14, 2026, by phone, recorded by Sam Ortiz. It
      // started what is listed on the right."
      approvedAlert: "{approvedBy} on {date}, {how}, recorded by {staff}.",
      approvedBy: "Approved by {by}",
      // Over a quote approved online: "Approved by Hannah Lee on December 3, 2026, from the emailed link."
      approvedOnline: "{approvedBy} on {date}, {from}.",
      from: { link: "from the emailed link", copied: "from the link staff copied", portal: "in the portal" },
      startedRight: "It started what is listed on the right.",
      // Over a quote declined: "Declined by Dr. Ian Murray on November 19, 2026: “Going with our current vendor for the
      // firewall this year.”", without the reason when they gave none.
      declinedAlert: "{declinedBy} on {date}.",
      declinedAlertWhy: "{declinedBy} on {date}: “{reason}”",
      declinedBy: "Declined by {by}",
      // How the yes was given, as a sentence says it.
      given: { phone: "by phone", email: "by email", in_person: "in person", paper: "on paper" },
      // The approval: what is kept of a yes given to staff. "Recorded by: Sam Ortiz, Dec 15, 2026, 3:04 PM".
      approval: "The approval",
      approvalSub: "Kept with the quote",
      // Under The approval of one given online, whose PDF is the signed copy; and the summary's button to it.
      approvalSubSigned: "Kept with the quote, and printed on the signed copy",
      signedCopy: "Signed copy",
      approvalBy: "Approved by",
      approvalWhen: "When",
      approvalHow: "How",
      approvalProof: "Proof",
      approvalRecorded: "Recorded by",
      recordedLine: "{who}, {when}",
      // What is kept of an approval given online: "Typed name: “Hannah Lee”", "From: The emailed link", "Device: Safari
      // on an iPhone", "Agreed to: Fjord Works's terms, as shown with the quote".
      approvalTyped: "Typed name",
      approvalFrom: "From",
      approvalAddress: "IP address",
      approvalDevice: "Device",
      approvalAgreed: "Agreed to",
      agreedTerms: "{business}'s terms, as shown with the quote",
      // The same, sent before the business had a name.
      agreedTermsNoName: "The terms, as shown with the quote",
      through: { link: "The emailed link", copied: "The link staff copied", portal: "The portal" },
      quoted: "“{words}”",
      // The decline, in place of Where it stands: who declined it, when, from where, and their reason, if they gave one.
      decline: "The decline",
      declineBy: "Declined by",
      declineReason: "Their reason",
      // What it started: the subscription the approval made or added to, the invoices it made, and the invites sent
      // since. "Subscription: Website care", "$79.00 a month from January 1, 2027"; "$390.00 a month added to it".
      started: "What it started",
      startedSubscription: "Subscription: {name}",
      startedMade: "{amount} a month from {date}",
      startedAdded: "{amount} a month added to it",
      // A one-time part billed with the subscription, until the run that bills it: "Website setup, $600.00", "On the
      // first invoice, Jan 1, 2027, with January's $79.00"; with more lines: "Website setup and 2 more, $1,450.00".
      startedPart: "{part}, {amount}",
      partMore: "{first} and {n} more",
      startedFirst: "On the first invoice, {date}",
      startedFirstWith: "On the first invoice, {date}, with {month}'s {amount}",
      startedNext: "On the next invoice, {date}",
      startedNextWith: "On the next invoice, {date}, with {month}'s {amount}",
      // "Deposit invoice INV-2026-0042", "$2,284.74, due on receipt"; one not sent yet has no number: "$2,284.74, being
      // sent".
      startedDeposit: "Deposit invoice {number}",
      startedInvoice: "Invoice {number}",
      depositInvoice: "Deposit invoice",
      oneTimeInvoice: "Invoice",
      startedOnReceipt: "{amount}, due on receipt",
      startedDue: "{amount}, due {date}",
      startedSending: "{amount}, being sent",
      // The rest of the one-time part, drafted by staff: "$6,854.21, a draft to send when the work is done"; any other
      // draft no send waits for: "$600.00, a draft".
      startedRest: "{amount}, a draft to send when the work is done",
      startedDraft: "{amount}, a draft",
      // "Portal invite to Hannah Lee", "Sent by Sam Ortiz on Dec 4".
      startedInvite: "Portal invite to {to}",
      startedLink: "Sign-in link to {to}",
      startedSentBy: "Sent by {who} on {date}",
      invited: "Invited",
      linkSent: "Sent",
      // Once whoever it went to has signed in to the portal, as the drawing badges the invite.
      active: "Active",
      // After Mark approved: "QUO-2026-0090 is approved."
      approvedToast: "{number} is approved.",
      // In More, while no run has billed what an approved quote started; and once it has moved: "QUO-2026-0091 now
      // starts with the run on Mar 1, 2027."
      moveStart: "Move the start",
      // In the summary of an approved quote, until it is drafted: the rest of the one-time part, less the deposit, or
      // with no deposit, all of it; and once drafted, as its draft opens.
      invoiceRest: "Invoice the rest",
      invoiceOneTime: "Invoice the one-time part",
      restDrafted: "The rest is drafted, less the deposit. Send it when the work is done.",
      oneTimeDrafted: "The one-time part is drafted. Send it when the work is done.",
      startMovedToast: "{number} now starts with the run on {day}.",
    },
    // Where it stands: what was done with a quote, the latest first. A send names the first address and how many more:
    // "Sent to office@harborpine.example and 2 others by Alex Rivera".
    stands: {
      written: "Written by {who}",
      sent: "Sent to {to} by {who}",
      sentAgain: "Sent again to {to} by {who}",
      // Extend and resend: "Extended to Jan 14 and sent to cody@redtail.example by Alex Rivera".
      extended: "Extended to {date} and sent to {to} by {who}",
      toMany: "{first} and {n} other | {first} and {n} others",
      // The latest send, while nobody has opened it since: "Sent to cody@redtail.example by Alex Rivera; not viewed
      // yet".
      notViewed: "{line}; not viewed yet",
      viewed: "Viewed by {who}",
      // A reminder, by how long the quote had left: "Reminder sent: a week left", as the morning's is; one sent from
      // the quote's page names who sent it.
      reminded: "Reminder sent: {left}",
      remindedBy: "Reminder sent by {who}: {left}",
      week: "a week left",
      left: "its last day | a day left | {n} days left",
      ranOut: "Ran out, never approved",
    },
    // The send window, which names the quote: "Send QUO-2026-0093". Extend and resend opens it with a new last day.
    sending: {
      title: "Send {number}",
      extendTitle: "Extend and resend {number}",
      to: "To",
      subject: "Subject",
      message: "Message",
      attach: "Attach the PDF",
      note: "The email’s Review quote button opens this quote only.",
      // While Settings › Customer portal lets a quote's link answer it, the note says how, naming whom it is for as the
      // contact is called: "… Ava can approve it there with a typed name, or decline it with a reason."
      noteAnswers:
        "The email’s Review quote button opens this quote only. {who} can approve it there with a typed name, or decline it with a reason.",
      noteAnswersThey:
        "The email’s Review quote button opens this quote only. They can approve it there with a typed name, or decline it with a reason.",
      // After either, for a role that may not send invoices, as approving a quote sends one.
      noteReads: "Sent to anyone who does not approve quotes for the customer, it opens the quote to read.",
      cancel: "Cancel",
      send: "Send quote",
      // After it is sent: "Sent QUO-2026-0093 to shop@northwindcycles.example."
      sent: "Sent {number} to {to}.",
    },
    // Approve for them: staff's record of a yes the customer gave them, in a window that names the customer, "Approve
    // for Harbor & Pine Dental", and calls their contact by name: "… as if Dana had approved it online."
    approving: {
      title: "Approve for {customer}",
      about:
        "For a yes given by phone, by email or on paper. The quote is marked approved, and what it starts goes ahead as if {name} had approved it online.",
      aboutThem:
        "For a yes given by phone, by email or on paper. The quote is marked approved, and what it starts goes ahead as if they had approved it online.",
      by: "Approved by",
      how: "How",
      on: "On",
      ways: { phone: "By phone", email: "By email", in_person: "In person", paper: "Signed on paper" },
      // The proof, if staff have it: the box's words until a file is chosen, then the file's name.
      proof: "Proof",
      optional: "(optional)",
      attach: "Attach the email or the signed page",
      // What approving it starts at once: "Deposit invoice, sent now … $2,284.74", "Added to Managed IT & website care
      // … $390.00 a month".
      deposit: "Deposit invoice, sent now",
      invoice: "Invoice, sent now",
      added: "Added to {name}",
      own: "A subscription of its own",
      // A one-time part billed with the subscription: "With its first invoice … $600.00".
      withFirst: "With its first invoice",
      withNext: "With its next invoice",
      aMonth: "{amount} a month",
      record: "The record says it was approved by staff, by whom and how, and Activity logs it.",
      cancel: "Cancel",
      mark: "Mark approved",
    },
    // Move the start, a window the drawing does not have, over an approved quote: "Website care bills what QUO-2026-0091
    // started from its run on January 1, 2027." The runs are offered by day: "Mar 1, 2027".
    moving: {
      title: "Move the start of {number}",
      about:
        "{name} bills what {number} started from its run on {day}. When the new work starts later, choose the run it starts with.",
      once: "What it bills once moves with it, to that run's invoice.",
      on: "Start with the run on",
      told: "Nobody is emailed, and Activity logs it.",
      cancel: "Cancel",
      move: "Move the start",
    },
  },

  // ---- invoices: the list of them, the editor a draft is written in, and the sheet it prints as
  invoices: {
    title: "Invoices",
    new: "New invoice",
    // Export: the list as it stands, every page of it, as a CSV of the list's columns and each invoice's currency.
    export: "Export",
    csv: {
      file: "invoices-{day}.csv",
      number: "Invoice",
      title: "Title",
      customer: "Customer",
      issued: "Issued",
      due: "Due",
      currency: "Currency",
      total: "Total",
      balance: "Balance",
      status: "Status",
    },
    // Under the title: "14 invoices this year".
    count: "{n} invoices this year | {n} invoice this year | {n} invoices this year",
    // After the year's count: "· $6,112.50 outstanding", what every open invoice comes to.
    outstanding: "{amount} outstanding",
    nothingOutstanding: "nothing outstanding",
    tabs: "Invoices by status",
    all: "All",
    drafts: "Drafts",
    // The tabs of invoices sent, by where they stand.
    dueTab: "Due",
    overdueTab: "Overdue",
    paidTab: "Paid",
    voidTab: "Void",
    find: "Find an invoice or a customer",
    customer: "Customer",
    allCustomers: "All customers",
    when: "When",
    // The periods a list covers, by the day each invoice is dated, by the names the API gives them.
    periods: {
      "this-year": "This year",
      "last-30-days": "Last 30 days",
      "last-quarter": "Last quarter",
      "last-year": "Last year",
      "any-time": "Any time",
    },
    // The list's columns. A draft has no number until it is sent, and is due nothing until then.
    invoice: "Invoice",
    issued: "Issued",
    due: "Due",
    total: "Total",
    balance: "Balance",
    status: "Status",
    noNumber: "No number yet",
    nothing: "—",
    // Where an invoice stands, by the status the API gives.
    statuses: {
      draft: "Draft",
      due: "Due",
      overdue: "Overdue",
      paid: "Paid",
      void: "Void",
      // A draft waiting to be sent at a time chosen.
      scheduled: "Scheduled",
      // An open invoice that payments have paid some of.
      partial: "Part paid",
    },
    // Under a scheduled draft's badge, when it goes: "Sends Wed, Dec 9, 8:00 AM"; and under a draft that could not be
    // sent as scheduled, that it was not.
    sends: "Sends {when}",
    notSent: "Not sent as scheduled",
    // Beside the badge of an invoice autopay charges, has charged or is trying, its mark's words.
    byAutopay: "Autopay",
    // Under an overdue invoice's due day: "12 days late".
    daysLate: "{n} days late | {n} day late | {n} days late",
    // Under the due day of one a bank payment is clearing towards.
    paymentClearing: "Payment clearing",
    none: "No invoices yet",
    noneMore: "Create one, or let a subscription make them for you.",
    // For those who may import, the import beside New invoice and New subscription.
    noneImport:
      "Create one, or let a subscription make them for you. Invoices from another system come across with their numbers when you import.",
    newSubscription: "New subscription",
    importElsewhere: "Import from another system",
    noMatch: "Nothing here matches. Try other filters.",
    // Under a search: "2 invoices match “hosting”, by number, title, customer or total".
    matched:
      "{n} invoices match “{q}”, by number, title, customer or total | {n} invoice matches “{q}”, by number, title, customer or total | {n} invoices match “{q}”, by number, title, customer or total",
    // The boxes for choosing several, and the bar over the list once some are chosen: "3 chosen".
    selectAll: "Select all",
    select: "Select {number}",
    selectDraft: "Select draft",
    chosen: "{n} chosen",
    remindChosen: "Send reminders",
    downloadPDFs: "Download PDFs",
    recordChosen: "Record payments",
    clear: "Clear",
    // What reminding several at once came to, in a toast: "Sent reminders for 3 invoices. Passed over: 1 left out of
    // reminders and 2 reminded today already."
    remindedSeveral: {
      sent: "No reminders sent. | Sent a reminder for {n} invoice. | Sent reminders for {n} invoices.",
      passedOver: "Passed over: {list}.",
      leftOut: "{n} left out of reminders",
      today: "{n} reminded today already",
      notOpen: "{n} no longer open",
    },
    // What Record payments passes over of those chosen, in a toast as it opens Record a payment, or in its window for
    // several customers: "Passed over: 1 draft, 2 paid, and 1 clearing." One clearing is owed no more than a bank
    // payment clearing brings it; one no longer open was paid or voided since the list was read.
    recordPassed: {
      passedOver: "Passed over: {list}.",
      drafts: "{n} draft | {n} drafts",
      void: "{n} void",
      paid: "{n} paid",
      clearing: "{n} clearing",
      notOpen: "{n} no longer open",
    },
    // The window recording a payment from each of several customers, each for what their invoices chosen owe: each
    // customer with what their payment comes to, and a line for each invoice, "To INV-2026-0141". Once recorded, what
    // came of each, "PAY-2026-0415 recorded: $3,607.50 from Harbor & Pine Dental.", or why it was not: "Nothing
    // recorded from Kestrel Law. INV-2026-0139 is not one of Kestrel Law's open invoices."
    recordSeveral: {
      title: "Record payments",
      about: "One payment from each customer, for exactly what the invoices chosen of theirs owe.",
      record: "Record payments | Record {n} payment | Record {n} payments",
      failed: "Nothing recorded from {customer}. {why}",
    },
    // Over the Overdue tab: "$6,112.50 is overdue across 6 invoices. Reminders go out on their own, 3, 7 and 14 days
    // after the due date. Change the rules." Owed in several currencies, each is said: "$6,112.50 and €200.00 are
    // overdue across 7 invoices."
    overdueNotice: {
      title:
        "{total} is overdue across {n} invoices. | {total} is overdue across {n} invoice. | {total} is overdue across {n} invoices.",
      titleSeveral:
        "{total} are overdue across {n} invoices. | {total} are overdue across {n} invoice. | {total} are overdue across {n} invoices.",
      reminders:
        "Reminders go out on their own, {list} day after the due date. | Reminders go out on their own, {list} days after the due date.",
      noReminders: "No reminders go out on their own after the due date.",
      // The same while late fees are added, with when the first comes: "…; late fees are added after 14 days."
      remindersFees:
        "Reminders go out on their own, {list} day after the due date; late fees are added after {after}. | Reminders go out on their own, {list} days after the due date; late fees are added after {after}.",
      noRemindersFees: "No reminders go out on their own after the due date; late fees are added after {after}.",
      days: "{n} day | {n} days",
      rules: "Change the rules",
      remindAll: "Remind all now",
    },

    // ---- the editor
    newTitle: "New invoice",
    draftTitle: "Draft invoice",
    draftCrumb: "Draft",
    // Under the title: "Kestrel Law · Website redesign · no number until it is sent", the customer a link to them.
    noNumberYet: "No number until it is sent",
    draftSub: "{customer} · {title} · no number until it is sent",
    draftSubUntitled: "{customer} · no number until it is sent",
    views: "Edit or preview",
    edit: "Edit",
    preview: "Preview",
    saveDraft: "Save draft",
    saved: "Draft saved.",
    send: "Send",
    // The menu beside Save draft, of what is done less often.
    more: "More",
    deleteDraft: "Delete draft",
    deleteTitle: "Delete this draft?",
    deleteBody: "It has no number yet, so no number is skipped. Activity keeps a line saying it was deleted.",
    keep: "Keep it",
    deleted: "Draft deleted.",
    // A draft scheduled to be sent, over its form: "Sends Wed, Dec 9, 8:00 AM. To billing@kestrel.example, as Sam Ortiz
    // scheduled it. …"
    scheduledHead: "Sends {when}.",
    scheduledMore: "To {to}, as {name} scheduled it. Until then it stays as it is: cancel the send to change it.",
    cancelSend: "Cancel the send",
    unscheduled: "The send is cancelled, and the draft can be changed again.",
    // A draft that could not be sent as scheduled, with why: "Not sent as scheduled, Wed, Dec 9, 8:00 AM. Kestrel Law is
    // archived: bring them back to send them an invoice."
    notSentHead: "Not sent as scheduled, {when}.",
    dismiss: "Dismiss",
    // Bill to.
    billTo: "Bill to",
    customerLabel: "Customer",
    chooseCustomer: "Choose a customer",
    sendTo: "Send to",
    sendToAdd: "Add a recipient",
    sendToWaits: "Filled in with the customer",
    titleLabel: "Title",
    optional: "(optional)",
    titlePlaceholder: "What it is for, printed on the invoice",
    issueDate: "Issue date",
    terms: "Terms",
    dueLabel: "Due",
    number: "Number",
    numberHelp: "Given when it is sent",
    // The lines.
    lines: "Lines",
    linesSub:
      "Drag to reorder. Products bring their price, and whether they are taxable; {name}’s address sets the rate.",
    linesSubNoCustomer:
      "Drag to reorder. Products bring their price, and whether they are taxable; the customer’s address sets the rate.",
    linesSubOneRate: "Drag to reorder. Products bring their price, and whether they are taxable.",
    item: "Item",
    itemPlaceholder: "Product, service or description",
    details: "Details",
    detailsPlaceholder: "Details, printed under the item",
    qty: "Qty",
    quantity: "Quantity",
    rate: "Rate",
    tax: "Tax",
    taxable: "Taxable",
    notTaxable: "Not taxable",
    amount: "Amount",
    // A quote's line is billed once or every month, and what one billed every month comes to is for a month:
    // "$150.00/mo".
    billed: "Billed",
    once: "One-time",
    everyMonth: "Every month",
    perMonth: "/mo",
    remove: "Remove the line",
    removeHead: "Remove",
    // The head of the column of handles, for a screen reader.
    moveHead: "Move",
    // The handle a line is dragged by, which the arrow keys move as well, and what a screen reader hears once it has.
    move: "Move line {n}: drag it, or press the up or down arrow",
    moved: "Line {n} of {total}.",
    // A discount: what it is for, how much it takes off, and whether that is a percent or an amount.
    discount: "Discount",
    discountOff: "How much is taken off",
    discountBy: "Taken off as",
    byPercent: "%",
    // What a line comes to before it is worked out: what it is for, or how many and at what, is still to be typed.
    notYet: "—",
    // What was typed and cannot be read.
    quantityUnread: "Type a quantity, such as 1 or 2.5.",
    priceUnread: "Type the rate as a number, such as {example}.",
    percentUnread: "Type a percent, such as 10 or 12.5.",
    amountUnread: "Type the amount as a number, such as {example}.",
    // Add a line, and its menu.
    addLine: "Add a line",
    findProduct: "Find a product or service",
    products: "Products and services",
    // A product in the menu: "HW-7020 · $620.00 each · taxed".
    productEach: "{price} each",
    productPer: "{price} / {unit}",
    taxed: "taxed",
    noProducts: "No product in {currency} matches.",
    noProductsYet: "No products in {currency} yet.",
    discountMore: "A percent or an amount, off everything above it",
    blankLine: "Blank line",
    // Add a line's Time from a project, and what it says when the customer has no time to invoice.
    timeFromProject: "Time from a project",
    timeFromProjectMore: "Unbilled hours: one line, or a line per task",
    noTimeToInvoice: "{name} has no project with time to invoice.",
    timeAdded: "Added the time to the draft.",
    // Under a line billing a project's time: "9.25 h from Office move, network and phones".
    timeFrom: "{hours} from {project}",
    // The card of the project a draft bills: its time, "9.25 h at $125.00 an hour, logged by Sam Ortiz. Sending this
    // invoice marks the time invoiced on the project."; or a milestone of its fixed price.
    fromTime: "From project time",
    fromTimeLine:
      "{hours} at {rate} an hour, logged by {who}. Sending this invoice marks the time invoiced on the project.",
    fromMilestone: "From a project",
    fromMilestoneLine:
      "A milestone of its fixed price. Sending this invoice marks the milestone invoiced on the project.",
    addDiscount: "Add a discount",
    // The totals under the lines. Before a customer is chosen, the tax waits for their address.
    subtotal: "Subtotal",
    salesTax: "Sales tax",
    fromAddress: "From the customer’s address",
    noTaxable: "No taxable lines",
    // Notes.
    notes: "Notes",
    note: "Note to the customer",
    notePlaceholder: "Printed under the lines",
    termsText: "Terms",
    termsTextHelp: "Written from the terms, until it is changed for this invoice.",
    termsTextTyped: "Changed for this invoice. Emptied, it is written from the terms again.",
    // The editor's Reminders card: an invoice can be left out of them, unless its customer is already.
    reminders: "Reminders",
    sendReminders: "Send reminders",
    remindersAsSetFor: "As set for {name}.",
    remindersAsSet: "As set for the customer.",
    remindersLeftOut: "{name} is left out of reminders, on their page.",
    addLateFees: "Add late fees if it goes overdue",
    lateFeesLeftOut: "{name} is left out of late fees, on their page.",
    bothLeftOut: "{name} is left out of reminders and late fees, on their page.",
    // The editor's Autopay card: the card or bank account the customer's autopay charges, and what it pays ("Pays
    // Managed IT by autopay, on the issue date, their choice"), with the tick that charges this invoice to it too, as
    // the customer agreed; or why it cannot.
    autopay: {
      title: "Autopay",
      choose: "Choose a customer to see whether they pay by autopay.",
      their: "their",
      pays: "Pays {names} by autopay, {day}",
      paysAll: "Pays by autopay, {day}",
      tickSent: "Charge this invoice to it too, when it is sent",
      tickDue: "Charge this invoice to it too, on the due date, {date}",
      help: "Only if {name} agreed to this invoice being charged. Otherwise they pay it from the email or the portal.",
      // A draft a subscription's run made, which autopay charges as it charges each of the subscription's.
      byRun: "Its subscription charges itself, so autopay charges this invoice too once it is sent.",
      off: "{name} does not pay by autopay: they pay this invoice from the email or the portal.",
      paused:
        "Autopay is paused for {name} until they choose another card or bank account: they pay this invoice from the email or the portal.",
      pausedPayPal:
        "Autopay is paused for {name} until they choose another card, bank account or PayPal account: they pay this invoice from the email or the portal.",
      // While the one it charged is saved still, but autopay is kept from it.
      pausedLeftOut:
        "Autopay is paused for {name} until they choose another method: they pay this invoice from the email or the portal.",
      // While How they can pay has the way of the method it charges turned off.
      notTaken: {
        card: "This invoice isn’t paid by card, so autopay doesn’t charge it: {name} pays it themselves.",
        paypal: "This invoice isn’t paid with PayPal, so autopay doesn’t charge it: {name} pays it themselves.",
        bank_account:
          "This invoice isn’t paid from a bank account, so autopay doesn’t charge it: {name} pays it themselves.",
      },
    },
    // The editor's How they can pay card: the ways Settings › Payments offers, each with what it costs, and a check or a
    // transfer, any of which this invoice can turn off; then whether it may be paid online in parts.
    howTheyPay: {
      title: "How they can pay",
      card: "Card",
      cardFee: "Card, with the {fee} fee",
      paypal: "PayPal",
      paypalFee: "PayPal, with the {fee} fee",
      bank: "US bank account",
      bankNoFee: "US bank account, no fee",
      byHand: "Check or bank transfer, recorded by staff",
      none: "Leave at least one way to pay on.",
      parts: "Allow part payments, at least {amount}",
      partsAny: "Allow part payments",
      partsHelp: "As {settings} has it.",
      settings: "Settings › Payments",
    },
    // The terms in words, as an invoice prints them unless they were changed: "Payment is due within 15 days."
    termsWords: "Payment is due within {n} days. | Payment is due within {n} day. | Payment is due within {n} days.",
    termsNow: "Payment is due on receipt.",
    // Preview.
    previewWaits: "Choose a customer to see the invoice as they will.",
    // Beside it, the email sending sends, as the customer's template writes it, and what sending will do.
    theEmail: "The email",
    // Beside it, what opens the template it is written from, under Settings › Email templates.
    emailTemplate: "Template",
    emailFrom: "From",
    emailTo: "To",
    emailSubject: "Subject",
    // Under the amount in the email: "Due December 22, 2026". Account credit that comes off the invoice as it is sent is
    // said under that, and the amount is what it leaves to pay; credit that pays all of it is said in its place.
    mailDue: "Due {date}",
    mailCredit: "{amount} of your account credit came off it.",
    mailPaidByCredit: "Paid from your account credit",
    viewInvoice: "View invoice",
    // While the invoice can be paid online, the email's button pays it, and the words under it name the ways: "The
    // button opens this invoice only, to pay by card or bank account."
    viewAndPay: "View and pay invoice",
    buttonOpens: "The button opens this invoice only.",
    buttonOpensToPay: "The button opens this invoice only, to pay by {ways}.",
    ready: "Ready to send",
    readyDue: "Due {date}, net {n}",
    readyDueNow: "Due {date}, on receipt",
    // "In English and US dollars, as set for Kestrel Law".
    readyLanguage: "In {language} and {currency}, as set for {name}",
    readyNumber: "Takes the number {number}",
    // Whether autopay charges it once sent: "Charged to Visa ••4242 by autopay when it is sent", or on its due date.
    readyAutopayNot: "Not charged by autopay",
    readyAutopaySent: "Charged to {method} by autopay when it is sent",
    readyAutopayDue: "Charged to {method} by autopay on {date}",
    // What of the customer's account credit comes off it when it is sent, as things stand: "$50.00 of account credit
    // comes off it when it is sent"; or that it pays all of it.
    readyCredit: "{amount} of account credit comes off it when it is sent",
    readyCreditAll: "Paid in full from account credit when it is sent",
    // While it can be paid online: "Card and bank account payments on".
    readyPaying: "{ways} payments on",
    // While every way online is turned off for it.
    readyByHand: "Paid by check or bank transfer",
    // The last of several ways that are all on: "card and bank account".
    and: "{first} and {last}",
    // For a draft scheduled to be sent, which takes its number when it goes: "Sends Wed, Dec 9, 8:00 AM, with the next
    // number: INV-2026-0142 as things stand".
    readySends: "Sends {when}, with the next number: {number} as things stand",
    // The send window, from the editor and from an invoice sent.
    sending: {
      title: "Send the invoice to {name}",
      to: "To",
      toHelp: "Every address {name}’s invoices go to. Take one off for this invoice, or add another.",
      toAdd: "Add a recipient",
      subject: "Subject",
      message: "Message",
      attach: "Attach the PDF",
      numberNote: "Sending gives it the number {number}. The email’s View invoice button opens this invoice only.",
      againNote: "Each address gets a link of its own. The email’s View invoice button opens this invoice only.",
      // While the invoice can be paid online, the email's button pays it: "… to pay by card or bank account."
      numberNotePay:
        "Sending gives it the number {number}. The email’s View and pay invoice button opens this invoice only, to pay by {ways}.",
      againNotePay:
        "Each address gets a link of its own. The email’s View and pay invoice button opens this invoice only, to pay by {ways}.",
      // When another invoice took the number, or the count was raised, while the window was open: "While this window
      // was open, the next number moved on to INV-2026-0143. Where the email said INV-2026-0142, it now says
      // INV-2026-0143: check it, then send."
      renumbered:
        "While this window was open, the next number moved on to {now}. Where the email said {was}, it now says {now}: check it, then send.",
      cancel: "Cancel",
      send: "Send invoice",
      // After it is sent: "Sent INV-2026-0142 to billing@kestrel.example."
      sent: "Sent {number} to {to}.",
      // Send later, and its menu: tomorrow morning and Monday morning, each at eight where the business is, under it the
      // day and time it is ("Wed, Dec 9, 8:00 AM"); and a day and a time chosen in the window.
      later: "Send later",
      tomorrow: "Tomorrow morning",
      monday: "Monday morning",
      choose: "Choose a day and time…",
      day: "Day",
      time: "Time",
      // Under the day and the time chosen: "Eastern time, where the business is."
      zoneHelp: "{zone} time, where the business is.",
      zoneHelpOther: "In the {zone} time zone, where the business is.",
      sendNow: "Send it now instead",
      schedule: "Schedule",
      // A draft sent later takes the next number when it goes, which may not be the one it would take now.
      laterNote:
        "It takes the next number when it goes: {number}, unless another invoice is sent first. The email names the number it takes.",
      // Opened on a draft scheduled already: "Scheduled to be sent Wed, Dec 9, 8:00 AM. …"
      scheduledNote:
        "Scheduled to be sent {when}. Sending it now gives it the number {number} and calls off the send; Send later chooses another time.",
      // Once scheduled: "Scheduled to be sent Wed, Dec 9, 8:00 AM, to billing@kestrel.example."
      scheduled: "Scheduled to be sent {when}, to {to}.",
    },
    // An invoice sent, on its own page.
    view: {
      // Under the number: "Kestrel Law · Website redesign", the customer a link to them.
      sub: "{customer} · {title}",
      subUntitled: "{customer}",
      send: "Send",
      pdf: "PDF",
      // The invoice in the customer's portal, as their contact sees it.
      viewAs: "View as customer",
      more: "More",
      void: "Void invoice",
      // Over a void invoice: "Void. Billed twice. The number INV-2026-0142 stays used, …"
      voidWord: "Void.",
      voidAlert: "{void} {why} The number {number} stays used, and the customer’s link shows the invoice as void.",
      balanceDue: "Balance due",
      nothingOwed: "Nothing owed",
      // Under the figure: "Due Dec 23 · in 15 days", "Due Nov 3 · 35 days late", "Voided Dec 9 by Sam Ortiz".
      dueLine: "Due {date} · {when}",
      lateLine: "Due {date} · {n} days late | Due {date} · {n} day late | Due {date} · {n} days late",
      voidedLine: "Voided {date} by {who}",
      theLink: "The customer’s link",
      copy: "Copy link",
      copied: "Copied",
      linkAbout: "Opens this invoice only, without signing in. Safe to forward.",
      // As drawn, while it can be paid online.
      linkAboutPay: "Opens this invoice only, to view, download and pay. Safe to forward.",
      // When every link to it has run out: links last as long as Settings › Customer portal says, "90 days".
      noLink: "Its links work for {length}, and every one has run out.",
      // When no link to it was ever made, as for one imported, which was sent before BillCycle had it.
      neverLinked: "No link to it has been made yet.",
      makeLink: "Make a new link",
      linkMade: "A new link is ready to copy.",
      history: "History",
      // Sends the reminder that fits the day now, to each address the invoice goes to: "Sent a reminder for
      // INV-2026-0142 to billing@kestrel.example."
      remind: "Send a reminder",
      reminded: "Sent a reminder for {number} to {to}.",
      // Paid in full: the box's figure is what it came to, and under it when and how: "Paid Dec 6 by Check 3134", or
      // by how many payments.
      paidInFull: "Paid in full",
      paidLine: "Paid {date} by {how}",
      paidLineSeveral: "Paid {date}, by {n} payments",
      // Paid by the customer's account credit alone: "Paid Dec 9 from account credit".
      paidLineCredit: "Paid {date} from account credit",
      // Paid by autopay: "Paid Dec 1 by autopay".
      paidLineAutopay: "Paid {date} by autopay",
      // Over an invoice paid in full: "Paid by Check 3134 on December 6, 2026: $2,337.30, recorded by Sam Ortiz."; or,
      // paid online, "Paid online on December 11, 2026: $950.00 and a $28.50 card fee, to Visa ••4242.", the fee said
      // only when the payment paid this invoice alone.
      paidAlert: "{paid} on {date}: {amount}, recorded by {who}.",
      paidBy: "Paid by {how}",
      paidOnline: "Paid online",
      // Over one paid by a charge to the customer's saved card: "Charged by Sam Ortiz on December 12, 2026: $2,337.30
      // and a $70.12 card fee, to Visa ••4242."
      chargedBy: "Charged by {who}",
      paidAlertOnline: "{paid} on {date}: {amount}, to {card}.",
      paidAlertOnlineFee: "{paid} on {date}: {amount} and a {fee} card fee, to {card}.",
      paidAlertSeveral: "{paid} on {date}, by {n} payments.",
      // Over one the customer's account credit paid: "Paid from account credit on December 9, 2026: $120.00, applied by
      // Sam Ortiz."
      paidFromCredit: "Paid from account credit",
      paidAlertCredit: "{paid} on {date}: {amount}, applied by {who}.",
      // Over one autopay charged: "Paid by autopay on December 1, 2026: $950.00 and a $28.50 card fee, to Visa ••4242.
      // The receipt went to office@harborpine.example."
      paidByAutopay: "Paid by autopay",
      paidAlertAutopay: "{paid} on {date}: {amount}, to {card}. The receipt went to {to}.",
      paidAlertAutopayFee: "{paid} on {date}: {amount} and a {fee} card fee, to {card}. The receipt went to {to}.",
      // One autopay charged to a PayPal account: "Paid by autopay on January 1, 2027: $950.00 and a $33.25 PayPal fee,
      // with PayPal. The receipt went to stay{'@'}blueheroninn.example."
      paidAlertAutopayPayPal: "{paid} on {date}: {amount}, with PayPal. The receipt went to {to}.",
      paidAlertAutopayPayPalFee:
        "{paid} on {date}: {amount} and a {fee} PayPal fee, with PayPal. The receipt went to {to}.",
      // Over one the customer paid with PayPal: "Paid online with PayPal on December 3, 2026: $600.00 and a $21.00
      // PayPal fee."
      paidOnlineWithPayPal: "Paid online with PayPal",
      paidAlertPayPal: "{paid} on {date}: {amount}.",
      paidAlertPayPalFee: "{paid} on {date}: {amount} and a {fee} PayPal fee.",
      // The customer's account credit, on its own card while the invoice is owed: how much, and the payments and credit
      // notes it came from ("From PAY-2026-0012."), a credit note alone with why it was given ("From CN-2026-0007:
      // Community website down Nov 12–14."), with Apply for a role that may record payments.
      credit: "Credit",
      accountCredit: "Account credit",
      creditFrom: "From {from}.",
      creditFromNote: "From {number}: {reason}.",
      applyCredit: "Apply to this invoice",
      paidWord: "Paid in full",
      // Paid in full, the receipt of the payment that paid the last of it.
      downloadReceipt: "Download receipt",
      refund: "Refund",
      record: "Record a payment",
      // Under Record a payment, for a role that may charge them: the customer's one saved card, bank account or PayPal
      // account by its name, "Charge Visa ••4242", "Charge PayPal"; or, with several, the kinds there are.
      chargeWith: "Charge {method}",
      chargeSaved: {
        card: "Charge a saved card",
        bank_account: "Charge a saved bank account",
        paypal: "Charge a saved PayPal account",
        both: "Charge a saved card or bank account",
        cardPayPal: "Charge a saved card or PayPal account",
        bankPayPal: "Charge a saved bank account or PayPal account",
        all: "Charge a saved card, bank account or PayPal account",
      },
      // The payments towards it, each with what went to it, the day it came in, how and who recorded it, or that it was
      // paid online: "Dec 11, 2026 · Visa ••4242 · paid online", under "$950.00 + $28.50 card fee" when it paid this
      // invoice alone.
      payments: "Payments",
      noPayments: "No payments yet.",
      noPaymentsRecord: "No payments yet. {record}, or send a reminder.",
      // With a saved card or bank account to charge: "No payments yet. Record one, or charge the saved card."
      noPaymentsCharge: "No payments yet. {record}, or {charge}.",
      recordOne: "Record one",
      chargeOne: {
        card: "charge the saved card",
        bank_account: "charge the saved bank account",
        paypal: "charge the saved PayPal account",
      },
      chargeSome: {
        card: "charge a saved card",
        bank_account: "charge a saved bank account",
        paypal: "charge a saved PayPal account",
        both: "charge a saved card or bank account",
        cardPayPal: "charge a saved card or PayPal account",
        bankPayPal: "charge a saved bank account or PayPal account",
        all: "charge a saved card, bank account or PayPal account",
      },
      paymentLine: "{date} · {how} · recorded by {who}",
      paymentLineOnline: "{date} · {how} · paid online",
      paymentLineCharged: "{date} · {how} · charged by {who}",
      paymentLineAutopay: "{date} · {how} · autopay",
      // What of a payment's account credit paid it, on the day it was applied: "Dec 9, 2026 · Account credit from
      // PAY-2026-0012 · applied by Sam Ortiz".
      paymentLineCredit: "{date} · Account credit from {payment} · applied by {who}",
      // Beside what a payment paid, small, the card fee on top: "+ $28.50 card fee"; or PayPal's, for one paid with
      // PayPal: "+ $21.00 PayPal fee".
      plusFee: "+ {fee} card fee",
      plusPayPalFee: "+ {fee} PayPal fee",
    },
    // What happened to an invoice, as its History card says it, the latest first.
    history: {
      draft_made: "Created by {who}",
      // One made from a project's time, and one of a fixed price's milestone: "Created by Alex Rivera from project
      // time", "Created by BillCycle for the milestone Design".
      fromTime: "Created by {who} from project time",
      fromMilestone: "Created by {who} for the milestone {milestone}",
      // One a subscription's run made, by the subscription's name: "Issued by its subscription, Managed IT & website
      // care".
      issuedByRun: "Issued by its subscription, {name}",
      sent: "Sent to {to}",
      sent_again: "Sent again to {to}",
      viewed: "Viewed by {who}",
      voided: "Voided by {who}: {why}",
      link_renewed: "Fresh link sent to {email}",
      // A reminder sent, by how long until the invoice was due, or how long since: "Reminder sent: 3 days overdue".
      // Only one sent by hand falls on the due date itself, and says who sent it: "Reminder sent by Sam Ortiz: due
      // today".
      remindedBefore: "Reminder sent: due today | Reminder sent: due tomorrow | Reminder sent: due in {n} days",
      remindedAfter: "Reminder sent: {n} days overdue | Reminder sent: 1 day overdue | Reminder sent: {n} days overdue",
      remindedBeforeBy:
        "Reminder sent by {who}: due today | Reminder sent by {who}: due tomorrow | Reminder sent by {who}: due in {n} days",
      remindedAfterBy:
        "Reminder sent by {who}: {n} days overdue | Reminder sent by {who}: 1 day overdue | Reminder sent by {who}: {n} days overdue",
      // Whom it went to, by the first address: "billing@kestrel.example and 1 other".
      toMore: "{first} and {n} others | {first} and {n} other | {first} and {n} others",
      // A payment towards it, by what went to it and how it came: "Paid $950.00 by Check 3134", which a bank payment
      // says once it clears; a bank payment towards it that has started, which pays nothing until it clears:
      // "Payment started $950.00 by Ledyard Bank ••3307"; and one the bank returned, which paid nothing: "Payment of
      // $950.00 by Ledyard Bank ••3307 returned".
      payment: "Paid {amount} by {how}",
      bankStarted: "Payment started {amount} by {how}",
      // One staff charged to the customer's saved card or bank account: "Paid $2,337.30 by Visa ••4242, charged by Sam
      // Ortiz".
      charged: "Paid {amount} by {how}, charged by {who}",
      bankStartedCharged: "Payment started {amount} by {how}, charged by {who}",
      bankReturned: "Payment of {amount} by {how} returned",
      // Money given back from a payment, by what came off it: "Refunded $50.00 of PAY-2026-0414"; and the same of an
      // invoice autopay was still to charge, which it then no longer does.
      refund: "Refunded {amount} of {payment}",
      refundStopsAutopay: "Refunded {amount} of {payment}, so autopay no longer charges the invoice",
      // The money a payment's lost dispute took back off it, which the card holder's bank decided: "Dispute lost:
      // $950.00 of PAY-2026-0415 went back"; and such a dispute decided for the business after all, the money back
      // on the invoice: "PAY-2026-0415's lost dispute was reversed, and $950.00 paid it again".
      refundDisputeLost: "Dispute lost: {amount} of {payment} went back",
      refundDisputeLostStopsAutopay:
        "Dispute lost: {amount} of {payment} went back, so autopay no longer charges the invoice",
      disputeReversed: "{payment}'s lost dispute was reversed, and {amount} paid it again",
      // The customer's account credit applied to it, by what it paid: "Paid $120.00 from account credit, applied by
      // Sam Ortiz", or, as the invoice was sent, "Paid $120.00 from account credit as it was sent".
      creditApplied: "Paid {amount} from account credit, applied by {who}",
      creditAtSend: "Paid {amount} from account credit as it was sent",
      // A late fee added, by the fee before any tax on it and the rule it was worked out by: "Late fee of $25.00 added
      // (1.5%, at least $25.00)", the percent alone when the rule had no smallest fee, and a fixed fee as itself; and
      // one staff removed: "Late fee of $25.00 removed by Sam Ortiz".
      lateFeeAdded: "Late fee of {amount} added ({rule})",
      lateFeeAddedFixed: "Late fee of {amount} added",
      lateFeeRule: "{percent}, at least {least}",
      lateFeeRemoved: "Late fee of {amount} removed by {who}",
      // What autopay did: a payment it made, "Paid $950.00 by Visa ••4242 (autopay)", or a bank payment it started,
      // with who tried it now when staff did; each try the bank declined, in the bank's words: "Autopay tried Mastercard
      // ••5100: declined. Your card has insufficient funds."; giving up after the last try, by what became of the
      // invoice; and staff asking the customer for a new card: "Sam Ortiz asked accounts@atlasfab.example for a new card".
      autopay: {
        paid: "Paid {amount} by {how} (autopay)",
        paidNow: "Paid {amount} by {how} (autopay), tried now by {who}",
        started: "Payment started {amount} by {how} (autopay)",
        startedNow: "Payment started {amount} by {how} (autopay), tried now by {who}",
        declined: "Autopay tried {how}: declined. {reason}",
        declinedBare: "Autopay tried {how}: declined",
        gaveUpKept: "Autopay stopped after its last try was declined: the invoice stays due",
        gaveUpUncollectible: "Autopay stopped after its last try was declined: the invoice is marked uncollectible",
        asked: "{who} asked {to} for a new card",
        askedBank: "{who} asked {to} for another bank account",
        askedPayPal: "{who} asked {to} to update PayPal",
        // After the bank wanted the customer to approve the payment: "Sam Ortiz asked dana@harborpine.example to pay it
        // from its link".
        askedToPay: "{who} asked {to} to pay it from its link",
      },
    },
    // Sent by BillCycle at the time somebody scheduled it for: "Sent to billing@kestrel.example, as Sam Ortiz scheduled it".
    sentAsScheduled: "Sent to {to}, as {name} scheduled it",
    // Voiding, in its window.
    voiding: {
      title: "Void {number}?",
      body: "The invoice stops being owed and the customer’s link shows it as void. The number stays used, so the year’s numbers keep no gaps. This cannot be undone: to bill again, make a new invoice.",
      why: "Why",
      whyPlaceholder: "Billed to the wrong customer",
      confirm: "Type {number} to confirm",
      cancel: "Cancel",
      void: "Void invoice",
      voided: "{number} is void.",
    },
    // The notice over an owed invoice whose money went back while autopay was still to charge it, which it then no
    // longer does: "Autopay no longer charges this invoice: $50.00 of PAY-2026-0414 went back in a refund. It stays due
    // for Atlas Fabrication to pay from its link, or for staff to charge."
    wentBack: {
      lead: "Autopay no longer charges this invoice",
      refund: "{amount} of {payment} went back in a refund.",
      disputeLost: "{amount} of {payment} went back as its dispute was lost.",
      rest: "It stays due for {customer} to pay from its link, or for staff to charge.",
    },
    // A late fee on an invoice's page. Over an overdue one with a fee standing: "22 days overdue. A late fee of $25.00
    // was added on Nov 28. Reminders went out 3, 7 and 14 days after the due date." Several: "2 late fees, $50.00 in
    // all, were added, the latest on Dec 28." Remove the fee removes the latest, once its window has asked.
    lateFee: {
      late: "{n} days overdue. | 1 day overdue. | {n} days overdue.",
      one: "A late fee of {fee} was added on {day}.",
      several: "{n} late fees, {fees} in all, were added, the latest on {day}.",
      reminder:
        "A reminder went out {n} days after the due date. | A reminder went out 1 day after the due date. | A reminder went out {n} days after the due date.",
      reminders: "Reminders went out {list} days after the due date.",
      remove: "Remove the fee",
      removeTitle: "Remove the late fee?",
      // "The late fee of $25.00 added on Nov 28 comes off INV-2026-0358, which then owes $1,450.00. Nobody is emailed."
      removeBody:
        "The late fee of {fee} added on {day} comes off {number}, which then owes {balance}. Nobody is emailed.",
      cancel: "Cancel",
      removed: "Removed the late fee of {fee} from {number}.",
    },
    // The sheet: an invoice as the customer reads it, in their language.
    sheet: {
      word: "Invoice",
      // What heads one that charges tax, where Settings › Taxes asks for it.
      taxWord: "Tax invoice",
      number: "Invoice",
      date: "Date",
      due: "Due",
      terms: "Terms",
      billTo: "Bill to",
      for: "For",
      taxId: "Tax ID {id}",
      // The number a tax is collected under, under the business's address: "GST number 123456789 RT0001".
      taxNumber: "{name} number {number}",
      // The note a document has that leaves a tax to its customer, whose first two words the law asks for.
      reverse: "Reverse charge",
      reverseNote: "The customer accounts for the {tax}, so none is charged.",
      description: "Description",
      qty: "Qty",
      rate: "Rate",
      tax: "Tax",
      amount: "Amount",
      subtotal: "Subtotal",
      // A tax on what it is charged on: "Vermont sales tax 6% on $1,116.00".
      taxOn: "{tax} on {base}",
      // The deposit the rest of a quote takes off, after the taxes, by the deposit invoice's number, as the PDF prints
      // it: "Deposit, INV-2026-0042"; one not sent yet has no number.
      deposit: "Deposit",
      depositOn: "Deposit, {number}",
      // A late fee standing on it, between the taxes and the total, as the PDF prints it: "Late fee, added Nov 28"; and
      // under one that was taxed, the tax on it.
      lateFee: "Late fee, added {day}",
      lateFeeTax: "Tax on the late fee",
      total: "Total",
      balanceDue: "Balance due",
      // What is left of a void or a paid invoice: nothing.
      balance: "Balance",
      // What payments paid of it, under the total, and the note that takes the place of how to pay once it is paid.
      paid: "Paid",
      // What the customer's account credit paid of it, on a line of its own under what payments paid.
      credit: "Credit applied",
      paidInFull: "Paid in full on {date}. Thank you.",
      paidInFullUndated: "Paid in full. Thank you.",
      paying: "Paying",
      void: "Void",
      voidNote: "Nothing is owed on this invoice.",
      // How to pay, as the PDF says it: "Pay online at billing.fjord.example: card (a 3% processing fee is added),
      // PayPal (a 3.5% fee) or bank account (no fee). Checks to Fjord Works LLC, at the address above."
      payOnline: "Pay online at {site}: {ways}.",
      byCardFee: "card (a {fee} processing fee is added)",
      byPayPalFee: "PayPal (a {fee} fee)",
      byBankNoFee: "bank account (no fee)",
      way: {
        card: "card",
        paypal: "PayPal",
        bank_account: "bank account",
      },
      // The last of several ways to pay: "card or bank account".
      or: "{first} or {last}",
      byCheck: "Checks to {name}, at the address above.",
      // Before the business has a name, checks go to the address alone.
      byCheckNoName: "Checks to the address above.",
      questions: "Questions",
      // The foot of each page: "Fjord Works · Invoice INV-2026-0142 · Page 1 of 1".
      foot: "{seller} · Invoice {number} · Page {page} of {pages}",
      footNoNumber: "{seller} · Invoice · Page {page} of {pages}",
      // The same two before the business has a name: "Invoice INV-2026-0142 · Page 1 of 1".
      footNoName: "Invoice {number} · Page {page} of {pages}",
      footNoNumberNoName: "Invoice · Page {page} of {pages}",
    },
  },

  // ---- autopay's tries
  // What staff's pages say of an invoice autopay is retrying: the subscriptions list and a subscription's page, the
  // invoice's page and its Autopay card, Home, and Payments' Failed tab with a failed try's page.
  autopayTries: {
    retrying: "Retrying",
    // How many times the bank declined: "declined twice".
    once: "once",
    twice: "twice",
    times: "{n} times",
    // The notices' first words: on the subscriptions list, on a subscription's page, and on the invoice's.
    whose: "{customer}'s {issued} invoice was declined {times}",
    the: "The {issued} invoice was declined {times}",
    invoice: "Autopay was declined {times}",
    // What the customer is asked to update, inside a sentence, as the emails that say autopay failed name it: the card,
    // the bank account, or a PayPal account by its address, "PayPal (stay@blueheroninn.example)", or "PayPal" when
    // PayPal did not say it.
    theCard: "the card",
    theBank: "the bank account",
    payPalAt: "PayPal ({email})",
    payPal: "PayPal",
    // What comes next, as the list's notice says it, with the try after next when there is one, and whether the
    // customer's contact was asked to update the card: "… Dana has been asked to update the card."
    again: "BillCycle tries again on {next}.",
    againThen: "BillCycle tries again on {next}, then on {then}.",
    againAsked: "BillCycle tries again on {next}; {contact} has been asked to update {what}.",
    againThenAsked: "BillCycle tries again on {next}, then on {then}; {contact} has been asked to update {what}.",
    // A subscription's page.
    nextIs: "The next try is {next}.",
    nextIsAsked: "The next try is {next}, and {contact} has been asked to update {what}.",
    // The invoice's page.
    againEmailed: "BillCycle tries again on {next}, and emailed {contact} to update {what}.",
    noneLeft: "There is no try left to make.",
    // A try the bank, or PayPal, declined as it wants the customer to approve the payment, which nobody is there to do
    // when autopay charges: said in BillCycle's words, as the payment provider words that one for its developers, and
    // autopay tries the invoice no more. "Autopay was declined once: The bank wants the customer to approve this payment
    // themselves. Autopay can't, so it doesn't try again: the invoice stays due, and Dana Whitlock was emailed its link
    // to pay it."
    approve: "The bank wants the customer to approve this payment themselves.",
    approvePayPal: "PayPal wants the customer to approve this payment themselves.",
    approveKept: "Autopay can't, so it doesn't try again: the invoice stays due for {contact} to pay.",
    approveKeptEmailed:
      "Autopay can't, so it doesn't try again: the invoice stays due, and {contact} was emailed its link to pay it.",
    // Once the last try was declined, as the invoice's page says it: "Autopay was declined 4 times: Your card has
    // insufficient funds. That was the last try, so the invoice stays due, and autopay is paused for Atlas Fabrication
    // until they update the card."
    gaveUpKept: "That was the last try, so the invoice stays due.",
    gaveUpUncollectible: "That was the last try, so the invoice is marked uncollectible.",
    gaveUpKeptPaused:
      "That was the last try, so the invoice stays due, and autopay is paused for {customer} until they update {what}.",
    gaveUpUncollectiblePaused:
      "That was the last try, so the invoice is marked uncollectible, and autopay is paused for {customer} until they update {what}.",
    // A PayPal account's last try, as PayPal's emails say what starts autopay again.
    gaveUpKeptPausedPayPal:
      "That was the last try, so the invoice stays due, and autopay is paused for {customer} until they choose another method for it.",
    gaveUpUncollectiblePausedPayPal:
      "That was the last try, so the invoice is marked uncollectible, and autopay is paused for {customer} until they choose another method for it.",
    // The tries card: its title on the invoice's page and on a subscription's, the card or bank account autopay charges
    // ("Mastercard ••5100 · expires 01/27"), and its timeline, the next try first.
    title: "Autopay",
    triesFor: "Tries for {invoice}",
    methodLine: "{method} · expires {date}",
    next: "Try {n} of {of}, on its own",
    tried: "Try {n} of {of}: {result}",
    declined: "declined. {reason}",
    declinedBare: "declined",
    paid: "went through",
    working: "under way",
    triedBy: "{result} Tried now by {who}.",
    // The same, after words that end no sentence of their own: "went through. Tried now by Sam Ortiz."
    triedByBare: "{result}. Tried now by {who}.",
    thenLast: "Then on {then}, the last try.",
    // A subscription's page, while more tries come after the one after the next: "Then on Dec 15, and 2 more after it."
    thenMore:
      "Then on {then}, and {n} more after it. | Then on {then}, and one more after it. | Then on {then}, and {n} more after it.",
    // What comes after the last, as a subscription's page says it.
    afterThatKept: "After that the invoice stays due and autopay is paused until {what} is updated.",
    afterThatUncollectible:
      "After that the invoice is marked uncollectible and autopay is paused until {what} is updated.",
    afterThatKeptPayPal:
      "After that the invoice stays due and autopay is paused until another method is chosen for it.",
    afterThatUncollectiblePayPal:
      "After that the invoice is marked uncollectible and autopay is paused until another method is chosen for it.",
    // Autopay turned off or paused before its next try, which leaves the invoice to be paid by hand.
    stoppedNote: "Autopay stopped before its next try, so the invoice is paid by hand.",
    afterKept:
      "After the {nth} try fails, the invoice stays due and autopay is paused for {customer} until they update {what}.",
    afterUncollectible:
      "After the {nth} try fails, the invoice is marked uncollectible and autopay is paused for {customer} until they update {what}.",
    afterKeptPayPal:
      "After the {nth} try fails, the invoice stays due and autopay is paused for {customer} until they choose another method for it.",
    afterUncollectiblePayPal:
      "After the {nth} try fails, the invoice is marked uncollectible and autopay is paused for {customer} until they choose another method for it.",
    // A try's place among them, in words while there are few, as the drawing has it: "the third of 4", "After the
    // fourth try fails". Past these, it is numbered as a day of the month is: "the 11th".
    nth: {
      n1: "first",
      n2: "second",
      n3: "third",
      n4: "fourth",
      n5: "fifth",
      n6: "sixth",
      n7: "seventh",
      n8: "eighth",
      n9: "ninth",
      n10: "tenth",
    },
    changeThis: "Change this",
    tryNow: "Try now",
    // Asking for another, by what autopay could not charge, and its toast: "Stay at Blue Heron was emailed to update
    // PayPal (stay@blueheroninn.example)."
    askForCard: "Ask for a new card",
    askForBank: "Ask for another bank account",
    askForPayPal: "Ask to update PayPal",
    askedToast: "{contact} was emailed for a new card.",
    askedToastBank: "{contact} was emailed for another bank account.",
    askedToastPayPal: "{contact} was emailed to update {what}.",
    // After the bank, or PayPal, wanted the customer to approve the payment, the card is fine, and autopay tries the
    // invoice no more: they are asked to pay it from its link, approving the payment there.
    askToPay: "Ask to pay this invoice",
    askedToastToPay: "{contact} was emailed the invoice's link to pay it.",
    // Try now, with the payment provider still at it.
    workingToast: "Autopay's try is still going through. The invoice shows the payment once it does.",
    open: "Open",
    nextTry: "Next try {day}",
    retryingNext: "Retrying, next {day}",
  },

  // ---- subscriptions
  // A subscription makes an invoice again and again on a schedule, from the same lines, for one customer.
  subscriptions: {
    title: "Subscriptions",
    new: "New subscription",
    newTitle: "New subscription",
    // The line under the title: monthly recurring, each currency apart, how many are active, in any currency, and how
    // many of those autopay charges.
    sub: "{amount} a month from {n} active · {m} charged by autopay",
    tabs: "Subscriptions by status",
    all: "All",
    // Cancelled is one its customer cancelled in the portal, which runs to the end of the period already invoiced.
    statuses: {
      active: "Active",
      scheduled: "Scheduled",
      paused: "Paused",
      cancelled: "Cancelled",
      ended: "Ended",
    },
    // The figures over the list, whatever its filters: monthly recurring, from how many active, and the next day any
    // subscription runs, with how many invoices it makes and what they bill before tax. While any its customers
    // cancelled are yet to end, the first tile says how many and the first day one ends: "12 active · 1 cancelled,
    // ending Dec 31".
    monthly: "Monthly recurring",
    monthlySub: "{n} active",
    monthlySubCancelled: "{n} active · {m} cancelled, ending {day}",
    // "Collected by autopay :: $950.00 :: 48% of the money · 3 of the 7".
    collected: "Collected by autopay",
    collectedSub: "{share} of the money · {n} of the {of}",
    nextRun: "Next run",
    nextRunSub: "{n} invoices · {amounts} | {n} invoice · {amounts} | {n} invoices · {amounts}",
    noNextRun: "None to come",
    find: "Find a customer or a service",
    sort: "Sort",
    sorts: {
      next: "Next run first",
      largest: "Largest first",
      customer: "Customer A to Z",
    },
    // The Autopay filter: every one, those autopay charges, or those emailed to pay.
    autopayFilter: "Autopay",
    autopayings: {
      all: "Charged or emailed",
      charged: "Charged by autopay",
      emailed: "Emailed to pay",
    },
    // The list's columns, and what a row says under them. On a phone the customer's line names what it bills and when
    // it runs next.
    customer: "Customer",
    bills: "Bills",
    amount: "Amount",
    nextRunColumn: "Next run",
    // The Autopay column: the card or bank account autopay charges, Paused while it waits for another, or how each
    // invoice is paid instead.
    autopay: "Autopay",
    autopayPaused: "Paused",
    emailedToPay: "Emailed to pay",
    status: "Status",
    nextOn: "{name} · next {day}",
    whenResumes: "when it resumes",
    nothing: "—",
    // A cancelled one's row: the day it ends on a phone's customer line and under No more runs, and under its status who
    // cancelled it and when: "By the customer, Dec 5".
    endsOn: "{name} · ends {day}",
    noMoreRuns: "No more runs",
    itEnds: "It ends {day}",
    byCustomer: "By the customer, {day}",
    // The Cancelled tab's notice, in place of the figures. Of the one cancelled, as drawn: "Wildflower Florist cancelled
    // their subscription in the portal on Dec 5. It runs to December 31, 2026, the end of the month already invoiced,
    // then ends: no more invoices. December's invoice, INV-2026-0398, $240.00, is still to pay." Of more, how many, and
    // the first day one ends.
    cancelledOneHead: "{customer} cancelled their subscription",
    cancelledOne:
      "in the portal on {day}. It runs to {ends}, the end of the {period} already invoiced, then ends: no more invoices.",
    cancelledOneOwed: "{what}, {number}, {amount}, is still to pay.",
    cancelledOneOwedNumber: "{number}, {amount}, is still to pay.",
    cancelledManyHead:
      "{n} subscriptions are cancelled. | {n} subscription is cancelled. | {n} subscriptions are cancelled.",
    cancelledMany:
      "Their customers cancelled them in the portal. Each runs to the end of the period already invoiced, then ends, the first on {ends}. | Its customer cancelled it in the portal. It runs to the end of the period already invoiced, then ends on {ends}. | Their customers cancelled them in the portal. Each runs to the end of the period already invoiced, then ends, the first on {ends}.",
    open: "Open",
    // What one period of a schedule is called, as a cancellation runs to the end of one; and the invoice it leaves
    // owed, by the month its run billed: "December's invoice".
    period: {
      month: "month",
      quarter: "quarter",
      year: "year",
      other: "period",
    },
    owedMonth: "{month}'s invoice",
    // What a customer can ask staff to change, as Activity and the history name it.
    changeKinds: {
      add: "Add seats or services",
      remove: "Remove seats or services",
      pause: "Pause it for a while",
      other: "Something else",
    },
    noMatch: "No subscriptions match.",
    matched: "{n} subscriptions with “{q}” | {n} subscription with “{q}” | {n} subscriptions with “{q}”",
    // The Failing tab and figure: the subscriptions autopay is failing for, with an invoice it is retrying. The figure
    // names whose it tries next.
    failing: "Failing",
    failingSub: "{customer} · next try {day}",
    failingNone: "None failing",
    // Run log opens Activity on the subscriptions' area.
    runLog: "Run log",
    none: "No subscriptions yet",
    noneMore:
      "A subscription issues an invoice on a schedule, and charges the customer's saved card, bank account or PayPal account when autopay is on for them.",
    importElsewhere: "Import from another system",
    // How often one runs: "Every month, on the 1st", "Every quarter, on the 15th", "Every 2 weeks". The day of the
    // month is said for a schedule in months or years.
    every: {
      days: "Every {n} days | Every day | Every {n} days",
      weeks: "Every {n} weeks | Every week | Every {n} weeks",
      months: "Every {n} months | Every month | Every {n} months",
      quarter: "Every quarter",
      years: "Every {n} years | Every year | Every {n} years",
    },
    // How often one runs after its amount, as the portal says it: "$950.00 every month, on the 1st".
    everyAfter: {
      days: "every {n} days | every day | every {n} days",
      weeks: "every {n} weeks | every week | every {n} weeks",
      months: "every {n} months | every month | every {n} months",
      quarter: "every quarter",
      years: "every {n} years | every year | every {n} years",
    },
    onThe: "{every}, on the {day}",
    // What an amount is billed for, after it: "$950.00 a month".
    per: {
      days: "every {n} days | a day | every {n} days",
      weeks: "every {n} weeks | a week | every {n} weeks",
      months: "every {n} months | a month | every {n} months",
      quarter: "a quarter",
      years: "every {n} years | a year | every {n} years",
    },
    // A day of the month, by the kind of ordinal the language gives the number: "1st", "2nd", "3rd", "4th".
    ordinal: {
      zero: "{n}th",
      one: "{n}st",
      two: "{n}nd",
      few: "{n}rd",
      many: "{n}th",
      other: "{n}th",
    },
    // How often one runs, as the Details card says it: "Month, on the 1st".
    detailsEvery: {
      month: "Month",
      quarter: "Quarter",
      year: "Year",
    },
    // The editor, for a new subscription or one being changed.
    editor: {
      newSub: "It issues an invoice on a schedule, and charges it when autopay is on for the customer.",
      // The bar's last crumb for a new one, after Subscriptions.
      newCrumb: "New",
      // "Harbor & Pine Dental · $950.00 a month", the customer a link to their page.
      editSub: "{customer} · {amount}",
      cancel: "Cancel",
      saveNew: "Save and schedule",
      saveChanges: "Save changes",
      saved: "Subscription saved",
      made: "Subscription scheduled",
      ended: "This subscription has ended, and is kept as it ended.",
      customerCard: "Customer",
      customer: "Customer",
      chooseCustomer: "Choose a customer",
      sameCustomer: "It bills the same customer for good once it has made an invoice.",
      name: "Name",
      namePlaceholder: "What it bills for, such as Website care",
      nameHelp: "Shown on each invoice and in the portal.",
      lines: "What each invoice bills",
      // {month} and {year} are given as themselves, as staff type them: "…filled in on each run, as December 2026."
      linesSub: "{month} and {year} are filled in on each run, as {example}.",
      eachInvoice: "Each invoice",
      schedule: "Schedule",
      every: "Every",
      howMany: "How many",
      unit: "Unit",
      units: {
        days: "days",
        weeks: "weeks",
        months: "months",
        years: "years",
      },
      onDay: "on day",
      dayOfMonth: "Day of the month",
      starts: "Starts",
      started: "Started",
      // Under the day it started: how many invoices it issued this year.
      startedHelp: "No invoices this year | {n} invoice this year | {n} invoices this year",
      terms: "Payment terms",
      ends: "Ends",
      endsNever: "Never; it runs until it is ended",
      endsOn: "On",
      endDate: "End date",
      endsAfter: "After",
      runs: "Number of invoices",
      invoices: "invoices",
      sending: "Sending and charging",
      sendItself: "Send by itself",
      sendHelp: "Issued and emailed on the day. Off: made as a draft, for you to check and send.",
      sendHelpTo: "Issued and emailed to {to} on the day. Off: made as a draft, for you to check and send.",
      recipients: "its {n} recipients | its {n} recipient | its {n} recipients",
      chargeItself: "Charge by itself",
      // "Charge by itself, to Visa ••4242", for a customer whose autopay is on; under it, the day it charges each
      // invoice and who turned autopay on: "Charged on the issue date, the customer's choice. Dana Whitlock turned on
      // autopay in the portal."
      chargeTo: "Charge by itself, to {method}",
      chargeHelp: "Charged {day}. {contact} turned on autopay in the portal.",
      chargeHelpCode: "Charged {day}. {contact} turned on autopay with a support code.",
      // After who turned autopay on, the days after the first try that a declined charge is tried again, as Settings ›
      // Autopay & retries sets them: "A declined charge is tried again 3, 7 and 14 days later."; or that it is not.
      retried: "A declined charge is tried again {days} later.",
      retryDays: "{list} days | {list} day | {list} days",
      notRetried: "A declined charge is not tried again.",
      chargePaused: "Autopay is paused: it waits for {who} to choose another card or bank account in the portal.",
      chargePausedPayPal:
        "Autopay is paused: it waits for {who} to choose another card, bank account or PayPal account in the portal.",
      // While the one it charged is saved still, but autopay is kept from it.
      chargePausedLeftOut: "Autopay is paused: it waits for {who} to choose another method in the portal.",
      chargeFirst: "Choose a customer first. It can be on only when autopay is on for the customer.",
      chargeOff: "Autopay is off for {name}. {who} can turn it on in the portal. It would charge {day}.",
      // While Settings let staff turn autopay on with a support code, which opens the customer's Payment methods.
      chargeOffCode:
        "Autopay is off for {name}. {who} can turn it on in the portal, or, when they ask you to, you can turn it on with a support code they read back. It would charge {day}.",
      turnOnCode: "Turn on with a support code",
      // Emails the customer's contact a link that signs them in and opens this subscription, where they turn autopay
      // on themselves; then the address it went to.
      sendLink: "Send them the link",
      linkSent: "A link to turn on autopay is on its way to {to}.",
      // Its own note to the customer, printed on each invoice it makes above the note every invoice has.
      notes: "Notes",
      note: "Note to the customer",
      optional: "(optional)",
      notePlaceholder: "Printed under the lines of each invoice",
      nextThree: "The next three",
      nextThreeSub: "Worked out from the schedule as set",
      nextWaits: "Its runs are worked out once it has a start and a schedule.",
      noRuns: "It ends before it runs again.",
      issuedAndEmailed: "Issued and emailed",
      emailedTo: "Emailed to {who}, due {date}",
      chargedTo: "Charged to {method}",
      madeAsDraft: "Made as a draft, due {date}",
      madeAsDraftNoCustomer: "Made as a draft, for you to check and send",
      makes: "What it makes",
      makesEmailed:
        "Each run issues an invoice with these lines, numbered in the year’s sequence, and emails it with a link that opens that invoice only.",
      makesDraft:
        "Each run makes a draft invoice with these lines, for you to check and send. It is numbered in the year’s sequence when it is sent.",
      changes: "When changes apply",
      changesFrom: "Changes apply from the next run, {date}. Invoices already issued stay as they are.",
      // Who is emailed the new amount, by the name of the customer's contact, or the customer's.
      changesEmailed: "{who} is emailed when the amount changes.",
    },
    // A subscription's page.
    view: {
      // "Harbor & Pine Dental · $950.00 a month · emailed to pay", the customer a link to their page.
      sub: "{customer} · {amount} · {how}",
      emailedToPay: "emailed to pay",
      madeAsDraft: "made as a draft",
      // One that charges itself: "Harbor & Pine Dental · $950.00 a month · autopay, Visa ••4242".
      autopayWith: "autopay, {method}",
      edit: "Edit",
      startsHead: "Starts {date}.",
      // One a quote's approval made: "Made when Hannah Lee approved QUO-2026-0091 on Dec 3."
      madeWhen: "Made when {by} approved {number} on {day}.",
      // Emailed while the customer's autopay is off, as drawn; while it is on, this subscription does not charge
      // itself, or autopay waits for another method.
      startsAutopayOff: "Autopay is off, so the first invoice is emailed to pay.",
      startsEmailed: "Its first invoice is emailed to pay.",
      startsDraft: "Its first invoice is made as a draft, for you to check and send.",
      startsCharged: "Its first invoice is charged to {method} {day}.",
      next: "What happens next",
      firstRun: "First run",
      nextRun: "Next run",
      whenResumes: "When it resumes",
      // "In 3 weeks · an invoice issued and emailed to ap@copperline.example to pay".
      howEmailed: "{when} · an invoice issued and emailed to {to} to pay",
      howDraft: "{when} · an invoice made as a draft, for you to check and send",
      // "In 3 weeks · an invoice issued and charged to Visa ••4242 on the issue date, the customer's choice".
      howCharged: "{when} · an invoice issued and charged to {method} {day}",
      howChargedDraft: "{when} · an invoice made as a draft, for you to send, then charged to {method} {day}",
      toMore: "{first} and {n} others | {first} and {n} other | {first} and {n} others",
      amount: "Amount",
      // Under the amount of a run that bills a quote's one-time part too: "with the $600.00 setup".
      amountSetup: "with the {setup} setup",
      then: "Then {days}, {amount} each.",
      thenOne: "Then {day}, {amount}.",
      // Runs that bill apart, as a line that starts at a later run makes them: "Then Feb 1, 2027, $950.00 and Mar 1,
      // 2027, $1,340.00."
      thenApart: "Then {runs}.",
      thenRun: "{day}, {amount}",
      noMore: "No more runs",
      noMoreSub: "It makes no more invoices.",
      // One autopay paused after its last try, which has no day it runs again from.
      noRunPaused: "No run until it resumes",
      noRunPausedSub:
        "It resumes once {customer} chooses another card or bank account for autopay, or when you resume it.",
      // While the customer can save a PayPal account for autopay.
      noRunPausedSubPayPal:
        "It resumes once {customer} chooses another card, bank account or PayPal account for autopay, or when you resume it.",
      invoices: "The invoices it issued",
      // Under the title: "12 invoices this year, $11,400.00", drafts and void ones left out.
      thisYear: "{n} invoices this year, {amount} | {n} invoice this year, {amount} | {n} invoices this year, {amount}",
      // Each invoice: its number, or that it is a draft for you to send; the month it bills under it; when it was paid
      // and how, or not yet, or that autopay is retrying it ("Retrying, next Dec 9").
      draft: "Draft",
      paid: "Paid",
      notYet: "Not yet",
      paidFromCredit: "Account credit",
      paidByAutopay: "Autopay",
      // Under the six newest, when it issued more this year: "6 of 12 invoices this year · See them all".
      ofThisYear:
        "{shown} of {n} invoices this year | {shown} of {n} invoice this year | {shown} of {n} invoices this year",
      seeAll: "See them all",
      noInvoices: "No invoices yet",
      firstInvoice: "The first invoice is made on {date}: {name}, {amount}.",
      // One that bills a quote's one-time part with it: "…: Website care, $79.00, with the $600.00 setup from the quote."
      firstInvoiceSetup:
        "The first invoice is made on {date}: {name}, {amount}, with the {setup} setup from the quote.",
      // Over the page, when its next run waits rather than running on its day.
      waitsHead: "It is not running.",
      waitsArchived: "{customer} is archived, and nobody archived is billed. Bring them back to start it again.",
      waitsCurrency:
        "{customer} pays in {now} now, and it bills in {was}. Check its amounts and save it to bill in {now}.",
      waitsCurrencyChanged:
        "{customer} pays in another currency now, and it bills in {was}. Check its amounts and save it again.",
      details: "Details",
      customer: "Customer",
      bills: "Bills",
      billsValue: "{name}, {amount}",
      every: "Every",
      terms: "Terms",
      starts: "Starts",
      started: "Started",
      ends: "Ends",
      never: "Never",
      endsAfter: "After {n} invoices | After {n} invoice | After {n} invoices",
      sendsItself: "Sends itself",
      yes: "Yes",
      asDrafts: "No; each is made as a draft",
      chargesItself: "Charges itself",
      // "Yes, Visa ••4242, on the issue date, the customer's choice"; or why not.
      chargesYes: "Yes, {method}, {day}",
      chargesPaused: "Yes, once autopay has another method; it is paused",
      chargesTurnedOff: "No; turned off for this subscription",
      autopayOff: "No; autopay is off",
      // With autopay off for a customer whose newest invoice from it was paid with PayPal.
      paysWithPayPal: "No; they pay each invoice with PayPal",
      history: "History",
      // What happened to it, the latest first: "Sam Ortiz started it, $950.00 a month", the person in bold.
      historyStarted: "{who} started it, {amount}",
      // One a quote's approval made: "Made by the approval of QUO-2026-0091".
      historyMadeByQuote: "Made by the approval of {number}",
      historyChanged: "{who} changed it",
      historyChangedAmount: "{who} changed it, from {before} to {amount}",
      // A change that left it no run to come, and its last run.
      historyEnded: "{who} ended it",
      historyEndedItself: "Ended, its last invoice made",
      // Each run, by what it made: "Ran: INV-2026-0407, $950.00", or a draft for you to check and send; one autopay
      // paid, by what it charged, its fee with it: "Ran: INV-2026-0395, charged $978.50"; and one autopay does not
      // charge: "Ran: INV-2026-0402, $240.00, emailed to pay".
      historyRan: "Ran: {number}, {amount}",
      historyRanDraft: "Ran: a draft of {amount}, for you to send",
      historyRanAutopay: "Ran: {number}, charged {amount}",
      historyRanEmailed: "Ran: {number}, {amount}, emailed to pay",
      // The payment that paid a run's invoice, by how it came: "INV-2026-0382 paid with PayPal", "INV-2026-0395 paid
      // with Visa ••4242".
      historyPaidWith: "{number} paid with {text}",
      // Autopay's tries at its invoices, by the try's number at its invoice, in the bank's words: "Try 2 declined. Your
      // card has insufficient funds.", with who tried it now when staff did; and autopay giving up after the last try.
      historyTry: "Try {number} declined. {text}",
      historyTryBare: "Try {number} declined",
      historyTryBy: "Try {number} declined. {text} Tried now by {who}.",
      historyTryByBare: "Try {number} declined. Tried now by {who}.",
      historyGaveUp: "Autopay stopped after its last try at {number} was declined",
      // Its customer's autopay turned on, by the method it charges, and off; and one of their people invited to the
      // portal: "Sam Ortiz invited Hannah Lee to the portal".
      historyAutopayOn: "{who} turned on autopay with {text}",
      historyAutopayOff: "{who} turned off autopay",
      historyInvited: "{who} invited {text} to the portal",
      // What staff did to it, and a pause BillCycle ended on its day: "Sam Ortiz paused it until Dec 15".
      historyRanNow: "{who} ran the {day} run now",
      historyStartedNow: "{who} started it now",
      historyPaused: "{who} paused it until {day}",
      // A pause autopay made after its last try at an invoice: "BillCycle paused it after autopay's last try at
      // INV-2026-0434 was declined".
      historyPausedAutopay: "{who} paused it after autopay's last try at {number} was declined",
      historyResumed: "{who} resumed it",
      historyResumedItself: "Resumed on its own",
      historySkipped: "{who} skipped the {day} run",
      historyEndSet: "{who} set it to end on {day}",
      // The start of what a quote started moved to a later run: "Sam Ortiz moved the start of QUO-2027-0004 to Mar 1".
      historyStartMoved: "{who} moved the start of {number} to {day}",
      // The head's actions, by where it stands: Run now and Pause while it runs, Resume while paused, Start now while
      // scheduled; End until it has ended. Skip it is on What happens next.
      runNow: "Run now",
      pause: "Pause",
      resume: "Resume",
      startNow: "Start now",
      end: "End",
      skipIt: "Skip it",
      // Over a paused one: "Paused until December 15, 2026 by Sam Ortiz. No invoices are made …".
      pausedHead: "Paused until {date}",
      pausedBody:
        "by {who}. No invoices are made while it is paused, and it is left out of monthly recurring. It starts again on its own with the {day} invoice.",
      // Over one autopay paused after its last try at an invoice, which has no day it ends.
      pausedAutopayHead: "Paused after autopay's last try was declined.",
      pausedAutopayBody:
        "{who} paused it, so no invoices are made, and it is left out of monthly recurring. It starts again on its own once {customer} chooses another card or bank account for autopay.",
      pausedAutopayBodyPayPal:
        "{who} paused it, so no invoices are made, and it is left out of monthly recurring. It starts again on its own once {customer} chooses another card, bank account or PayPal account for autopay.",
      resumeNow: "Resume now",
      resumed: "It runs again. The next invoice is on {day}.",
      resumedEnded: "It had no run left, and has ended.",
      cancel: "Cancel",
      // Run now, and Start now for one scheduled, which a window asks first, as each makes an invoice that may be
      // emailed at once.
      runNowTitle: "Make the {day} invoice now?",
      runNowEmailed:
        "Its invoice, for {month}, is made today and emailed to {to} to pay. The schedule then moves on as though the day had come.",
      runNowDraft:
        "Its invoice, for {month}, is made today as a draft, for you to check and send. The schedule then moves on as though the day had come.",
      startNowTitle: "Start it today?",
      startNowEmailed:
        "Its first invoice, for {month}, is made today and emailed to {to} to pay, and its runs follow its schedule from there.",
      startNowDraft:
        "Its first invoice, for {month}, is made today as a draft, for you to check and send, and its runs follow its schedule from there.",
      ranNow: "The {month} invoice is made.",
      startedNow: "It has started, and its first invoice is made.",
      // Pausing, until a day the window asks for.
      pauseTitle: "Pause this subscription?",
      pauseBody:
        "No invoices are made while it is paused, and it is left out of monthly recurring. It starts again on its own with its first run on or after the day you choose.",
      pauseUntil: "Until",
      pauseIt: "Pause it",
      paused: "Paused until {date}.",
      // Skipping the next run, as drawn: "Skip the Dec 1 run?".
      skipTitle: "Skip the {day} run?",
      skipBody: "No invoice is made on {date} and nothing is charged. The next run is {next}.",
      skipEmail: "Email {contact} that {month} is skipped",
      skipWhy: "Why",
      optional: "(optional)",
      skipWhyPlaceholder: "Shown in the history, not to the customer",
      skipDay: "Skip {day}",
      skipped: "The {day} run is skipped. The next is on {next}.",
      // Ending it, as drawn: after the next run, now, or on a day.
      endTitle: "End this subscription?",
      endBody: "No more invoices are made. Invoices already sent stay as they are, and anything owed is still owed.",
      endAfterNext: "After the next run, {date}",
      endNow: "Now",
      endOn: "On a date",
      endOnDay: "The last day it may run on",
      endEmail: "Email {contact} that it has ended",
      endNote: "To bill again later, start a new subscription.",
      // While autopay charges its invoices with a saved method, as drawn: "Visa ••4242 stays saved for other invoices."
      endNoteSaved: "{method} stays saved for other invoices. To bill again later, start a new subscription.",
      endIt: "End it",
      ended: "It has ended.",
      endsOn: "It ends on {date}.",
      viewAs: "View as customer",
      // One its customer cancelled. The head's line says when it ends, "ends Dec 31", and the notice over the page who,
      // when and why, as drawn: "Cancelled by Dana Whitlock in the portal on December 5, 2026: “Moving to a yearly
      // plan.” It runs to December 31, 2026, the end of the month already invoiced, then ends. No more invoices are made,
      // and staff were emailed." A customer may give no reason, and staff with no address are not emailed. A reason
      // that ends a sentence itself is given no other stop.
      endsDay: "ends {day}",
      cancelledHead: "Cancelled by {who}",
      cancelledIn: "in the portal on {date}: “{reason}”.",
      cancelledInStopped: "in the portal on {date}: “{reason}”",
      cancelledInQuiet: "in the portal on {date}.",
      cancelledRuns: "It runs to {ends}, the end of the {period} already invoiced, then ends.",
      cancelledNoMore: "No more invoices are made, and staff were emailed.",
      cancelledNoMoreQuiet: "No more invoices are made.",
      // What happens next for one cancelled: the day it ends, and the invoice it leaves owed. "December's invoice stays
      // owed, and is paid as usual, with Visa ••4242 as before. Nothing is refunded for the days left in the month."
      itEnds: "It ends",
      endsHow: "{when} · no next run, and no invoice after it",
      stillToPay: "Still to pay",
      owedLine: "{number}, due {day}",
      staysOwed: "{what} stays owed, and is paid as usual. Nothing is refunded for the days left in the {period}.",
      staysOwedWith:
        "{what} stays owed, and is paid as usual, with {method} as before. Nothing is refunded for the days left in the {period}.",
      paidUp: "Every invoice it issued is paid. Nothing is refunded for the days left in the {period}.",
      // Before it ends: keeping it going, when its customer asks staff to, and ending it sooner.
      beforeEnds: "Before it ends",
      keepGoing: "Keep it going",
      keepGoingBody:
        "Undoes the cancellation when {who} asks you to, by phone or email. You note how the customer asked, and Activity logs who did it. The {month} invoice is then made on {day}, as before.",
      endItNow: "End it now",
      endItNowBody: "Ends it today, not on {day}. {number} stays owed, and nothing is refunded.",
      endItNowBodyPaid: "Ends it today, not on {day}. Nothing is refunded.",
      // The cancellation as the portal recorded it, and the emails that told of it, each opening as it was sent.
      cancellation: "The cancellation",
      cancelledBy: "Cancelled by",
      accountOwner: "The account owner",
      when: "When",
      from: "From",
      thePortal: "The portal",
      theirReason: "Their reason",
      noReason: "None given",
      quoted: "“{text}”",
      emailedToThem: "Emailed to them",
      emailedToStaff: "Emailed to staff",
      notEmailed: "Nobody",
      cancelledByCustomer: "Cancelled by the customer",
      noMoreInvoices: "No more invoices",
      historyCancelled: "{who} cancelled it in the portal: “{text}”",
      historyCancelledQuiet: "{who} cancelled it in the portal",
      historyKept: "{who} kept it going in the portal",
      historyKeptHow: "{who} kept it going, as the customer asked: {text}",
      historyChangeAsked: "{who} asked for a change: {text}",
      historyEndedCancelled: "Ended, as cancelled",
      historyStaffEmailed: "Staff emailed: {text}",
      // Keeping it going, which a window asks how the customer asked for first.
      keepTitle: "Keep it going?",
      keepBody:
        "It runs again as before: the {month} invoice is made on {day}. Do this only when the customer asks you to.",
      keepHow: "How they asked",
      keepHowPlaceholder: "By phone, with the account owner",
      keepHowHelp: "Kept with the entry in Activity.",
      keepIt: "Keep it going",
      kept: "It runs again. The next invoice is on {day}.",
      // Ending one cancelled sooner, which can only be now.
      endNowTitle: "End it today?",
      endNowBody:
        "It ends today, not on {day}, and makes no more invoices. Invoices already sent stay as they are, and anything owed is still owed.",
    },
    // A customer's Subscriptions tab: each of theirs, with what it bills, how often and when next, and how each invoice
    // goes.
    customerTab: {
      title: "Subscriptions",
      line: "{amount}{onDay} · next {date}",
      lineEnded: "{amount}{onDay} · no more runs",
      onDay: ", on the {day}",
      // After the line, once one has started: "12 invoices this year".
      thisYear: "no invoices this year | {n} invoice this year | {n} invoices this year",
      emailed: "Each invoice emailed to {to}",
      drafts: "Each invoice made as a draft, for you to check and send",
      // One that charges itself: "Charged to Visa ••4242 by autopay on the issue date, the customer's choice, and each
      // invoice emailed to office@harborpine.example and 2 others"; or, while autopay waits for another method, so.
      charged: "Charged to {method} by autopay {day}, and each invoice emailed to {to}",
      chargedDrafts:
        "Charged to {method} by autopay {day}, and each invoice made as a draft, for you to check and send",
      waits: "Autopay waits for the customer to choose another method, and each invoice is emailed to {to}",
      waitsDrafts: "Autopay waits for the customer to choose another method, and each invoice is made as a draft",
      open: "Open",
      edit: "Edit",
      none: "No subscriptions",
      noneMore: "{name} has no subscription. A subscription issues an invoice to them on a schedule.",
      // The card under them: the latest few invoices their subscriptions issued, "it" for a customer with one.
      lately: "The invoices it issued lately | The invoices they issued lately",
      allOfThem: "All of them",
    },
  },

  // ---- payments
  payments: {
    title: "Payments",
    // Export: the tab as it stands, every page of it, as a CSV of its columns: the payments, those clearing, autopay's
    // failed tries or the refunds.
    export: "Export",
    csv: {
      files: {
        all: "payments-{day}.csv",
        pending: "payments-clearing-{day}.csv",
        failed: "payments-failed-{day}.csv",
        refunds: "refunds-{day}.csv",
      },
      payment: "Payment",
      receipt: "Receipt",
      customer: "Customer",
      date: "Date",
      came: "How it came",
      method: "Method",
      currency: "Currency",
      amount: "Amount",
      fee: "Fee",
      status: "Status",
      clears: "Clears about",
      failure: "Why it failed",
      try: "Try",
      invoice: "Invoice",
      why: "Why",
      refundOf: "Refund of",
      to: "To",
      by: "By",
    },
    // A customer's autopay as staff's pages say it: the day it charges each invoice, inside a sentence ("on the issue
    // date, Dana's choice") and starting one ("On the issue date, Dana's choice"), or the day an Admin fixed for
    // everyone in Settings › Autopay; and whose choice it is, by the name a sentence calls the contact by ("Dana's"),
    // or the customer's.
    autopay: {
      issued: "on the issue date, {whose} choice",
      due: "on the due date, {whose} choice",
      fixedIssued: "on the issue date, as Settings › Autopay fixes it",
      fixedDue: "on the due date, as Settings › Autopay fixes it",
      issuedStart: "On the issue date, {whose} choice",
      dueStart: "On the due date, {whose} choice",
      fixedIssuedStart: "On the issue date, as Settings › Autopay fixes it",
      fixedDueStart: "On the due date, as Settings › Autopay fixes it",
      whose: "{name}'s",
      theCustomers: "the customer's",
    },
    // Under the title: "14 payments this year · $21,145.90 in the last 30 days".
    count: "{n} payments this year | {n} payment this year | {n} payments this year",
    collectedSub: "{amount} in the last 30 days",
    nothingCollected: "nothing in the last 30 days",
    record: "Record a payment",
    tabs: "Payments by status",
    all: "All",
    // The bank payments the bank has yet to confirm, as a tab and as the figure that opens it.
    clearing: "Clearing",
    refunds: "Refunds",
    // Autopay's tries the bank declined, as a tab.
    failed: "Failed",
    // The Failed tab, over the tries: the latest one autopay is still retrying, as the drawing has it: "Autopay for Atlas
    // Fabrication was declined twice. Mastercard ••5100, for INV-2026-0434. The next try is December 9, 2026, the third
    // of 4. A failed try moves no money.", the first sentence in bold, with Open the invoice.
    failedList: {
      title: "Autopay for {customer} was declined {times}.",
      line: "{method}, for {invoice}. The next try is {next}, the {nth} of {of}. A failed try moves no money.",
      open: "Open the invoice",
      // Under a try's number: what it is. Its page, a click away, names the invoice it was at.
      what: "Autopay try",
      none: "Autopay has had no try declined. A try the bank declines is listed here, with what the bank said.",
    },
    // The Refunds tab: what this year's came to over every refund, the latest first: "$615.00 refunded this year".
    refundList: {
      thisYear: "{amount} refunded this year",
      line: "A refund goes back the way it was paid, and the provider keeps its own fee.",
      refundOf: "Refund of",
      to: "To",
      why: "Why",
      // Under the payment's number: who gave the money back.
      by: "By {who}",
      // Where the money went for a payment recorded by hand.
      byHand: "By hand",
      none: "Nothing refunded yet. Money given back from a payment is listed here.",
    },
    // The money marked to give back, over the refunds until a refund takes it: "$75.00 to give back".
    giveBackList: {
      title: "{amount} to give back",
      line: "Left over from payments, and marked to give back when they were recorded. Each is listed here until it is refunded from its payment.",
      // Under the payment's number: who marked it, as they recorded the payment.
      by: "Marked by {who}",
    },
    // The figure over the list: what came in over the last 30 days, and in how many payments.
    collected: "Collected, last 30 days",
    collectedCount: "{n} payments | {n} payment | {n} payments",
    // The figures beside it, as the drawing has them: the processing fees customers paid this year, and on what, "This
    // year: $3,584.25 on cards, $293.09 on PayPal"; and what each payment provider kept of this year's payments, "This
    // year: Stripe $4,151.11, PayPal $309.33". Each part is in every currency there was some in: "$28.50 + €6.00".
    fees: "Processing fees collected",
    kept: "What the providers kept",
    thisYear: "This year: {parts}",
    feesOn: {
      card: "{amount} on cards",
      paypal: "{amount} on PayPal",
    },
    keptBy: "{provider} {amount}",
    // The Clearing figure: what the bank payments still clearing are for, and how many there are.
    clearingCount: "{n} bank payments | {n} bank payment | {n} bank payments",
    // The Clearing tab: how many are clearing and what they are for, then what clearing means for their invoices.
    clearingList: {
      title:
        "{n} bank payments clearing, {amount}. | {n} bank payment clearing, {amount}. | {n} bank payments clearing, {amount}.",
      line: "A bank payment takes about four business days. Its invoice shows it as clearing until the bank confirms; if the bank returns it, the invoice is due again and the customer is emailed.",
      none: "Nothing is clearing. A bank payment is listed here from the day it starts until its bank confirms it.",
    },
    // Under a bank payment's status while it clears: the day it should clear about, "Clears about Dec 10".
    clearsAbout: "Clears about {day}",
    find: "Find a customer or reference",
    method: "Method",
    anyMethod: "Any method",
    // The Provider filter, as drawn: the payment providers this server has, by name, then those recorded by hand.
    provider: "Provider",
    anyProvider: "Any provider",
    byHand: "By hand",
    when: "When",
    periods: {
      "this-year": "This year",
      "last-30-days": "Last 30 days",
      "last-quarter": "Last quarter",
      "any-time": "Any time",
    },
    // The list's columns, and under a payment's number how it came: "Recorded by Sam Ortiz".
    payment: "Payment",
    customer: "Customer",
    date: "Date",
    amount: "Amount",
    fee: "Fee",
    status: "Status",
    recordedBy: "Recorded by {who}",
    paidOnline: "Paid online",
    // A customer's saved card or bank account staff charged, with the customer's agreement: "Charged by Sam Ortiz".
    chargedBy: "Charged by {who}",
    // One autopay charged, by itself or when staff tried it now.
    byAutopay: "Autopay",
    nothing: "—",
    // A payment's receipt, as a customer's list links it, its number heard after the word.
    receipt: "Receipt",
    noneThisYear: "No payments this year. Checks, transfers and cash are recorded here as they come in.",
    noMatch: "Nothing here matches. Try other filters.",
    // Under a search: "2 payments match “3134”, by number, reference, customer, invoice or amount".
    matched:
      "{n} payments match “{q}”, by number, reference, customer, invoice or amount | {n} payment matches “{q}”, by number, reference, customer, invoice or amount | {n} payments match “{q}”, by number, reference, customer, invoice or amount",
    // Where a payment stands, by the status the API gives.
    statuses: {
      pending: "Pending",
      succeeded: "Succeeded",
      failed: "Failed",
      refunded: "Refunded",
      part_refunded: "Part refunded",
      disputed: "Disputed",
    },
    // How a payment came, by the method the API gives: as recording offers it, or paid online.
    methods: {
      check: "Check",
      transfer: "Bank transfer",
      cash: "Cash",
      other: "Other",
      card: "Card",
      paypal: "PayPal",
      bank_account: "Bank account",
    },
    // A check by its number, as a list names it: "Check 3134".
    checkNumbered: "Check {reference}",
    // A card by its brand, in the payment provider's word for it, and its last four digits: "Visa ••4242".
    cards: {
      visa: "Visa",
      mastercard: "Mastercard",
      amex: "American Express",
      discover: "Discover",
      diners: "Diners Club",
      jcb: "JCB",
      unionpay: "UnionPay",
    },
    cardEnding: "{name} ••{last4}",
    // A bank account paid online from, by its bank and its last four digits: "Ledyard Bank ••3307".
    bankEnding: "{name} ••{last4}",
    // Where a receipt goes, by the first address and how many more: "office@harborpine.example and 2 others".
    toWhom: "{first} | {first} and {n} other | {first} and {n} others",
    // One payment, on its own page.
    view: {
      // Under the number: "Kestrel Law · December 6, 2026 · Recorded by Sam Ortiz", or "· Paid online", or "· Paid
      // online with PayPal".
      sub: "{customer} · {date} · {how}",
      paidOnline: "Paid online",
      paidOnlineWithPayPal: "Paid online with PayPal",
      more: "More",
      receipt: "Receipt",
      money: "The money",
      // Over the figure of a payment paid online: "Charged to Visa ••4242", or "Paid with PayPal"; of a bank payment,
      // the bank it is coming from while it clears, the one it was tried on once the bank returned it, or the one it
      // was paid from.
      chargedTo: "Charged to {card}",
      paidWithPayPal: "Paid with PayPal",
      comingFrom: "Coming from {bank}",
      triedOn: "Tried on {bank}",
      paidFrom: "Paid from {bank}",
      // A bank payment's fee row: "Processing fee · None on bank payments".
      processingFee: "Processing fee",
      noFeeBank: "None on bank payments",
      towardInvoices: "Toward invoices",
      fees: "Fees",
      noFees: "None",
      // The card fee on top, named by its terms as they were when it was paid: "Card processing fee, 3%"; or PayPal's:
      // "PayPal processing fee, 3.5%". One kept without its terms, as an import may have brought one, by its name
      // alone: "Card processing fee".
      cardFee: "Card processing fee, {terms}",
      cardFeePlain: "Card processing fee",
      payPalFee: "PayPal processing fee, {terms}",
      payPalFeePlain: "PayPal processing fee",
      // What the payment provider kept of it as its own fee, by the provider's name, as the drawing has it: "What PayPal
      // kept −$9.88"; for a provider the words do not know, the provider.
      kept: {
        stripe: "What Stripe kept",
        dev: "What the Stripe stand-in kept",
        paypal: "What PayPal kept",
        dev_paypal: "What the PayPal stand-in kept",
      },
      keptUnnamed: "What the provider kept",
      // What the payment provider kept besides for the payment's disputes, said as what it kept of it is: "What Stripe
      // kept for the dispute −$15.00"; for a provider the words do not know, the provider.
      keptForDisputes: {
        stripe: "What Stripe kept for the dispute",
        dev: "What the Stripe stand-in kept for the dispute",
        paypal: "What PayPal kept for the dispute",
        dev_paypal: "What the PayPal stand-in kept for the dispute",
      },
      keptForDisputesUnnamed: "What the provider kept for the dispute",
      // What the business keeps of it, by its name: "Fjord Works keeps".
      keeps: "{business} keeps",
      keepsUnnamed: "Kept",
      // What the business gets of a bank payment still clearing: "Fjord Works gets, once cleared".
      gets: "{business} gets, once cleared",
      getsUnnamed: "Once cleared",
      // What one the bank returned moved: nothing.
      moved: "Moved",
      // What one the bank returned was for, and the column of what it tried to pay each invoice.
      whatItWasFor: "What it was for",
      tried: "Tried",
      // The Refunds card of a bank payment still clearing.
      refundableOnceCleared: "A payment can be refunded once it has cleared.",
      // Over a bank payment still clearing: "Clearing. A bank payment takes about four business days; this one should
      // clear about December 10, 2026. INV-2026-0431 shows it as clearing. If the bank returns it, the invoice is due
      // again and Rosa Delgado is emailed.", the first word in bold.
      clearingHead: "Clearing.",
      clearingLine: "A bank payment takes about four business days; this one should clear about {day}.",
      clearingInvoices:
        "{invoices} shows it as clearing. If the bank returns it, the invoice is due again and {who} is emailed. | {invoices} show it as clearing. If the bank returns it, the invoices are due again and {who} is emailed.",
      // Who is emailed, when the customer has no contact named.
      theCustomer: "the customer",
      // Over one the bank returned: "Returned. The bank said: The account has insufficient funds. INV-2026-0431 is due
      // again, and Rosa Delgado was emailed.", the first word in bold.
      returnedHead: "Returned.",
      returnedWhy: "The bank said: {why}.",
      returnedNoWhy: "The bank gave no reason.",
      returnedInvoices:
        "{invoices} is due again, and {who} was emailed. | {invoices} are due again, and {who} was emailed.",
      whatItPaid: "What it paid",
      invoice: "Invoice",
      for: "For",
      applied: "Applied",
      // What of it went to no invoice, a line under them: "Account credit · Comes off their next invoice · $75.00", or
      // "To give back · Listed under Refunds until it is returned · $75.00".
      credit: "Account credit",
      creditKept: "Comes off their next invoice",
      creditOnceCleared: "Kept for their next invoice once it clears",
      giveBack: "To give back",
      giveBackListed: "Listed under Refunds until it is returned",
      // Over the page while some of it is marked to give back: "$75.00 to give back. It is listed under Refunds until it
      // is returned: give it back by check or transfer, then record the refund here." with what can be done about it.
      toGiveBack:
        "{amount} It is listed under Refunds until it is returned: give it back by check or transfer, then record the refund here.",
      toGiveBackAmount: "{amount} to give back.",
      refundIt: "Refund {amount}",
      keepAsCredit: "Keep as account credit",
      keptAsCredit: "{amount} is kept as {customer}’s account credit.",
      // What of that credit paid an invoice later, under the invoice's number: "From account credit, Dec 9, by Sam
      // Ortiz".
      creditApplied: "From account credit, {day}, by {who}",
      refunds: "Refunds",
      byHandRefunds:
        "A check, a transfer or cash is given back outside BillCycle: record it here as a refund to keep the balance right.",
      // A check's, as the drawing has it.
      checkRefunds: "A check is refunded outside BillCycle; record it here as a refund to keep the balance right.",
      // One paid online, until any of it has gone back: "Nothing refunded. Refund all or part, the card fee too; Stripe
      // keeps its own fee either way.", Refund all or part opening the refund window; without a card fee, no fee to
      // name. What the provider keeps of its own, by its name, ends it.
      nothingRefunded: "Nothing refunded. {refund}, the card fee too; {keeps}",
      nothingRefundedNoFee: "Nothing refunded. {refund}; {keeps}",
      // One paid with PayPal, as the drawing has it: "Nothing refunded. A refund, all or part and the PayPal fee too,
      // goes back through PayPal to stay@blueheroninn.example. PayPal keeps its own fee either way."; without a PayPal
      // fee, none to name. Where it goes is by the account it came from, when PayPal said which.
      nothingRefundedPayPal:
        "Nothing refunded. A refund, all or part and the PayPal fee too, goes back {through}. {keeps}",
      nothingRefundedPayPalNoFee: "Nothing refunded. A refund, all or part, goes back {through}. {keeps}",
      throughPayPalTo: "through PayPal to {email}",
      throughPayPal: "through PayPal",
      // A payment disputed, until any of it has gone back.
      nothingRefundedDisputed: "Nothing refunded, and nothing can be while the payment is disputed.",
      refundAllOrPart: "Refund all or part",
      keepsOwn: {
        stripe: "Stripe keeps its own fee either way.",
        dev: "the stand-in keeps no fee of its own.",
        paypal: "PayPal keeps its own fee either way.",
        dev_paypal: "the PayPal stand-in keeps its own fee either way.",
      },
      refund: "Refund",
      // The head's Refund of one paid with PayPal, as the drawing has it.
      refundThroughPayPal: "Refund through PayPal",
      // In the money: "Refunded, Jul 18".
      refunded: "Refunded, {day}",
      // Over the page, for the last refund: "$405.00 refunded on July 18, 2026: Booking widget dropped from the project.",
      // the first part in bold.
      refundedOn: "{refunded} on {date}: {why}.",
      // The same, of a payment paid online whose card fee the refund kept, or whose PayPal fee it kept.
      refundedOnFeeKept: "{refunded} on {date}: {why}. The card fee was kept.",
      refundedOnPayPalFeeKept: "{refunded} on {date}: {why}. The PayPal fee was kept.",
      refundedAmount: "{amount} refunded",
      // Over the page of a payment the card holder's bank disputed, which the drawing never shows: "Disputed." in bold,
      // what it means, and where it is answered, by the provider that took it, with Open in Stripe where it has a page.
      disputed:
        "{disputed} The card holder's bank is asking for this payment back, and none of it can be refunded while the bank decides. {answer}",
      // The same of one paid with PayPal, whose payer asks PayPal for it back: "… The dispute is answered in PayPal, by
      // the date PayPal gives."
      disputedPayPal:
        "{disputed} The payer is asking PayPal for this payment back, and none of it can be refunded while PayPal decides. {answer}",
      disputedHead: "Disputed.",
      answered: {
        stripe: "The dispute is answered in Stripe, by the date Stripe gives.",
        dev: "The stand-in asks for no answer.",
        paypal: "The dispute is answered in PayPal, by the date PayPal gives.",
        dev_paypal: "The PayPal stand-in asks for no answer.",
      },
      openIn: "Open in {provider}",
      // Under a refund: "Jul 18, 2026 · by Sam Ortiz · Booking widget dropped from the project".
      refundLine: "{date} · by {who} · {why}",
      // Of one paid online, with the card it went back to: "Jul 18, 2026 · to Mastercard ••8812 · by Sam Ortiz · …".
      refundLineTo: "{date} · to {card} · by {who} · {why}",
      // Under a lost dispute's refund whose money came back, the card holder's bank having decided for the business
      // after all, which the drawing never shows: "Reversed Dec 6, 2026: the money came back", and its badge, in green,
      // in place of Refunded.
      reversedLine: "Reversed {date}: the money came back",
      reversed: "Reversed",
      stillRefundable: "{amount} can still be refunded.",
      details: "Details",
      customer: "Customer",
      method: "Method",
      // Under a card, its expiry as it is saved now: "Expires 08/28".
      expires: "Expires {date}",
      // Under the method of one paid with PayPal, the account it came from: "Paid from stay@blueheroninn.example".
      paidFromAccount: "Paid from {email}",
      // Under it, while autopay charges the account, since when and who agreed: "Saved for autopay since, by Martha
      // Quinn in the portal, Dec 3", or, agreed with a support code, by the member of staff it was read back to.
      autopaySince: "Saved for autopay since, by {who} in the portal, {day}",
      autopaySinceCode: "Saved for autopay since, by {who} with a support code, {day}",
      when: "When",
      how: "How",
      reference: "Reference",
      // The day a bank payment cleared.
      cleared: "Cleared",
      // Where the receipt of a bank payment still clearing will go, and of one the bank returned.
      receiptWhenCleared: "Sent when it clears",
      noReceipt: "No receipt: nothing was paid",
      // The payment provider's own ID for a payment paid online, by the provider's name, with Copy. The two
      // development stand-ins are named apart, as Payment events names them.
      providers: {
        stripe: "Stripe",
        dev: "Stripe stand-in",
        paypal: "PayPal",
        dev_paypal: "PayPal stand-in",
      },
      // PayPal's capture of one paid with PayPal, shown in place of its order: "PayPal capture".
      captureOf: "{provider} capture",
      copy: "Copy",
      trail: "Its trail",
      // What happened to it, the latest first: "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402", with
      // what the invoices did not take, kept as account credit, or all of it kept so when it went to none.
      recorded: "{who} recorded {how} for {invoices}",
      recordedCredit: "{who} recorded {how} for {invoices}, and kept {credit} as account credit",
      recordedAsCredit: "{who} recorded {how}, kept as account credit",
      // What the invoices did not take marked to give back, or all of it when it went to none.
      recordedGiveBack: "{who} recorded {how} for {invoices}, and marked {credit} to give back",
      recordedAsGiveBack: "{who} recorded {how}, marked to give back",
      recordedNothing: "{who} recorded {how}",
      // One paid online: "Dana Whitlock paid INV-2026-0401 with Visa ••4242 in the portal", or what was paid, when none
      // of it went to an invoice.
      paidOnlineEntry: "{who} paid {invoices} with {card} in the portal",
      paidOnlineNothing: "{who} paid {amount} with {card} in the portal",
      // From an invoice's emailed link, as drawn: "Martha Quinn paid INV-2026-0433 with PayPal, from the emailed link".
      paidOnlineLinkEntry: "{who} paid {invoices} with {card}, from the emailed link",
      paidOnlineLinkNothing: "{who} paid {amount} with {card}, from the emailed link",
      // One staff charged to the customer's saved card or bank account: "Sam Ortiz charged Visa ••4242 for
      // INV-2026-0406", or what was charged, when none of it went to an invoice.
      chargedEntry: "{who} charged {card} for {invoices}",
      chargedNothing: "{who} charged {card} {amount}",
      // One autopay charged by itself: "Autopay charged Visa ••4242 for INV-2026-0401", or what it charged, when none of
      // it went to an invoice.
      autopayEntry: "Autopay charged {card} for {invoices}",
      autopayNothing: "Autopay charged {card} {amount}",
      // How one autopay charged came, in its details: by itself, or tried now by staff, as a try autopay made says it
      // too.
      autopayOwn: "Autopay, charged on its own",
      autopayNow: "Autopay, tried now by {who}",
      // A bank payment: "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307 in the portal", the day it should
      // clear, at the head of the trail while it clears, and what the bank answered: "The bank returned it: The account
      // has insufficient funds".
      bankStartedEntry: "{who} paid {invoices} from {bank} in the portal",
      bankStartedNothing: "{who} paid {amount} from {bank} in the portal",
      // From an invoice's emailed link: "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307, from the emailed
      // link".
      bankStartedLinkEntry: "{who} paid {invoices} from {bank}, from the emailed link",
      bankStartedLinkNothing: "{who} paid {amount} from {bank}, from the emailed link",
      expected: "Expected to clear",
      clearedEntry: "Cleared: the bank confirmed it",
      returnedEntry: "The bank returned it: {why}",
      returnedEntryNoWhy: "The bank returned it",
      // A refund in its trail: "Sam Ortiz refunded $405.00: Booking widget dropped from the project".
      refundedEntry: "{who} refunded {amount}: {why}",
      // A dispute the card holder's bank decided for the business: "Stripe said the dispute was won".
      disputeWonEntry: "{who} said the dispute was won",
      // An inquiry the card holder's bank closed without a chargeback: "Stripe said the inquiry closed with no
      // dispute". A lost dispute decided for the business after all, by a late win or a dispute withdrawn late:
      // "Stripe said the lost dispute was reversed, and $950.00 came back", put back on the payment and its invoices,
      // or left to record by hand as they changed since. A dispute lost for more than was left of the payment, after a
      // refund, which took no more off it or its invoices, and which staff check at the provider, as it usually gives
      // back what was refunded before: "Stripe said the dispute was lost for $2,407.72, more than was left of the
      // payment, and $1,407.72 was recorded lost. Stripe usually gives back what was refunded before: check the
      // dispute there"; and one lost in another currency, which took nothing off it.
      inquiryClosedEntry: "{who} said the inquiry closed with no dispute",
      disputeReversedEntry: "{who} said the lost dispute was reversed, and {amount} came back",
      disputeReversedByHandEntry:
        "{who} said the lost dispute was reversed, and {amount} came back: its invoices changed since, so record it by hand",
      disputeOverEntry:
        "{who} said the dispute was lost for {amount}, more than was left of the payment, and {left} was recorded lost. {provider} usually gives back what was refunded before: check the dispute there",
      disputeCurrencyEntry:
        "{who} said the dispute was lost for {amount}, in another currency than the payment's, so nothing was taken off it",
      // Money marked to give back kept as account credit after all: "Sam Ortiz kept $75.00 as account credit".
      keptEntry: "{who} kept {amount} as account credit",
      // Where its receipt went, beside the receipt's number: "RCT-2026-0398, emailed to office@harborpine.example and
      // 2 others", while it waits to go, or why it did not.
      receiptEmailed: "{receipt}, emailed to {to}",
      receiptOnItsWay: "{receipt}, on its way to {to}",
      receiptNotSent: "Not sent: the email to {to} failed ({why})",
      // The failure, then where it is dealt with: "Not sent: … · Fix it".
      receiptFailed: "{failure} · {fix}",
      fixIt: "Fix it",
      // In its trail: "Receipt RCT-2026-0398 emailed to office@harborpine.example and 2 others".
      receiptSent: "Receipt {receipt} emailed to {to}",
      // In its trail too, the emails that told the customer a bank payment started, as the drawing has it, and that the
      // bank returned it: "Emailed Rosa Delgado: received, pending until the bank clears it".
      told: {
        bank_started: "Emailed {who}: received, pending until the bank clears it",
        bank_returned: "Emailed {who}: the bank returned the payment",
      },
      // Where it starts, an invoice it paid that a subscription's run sent, at the moment it did: "INV-2026-0395
      // issued by its subscription".
      issuedByRun: "{number} issued by its subscription",
      // What the payment provider said of it, each event by its name, which leads to it on Payment events: "Stripe
      // confirmed it: payment_intent.succeeded" once the payment went through, "Stripe: payment_intent.processing", and
      // one BillCycle could not apply, which waits for staff: "Stripe: charge.dispute.created, which failed to process".
      eventConfirmed: "{provider} confirmed it: {type}",
      eventSaid: "{provider}: {type}",
      eventFailed: "{provider}: {type}, which failed to process",
    },
    // One of autopay's tries the bank declined, on a page of its own, which shares the words of a payment's: "Autopay
    // try 2", and "Try 2" in the bar.
    tryView: {
      title: "Autopay try {n}",
      crumb: "Try {n}",
      // Over the page: "No money moved. The bank said: Your card has insufficient funds (insufficient_funds). The next
      // try is December 9, 2026, the third of 4.", the first words in bold; what comes next is said for the latest try.
      noMoney: "No money moved.",
      said: "The bank said: {reason} ({code}).",
      saidNoCode: "The bank said: {reason}.",
      // A PayPal account's try, as the email that told the customer says PayPal declined it: "PayPal gave no reason."
      saidPayPal: "PayPal said: {reason} ({code}).",
      saidPayPalNoCode: "PayPal said: {reason}.",
      noWhyPayPal: "PayPal gave no reason.",
      // BillCycle's own words for what the bank or PayPal wanted, as for a payment it wants the customer to approve:
      // "The bank wants the customer to approve this payment themselves (authentication_required)."
      saidOwn: "{reason} ({code}).",
      nextTry: "The next try is {next}, the {nth} of {of}.",
      // An invoice paid or voided since the try.
      paidSince: "{invoice} has been paid since.",
      voidSince: "{invoice} has been voided since.",
      tryCard: "The try",
      // How it was made, by autopay itself, in its details; tried now by staff, it says who, as a payment does.
      own: "Autopay, tried on its own",
      // The card's expiry, under it, while it is still saved.
      expires: "Expires {date}",
      // In its trail: "Emailed Dana Whitlock: autopay failed, we'll try again Dec 9", or that it was the last try.
      emailed: "Emailed {who}: autopay failed, we'll try again {day}",
      emailedLast: "Emailed {who}: autopay failed on its last try",
      emailedApprove: "Emailed {who}: autopay failed, for them to approve the payment",
    },
    // Recording a payment, on its page.
    new: {
      title: "Record a payment",
      // Under the title: "From Osprey Charter Services", or before a customer is chosen.
      from: "From {customer}",
      outside: "Money that came in outside Stripe and PayPal",
      cancel: "Cancel",
      payment: "The payment",
      paymentAbout:
        "For a check, a transfer or cash. Payments through Stripe (card and bank account) and through PayPal record themselves, when the provider confirms them.",
      customer: "Customer",
      chooseCustomer: "Choose a customer",
      amount: "Amount received",
      receivedOn: "Received on",
      how: "How",
      // Under How: online payments arrive from their provider and record themselves.
      howHelp: "Card, bank account and PayPal payments are not recorded here.",
      reference: "Reference",
      optional: "(optional)",
      referencePlaceholder: "Check number or note",
      openInvoices: "Open invoices",
      // Over the invoices: "Osprey Charter Services: 2 invoices, $2,499.00 owed".
      openSub:
        "{customer}: {n} invoices, {owed} owed | {customer}: {n} invoice, {owed} owed | {customer}: {n} invoices, {owed} owed",
      nothingOpen: "Nothing to pay",
      nothingOpenMore: "{customer} has no open invoices. What they pay is kept as account credit for their next one.",
      chooseFirst: "Choose a customer",
      chooseFirstMore: "Their open invoices show here, oldest first, ready to share the payment between them.",
      include: "Include",
      // A box's name for a screen reader: "Include INV-2026-0281", and the amount field beside it.
      includeOne: "Include {number}",
      apply: "Apply",
      applyTo: "Apply to {number}",
      invoice: "Invoice",
      due: "Due",
      owed: "Owed",
      // Under an invoice's number on a phone, where the Owed column is hidden: "Owes $2,420.00".
      owes: "Owes {amount}",
      // After what an invoice was for, the late fees standing on it, which the payment pays with it.
      withFees: "with a {amount} late fee | with {amount} in late fees",
      // Under an invoice: "93 days late", "in 10 days", "due today".
      daysLate: "{n} days late | {n} day late | {n} days late",
      filled: "Filled oldest first. Change any amount, or untick an invoice.",
      clearAll: "Clear all",
      // What the amount brings beyond what the invoices take: "Keep $75.00 as account credit", or "Mark $75.00 to give
      // back".
      leftOver: "What is left over",
      keepCredit: "Keep {amount} as account credit",
      keepCreditHelp: "It comes off their next invoice on its own.",
      keepCreditHelpOn: "It comes off their next invoice on its own, on {day}.",
      markGiveBack: "Mark {amount} to give back",
      markGiveBackHelp: "Listed under Refunds until it is returned.",
      stillOwed: "What is still owed",
      // A payment smaller than what is owed: "$1,499.00 is still owed after this. …"
      stillOwedBody: "{amount} is still owed after this. Reminders carry on for what is left.",
      stillOwedLate:
        "{amount} is still owed after this. Reminders carry on for what is left, and an overdue invoice stays overdue until it is paid in full.",
      // What the amount and the shares do not agree on, said before the payment can be recorded.
      overApplied: "That applies {applied}, more than the {amount} received.",
      overOwed: "{number} is owed {owed}, so no more than that can go to it.",
      summary: "Summary",
      received: "Received",
      // A line of the summary for each invoice: "To INV-2026-0281".
      to: "To {number}",
      credit: "Account credit",
      giveBack: "To give back",
      owedAfter: "Owed after this",
      // The button, with the amount: "Record $1,000.00".
      recordAmount: "Record {amount}",
      recordPayment: "Record payment",
      // The switch over the button: "Email a receipt to office@harborpine.example and 2 others".
      emailReceipt: "Email a receipt to {to}",
      startNote: "Choose the customer and type the amount. The receipt is emailed when it is recorded.",
      // Under the button: "It takes the number PAY-2026-0415."
      takesNumber: "It takes the number {number}.",
      takesNumberPortal: "It takes the number {number}, and shows in their portal at once.",
      recorded: "{number} recorded: {amount} from {customer}.",
    },
    // Recording a payment towards one invoice, in a window over it.
    dialog: {
      title: "Record a payment",
      amount: "Amount",
      // Under the amount: "Balance $2,337.30".
      balance: "Balance {amount}",
      paidOn: "Paid on",
      how: "How",
      reference: "Reference",
      optional: "(optional)",
      cancel: "Cancel",
      emailReceipt: "Email a receipt to {to}",
      recordAmount: "Record {amount}",
      record: "Record payment",
      recorded: "{number} recorded: {amount} towards {invoice}.",
    },
    // Giving back money from a payment, in a window over its page or its invoice's.
    refund: {
      title: "Refund a payment",
      // What it was: "$150.00, paid Dec 3 by Check 3134.", or with the card fee it carried on top: "$950.00 and a $28.50
      // card fee, paid Dec 1 by Visa ••4242.", or PayPal's: "$2,337.30 and a $81.81 PayPal fee, paid Dec 3 by PayPal."
      paid: "{amount}, paid {day} by {how}.",
      paidWithFee: "{amount} and a {fee} card fee, paid {day} by {how}.",
      paidWithPayPalFee: "{amount} and a {fee} PayPal fee, paid {day} by {how}.",
      // Once some has gone back: "$1,541.70 of it can still go back."
      left: "{amount} of it can still go back.",
      all: "All of it, {amount}",
      part: "Part of it",
      amount: "Amount",
      fee: "Give back the card fee too",
      payPalFee: "Give back the PayPal fee too",
      // What the payment provider keeps of its own on a refund, by its name.
      keeps: {
        stripe: "Stripe keeps its own fee on a refund either way.",
        dev: "The stand-in keeps no fee of its own.",
        paypal: "PayPal keeps its own fee on a refund either way.",
        dev_paypal: "The PayPal stand-in keeps its own fee on a refund either way.",
      },
      why: "Why",
      // Why money goes back, by the reason the API gives: the four the refund window offers, then three it never
      // does, which the Refunds tab still says: money given back at the payment provider, in its own dashboard, a
      // credit note's credit given back, for one whose credit note gave no reason, and money a payment's lost
      // dispute took back, which the provider took back for the card holder.
      reasons: {
        billed_by_mistake: "Billed by mistake",
        not_delivered: "Service not delivered",
        customer_asked: "Customer asked",
        other: "Other",
        at_provider: "Given back at the payment provider",
        credit_note: "A credit note's credit given back",
        dispute_lost: "Dispute lost",
      },
      note: "Note",
      optional: "(optional)",
      byHand:
        "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went.",
      // Where a payment made online goes back: "The money goes back to Visa ••4242 in 5 to 10 days."; one paid with
      // PayPal, to the account it came from, when PayPal said which: "The money goes back to stay@blueheroninn.example
      // through PayPal."
      toCard: "The money goes back to {card} in 5 to 10 days.",
      throughPayPalTo: "The money goes back to {email} through PayPal.",
      throughPayPal: "The money goes back through PayPal.",
      dueAgain: "The invoice becomes due again unless you also void it.",
      dueAgainMany: "It comes off the invoices it paid, the last first, which become due again for it.",
      cancel: "Cancel",
      refundAmount: "Refund {amount}",
      refund: "Refund",
      // Once given back: "$50.00 of PAY-2026-0414 refunded."
      done: "{amount} of {number} refunded.",
    },
    // Charging a customer's saved card, bank account or PayPal account for all that an invoice still owes, in a window
    // over the invoice, with the customer's agreement: "Charge Visa ••4242", "Charge PayPal", or with several saved,
    // the kinds there are.
    charge: {
      title: "Charge {method}",
      titleSome: {
        card: "Charge a saved card",
        bank_account: "Charge a saved bank account",
        paypal: "Charge a saved PayPal account",
        both: "Charge a saved card or bank account",
        cardPayPal: "Charge a saved card or PayPal account",
        bankPayPal: "Charge a saved bank account or PayPal account",
        all: "Charge a saved card, bank account or PayPal account",
      },
      // Why it may be charged, and only so: "Harbor & Pine Dental saved this card in the portal. It is charged for this
      // invoice only with their agreement."
      saved: {
        card: "{customer} saved this card in the portal. It is charged for this invoice only with their agreement.",
        bank_account:
          "{customer} saved this bank account in the portal. It is charged for this invoice only with their agreement.",
        paypal:
          "{customer} saved this PayPal account in the portal. It is charged for this invoice only with their agreement.",
        some: "{customer} saved these in the portal. One is charged for this invoice only with their agreement.",
      },
      // With several saved, one is chosen under "Charge", each by its name, a card with its expiry: "Visa ••4242 ·
      // expires 08/28".
      which: "Charge",
      expires: "{method} · expires {date}",
      balance: "Invoice balance",
      now: "Charged now",
      // A bank account's payment takes days to clear, as the invoice then shows it.
      clears:
        "A bank payment takes a few business days to clear. The invoice shows it clearing until the bank confirms it.",
      agreed: "{contact} agreed to this charge, by phone or in writing",
      // Why the tick matters, by the payment provider that would be asked to charge.
      agreedHelp: {
        stripe: "Stripe treats a charge the customer did not agree to as unauthorized, and it can be disputed.",
        paypal: "PayPal treats a charge the customer did not agree to as unauthorized, and it can be disputed.",
        other: "A charge the customer did not agree to is unauthorized, and it can be disputed.",
      },
      // A charge the bank declined, the first sentence in bold: "The card was declined. The bank said there isn't enough
      // money in it, and nothing was charged." What the bank said is by the payment provider's code, and a code these
      // words do not know is said as a plain decline. A bank that wants the payment approved wants the customer there to
      // approve it, which a charge cannot be: they pay the invoice themselves. PayPal declining a PayPal account says so
      // in PayPal's words, which have codes of their own.
      declined: {
        card: "The card was declined.",
        bank_account: "The bank declined this payment.",
        paypal: "PayPal declined this payment.",
        saidPayPal: {
          authentication_required:
            "PayPal wants {contact} to approve this payment themselves, and nothing was charged. They can pay the invoice in the portal.",
        },
        said: {
          card_declined: "Nothing was charged.",
          insufficient_funds: "The bank said there isn't enough money in it, and nothing was charged.",
          expired_card: "The bank said the card has expired, and nothing was charged.",
          authentication_required:
            "The bank wants {contact} to approve this payment themselves, and nothing was charged. They can pay the invoice in the portal.",
        },
      },
      cancel: "Cancel",
      chargeAmount: "Charge {amount}",
      charging: "Charging…",
      // Once it is done, over the invoice: "PAY-2026-0412 charged: $2,407.42 to Visa ••4242."; a bank payment started:
      // "PAY-2026-0412 started: $2,337.30 from Ledyard Bank ••3307, clearing in a few business days."; or a card the
      // payment provider is still working on.
      charged: "{number} charged: {amount} to {method}.",
      started: "{number} started: {amount} from {method}, clearing in a few business days.",
      processing: "The charge to {method} is still going through. The invoice shows the payment once it does.",
    },
    // Applying a customer's account credit to an invoice of theirs, in the drawing's window over it: what they have, and
    // the payments it came from ("Summit Peak HOA has $150.00 of credit from PAY-2026-0012."); how much, the most there
    // is or the invoice can take to start with; and what is left of each after.
    credit: {
      title: "Apply account credit",
      has: "{customer} has {amount} of credit from {from}.",
      applyTo: "Apply to {number}",
      help: "Balance {balance}. What is left stays as credit for the next invoice.",
      // While a bank payment towards it is clearing, which it does not take the place of: "Balance $120.00, $50.00 of
      // it clearing. …".
      helpClearing: "Balance {balance}, {clearing} of it clearing. What is left stays as credit for the next invoice.",
      tooMuch: "No more than {amount} can be applied.",
      leftAfter: "Credit left after",
      balanceAfter: "Invoice balance after",
      cancel: "Cancel",
      apply: "Apply",
      applyAmount: "Apply {amount}",
      applying: "Applying…",
      // Once it is done, over the invoice: "$120.00 of account credit applied to INV-2026-0432."
      applied: "{amount} of account credit applied to {number}.",
    },
  },

  // ---- credit notes
  // A credit note gives a customer money back against what they were billed: applied to an invoice as it is issued, or
  // kept as their account credit, which comes off their next invoice on its own.
  creditNotes: {
    title: "Credit notes",
    new: "New credit note",
    // The line under the title: "7 credit notes this year · $150.00 held as account credit", without the credit while
    // nobody holds any.
    sub: "{notes} this year",
    subHeld: "{notes} this year · {amounts} held as account credit",
    notes: "{n} credit note | {n} credit notes",
    customers: "{n} customer | {n} customers",
    tabs: "Sections",
    notesTab: "Credit notes",
    creditTab: "Account credit",
    // The figures over the list, each with how many it counts under it.
    issued: "Issued this year",
    applied: "Applied to invoices",
    refunded: "Refunded",
    held: "Held as credit",
    // With no credit note yet, and nobody holding credit.
    none: "No credit notes yet",
    noneMore:
      "A credit note gives money back against an invoice: applied to an invoice, refunded to the card, or kept as credit for the next one.",
    // The list's columns. Where a credit note's credit went: kept, applied to an invoice on a day, or to several, with
    // what is left of one partly applied; refunded, to the card or bank account paid online ("Refunded to Mastercard
    // ••8812"), or by hand, on a day; or voided, on a day.
    number: "Credit note",
    customer: "Customer",
    issuedOn: "Issued",
    where: "Where it went",
    amount: "Amount",
    status: "Status",
    statuses: {
      open: "Open",
      applied: "Applied",
      refunded: "Refunded",
      void: "Void",
    },
    kept: "Kept as account credit",
    keptSub: "Comes off their next invoice",
    appliedTo: "Applied to {invoice}",
    appliedToMany: "Applied to {n} invoices",
    left: "{amount} still kept as credit",
    refundedTo: "Refunded to {to}",
    refundedByHand: "Refunded by hand",
    voided: "Voided",
    // Account credit: each customer holding credit, a row for each credit note with credit left and one for what their
    // payments left over; their next invoice, which it comes off on its own ("Jan 1, 2027, $120.00"); and Apply, to the
    // open invoice it can go to now, which a phone shortens to Apply.
    holders: "Customers holding credit",
    holdersSub: "Credit comes off the customer's next invoice on its own, or can be applied to an open one now.",
    from: "From",
    overpayment: "An overpayment",
    nextInvoice: "Their next invoice",
    nextOn: "{day}, {amount}",
    nextSub: "It comes off on its own",
    credit: "Credit",
    apply: "Apply",
    applyTo: "Apply to {number}",
    nothing: "—",
    nobody: "Nobody holds account credit.",
    // New credit note: what it is for, what happens to it, and what it comes to when issued.
    newView: {
      sub: "It takes the number {number} when issued.",
      crumb: "New",
      cancel: "Cancel",
      issue: "Issue credit note",
      issuing: "Issuing…",
      whatFor: "What it is for",
      customer: "Customer",
      chooseCustomer: "Choose a customer",
      invoice: "For invoice",
      optional: "(optional)",
      noInvoice: "None",
      invoiceOption: "{number} · {title}",
      reason: "Reason",
      reasonHelp: "Printed on the credit note the customer gets.",
      amount: "Amount",
      // The most it may come to, with its tax: the invoice's total, or what can be paid of the invoice now when that
      // is less and it is applied now.
      upToTotal: "Up to {amount}, the invoice's total",
      upToOwed: "Up to {amount}, what {number} can be paid now",
      tax: "Tax",
      taxable: "Taxable",
      notTaxable: "Not taxable",
      // Tax starts as the invoice's lines were: taxable when any of them was. Taxable takes the customer's rates
      // today off too: "Vermont sales tax 6% + Woodstock local tax 1%".
      taxHelpInvoice: "As the invoice's lines were. Taxable takes off {rates} too.",
      taxHelp: "Taxable takes off {rates} too.",
      taxNone: "{customer} pays no tax, so it takes none off.",
      whatHappens: "What happens to it",
      applyNow: "Apply it to {number} now",
      applyNowHelp: "The balance goes from {from} to {to}.",
      applyNoInvoice: "Apply it to an invoice now",
      applyNoInvoiceHelp: "Choose the invoice it is for to apply it now.",
      // Refund it goes back through the payment that paid the invoice it is for, or else the customer's latest, which
      // the help names with how it was paid: "Through PAY-2026-0301, paid Oct 2 by Mastercard ••8812." Nothing paid,
      // it cannot be chosen.
      refund: "Refund it",
      refundHelp: "Through {payment}, paid {day} by {how}.",
      refundNothingOn: "Nothing has been paid on {number} to refund.",
      refundNothing: "{customer} has paid nothing to refund.",
      // The most a refund may come to, with its tax: what the payment it goes back through paid.
      upToRefund: "Up to {amount}, what {number} can give back",
      keep: "Keep it as account credit",
      keepHelp: "It comes off their next invoice on its own.",
      email: "Email the credit note to {to}",
      emailSomebody: "Email the credit note to the customer",
      emailNowhere: "{customer} has no address their invoices go to, so it cannot be emailed.",
      whenIssued: "When issued",
      number: "Number",
      credit: "Credit",
      owesNow: "{number} owes now",
      owesAfter: "Owes after",
      keptAsCredit: "Kept as credit",
      // Where a credit note refunded as it is issued goes: "Refunded to Mastercard ••8812", or by hand.
      refundedTo: "Refunded to {to}",
      refundedByHand: "Refunded by hand",
      gaps: "Credit notes count up with no gaps; one issued by mistake is voided, never deleted.",
      issued: "Credit note {number} issued.",
    },
    // A credit note's page.
    view: {
      // The line under its number: whose it is, and why it was given.
      sub: "{customer} · {reason}",
      send: "Send",
      sending: "Sending…",
      pdf: "PDF",
      onItsWay: "{number} is on its way to {to}.",
      // Over one with credit left: where it goes on its own, as the next invoice is sent, and Apply.
      keptHead: "Kept as account credit.",
      keptNextUse: "{amount} comes off {customer}'s next invoice on its own, on {day}, or apply it now to {number}.",
      keptNext: "{amount} comes off {customer}'s next invoice on its own, on {day}.",
      keptUse: "{amount} comes off {customer}'s next invoice on its own, or apply it now to {number}.",
      kept: "{amount} comes off {customer}'s next invoice on its own.",
      applyTo: "Apply to {number}",
      // Over one used up: where it went, and how.
      appliedHead: "Applied in full",
      appliedSent: "{head} to {invoice} on {day}, the next invoice after it was issued.",
      appliedIssued: "{head} to {invoice} as it was issued.",
      appliedOn: "{head} to {invoice} on {day}.",
      appliedMany: "{head} to {invoices}, the last of them on {day}.",
      // Over one refunded: where the last of it went, and when, as drawn: "Refunded to Mastercard ••8812 on November 27,
      // 2026. Nothing is left to use."; or by hand.
      refundedHead: "Refunded",
      refundedTo: "{head} to {to} on {day}. Nothing is left to use.",
      refundedByHand: "{head} by hand on {day}. Nothing is left to use.",
      // Over a void one: who voided it, when, and what that took back.
      voidHead: "Void.",
      voidAlert:
        "{head} {who} voided it on {day}, taking back the {amount} left of it. The number {number} stays used.",
      // The credit note as the customer gets it, and what of it was used.
      document: "The credit note",
      creditTo: "Credit to",
      number: "Credit note",
      issued: "Issued",
      reason: "Reason",
      credit: "Credit",
      appliedLine: "Applied to {invoice}, {day}",
      refundedLine: "Refunded to {to}, {day}",
      refundedLineByHand: "Refunded by hand, {day}",
      voidedLine: "Voided, {day}",
      leftToUse: "Left to use",
      // The card beside it: what is left, that it was all used, what of it went back, or what voiding took back, with
      // Apply, Refund it and Void while any is left.
      creditLeft: "Credit left",
      used: "Used",
      refunded: "Refunded",
      takenBack: "Taken back",
      ofKept: "of {total}, kept for {customer}",
      all: "all {total}",
      of: "of {total}",
      download: "Download PDF",
      refundIt: "Refund it",
      void: "Void",
      // What happened to it, the latest first.
      history: "History",
      issuedKept: "{who} issued it, {amount} kept as credit",
      issuedIt: "{who} issued it",
      issuedApplied: "{who} issued it, applied to {invoice}",
      sentAgain: "{who} emailed it again",
      emailedTo: "Emailed to {to}",
      appliedItself: "Applied to {invoice} on its own",
      appliedItselfPart: "{amount} applied to {invoice} on its own",
      appliedBy: "{who} applied {amount} to {invoice}",
      appliedByCustomer: "{who} applied {amount} to {invoice} in the portal",
      appliedSome: "{amount} applied to {invoice}",
      // Refunded, as drawn: "Sam Ortiz refunded it to Mastercard ••8812", naming how much only when it was not all of
      // it, and the payment provider's word that the money went back: "Stripe confirmed the refund: charge.refunded".
      refundedItTo: "{who} refunded it to {to}",
      refundedItByHand: "{who} refunded it by hand",
      refundedPartTo: "{who} refunded {amount} of it to {to}",
      refundedPartByHand: "{who} refunded {amount} of it by hand",
      confirmed: "{provider} confirmed the refund: {type}",
      voided: "{who} voided it",
      // An invoice voided gives the credit note its share back, which a void one takes back too.
      givenBack: "{who} voided {invoice}, which gave {amount} back to it",
      givenBackVoid: "{who} voided {invoice}, and the {amount} it gave back was taken back too",
    },
    // Refund it, in a window over the page: how much goes back, through which payment, and how the money gets there.
    refunding: {
      title: "Refund {number}?",
      body: "{amount} goes back through {payment}, paid {day} by {how}.",
      // What the payment has no room for stays the customer's.
      rest: "The {amount} left stays as account credit.",
      cancel: "Cancel",
      refund: "Refund {amount}",
      done: "{amount} of {number} refunded.",
    },
    // Void, in a window over the page, its number typed to be sure, as an invoice's is.
    voiding: {
      title: "Void {number}?",
      body: "The {amount} left stops being account credit, and what invoices took of it stays with them. The number stays used, so the year’s numbers keep no gaps. This cannot be undone: to give credit again, issue a new credit note.",
      confirm: "Type {number} to confirm",
      cancel: "Cancel",
      void: "Void credit note",
      voided: "{number} is void.",
    },
  },

  // ---- your profile
  profile: {
    title: "Your profile",
    sub: "Signed in with a BillCycle password",
    subDirectory: "Signed in with the directory",
    localAccount: "Local account",
    directoryAccount: "Directory account",
    roleFromGroup:
      "Your role comes from the directory group {group}, checked each time you sign in, so it cannot be changed in BillCycle.",
    details: "Details",
    save: "Save changes",
    saved: "Saved.",
    name: "Name",
    username: "Username",
    usernameHelp: "You sign in with it",
    usernameHelpDirectory: "Your directory username, which you sign in with",
    email: "Email",
    emailHelp: "Where notices and password resets go",
    // The zone admin shows its times in: the business's, by its name once the page knows it, or one chosen here.
    timeZone: "Show times in",
    businessZone: "The business's time zone",
    businessZoneNamed: "The business's time zone ({zone})",
    fromDirectory: "From the directory",
    setInDirectory: "Name and email are set in the directory. A change there shows here at your next sign-in.",
    // A directory account's password card.
    directoryPassword: {
      lead: "Your password is managed by the directory.",
      rest: "BillCycle checks it with the directory and never keeps it. Change it where you change your computer sign-in, or ask whoever looks after the directory.",
    },
    password: "Password",
    changedOn: "Changed {day}",
    changedJustNow: "Changed just now",
    current: "Current password",
    newPassword: "New password",
    // The new password's rules, as Settings › Staff sign-in sets them; {page} is that page, a link for whoever may open
    // it.
    newHelp: "At least {n} characters. Common and leaked passwords are refused; {page} sets the rules.",
    newHelpCommonAllowed: "At least {n} characters; {page} sets the rules.",
    rulesPage: "Staff sign-in",
    again: "Type it again",
    mismatch: "The two copies do not match.",
    change: "Change password",
    changeNote: "Signs you out everywhere else.",
    changed: "Password changed.",
    signedOutOne: "You were signed out on your {device}.",
    signedOutMany: "You were signed out on {n} other devices.",
    sessions: "Where you are signed in",
    // As Settings › Staff sign-in has it: "A session ends after 1 hour unused, and after 12 hours at most."
    sessionsSub: "A session ends after {idle} unused, and after {longest} at most.",
    youAreHere: "You are here",
    signedIn: "Signed in {when} · {ip}",
    signOut: "Sign out",
    signOutOthers: "Sign out everywhere else",
    emails: "Emails to you",
    quoteNotices: "A quote is approved or declined",
    autopayNotices: "Autopay fails",
    // Two-step sign-in, while it is on for all staff.
    twoStep: {
      title: "Two-step sign-in",
      on: "On",
      notSetUp: "Not set up",
      asks: "Each sign-in asks for a code from your authenticator app",
      notYet: "You have not set it up yet",
      notYetHelp: "Set it up now, or your next sign-in asks you to.",
      // "You turned it on for all staff on Nov 20, in Settings › Staff sign-in." {page} is that page, a link for
      // whoever may open it.
      turnedOn: "{who} turned it on for all staff on {day}, in {page}.",
      isOn: "It is on for all staff, in {page}.",
      you: "You",
      page: "Settings › Staff sign-in",
      codesFrom: "Codes from",
      app: "An authenticator app",
      backupCodes: "Backup codes",
      left: "None left | 1 left, which works once | {n} left, each works once",
      noneLeft: "You have used all your backup codes. Make new ones, so that a lost phone does not lock you out.",
      lost: "Lost your phone? Sign in with a backup code, or ask an Admin to reset your two-step sign-in.",
      newPhone: "Set up on a new phone",
      setUpNow: "Set up now",
      newCodes: "New backup codes",
      // Making new backup codes, in a window: what it does first, then the ten.
      newCodesLead:
        "Ten new codes, each of which works once in place of a code from your app. Your old ones stop working as soon as these are made.",
      make: "Make new codes",
      madeLead: "Your old backup codes have stopped working. These are shown only now: keep them somewhere safe.",
      // Codes that were made only once the person had gone on to another page, said there.
      unseen: "Your new backup codes were not shown.",
      unseenMore:
        "You left the page before they were ready, and your old ones have stopped working. Make new ones on Your profile.",
      done: "Done",
    },
  },

  // ---- settings
  settings: {
    title: "Settings",
    groups: {
      business: "Business",
      billing: "Billing",
      customers: "Customers",
      system: "System",
    },
    general: "General",
    branding: "Branding",
    invoicing: "Invoices & quotes",
    taxes: "Taxes",
    payments: "Payments",
    // By the section's name, as Activity names a section that changed.
    autopay: "Autopay & retries",
    late_fees: "Late fees",
    custom_fields: "Custom fields",
    portal: "Customer portal",
    templates: "Email templates",
    mail: "Sending mail",
    signin: "Staff sign-in",
    team: "Team",
    roles: "Roles",
    server: "Server",
    data: "Import & export",
    // Beside a section in the side nav that reports on something, for those who cannot see its dot.
    health: {
      warn: "Needs attention",
      danger: "Failing",
    },
    // A secret setting's control, such as the mail server's password.
    secret: {
      sealed: "Saved and sealed: it is never shown",
      replace: "Replace",
      keep: "Keep the saved one",
    },
    // Under a setting's control: where its value came from.
    source: {
      env: "Set in the server's environment, so it is changed there",
      // What a release is built with, such as the mode it runs in.
      built: "Built in, so nothing on the server changes it",
      notSaved: "Not saved yet",
      was: "· was {value}",
      setBy: "Set by {who}, {when}",
      changed: "Changed by {who}, {when} · default {value}",
      reset: "Reset",
      default: "Default: {value}",
    },
    recent: "Asks you to sign in again",
    // The bar at the foot of a settings page that saves it.
    save: {
      idle: "Every change here is saved when you press Save, and logged under Activity.",
      readOnly: "Your role can look at these settings, not change them.",
      unsaved: "{n} unsaved change | {n} unsaved changes",
      discard: "Discard",
      save: "Save changes",
      saved: "Saved.",
    },
  },
  general: {
    sub: "The business's own details, its time zone, and the currency and language customers are billed and written to in.",
    // Text left empty, said in a sentence ("Default: none", "· was none") and in its field.
    none: "none",
    nonePlaceholder: "None",
    business: "Your business",
    businessAbout: "Printed on every invoice, quote, receipt and statement, and shown in the portal.",
    businessName: "Business name",
    businessNameHelp: "What customers see in the portal, and in the From line of every email.",
    legalName: "Legal name",
    legalNameHelp: "Printed on documents, above the address.",
    address: "Address",
    addressHelp: "Printed on documents. Checks are mailed here.",
    addressWhy: "documents already sent keep the old address",
    taxNumber: "Tax number",
    taxNumberHelp: "Your sales tax account number, EIN or VAT number, printed under the address when it is set.",
    reach: "How customers reach you",
    reachAbout: "On documents, at the foot of every email, and in the portal.",
    billingEmail: "Billing email",
    billingEmailHelp: "Where replies to BillCycle's emails go, unless Sending mail says otherwise.",
    phone: "Phone",
    website: "Website",
    time: "Time and dates",
    timeZone: "Time zone",
    timeZoneHelp:
      "Due dates, the morning run of subscriptions, and reminders follow it. Every time in BillCycle is shown in it.",
    zoneNamed: "{name} · {zone}",
    otherZones: "Other time zones",
    dates: "Dates",
    datesHelp: "How dates are written in English. Each other language writes them its own way.",
    dateFormat: "Date format",
    // Each way of writing a date, in a sentence, with today written that way.
    datesAs: {
      month_day_year: "the month first, as in {example}",
      day_month_year: "the day first, as in {example}",
      numeric: "in figures, as in {example}",
      iso: "the year first, as in {example}",
    },
    weekStart: "Weeks start on",
    weekStartHelp: "For timesheets, and the weeks on reports.",
    weekStartLabel: "First day of the week",
    money: "Currency and language",
    moneyAbout: "Each customer is billed in one currency and written to in one language.",
    currency: "Currency",
    currencyHelp:
      "One currency for everyone, or each customer chooses theirs. Reports total each currency on its own, and nothing is converted.",
    currencyOption: "{name} · {code}",
    one: "One currency for everyone",
    oneHelp:
      "Every customer is billed in it and pays in it, and staff can't choose another for a customer. A card or PayPal account in another currency still pays: the customer's bank or PayPal converts the payment.",
    oneLabel: "The currency for everyone",
    choose: "Let customers choose",
    chooseHelp:
      "Each customer chooses from the currencies offered, in the portal, until their first invoice. Staff can choose for them too.",
    chooseWhy: "customers with no invoice yet can choose their currency from their next sign-in",
    offered: "Currencies offered",
    startsInIt: "New customers start in it",
    add: "Add a currency",
    addLabel: "The currency to offer",
    startIn: "New customers start in",
    // The rule in a sentence, after "Default:" or "· was".
    ruleOne: "one currency for everyone, {name}",
    ruleChoose: "customers choose from {names}",
    noConversion: "Nothing is converted.",
    noConversionMore:
      "A customer who chooses {name} is billed in {name}, at the amounts staff set on their quotes, subscriptions and invoices. If they change currency after staff set amounts, staff are told on Home, and the first invoice waits for amounts in the new currency. Once a customer has an invoice, their currency stays.",
    language: "Language",
    languageHelp: "Of a new customer's documents, emails and portal.",
    languageLabel: "Language for new customers",
    // How many customers on the lists each currency and language has: "In use: US dollar · 39 customers".
    inUse: "In use: {list}",
    inUseOne: "{name} · {n} customers | {name} · {n} customer | {name} · {n} customers",
    // Asked before a new time zone is saved.
    zone: {
      title: "Change the time zone to {zone}?",
      later: "Everything BillCycle does at a time of day happens {amount} later than it does now.",
      earlier: "Everything BillCycle does at a time of day happens {amount} earlier than it does now.",
      same: "Everything BillCycle does at a time of day happens at the same moment as it does now.",
      hours: "{n} hours | an hour | {n} hours",
      minutes: "{n} minutes | a minute | {n} minutes",
      hoursAndMinutes: "{hours} and {minutes}",
      run: "The subscription run issues the day's invoices at {time} {zone}.",
      due: "A due date stays the same date, and ends at midnight {zone}.",
      reminders: "Reminders and autopay tries go out at their usual hour, {zone} time.",
      history: "Times already in the history keep the moment they happened, shown in {zone} time.",
      portal: "Customers see times in the portal in this zone too.",
      change: "Change to {zone}",
    },
  },
  // Settings › Branding: the business's logo, a light version of it for dark grounds, its icon, the accent colour of
  // what customers press and follow, and Powered by BillCycle at the foot once the business's own logo is in use.
  branding: {
    sub: "How {name} looks to customers: the logo, and the colour of buttons and links.",
    logoSection: "Logo",
    logoAbout: "On documents, emails and the portal's bar.",
    logo: "Logo",
    logoHelp:
      "For light grounds: documents, emails, and the portal in light mode. Until one is uploaded, they carry BillCycle's logo.",
    logoNow: "On documents now, until you upload yours",
    yourLogo: "your logo",
    hint: "SVG, or PNG at least 400 pixels wide",
    replace: "Replace",
    useBillCycle: "Use BillCycle's logo",
    logoDark: "Logo for dark grounds",
    logoDarkHelp: "A light version, for the portal in dark mode. Without one, the logo sits on a white tile there.",
    aLightVersion: "a light version",
    icon: "Icon",
    // Mail apps show a sender's picture only from the domain's own records, which BillCycle cannot set, so the icon is
    // the browser tab's alone.
    iconHelp: "Square: in the browser's tab.",
    addIcon: "Add an icon",
    colour: "Colour",
    colourAbout:
      "Buttons, links and highlights in the portal, on emailed links and in emails. Admin keeps BillCycle's colours.",
    accent: "Accent colour",
    accentSignal: "BillCycle's signal blue.",
    accentTyped: "Typed in from a brand guide.",
    contrast: "Contrast check",
    contrastHelp:
      "Text on a button, and a link on the page, must stand 4.5 times apart from their ground for everyone to read them.",
    onLight: "On light pages, {hex}",
    onDark: "On dark pages, {hex}",
    onDarkLighter: "On dark pages, {hex}, a lighter shade",
    passes: "Passes",
    tooFaint: "Too faint",
    lightPages: "Light pages",
    darkPages: "Dark pages",
    // The previews' button and link, as the portal has them; the amount is an example, in the business's currency.
    pay: "Pay {amount}",
    seeInvoices: "See invoices",
    workedOut: "Worked out from the colour as typed",
    // The contrast check's line while the colour cannot be read.
    unreadable: "Write the colour as # and six hex digits, such as #2F5BFF.",
    // The alert under a colour too faint on light pages; {shade} is the shade's swatch and its colour, "▢ #197F64".
    faint: "Too faint on light pages.",
    faintMore: "White on {hex} is {ratio}. The nearest shade that passes is {shade}, at {passing}.",
    use: "Use {hex}",
    // Why the save bar waits.
    faintWhy: "pick a colour that passes the contrast check",
    unreadableWhy: "write the colour as # and six hex digits",
    powered: "Powered by BillCycle",
    foot: "At the foot",
    footOwn:
      "Shown at the foot of the portal, documents and emails, because your own logo is in use. It links to BillCycle on GitHub.",
    footDefault:
      "Shown at the foot of the portal, documents and emails once your own logo is in use. While BillCycle's logo is up top, it would say the same thing twice.",
    footBusiness: "{name} · {email}",
    notShown: "Not shown",
    always: "Always, with your own logo",
    // A picture as it is described for those who cannot see it.
    alt: {
      logo: "Your logo",
      logo_dark: "Your logo for dark grounds",
      icon: "Your icon",
    },
    // What a setting holds, in words: "Default: BillCycle's logo", "· was your logo", and on Activity, where a picture
    // is named by its file.
    said: {
      billcycleLogo: "BillCycle's logo",
      billcycleIcon: "BillCycle's icon",
      none: "none",
      logo: "your logo",
      logo_dark: "your light version",
      icon: "your icon",
      signalBlue: "{hex}, signal blue",
      uploaded: "Uploaded file {n}",
    },
  },
  // Settings › Taxes, the windows that change its states and rates, and the words every page says tax in.
  // Settings › Invoices & quotes. {year}, {number} and {customer}, which the forms hold as themselves, are given to a
  // message as values, as a message cannot hold braces of its own.
  invoicing: {
    sub: "How documents are numbered, the terms they carry, what they say, and the PDF.",
    numbers: "Numbers",
    // Invoices, quotes, credit notes and payments each have a count. A document takes its number as it is sent, first
    // saved, issued or recorded, so the year is the one it takes its number in.
    numbersAboutYearly:
      "Each counter counts on its own. {year} is the year the document takes its number, and {number} its place in that year.",
    numbersAboutOnward:
      "Each counter counts on its own. {year} is the year the document takes its number, and {number} its place in the count.",
    invoiceNumbers: "Invoice numbers",
    formLabel: "Invoice numbers, form",
    digitsLabel: "Digits",
    digits: "{n} digits | {n} digit | {n} digits",
    // The next number as the form is typed, under it: "Next: INV-2026-0436".
    next: "Next: {number}",
    // The form and its digits in words, as the row's source line says them.
    formSaid: "{form}, {digits}",
    formNote: "Invoices already sent keep their numbers. The new form starts with the next one, {number}.",
    formNoteNoNumber: "Invoices already sent keep their numbers. The new form starts with the next one.",
    // The payment number's row, as the invoice number's: its form and digits, and the next under them.
    paymentNumbers: "Payment numbers",
    // The receipt shares the payment's number, as the next payment's would: "… as RCT-2026-0415."
    paymentNumbersHelp: "Each receipt has the same number, as {number}.",
    paymentNumbersHelpNoNumber: "Each receipt has the same number.",
    paymentFormLabel: "Payment numbers, form",
    paymentFormNote: "Payments already recorded keep their numbers. The new form starts with the next one, {number}.",
    paymentFormNoteNoNumber: "Payments already recorded keep their numbers. The new form starts with the next one.",
    // The quote number's row, as the credit note number's, under the invoice's as drawn. A quote takes its number when
    // it is first saved, so the note speaks of quotes saved.
    quoteNumbers: "Quote numbers",
    quoteFormLabel: "Quote numbers, form",
    quoteFormNote: "Quotes already saved keep their numbers. The new form starts with the next one, {number}.",
    quoteFormNoteNoNumber: "Quotes already saved keep their numbers. The new form starts with the next one.",
    // The credit note number's row, as the payment number's, between the quote's and the payment's as drawn.
    creditNoteNumbers: "Credit note numbers",
    creditNoteFormLabel: "Credit note numbers, form",
    creditNoteFormNote:
      "Credit notes already issued keep their numbers. The new form starts with the next one, {number}.",
    creditNoteFormNoteNoNumber:
      "Credit notes already issued keep their numbers. The new form starts with the next one.",
    why: "numbers already sent stay as they are",
    restart: "Start again each year",
    // When a year starts, by the business's time zone: its name, or its own when it has none.
    restartHelp: "On January 1, {zone} time, each counter starts again at 1.",
    restartHelpZone: "On January 1 in the {zone} time zone, each counter starts again at 1.",
    on: "on",
    off: "off",
    nextInvoice: "Next invoice number",
    nextInvoiceHelp: "Can go up, never down, so no number is ever used twice.",
    raise: "Raise it",
    nextInOrder: "the next in order",
    raisedBy: "Raised by {who}, {when}",
    noGaps: "No gaps",
    noGapsHelp:
      "A draft takes its number only when it is sent, and a sent invoice can be voided but never deleted. So each number is used once, in order.",
    alwaysOn: "Always on",
    numbered:
      "No invoices numbered yet this year | {n} invoice numbered this year, none missing | {n} invoices numbered this year, none missing",
    // Numbers below the next that no invoice holds: raised past, or left by an import whose numbers had gaps.
    skipped: "{n} skipped",
    terms: "Terms",
    paymentTerms: "Payment terms",
    paymentTermsHelp: "Where a new customer starts. A customer’s own terms win.",
    // With customers, how many are on each terms: "… win: 25 are on Net 15 and 15 on Net 30."
    paymentTermsHelpIn: "Where a new customer starts. A customer’s own terms win: {list}.",
    termsFirst: "{n} are on {terms} | {n} is on {terms} | {n} are on {terms}",
    termsMore: "{n} on {terms}",
    // How long a quote is good for, which sets a new quote's Valid until, under the payment terms as drawn.
    quoteDays: "Quotes are good for",
    quoteDaysHelp: "After that a quote is Expired, and cannot be approved until it is sent again.",
    quoteDaysLabel: "Days a quote is good for",
    days: "days",
    quoteDaysSaid: "{n} days | {n} day | {n} days",
    // The deposit a new quote starts with, as a percent of its one-time total, under how long a quote is good for.
    quoteDeposit: "Deposit on a new quote",
    quoteDepositHelp: "Where a new quote starts. Each quote can ask for its own.",
    quoteDepositLabel: "Deposit",
    percentSaid: "{n}%",
    documentsSay: "What documents say",
    note: "Note on invoices",
    noteHelp: "At the foot of every invoice. A subscription can add its own.",
    // What a customer agrees to as they approve a quote: while the setting is empty, BillCycle's own words, termsWords.
    quoteTerms: "Terms on quotes",
    quoteTermsHelp: "Shown above Approve, and agreed to with the customer's typed name.",
    ownTerms: "BillCycle's wording",
    termsWords: "Approving this quote accepts the work and the prices above. What approving starts is listed with it.",
    // How an invoice sent now says to pay it, word for word, which is changed on Payments and General, not here; while
    // it says nothing, neither a way to pay online nor an address for checks: "Nothing, until a way to pay online is
    // offered or the business has an address for checks."
    howToPay: "How to pay",
    howToPayHelp: "Written from Payments and General, so it always matches what is offered.",
    howToPayNone: "Nothing, until a way to pay online is offered or the business has an address for checks.",
    followsPayments: "Follows Payments",
    none: "none",
    pdf: "PDF",
    paper: "Paper",
    papers: {
      letter: "Letter",
      a4: "A4",
    },
    attach: "Attach the PDF to emails",
    attachHelp: "The email links to the invoice either way.",
    attachSwitch: "Attach the PDF",
    fileName: "File name",
    // The next invoice's file name, to a customer, as the form being typed gives it: "As INV-2026-0436 Harbor & Pine
    // Dental.pdf". Until there is a number to write, or a customer for a form that names one, what the names stand for.
    fileNameAs: "As {name}",
    fileNameHelp: "{number} is the invoice’s number, and {customer} the name of the customer it is to.",
    stamps: "Stamps",
    stampsHelp: "Overdue and Void, pressed beside who the bill is to, as on screen.",
    stampsSwitch: "Stamp documents",
    // The window that raises the next invoice number. The places are written as the number has them: "0436".
    raiseTitle: "Raise the next invoice number",
    raiseBody: "The next invoice will be {number}. A number can go up, never down, so none is used twice.",
    nextNumber: "Next number",
    skips: "{first} to {last} are skipped, and Activity records that they were skipped on purpose.",
    skipsOne: "{first} is skipped, and Activity records that it was skipped on purpose.",
    skipsAny: "The numbers between are skipped, and Activity records that they were skipped on purpose.",
    raiseTo: "Raise to {n}",
    typeNumber: "Type the number the next invoice takes, in digits.",
    raised: "The next invoice is now {number}.",
  },
  taxes: {
    sub: "Where tax is charged and at what rate, how it is worked out, and the customers who pay none.",
    howCharged: "How tax is charged",
    taxBy: "Tax by",
    byLocation: "By location",
    byLocationHelp:
      "Each customer pays the rates where their billing address is: the state’s or the country’s, and the town’s where it adds one.",
    oneRate: "One rate everywhere",
    oneRateHelp: "The same rates for every customer, wherever they are.",
    where: "Where a customer is",
    whereHelp:
      "Read from the billing address on the customer: the country, the state or region, and the town for a local rate.",
    fromAddress: "From the billing address",
    always: "How BillCycle always works",
    // What choosing one rate everywhere would do, before it is saved.
    oneRateStart:
      "With one rate, every customer’s taxable lines take {rate}, wherever they are: the one customer where no tax is charged now would start paying it, unless exempt. Invoices already sent keep their tax. | With one rate, every customer’s taxable lines take {rate}, wherever they are: the {n} customers where no tax is charged now would start paying it, unless exempt. Invoices already sent keep their tax.",
    oneRateStartIn:
      "With one rate, every customer’s taxable lines take {rate}, wherever they are: the one customer in {places}, where no tax is charged now, would start paying it, unless exempt. Invoices already sent keep their tax. | With one rate, every customer’s taxable lines take {rate}, wherever they are: the {n} customers in {places}, where no tax is charged now, would start paying it, unless exempt. Invoices already sent keep their tax.",
    oneRateSame:
      "With one rate, every customer’s taxable lines take {rate}, wherever they are. Invoices already sent keep their tax.",
    oneRateNone: "No rate is added yet: until one is, no customer pays tax. Invoices already sent keep their tax.",
    why: "invoices already sent keep their tax",
    // The states the business collects sales tax in.
    unitedStates: "United States",
    unitedStatesAbout:
      "Each state where the business is registered to collect sales tax. In the others, no tax is charged.",
    noStates: "No state is listed, so customers in the United States pay no tax.",
    state: "State",
    rate: "Rate",
    registration: "Registration",
    customers: "Customers",
    actions: "Actions",
    noRate: "None",
    noSalesTax: "No sales tax",
    plusFirst: "Plus {rate} local tax in {towns}",
    plusMore: "{rate} in {towns}",
    more: "{n} more",
    there: "{rate} there",
    from: "{rate} from {date}",
    notNeeded: "Not needed",
    notGiven: "Not given",
    change: "Change",
    // Change and Edit beside a state, and Edit beside a rate, as a screen reader names them.
    changeState: "Change {state}",
    edit: "Edit",
    elsewhere: "Everywhere else",
    elsewhereIn: "Not registered, so no tax: {places}",
    elsewhereNone: "Not registered, so no tax",
    noPlace:
      "{n} customers with no state or country given | {n} customer with no state or country given | {n} customers with no state or country given",
    inTownsOf:
      "No customers are in a town with {state}’s local tax. | {n} customer is in a town with {state}’s local tax. | {n} customers are in a town with {state}’s local tax.",
    inTowns:
      "No customers are in a town with a local tax. | {n} customer is in a town with a local tax. | {n} customers are in a town with a local tax.",
    addRegion: "Add a state or region",
    // The European Union's VAT, charged in all of its countries under one number.
    eu: "EU VAT",
    euAbout: "For customers in the European Union.",
    euOff:
      "Off: no customer is in the EU. | Off: the one customer in the EU pays no tax. | Off: the {n} customers in the EU pay no tax.",
    euOn: "No customer is in the EU yet. | {n} customer is in the EU. | {n} customers are in the EU.",
    euCharge: "Charge VAT",
    euChargeHelp: "To customers whose billing address is in an EU country.",
    euChargeSwitch: "Charge EU VAT",
    euNumber: "Your VAT number",
    euNumberHelp: "Printed on every invoice to an EU customer.",
    euNone: "None",
    euConsumers: "Consumers in other EU countries",
    euConsumersHelp: "Which country’s rate they pay.",
    euTheirs: "The rate of their own country",
    euOurs: "The rate of your own country, {country}",
    euOursUnknown: "The rate of your own country",
    euOursHelp:
      "While what you sell to consumers in other EU countries comes to less than 10,000 euros a year, or when it is taxed where you are.",
    euRates: "Rates by country",
    euRatesHelp: "A consumer pays the rate of their own country.",
    euRatesOurs: "Every consumer pays the rate of your own country.",
    euCustomers: "{n} customer | {n} customers",
    euStandard: "Standard rate {rate}",
    euShowAll: "Show the other {n}",
    euShowFew: "Show fewer",
    euInAll: "{n} countries in all",
    euChanged: "Changed for {countries}",
    euUseStandard: "Use the standard {rate}",
    euReset: "{tax} is back at its standard rate, {rate}.",
    euReverse: "Business customers",
    euReverseHelp: "A business with a VAT number accounts for the VAT itself.",
    euReverseSwitch: "Reverse charge for a VAT number",
    euReverseMore: "No VAT is charged. The invoice shows both VAT numbers and says the customer accounts for the VAT.",
    euRegionHelp:
      "{country}’s VAT is charged under EU VAT. Name a region that has taxes of its own instead, such as the Canary Islands.",
    vat: "VAT",
    // A place outside the European Union and the United States that leaves its taxes to a customer with a Tax ID.
    reverse: "Reverse charge for a Tax ID",
    reverseHelp:
      "A customer there with a Tax ID is charged none. The invoice shows it and says they account for the tax themselves.",
    // The countries outside the United States the business collects tax in, each with its taxes by name.
    otherCountries: "Other countries",
    otherCountriesAbout:
      "Each country, or region of one, where the business is registered to collect a tax such as VAT or GST.",
    noCountries: "None is listed, so customers outside the United States pay no tax.",
    noCountriesButEu: "None is listed, so customers outside the United States and the European Union pay no tax.",
    place: "Place",
    tax: "Tax",
    salesTax: "Sales tax",
    // Under a whole country with regions listed by themselves: "Except Quebec and Ontario".
    except: "Except {places}",
    addCountry: "Add a country",
    // Add a state or region, and Edit of a state listed.
    editRegion: "Edit {state}",
    country: "Country",
    chooseCountry: "Choose a country",
    province: "Province",
    region: "Region",
    regionOptional: "(optional)",
    regionHelp:
      "Only for a region with taxes of its own, such as the Canary Islands. They take the place of the country’s.",
    allOf: "All of {country}",
    // A tax of a place outside the United States, which may charge several.
    taxNumbered: "Tax {n}",
    taxPlaceholder: "VAT",
    numberPlaceholder: "As invoices should print it",
    takeOffTax: "Take {tax} off",
    addTax: "Add another tax",
    filledIn: "The standard rate as of {date} is filled in. Check it before adding it.",
    rateByChange: "A listed tax’s rate changes from a day, with Change.",
    thereNow: "No customers are there yet | {n} customer is there | {n} customers are there",
    registrationNumber: "Registration number",
    registrationPlaceholder: "As the state issued it",
    localRates: "Local rates",
    localRate: "Local rate {n}",
    town: "Town",
    takeOffTown: "Take {town} off",
    addTown: "Add a town",
    localRatesHelp: "For a town that adds its own rate, as some Vermont towns do.",
    addNote:
      "Customers whose billing address is there are charged it from today. Invoices already sent keep their tax.",
    editNote: "Invoices issued from today use the towns’ rates as saved. Invoices already sent keep their tax.",
    editPlaceNote: "Invoices issued from today use the taxes as saved. Invoices already sent keep theirs.",
    addState: "Add state",
    addOneRegion: "Add region",
    addOneCountry: "Add country",
    save: "Save",
    takeOff: "Take off the list",
    keepIt: "Keep it",
    takeItOff: "Take it off",
    removeAsk: "Take {state} off the list?",
    removeMore:
      "Customers there pay no sales tax from today, as everywhere not listed. Invoices already sent keep their tax.",
    // The same of a place outside the United States, and of a region whose country is listed too.
    removePlaceMore:
      "Customers there pay no tax from today, as everywhere not listed. Invoices already sent keep their tax.",
    removePartMore:
      "Customers there pay the taxes of the rest of {country} from today. Invoices already sent keep their tax.",
    regionAdded: "Added {state}.",
    regionAddedMore: "Its customers pay its sales tax from today.",
    placeAddedMore: "Its customers pay its tax from today.",
    regionSaved: "Saved {state}.",
    regionRemoved: "Took {state} off the list.",
    regionRemovedMore: "Its customers pay no sales tax from today.",
    placeRemovedMore: "Its customers pay no tax from today.",
    partRemovedMore: "Its customers pay the taxes of the rest of {country} from today.",
    // Change of a tax's rate from a day: "Change Vermont sales tax", "Change Quebec QST".
    changeTitle: "Change {tax}",
    newRate: "New rate",
    nowRate: "Now {rate}",
    fromDay: "From",
    fromHelp: "Invoices issued before keep {rate}",
    // A draft is taxed on the day it is issued, as is an invoice a subscription makes.
    changeFor:
      "Drafts, and invoices from subscriptions, issued from then on use the new rate; no customer is in {state} yet. | Drafts, and invoices from subscriptions, issued from then on use the new rate, for the one customer in {state}. | Drafts, and invoices from subscriptions, issued from then on use the new rate, for the {n} customers in {state}.",
    changeTowns: "The towns’ local rates stay as they are.",
    changeTownsRate: "The towns’ {rate} local tax stays as it is.",
    changeSent: "Invoices already sent keep the rate they were sent with.",
    // The open quotes the rate taxes, which show it until they are sent again: three by number and customer at most, and
    // past that two and how many more. "Open quotes QUO-2026-0090 (Harbor & Pine Dental), QUO-2026-0091 (Kestrel Law),
    // and 4 more show the rate they were sent with until they are sent again."
    quoteNamed: "{number} ({customer})",
    changeQuotes:
      "Open quote {quotes} shows the rate it was sent with until it is sent again. | Open quotes {quotes} show the rate they were sent with until they are sent again.",
    moreQuotes: "{n} more",
    changeFrom: "Change from {date}",
    rateChanged: "{tax} changes to {rate} on {date}.",
    rateChangedToday: "{tax} is {rate} from today.",
    rateTakenBack: "{tax} stays {rate}.",
    rateTakenBackMore: "The change set for {date} is taken back.",
    // The named rates of the one-rate way.
    rates: "Tax rates",
    ratesAbout: "A line marked taxable takes the default rate. A customer with an exemption takes none.",
    name: "Name",
    appliesTo: "Applies to",
    // How many invoices each rate was on this year, as Reports › Tax collected counts them.
    thisYear: "This year",
    invoices: "{n} invoices | {n} invoice | {n} invoices",
    noRates: "No rate yet. Until one is added, no customer pays tax.",
    default: "Default",
    appliesDefault: "Products marked taxable",
    appliesOther: "None while another is the default",
    exemptRate: "Exempt",
    appliesExempt: "Customers with an exemption certificate",
    addRate: "Add a rate",
    // Add a rate, and Edit of one.
    editRate: "Edit {name}",
    namePlaceholder: "Sales tax",
    makeDefault: "Make it the default",
    makeDefaultHelp: "The rate every customer’s taxable lines take.",
    firstDefault: "The first rate is the default.",
    staysDefault: "It stays the default until another rate is made it.",
    rateNote: "Invoices issued from today use it as saved. Invoices already sent keep their tax.",
    addRateSubmit: "Add rate",
    removeRateAsk: "Take {name} off the list?",
    removeRateMore: "Invoices already sent keep their tax.",
    removeLastMore:
      "It is the only rate: until another is added, no tax is charged. Invoices already sent keep their tax.",
    rateAdded: "Added {name}.",
    rateSaved: "Saved {name}.",
    rateRemoved: "Took {name} off the list.",
    rateRemovedLast: "No tax is charged until a rate is added.",
    // How tax is worked out.
    howWorkedOut: "How tax is worked out",
    prices: "Prices",
    beforeTax: "Before tax: tax is added to the total",
    includingTax: "Including tax",
    rounding: "Rounding",
    roundingHelp: "Tax worked out once, on the invoice’s taxable total, comes to the cent the customer expects.",
    onTheTotal: "On the invoice’s taxable total",
    onEachLine: "On each line",
    onDocuments: "On documents",
    onDocumentsHelp: "Each tax is its own line under the subtotal, such as the state’s, then the town’s.",
    showRates: "Show the rate on each line",
    // Some countries ask for the words on the invoice itself.
    taxInvoice: "Tax invoice",
    taxInvoiceHelp:
      "Some countries, such as Australia and Singapore, want an invoice that charges tax to be called a tax invoice.",
    taxInvoiceSwitch: "Use “Tax invoice” as the heading",
    lateFees: "Tax on late fees",
    lateFeesHelp: "Whether tax is worked out on a late fee too.",
    lateFeesSwitch: "Tax late fees",
    whenCounts: "When tax counts",
    whenCountsHelp:
      "The day an invoice’s tax goes into Reports › Tax collected. Choose the one your tax returns go by.",
    countsPaid: "When the invoice is paid",
    countsPaidHelp: "Often called cash accounting.",
    countsIssued: "When the invoice is issued",
    countsIssuedHelp: "Paid or not. A void invoice doesn’t count.",
    // The processing fee, which Settings › Payments sets for each payment provider, and which nothing taxes: "Set for
    // each payment provider under Payments: not taxed.", Payments opening it.
    fee: "The processing fee",
    feeHelp: "Set for each payment provider under {payments}: not taxed.",
    feePayments: "Payments",
    feeNotTaxed: "Not taxed",
    // Exemptions.
    exemptions: "Exemptions",
    exemptCustomers: "Exempt customers",
    exemptCustomersHelp: "Charged no tax on any line, wherever they are.",
    noneExempt: "None",
    exemptCount:
      "{n} customers, marked on the customer | {n} customer, marked on the customer | {n} customers, marked on the customer",
    askCertificate: "Ask for the certificate",
    askCertificateHelp:
      "When a customer is marked exempt, staff type its number and when it expires, and can attach a copy.",
    askCertificateSwitch: "Ask for a certificate number",
    // The tax collected this year, as Reports › Tax collected adds it up: "$376.10 on paid invoices this year · Reports",
    // and a line for each other currency there is any in; or, where tax counts when an invoice is issued, the tax charged.
    collected: { paid: "Tax collected", issued: "Tax charged" },
    collectedOn: { paid: "on paid invoices this year", issued: "on invoices issued this year" },
    collectedPlus: "+ {amount}",
    collectedReports: "Reports",
    collectedFrom: "Added up from the invoices",
    // An exempt customer's certificate, as far as it was given.
    certificate: "Certificate {number}",
    certificateUntil: "Certificate {number}, until {date}",
    certificateExpired: "Certificate {number}, expired {date}",
    noCertificate: "No certificate on file",
    // Each setting's value, as the line under it says it: "Default: one rate everywhere".
    said: {
      by: {
        location: "by location",
        one_rate: "one rate everywhere",
      },
      prices: {
        before_tax: "before tax",
        including_tax: "including tax",
      },
      rounding: {
        total: "on the taxable total",
        line: "on each line",
      },
      counts: {
        paid: "when paid",
        issued: "when issued",
      },
      consumers: {
        their_rate: "their own country’s rate",
        our_rate: "your own country’s rate",
      },
      euRates: "each country’s standard rate",
      none: "none",
      on: "on",
      off: "off",
    },
    // A rate a customer pays, by its name, as documents print it: "Vermont sales tax 6%".
    names: {
      state: "{state} sales tax",
      local: "{town} local tax",
      // Another country's tax where several places' are listed: "Quebec QST". Its own customer's documents name it alone.
      place: "{place} {tax}",
      // One the customer accounts for themselves, and pays none of.
      reverse: "{tax} reverse charge",
    },
    applied: "{name} {rate}",
    // Why a customer pays no tax, by the reason the server gives.
    none: {
      exempt: "Exempt",
      no_place: "None until the address says where they are",
      not_registered: "None: not registered in {place}",
      no_tax: "None in {place}",
      no_rate: "None: no rate is set",
    },
  },
  // Settings › Late fees: when reminders ask for payment. How to pay, and the late fee itself, join its words with them.
  // Settings › Payments: how customers pay, online and recorded by hand.
  paymentSettings: {
    sub: "The payment providers, Stripe and PayPal: their connections, what customers can pay with, and each one’s processing fee.",
    stripe: "Stripe",
    stripeSub:
      "Cards and US bank accounts. Stripe keeps them and moves the money; invoices, subscriptions and retries are BillCycle’s own.",
    cards: "Cards",
    cardsHelp:
      "Visa, Mastercard, American Express and Discover, and Apple Pay and Google Pay where the device has them.",
    offerCards: "Offer cards",
    // Under the switch, once Stripe offers both at the address customers pay at; what stands in the way is the server's.
    walletsOn: "Apple Pay and Google Pay are on for {domain}.",
    banks: "US bank accounts (ACH)",
    banksHelp:
      "Cheaper than cards, and slower: a payment takes about four business days to clear, and the invoice shows it as clearing until then. No fee.",
    offerBanks: "Offer bank accounts",
    fee: "Processing fee",
    feeHelp:
      "Added to card payments, to cover what Stripe charges. Shown before the customer pays, and on the receipt.",
    feeSwitch: "Fee on card payments",
    feePercent: "Fee on card payments, percent",
    feeFixed: "Fee on card payments, fixed amount",
    // A fee of a percent and a fixed part, as the source line and the customer's words say it: "2.9% + $0.30".
    feeBoth: "{percent} + {fixed}",
    wording: "What the customer reads",
    wordingHelp: "Shown beside the fee before they pay.",
    wordingLabel: "Card fee wording",
    ownWording: "BillCycle’s wording",
    // BillCycle's own words for the fee, which follow it: "A 3% processing fee is added to card payments."
    wordingFee: "A {fee} processing fee is added to card payments.",
    wordingBank: "Pay from a bank account to avoid it.",
    paypal: "PayPal",
    // Under PayPal's name, with how many payments came through it this year once it is connected.
    paypalSub: "PayPal accounts. PayPal moves the money.",
    paypalSubCount:
      "PayPal accounts. PayPal moves the money; no payments came this way this year. | PayPal accounts. PayPal moves the money; one payment came this way this year. | PayPal accounts. PayPal moves the money; {n} payments came this way this year.",
    offerPayPal: "Offer PayPal",
    offerPayPalHelp: "Customers pay from their PayPal account, approving each payment at PayPal.",
    saving: "Saved PayPal accounts",
    savingHelp:
      "Customers can save a PayPal account, in Payment methods or when they turn autopay on, agreeing at PayPal. Autopay charges it, and it can pay any invoice. PayPal keeps the account; BillCycle keeps only PayPal’s token for it.",
    savingSwitch: "Let customers save a PayPal account",
    savingNeeds: "Your PayPal business account must allow saved accounts. Check connection says whether it does.",
    savingRefused:
      "PayPal doesn’t let your business account save accounts yet, so none can be saved. Check connection says once it does.",
    paypalFeeHelp:
      "Added to every PayPal payment, to cover what PayPal charges. Shown before the customer pays, and on the receipt.",
    paypalFeeSwitch: "Fee on PayPal payments",
    paypalFeePercent: "Fee on PayPal payments, percent",
    paypalFeeFixed: "Fee on PayPal payments, fixed amount",
    paypalWordingLabel: "PayPal fee wording",
    // BillCycle's own words for PayPal's fee, which follow it: "A 3.5% processing fee is added to PayPal payments."
    paypalWordingFee: "A {fee} processing fee is added to PayPal payments.",
    limits:
      "Card networks limit fees like this: no more than 3% on Visa and Mastercard, never on debit or prepaid cards, and some states do not allow them at all. Check the rules where your customers are.",
    online: "Paying online",
    onlineSub: "For every payment provider.",
    part: "Part payments",
    partHelp: "Customers may pay less than the balance online. Staff can always record a part payment.",
    partSwitch: "Allow part payments",
    // Before the least part payment's box: "At least $".
    atLeast: "At least {symbol}",
    least: "Smallest part payment",
    // Part payments as the source line says them: "on, at least $50.00".
    partOn: "on, at least {least}",
    // Rows of how BillCycle always works, for every provider.
    autopayFees: "Fees on autopay",
    autopayFeesHelp: "Autopay pays the fee of the method it charges, as a payment by hand does.",
    included: "Included",
    savingMethods: "Saving a card or PayPal account",
    savingMethodsHelp:
      "One used for a one-time payment is not saved. One the customer saved can pay any invoice, one-time ones too.",
    whenSaved: "Only when the customer saves it",
    always: "How BillCycle always works",
    byHand: "Payments recorded by hand",
    byHandSub: "The ways a payment can arrive besides the payment providers.",
    methods: "Methods",
    methodsHelp: "Each shows in Record a payment.",
    // By method, as the boxes name them.
    method: {
      check: "Check",
      transfer: "Bank transfer",
      cash: "Cash",
      other: "Other, with a note",
    },
    // By method, as the source line lists them: "check, bank transfer, other".
    methodSaid: {
      check: "check",
      transfer: "bank transfer",
      cash: "cash",
      other: "other",
    },
    on: "on",
    off: "off",
    // Beside the count of changes when the fee is one of them.
    whyFee: "customers see the new fee on their next payment",
  },
  // Stripe's connection, at the top of Settings › Payments' Stripe section.
  stripeSettings: {
    steps: {
      keys: "Paste your keys",
      check: "Check with Stripe",
      events: "Add the payment events",
      save: "Save",
    },
    publishable: "Publishable key",
    publishablePlaceholder: "pk_live_…",
    publishableHelp: "Used in the customer’s browser, to open Stripe’s card and bank fields.",
    secret: "Secret key",
    secretPlaceholder: "sk_live_… or rk_live_…",
    secretHelp:
      "The secret key, or a restricted key with permissions you have tried in test mode: PaymentIntents, SetupIntents, PaymentMethods, Customers, Charges and Payment Method Domains, each Write, and Events, Disputes, Balance and Webhook Endpoints, each Read.",
    secretRowHelp: "Never shown again once saved. Replacing it asks you to sign in again.",
    checkWith: "Check with Stripe",
    testKeys: "Use test keys first",
    answered: "Stripe answered.",
    answeredAccount: "{name}, {mode} mode.",
    answeredRestricted: "A restricted key, in {mode} mode.",
    allEvents: "The payment events are signed and all {count} are on.",
    live: "live",
    test: "test",
    liveChip: "Live",
    testChip: "Test",
    account: "Account",
    accountHelp: "The Stripe account the keys belong to.",
    unnamed: "A restricted key can’t read the account’s name",
    connectedBy: "Connected by {who}, {when}",
    sealedBy: "Sealed and write-only · saved by {who}, {when}",
    events: "Payment events",
    eventsHelp:
      "Stripe tells BillCycle when a payment succeeds, fails or is disputed. Add this address in Stripe, with these events.",
    copy: "Copy address",
    // When Stripe's last event came, which says its events reach BillCycle: "Last event today, 9:12 AM", with the way to
    // them (named as their page is) for a role that may read them, or by default none yet.
    lastEvent: "Last event {when}",
    noEvent: "none yet",
    signing: "Signing secret",
    signingPlaceholder: "whsec_…",
    signingHelp: "Stripe shows it on the endpoint’s page once the endpoint is added.",
    noSigning: "Stripe takes no payments until the signing secret is saved.",
    replace: "Replace",
    replaceSecret: "Replace Stripe’s secret key",
    replaceSigning: "Replace Stripe’s signing secret",
    replaceSecretText: "The new key is checked with Stripe, then sealed. The old key stops being used at once.",
    replaceSigningText: "The new secret is sealed. Events signed with the old one are refused from then on.",
    // How long a typed password counts, as the session's rules say it: "in the last 15 minutes".
    recentNote: "Changing a key needs a sign-in in the last {length}, so you may be asked for your password first.",
    newSecret: "New secret key",
    newSecretHelp:
      "A restricted key needs PaymentIntents, SetupIntents, PaymentMethods, Customers, Charges and Payment Method Domains, each Write, and Events, Disputes, Balance and Webhook Endpoints, each Read.",
    newSigning: "New signing secret",
    saveKey: "Save key",
    saveSecret: "Save secret",
    cancel: "Cancel",
    check: "Check connection",
    checkHelp: "Tries Stripe’s keys and its payment events, without saving anything.",
    connected: "Stripe is connected.",
    savedKey: "The key is saved.",
    savedSigning: "The signing secret is saved.",
  },
  paypalSettings: {
    steps: {
      keys: "Paste the app’s keys",
      check: "Check with PayPal",
      events: "Add the payment events",
      save: "Save",
    },
    clientId: "Client ID",
    clientIdHelp: "Identifies the app to PayPal, with its secret.",
    keyPlaceholder: "From your PayPal app",
    secret: "Secret",
    secretHelp: "From a REST app in PayPal’s developer dashboard, live mode.",
    secretRowHelp: "Never shown again once saved. Replacing it asks you to sign in again.",
    checkWith: "Check with PayPal",
    sandboxKeys: "Use sandbox keys first",
    // PayPal's answer to a check: "PayPal answered. Fjord Works LLC, live mode. PayPal lets the app save accounts for
    // autopay.", with, after Check connection, that every event the app sends here is verified, as drawn: "…; the
    // payment events are verified and all 8 are on." The drawing's "The app can take and refund payments" is not said:
    // the check buys a token and reads the account, which does not show what the app may do with payments.
    answered: "PayPal answered.",
    answeredAccount: "{name}, {mode} mode.",
    answeredLive: "Live mode.",
    answeredSandbox: "Sandbox mode.",
    vault: "PayPal lets the app save accounts for autopay.",
    noVault: "PayPal doesn’t let the app save accounts for autopay yet.",
    vaultAndEvents:
      "PayPal lets the app save accounts for autopay; the payment events are verified and all {count} are on.",
    noVaultAndEvents:
      "PayPal doesn’t let the app save accounts for autopay yet; the payment events are verified and all {count} are on.",
    live: "live",
    sandbox: "sandbox",
    liveChip: "Live",
    sandboxChip: "Sandbox",
    account: "Account",
    accountHelp: "The PayPal business account the app belongs to.",
    unnamed: "PayPal doesn’t name the account to the app",
    connectedBy: "Connected by {who}, {when}",
    sealedBy: "Sealed and write-only · saved by {who}, {when}",
    events: "Payment events",
    eventsHelp:
      "PayPal tells BillCycle when a payment is completed, denied, refunded or disputed, and when a customer saves a PayPal account or removes it. Add this address to the app, with these events.",
    copy: "Copy address",
    hookId: "The ID PayPal gave it",
    noHook:
      "PayPal takes no payments until the app sends its events to this address. Add it to the app with these events, check the connection, and save PayPal’s answer.",
    // When PayPal's last event came, as Stripe's is said.
    lastEvent: "Last event {when}",
    noEvent: "none yet",
    replace: "Replace",
    replaceSecret: "Replace PayPal’s secret",
    replaceSecretText: "The new secret is checked with PayPal, then sealed. The old one stops being used at once.",
    // How long a typed password counts, as the session's rules say it: "in the last 15 minutes".
    recentNote: "Changing a key needs a sign-in in the last {length}, so you may be asked for your password first.",
    newSecret: "New secret",
    newSecretHelp: "The same app’s, from PayPal’s developer dashboard.",
    saveSecret: "Save secret",
    cancel: "Cancel",
    check: "Check connection",
    checkHelp: "Tries PayPal’s keys and its payment events, without saving anything.",
    // After Check connection, when PayPal's answer is not what was saved with the keys: a webhook added since, say.
    differs: "That isn’t what was saved with the keys.",
    saveAnswer: "Save PayPal’s answer",
    connected: "PayPal is connected.",
    keysSaved: "PayPal’s keys are saved. It takes payments once the app sends its events here.",
    savedSecret: "The secret is saved.",
    savedAnswer: "PayPal’s answer is saved.",
  },
  // Settings › Autopay & retries: how a customer's saved card, bank account or PayPal account pays their
  // subscriptions' invoices.
  autopaySettings: {
    sub: "Who autopay charges, when, what happens when a charge fails, and cards that expire.",
    noProvider: "Neither Stripe nor PayPal is connected, so autopay can't charge anyone yet.",
    noProviderMore:
      "Subscriptions' invoices are still issued and emailed, for customers to pay by hand. These rules can be set now, and apply once a provider is connected.",
    connect: "Connect a provider",
    who: "Who it charges",
    // "3 of 7 active subscriptions", "43% of them · See them".
    onNow: "On autopay now",
    onNowCount: "{n} of {of} active subscriptions | {n} of {of} active subscription | {n} of {of} active subscriptions",
    onNowShare: "{share} of them",
    seeThem: "See them",
    onNowNone: "No one yet: customers save a card, bank account or PayPal account once a provider is connected.",
    onNowSource: "Counted from the subscriptions",
    whoSub:
      "Autopay pays a subscription's invoices from a saved card, bank account or PayPal account, and only for customers who turned it on, or approved it.",
    staff: "Staff turning it on",
    staffHelp:
      "Only with the customer's approval. BillCycle emails the customer a random 6-digit support code, good for 30 minutes, and the customer reads it back to staff.",
    staffSwitch: "Let staff turn on autopay with a support code",
    // The last time staff did: "Last: Sam Ortiz for Juniper Ridge Veterinary, Dec 5 · See how", the customer a link to
    // their page, and See how to their Payment methods, where it is done.
    lastCode: "Last: {who} for {customer}, {day}",
    seeHow: "See how",
    agreement: "What the customer agrees to",
    agreementHelp: "Shown when they turn autopay on, and kept with the date, the method and who agreed.",
    agreementLabel: "Autopay agreement",
    ownAgreement: "BillCycle's wording",
    // BillCycle's own words for the agreement, as the portal shows them to a customer turning autopay on, which
    // follow the business's name, what autopay charges, when, and the fees: "You let Fjord Works charge this card,
    // bank account or PayPal account for each of your subscription invoices on the day it is issued. You can turn
    // this off at any time in the portal." and, a paragraph of its own, "A 3% card fee is added to each card payment,
    // and 3.5% to each PayPal payment. A bank account has none."
    agreementWords:
      "You let {business} charge this {methods} for each of your subscription invoices {when}. You can turn this off at any time in the portal.",
    agreementCard: "card",
    agreementCardOrBank: "card or bank account",
    agreementCardOrPayPal: "card or PayPal account",
    agreementAny: "card, bank account or PayPal account",
    agreementIssued: "on the day it is issued",
    agreementDue: "on its due date",
    agreementFee: "A {fee} card fee is added to each card payment.",
    agreementFeeBank: "A {fee} card fee is added to each card payment. A bank account has none.",
    agreementFeePayPal: "A {fee} processing fee is added to each PayPal payment.",
    agreementFeeBoth: "A {fee} card fee is added to each card payment, and {paypal} to each PayPal payment.",
    agreementFeeBothBank:
      "A {fee} card fee is added to each card payment, and {paypal} to each PayPal payment. A bank account has none.",
    banks: "Bank accounts",
    banksHelp:
      "A bank charge takes about four business days to clear, and the invoice shows it as clearing until then.",
    banksSwitch: "Charge bank accounts too",
    // Under Charge bank accounts too, and under Let customers save a PayPal account in Payments, how many customers'
    // autopay charges one now; and, once that is turned off but not saved yet, what saving it does to them.
    now: {
      bank_account:
        "No customer's autopay charges a bank account now. | {n} customer's autopay charges a bank account now. | {n} customers' autopay charges a bank account now.",
      paypal:
        "No customer's autopay charges a PayPal account now. | {n} customer's autopay charges a PayPal account now. | {n} customers' autopay charges a PayPal account now.",
    },
    nowStops:
      "Once you save, it waits for them to choose another method, and they pay their invoices by hand until then. They are emailed the next morning.",
    // PayPal accounts: "Charged", or "Not charged" while Payments lets nobody save one, then "Customers save one when
    // Payments allows it · 2 customers now", Payments a link to its page; before PayPal is connected, that it waits for
    // it.
    paypal: "PayPal accounts",
    paypalHelp:
      "A saved PayPal account is charged through PayPal, at once, as a card is, with PayPal's {fee} fee. If the customer removes {business} in their PayPal settings, autopay pauses and they are emailed.",
    paypalHelpNoFee:
      "A saved PayPal account is charged through PayPal, at once, as a card is. If the customer removes {business} in their PayPal settings, autopay pauses and they are emailed.",
    yourBusiness: "your business",
    paypalWaits: "Once PayPal is connected",
    charged: "Charged",
    notCharged: "Not charged",
    paypalSaved: "Customers save one when {payments} allows it",
    payments: "Payments",
    paypalNow: "{n} customers now | {n} customer now | {n} customers now",
    paypalSource: "Follows Saved PayPal accounts, in Payments",
    when: "When it charges",
    chargeOn: "When to charge",
    chargeOns: {
      customer: "Let each customer choose",
      issued: "Always on the issue date",
      due: "Always on the due date",
    },
    chargeOnHelps: {
      customer: "They start on the issue date, and can change it in the portal.",
      issued: "The morning the subscription run issues the invoice.",
      due: "Gives the customer until then to change their mind.",
    },
    // Under the choices, as drawn, how many customers autopay charges on each day now, as saved: "Now: 19 customers on
    // the issue date, 0 customers on the due date".
    chargeNow: "Now: {issued}, {due}",
    chargeNowIssued:
      "{n} customers on the issue date | {n} customer on the issue date | {n} customers on the issue date",
    chargeNowDue: "{n} customers on the due date | {n} customer on the due date | {n} customers on the due date",
    // As a source line says a choice: "Default: let each customer choose".
    chargeOnSaid: {
      customer: "let each customer choose",
      issued: "always on the issue date",
      due: "always on the due date",
    },
    before: "Tell the customer first",
    beforeHelp: "An email a few days before each charge, with the amount and the method.",
    beforeSwitch: "Email before charging",
    howLong: "How long before",
    daysBefore: "{n} day before | {n} days before",
    on: "on",
    off: "off",
    fails: "When a charge fails",
    failsSub:
      "A card can be declined for a day or two: low funds, a fraud check, a bank that is down. BillCycle tries again on its own, unless the bank wants the customer to approve the payment: then they pay the invoice themselves.",
    retry: "Try again after",
    retryHelp: "Days after the first try: {n} try in all. | Days after the first try: {n} tries in all.",
    retryLabel: "Retry {n}",
    days: "days",
    addTry: "Add a try",
    // The days to try again as a list: "3, 7 and 14 days".
    retriesSaid: "{list} day | {list} days",
    noRetries: "tried once",
    playsOut: "As it plays out",
    playsOutHelp: "A charge declined today, and the days it would be tried again.",
    // A try, numbered, and its day: "2 · Dec 16".
    tryOn: "{n} · {day}",
    nextAndLast: "Next try {next}, and the last {last}.",
    nextIsLast: "Next try {next}, the last.",
    notAgain: "It is not tried again.",
    workedOut: "Worked out from the days above",
    failed: "Email after a failed try",
    failedHelp: "Asks the customer to check the card or choose another, with a link to their payment methods.",
    failedSwitch: "Email the customer",
    afterLast: "After the last try",
    afterLasts: {
      keep_due: "Keep the invoice due, and pause autopay until the customer adds a new method",
      uncollectible: "Mark the invoice uncollectible, and pause autopay",
    },
    // As a source line says a choice: "default mark it uncollectible".
    afterLastSaid: {
      keep_due: "keep it due",
      uncollectible: "mark it uncollectible",
    },
    pauseSubscription: "Also pause their subscription",
    alsoPaused: "{after}, and pause the subscription",
    tellStaff: "Tell staff",
    tellStaffHelp: "Emails Admins and Billing when the last try fails.",
    tellStaffSwitch: "Email staff",
    cards: "Saved cards that expire",
    remind: "Remind the customer",
    remindHelp: "Asks them to add the new card before the old one stops working.",
    remindLabel: "When to remind",
    remindOff: "Off",
    remindDays: "{n} days before",
    expiring: "Expiring soon",
    expiringCard: "{card} · expires {date}",
    noneExpiring: "None in the next two months",
    expiringSource: "Saved cards that end in the next two months",
    newNumbers: "New card numbers",
    newNumbersHelp:
      "Card networks give Stripe the new number and date of many reissued cards. Autopay uses them as they come.",
    alwaysOn: "Always on",
    byStripe: "Done by Stripe",
  },
  lateFees: {
    sub: "Reminders before and after the due date, and the fee added when an invoice stays unpaid.",
    reminders: "Reminders",
    remindersSub:
      "Emails that ask for payment, before and after the due date. Each says how to pay, and when a late fee would be added.",
    before: "Before the due date",
    beforeSwitch: "Remind before it is due",
    howLong: "How long before",
    daysBefore: "{n} day before | {n} days before",
    noneBefore: "none before",
    after: "After the due date",
    afterHelp: "Then they stop, and the invoice waits for a person.",
    afterLabel: "Reminder after the due date {n}",
    days: "days",
    // The days after the due date as a list: "3, 7 and 14 days after".
    daysAfter: "{list} day after | {list} days after",
    noneAfter: "none after",
    // No reminders for: the invoices the daily reminders leave alone, each kind a checkbox.
    skip: "No reminders for",
    skipAutopay: "Invoices on autopay while tries are left",
    skipClearing: "Invoices with a bank payment clearing",
    // The kinds left out in words, as the source line says them: "Default: both kinds of invoice".
    skipBoth: "both kinds of invoice",
    skipAutopaySaid: "invoices on autopay",
    skipClearingSaid: "invoices with a bank payment clearing",
    skipNeither: "neither kind of invoice",
    optOut: "Opting out",
    optOutHelp: "A customer, or a single invoice, can be left out of reminders and late fees, on its own page.",
    onCustomer: "On the customer",
    onInvoice: "on the invoice",
    perEach: "Per customer and per invoice",
    // The Late fees section.
    fees: "Late fees",
    feesSub: "An amount added to an invoice that stays unpaid.",
    add: "Add late fees",
    addSwitch: "Add late fees",
    addOff: "Overdue invoices get reminders only.",
    howMuch: "How much",
    howMuchHelp: "A percent of what is overdue, and never less than a set amount.",
    percentLabel: "Percent of the overdue balance",
    atLeast: "at least {symbol}",
    leastLabel: "Smallest late fee",
    // The amount in words, as the source line says it: "1.5%, at least $25.00"; the part changed alone after "was".
    howMuchSaid: "{percent}, at least {least}",
    leastSaid: "at least {least}",
    when: "When",
    whenHelp: "The first fee, then again while it stays unpaid.",
    afterWord: "after",
    everyWord: "every",
    mostWord: "at most",
    times: "times",
    afterFeeLabel: "Days after the due date",
    everyLabel: "Days between fees",
    mostLabel: "Most fees on one invoice",
    // When in words, as the source line says it: "after 14 days, every 30, 3 times at most".
    afterSaid: "after {n} days | after {n} day | after {n} days",
    everySaid: "every {n}",
    mostSaid: "{n} times at most | {n} time at most | {n} times at most",
    tell: "Tell the customer",
    tellHelp: "Emails them the fee and the new balance.",
    tellSwitch: "Email the customer",
    // The worked example, of the invoice the rule is worked out on ("INV-2026-0358, Copperline Logistics."): what came
    // of the fee added to it, or what the rule as typed would add; each with the smallest fee, when the percent comes
    // to less, and for a fixed fee, of no percent.
    example: "Worked example",
    exampleOf: "{number}, {customer}.",
    exampleSource: "Worked out from the rule above",
    exampleAdded: "{base} was due {day}. {percent} of it is {byRate}, so {fee} was added on {added}.",
    exampleAddedLeast:
      "{base} was due {day}. {percent} of it is {byRate}, less than {least}, so {fee} was added on {added}.",
    exampleAddedFixed: "{base} was due {day}, so {fee} was added on {added}.",
    exampleWould: "{percent} of {base} is {byRate}, so {fee} would be added {after} after the due date.",
    exampleWouldLeast:
      "{percent} of {base} is {byRate}, less than {least}, so {fee} would be added {after} after the due date.",
    exampleWouldFixed: "{fee} would be added {after} after the due date.",
    // This year's fees: "1 late fee, $25.00", what they come to in each currency.
    year: "This year",
    yearSaid: "No late fees | 1 late fee, {amounts} | {n} late fees, {amounts}",
    yearSource: "Added up from the invoices",
    overdue: "Overdue invoices",
    on: "on",
    off: "off",
    warning:
      "Some states cap late fees, or allow them only when your terms say so. Put the rule in the note on invoices, under {link}.",
    warningLink: "Invoices & quotes",
  },
  // The late fee's rule in words, as an invoice's terms state it in the words its PDF prints them in, and as the pages
  // that name it say it: "1.5% a month, at least $25.00".
  lateFeeRule: {
    month: "{fee} a month",
    every: "{fee} every {n} days | {fee} every day | {fee} every {n} days",
    least: "{rule}, at least {least}",
    days: "{n} days | {n} day | {n} days",
    most: "at most {n} times | once | at most {n} times",
    terms: "A late fee of {rule} is added from {after} after the due date.",
    termsLeast: "A late fee of {rule}, at least {least}, is added from {after} after the due date.",
  },
  // Settings › Custom fields: the business's own fields, on customers, invoices, quotes and payments, and what each
  // record holds in them wherever a page shows it.
  customFields: {
    sub: "Fields of your own, on customers, invoices, quotes, payments and projects.",
    add: "Add a field",
    count: "{n} fields | {n} field | {n} fields",
    countAbout: "Each can be put in an email template, as its variable.",
    field: "Field",
    shows: "Shows",
    inEmails: "In emails",
    change: "Change",
    // A row across the list over each record's fields.
    on: {
      customer: "On customers",
      invoice: "On invoices",
      quote: "On quotes",
      payment: "On payments",
      project: "On projects",
    },
    // The window's On, by record.
    records: {
      customer: "Customers",
      invoice: "Invoices",
      quote: "Quotes",
      payment: "Payments",
      project: "Projects",
    },
    // The window's Type, by type, and a type as the list says it under the field's name.
    kinds: {
      text: "Text",
      number: "Number",
      date: "Date",
      yes_no: "Yes or no",
      one_of: "One of a list",
      several_of: "Several of a list",
    },
    oneOf: "One of: {choices}",
    severalOf: "Several of: {choices}",
    // Under the type, when the field is required: always, or while a yes-or-no field of the customer's is yes.
    required: "Required",
    requiredWhen: "Required when the customer's {name} is yes",
    addedBy: "Added by {who}, {when}",
    // Where a field shows beyond admin, as the Shows column joins them: "PDF, portal and emails", "PDF and portal".
    staffOnly: "Staff only",
    places: {
      pdf: "PDF",
      portal: "portal",
      emails: "emails",
    },
    two: "{a} and {b}",
    three: "{a}, {b} and {c}",
    edit: "Edit",
    editField: "Edit {name}",
    none: "No custom fields yet",
    noneAbout: "Add a field for what BillCycle has no place for, such as a purchase order number on invoices.",
    // For those who may import, the import beside Add a field.
    noneImport:
      "Add a field for what BillCycle has no place for, such as a purchase order number on invoices. Fields from another system come across when you import.",
    importElsewhere: "Import from another system",
    // The Add a field window, which is Edit's too.
    onLabel: "On",
    type: "Type",
    name: "Name",
    choices: "Choices",
    choicesHelp: "One a line.",
    showsLabel: "Shows",
    onPdf: "On PDF documents",
    inPortal: "In the portal",
    inEmailsCheck: "In emails, as a variable",
    customerEdits: "The customer can change it in the portal",
    requiredSwitch: "Required",
    // Beside Required, when the customer has a yes-or-no field it can depend on.
    requiredWhich: "When it is required",
    always: "Always",
    whenYes: "When {name} is yes",
    inTemplates: "In email templates:",
    addSubmit: "Add field",
    save: "Save",
    remove: "Remove",
    removeAsk: "Remove {name}?",
    removeHeld:
      "What {n} records hold in it is removed with it. | What 1 record holds in it is removed with it. | What {n} records hold in it is removed with it.",
    removeEmpty: "No record holds anything in it yet.",
    keep: "Keep it",
    removeSubmit: "Remove field",
    added: "{name} added.",
    saved: "{name} saved.",
    removed: "{name} removed.",
    // What a record holds, as a page shows it.
    notSet: "Not set",
    yes: "Yes",
    no: "No",
    // A form's fields: beside one that may be left empty; the card that holds a customer's, under where they are set;
    // and under a yes-or-no field of the customer's that another field is required by while it is yes, a sentence for
    // each such field, with "a" or "an" before its name.
    optional: "(optional)",
    card: "Custom fields",
    cardSub: "The fields set in {settings}.",
    settings: "Settings › Custom fields",
    needs: {
      customer: "When yes, the customer cannot be saved without {a} {name}.",
      invoice: "When yes, an invoice cannot be sent without {a} {name}.",
      quote: "When yes, a quote cannot be sent without {a} {name}.",
      payment: "When yes, a payment cannot be recorded without {a} {name}.",
      project: "When yes, a project cannot be saved without {a} {name}.",
    },
    a: "a",
    an: "an",
    // Under a field on an invoice or a quote, as drawn, and on Record a payment, where the drawing links the settings;
    // the card beside a sheet with the fields it does not print; and a customer's field as a sheet prints it under who
    // it is to.
    help: "A custom field, set in Settings › Custom fields.",
    helpSet: "A custom field, set in {settings}.",
    staffSub: "For staff: not on the PDF or in the portal.",
    // A field an email template writes, which is not removed or taken out of emails until the template no longer does.
    writtenRemove:
      "The email template “{template}” writes {variable} in {language}: take it out of the template, under Settings › Email templates, before removing {name}.",
    writtenInEmails:
      "The email template “{template}” writes {variable} in {language}: take it out of the template, under Settings › Email templates, before taking {name} out of emails.",
    line: "{name}: {value}",
  },
  // Settings › Customer portal: what customers can do for themselves, how they sign in, the links in emails, and a
  // notice for them.
  portalSettings: {
    sub: "What customers can do, how they sign in, the links in emails, and a notice for them.",
    on: "on",
    off: "off",
    can: "What customers can do",
    canSub: "In the portal, signed in. Staff can always do these for them.",
    pay: "Pay invoices",
    payHelp: "By card, bank account or PayPal, as {payments} allows.",
    payments: "Payments",
    paySwitch: "Pay online",
    approve: "Approve and decline quotes",
    approveHelp: "With a typed name and the terms.",
    approveSwitch: "Approve and decline",
    saveMethods: "Save payment methods",
    saveMethodsHelp:
      "Cards and bank accounts, kept by Stripe, and PayPal accounts, kept by PayPal. One used for a one-time payment is not saved.",
    saveMethodsSwitch: "Save payment methods",
    autopay: "Autopay",
    autopayHelp: "Turning it on records their agreement, in the words set under {autopay}.",
    autopayLink: "Autopay",
    autopaySwitch: "Turn autopay on and off",
    company: "Company details",
    companyHelp: "The name, address and tax ID on their invoices. Staff are told of each change.",
    companySwitch: "Change company details",
    people: "People",
    peopleHelp: "Who else can sign in, and what each gets by email.",
    peopleSwitch: "Add and remove people",
    cancel: "Cancel subscriptions",
    cancelHelp:
      "A cancelled subscription runs to the end of the period already paid for, then ends. Staff are told by email. Pausing stays with staff.",
    cancelSwitch: "Customers can cancel their subscriptions",
    tellStaffAt: "Tell staff at",
    // Where staff are told, beside the switch in a source line: "on, told at desk{'@'}larkspur.example".
    toldAt: "{on}, told at {address}",
    // Under the address, the subscription a customer cancelled last: "Last: Harbor & Pine Dental, Dec 2; it ends Dec
    // 31 · See it".
    lastCancelled: "Last: {customer}, {day}; it ends {ends}",
    lastCancelledEnded: "Last: {customer}, {day}; it ended {ends}",
    seeIt: "See it",
    signIn: "Signing in",
    // How far into the portal the customers have come, counted per customer from its people: "34 customers have signed
    // in · 1 invited · 5 never", each number in bold.
    whoSignedIn: "Who has signed in",
    signedIn: "{n} customer has signed in | {n} customers have signed in",
    invitedCount: "{n} invited",
    neverCount: "{n} never",
    seeCustomers: "See customers",
    countedFrom: "Counted from the customers",
    invite: "Invite new customers",
    inviteHelp: "Emails the billing contact an invitation when a customer is added.",
    inviteSwitch: "Send an invitation",
    linkFor: "Sign-in links last",
    linkForHelp: "The link a customer asks for by email.",
    passwords: "Passwords",
    passwordsHelp: "An emailed link always works as well.",
    passwordsSwitch: "Customers may set a password",
    stayFor: "Stay signed in",
    stayForHelp: "On a device they ticked as their own.",
    links: "Links in emails",
    linksSub:
      "View invoice and Review quote open only that invoice or quote, without signing in, so they are safe to forward.",
    linksFor: "Links last",
    linksForHelp: "After that, the link offers to email a fresh one.",
    approveFromLink: "Approve from the link",
    approveFromLinkHelp:
      "With a typed name and the terms, as in the portal. Off: the link shows the quote, and approving needs a sign-in.",
    approveFromLinkSwitch: "Approve and decline from the link",
    payFromLink: "Pay from the link",
    payFromLinkHelp: "Saving a card from a link asks for a sign-in, so a forwarded link cannot.",
    payFromLinkSwitch: "Pay from the link",
    revoke: "Revoke every link",
    revokeHelp:
      "Every link sent so far stops working at once. Customers who use one are offered a fresh link by email.",
    // When every link was last revoked, in its row's source line: "Last done: Dec 18, by Sam Ortiz".
    lastDone: "Last done: {day}, by {who}",
    lastDoneNever: "Last done: never",
    // Once revoked, how many links stopped, the links to documents and the sign-in links together.
    revoked:
      "Every link was revoked. | Every link was revoked: one stopped working. | Every link was revoked: {n} stopped working.",
    // The window that asks to be sure. Its first line names every kind of link that stops, the receipts' and the sign-in
    // links not yet used too, for the customers on the lists: "for all 40 customers".
    revoking: {
      title: "Revoke every link?",
      body: "Every View invoice, Review quote and View receipt link sent so far stops working at once, and so does every sign-in link not yet used. | Every View invoice, Review quote and View receipt link sent so far stops working at once, for the one customer, and so does every sign-in link not yet used. | Every View invoice, Review quote and View receipt link sent so far stops working at once, for all {n} customers, and so does every sign-in link not yet used.",
      fresh: "A customer who opens an old link is offered a fresh one, sent to the email the invoice went to.",
      signedIn: "Signed-in customers are not signed out.",
      after: "Links in emails sent after this work as usual.",
      // How long a typed password counts, as the session's rules say it: "more than 15 minutes ago".
      password: "This asks for your password first: you last typed it more than {length} ago.",
      why: "Why",
      whyPlaceholder: "A forwarded email reached the wrong person",
      kept: "Kept in Activity.",
    },
    notices: "Notice to customers",
    noticesSub:
      "A line under the portal's bar, on every page and on emailed links. For a holiday, or mail running late.",
    notice: "Notice",
    noNotice: "None",
    // The notice in a source line: "· was no notice", "Default: none".
    noticeWas: "no notice",
    noticeNone: "none",
    show: "Show",
    from: "From",
    until: "Until",
    // When the notice shows, in a source line: "now, until taken down", "from Dec 20, until Jan 2, 2027".
    shown: "{from}, until {until}",
    // Over the notice as it is written, drawn as the portal draws it.
    asSeen: "As customers will see it",
    shownNow: "now",
    shownFrom: "from {day}",
    takenDown: "taken down",
    // What saving the notice does, beside the count of changes.
    shownOn: "shown from {day}",
    shownAtOnce: "shown at once",
    takenDownAtOnce: "taken down at once",
  },
  // Settings › Email templates: every email BillCycle sends, the customers' and staff's, each a template that can be
  // changed in full, and the editor that changes one beside a live preview of it.
  emailTemplates: {
    sub: "Every email BillCycle sends, as HTML you can change, in each language, with a live preview and a test send.",
    customers: "Emails customers get",
    // How many there are, then the languages a customer can be offered, each of which a template has a version in.
    customersAbout:
      "{count}. Each one's HTML is yours to change, with one version for each language a customer can be offered ({languages}). A customer gets the one in their language; until a version is changed, BillCycle's own is sent.",
    count: "{n} emails | {n} email | {n} emails",
    staff: "Emails staff get",
    edited: "Edited",
    lastSent: "Last sent {when}",
    notSent: "Not sent yet",
    editedBy: "{language} edited by {who}, {when}",
    // A template staff saved that BillCycle can no longer write, as when an upgrade took away a variable it used.
    broken: "No longer works: BillCycle's own is sent until it is fixed.",
    edit: "Edit",
    editKind: "Edit {name}",
    // Each kind of email: its name and when it goes, as the list says them, and what a template saved for it next goes
    // out with, as the editor's save bar says it.
    kinds: {
      invoice: {
        name: "New invoice",
        when: "When an invoice is sent, by hand or by the subscription run, to everyone the customer's invoices go to",
        next: "the next invoice sent",
      },
      reminder: {
        name: "Reminder before the due date",
        when: "As set under Late fees",
        next: "the next reminder before a due date",
      },
      overdue: { name: "Overdue reminder", when: "As set under Late fees", next: "the next overdue reminder" },
      late_fee: { name: "Late fee added", when: "When a late fee is added", next: "the next late fee" },
      receipt: { name: "Receipt", when: "When a payment succeeds", next: "the next receipt" },
      bank_started: {
        name: "Bank payment started",
        when: "When a bank payment starts to clear",
        next: "the next bank payment that starts",
      },
      bank_returned: {
        name: "Bank payment returned",
        when: "When the bank returns a bank payment",
        next: "the next bank payment returned",
      },
      autopay_before: {
        name: "Before an autopay charge",
        when: "As set under Autopay",
        next: "the next email before an autopay charge",
      },
      autopay_failed: { name: "Autopay failed", when: "After each failed try", next: "the next failed try" },
      autopay_new_card: {
        name: "Another card asked for",
        when: "When staff ask for another card or bank account for autopay",
        next: "the next request for another card",
      },
      card_expiring: { name: "Card expiring", when: "As set under Autopay", next: "the next card expiring" },
      autopay_on: {
        name: "Autopay turned on",
        when: "When autopay is turned on for a subscription",
        next: "the next autopay turned on",
      },
      support_code: {
        name: "Support code",
        when: "When staff ask to turn autopay on for the customer",
        next: "the next support code",
      },
      autopay_link: {
        name: "Link to turn on autopay",
        when: "When staff send the customer a link to turn autopay on",
        next: "the next link to turn on autopay",
      },
      method_request: {
        name: "Payment method asked for",
        when: "When staff ask the customer to add a payment method",
        next: "the next request for a payment method",
      },
      autopay_removed: {
        name: "PayPal account removed",
        when: "When the PayPal account autopay charges is removed in PayPal",
        next: "the next PayPal account removed",
      },
      autopay_paused: {
        name: "Autopay paused",
        when: "The morning after Settings stops autopay charging the customer's bank account or PayPal account",
        next: "the next autopay paused",
      },
      subscription_cancelled: {
        name: "Subscription cancelled",
        when: "When the customer cancels a subscription",
        next: "the next subscription cancelled",
      },
      subscription_skipped: {
        name: "Subscription run skipped",
        when: "When staff skip a run and ask for the customer to be told",
        next: "the next run skipped",
      },
      subscription_ended: {
        name: "Subscription ended",
        when: "When staff end a subscription and ask for the customer to be told",
        next: "the next subscription ended",
      },
      subscription_amount: {
        name: "Subscription amount changed",
        when: "When what a subscription bills changes",
        next: "the next amount changed",
      },
      quote: { name: "New quote", when: "When a quote is sent", next: "the next quote sent" },
      quote_reminder: {
        name: "Quote reminder",
        when: "In the week before a quote runs out, or when staff remind the customer of it",
        next: "the next quote reminder",
      },
      quote_approved: {
        name: "Quote approved",
        when: "To the customer, when they approve",
        next: "the next quote approved",
      },
      credit_note: { name: "Credit note", when: "When a credit note is issued", next: "the next credit note" },
      statement: { name: "Statement", when: "When staff send one", next: "the next statement" },
      portal_invite: {
        name: "Portal invitation",
        when: "When a customer or a person is added",
        next: "the next portal invitation",
      },
      signin_link: { name: "Sign-in link", when: "When a customer asks for one", next: "the next sign-in link" },
      quote_decided: {
        name: "A quote was decided",
        when: "To Admins and Billing, when a customer approves or declines",
        next: "the next quote decided",
      },
      autopay_stopped: {
        name: "Autopay stopped",
        when: "To Admins and Billing, after the last try fails",
        next: "the next time autopay stops",
      },
      subscription_cancelled_staff: {
        name: "A subscription was cancelled",
        when: "To the address set under Customer portal, when a customer cancels",
        next: "the next cancellation",
      },
      subscription_change: {
        name: "A change was asked for",
        when: "To Admins and Billing, when a customer asks for a change to a subscription",
        next: "the next change asked for",
      },
      project_budget: {
        name: "A project's budget is 80% used",
        when: "To its lead, when its hours pass 80% of its budget",
        next: "the next project past 80% of its budget",
      },
      password_reset: {
        name: "Password reset",
        when: "To a staff member who asks, for a local account",
        next: "the next password reset",
      },
    },
    // The editor's head, under the page's title.
    allTemplates: "All templates",
    editedHead: "edited by {who}, {when}",
    // The section's line for a kind whose days are set on another page, which it leads to.
    after:
      "Sent {days} day after the due date, as set under {settings}. | Sent {days} days after the due date, as set under {settings}.",
    afterNone: "None is sent: no reminder goes after the due date, as set under {settings}.",
    before:
      "Sent {days} day before the due date, as set under {settings}. | Sent {days} days before the due date, as set under {settings}.",
    beforeNone: "None is sent: no reminder goes before the due date, as set under {settings}.",
    beforeCharge:
      "Sent {days} day before each autopay charge, as set under {settings}. | Sent {days} days before each autopay charge, as set under {settings}.",
    beforeChargeNone: "None is sent: no email goes before an autopay charge, as set under {settings}.",
    expiring:
      "Sent {days} day before a saved card runs out, as set under {settings}. | Sent {days} days before a saved card runs out, as set under {settings}.",
    expiringNone: "None is sent: nobody is asked for a new card, as set under {settings}.",
    language: "Language",
    languageEdited: "{language}: edited by {who}, {when}.",
    languageOwn: "{language}: BillCycle's own, until it is changed.",
    otherLanguages: "The other languages send BillCycle's own until they are changed.",
    subject: "Subject",
    html: "HTML",
    htmlHelp:
      "The whole email: its layout, colours and words. Checked before saving: every variable must be one BillCycle knows.",
    htmlHelpMust:
      "The whole email: its layout, colours and words. Checked before saving: every variable must be one BillCycle knows, and {must} must be there.",
    // What the help says a kind's template must hold, by the variable a save is refused without.
    must: {
      pay: "the link to pay",
      receipt: "the link to the receipt",
      code: "the support code",
      autopay: "the link to turn on autopay",
      quote: "the link to the quote",
      signIn: "the link to sign in",
      reset: "the link to choose a password",
    },
    variables: "Variables",
    variablesHelp: "Click one to put it where the cursor is. Custom fields are listed too.",
    livePreview: "Live preview",
    previewWith: "Preview with",
    byName: "Each variable by its name",
    to: "To",
    previewSubject: "Subject",
    sendTest: "Send a test to me",
    reset: "Reset to BillCycle's",
    // Beside Send a test: where it goes, what fills it in, and in which language; and in the notice once it went.
    sendsTo: "Sends to {email}, {from}, in {language}. Nothing is saved.",
    from: "filled in from {from}",
    fromSent: "filled in from the email sent {when}",
    fromNames: "with each variable by its name",
    noAddress: "You have no email address to send a test to: add one under {profile}.",
    profile: "Profile",
    tested: "Test sent to {email}, {from}, in {language}.",
    notTested: "The test was not sent: {problem}",
    resetDone: "Reset to BillCycle's own.",
    savedIdle: "Saved, it goes out with {next} in {language}. Every change is logged under Activity.",
  },
  // A length of time a setting gives, in the largest unit it is whole in: "15 minutes", "1 hour", "30 days", "1 year".
  lengths: {
    minutes: "{n} minute | {n} minutes",
    hours: "{n} hour | {n} hours",
    days: "{n} day | {n} days",
    years: "{n} year | {n} years",
    // One hour, as a sentence says it: "It works once, within an hour."
    anHour: "an hour",
  },
  // The foot of every list: how many of its rows are shown, of how many and of what, "15 of 39 customers", and for a
  // list longer than a page the pages by number.
  pager: {
    // By what the list is of, as BasePager's what names it; the words agree with how many there are in all.
    of: {
      customers: "{shown} of {total} customers | {shown} of {total} customer | {shown} of {total} customers",
      quotes: "{shown} of {total} quotes | {shown} of {total} quote | {shown} of {total} quotes",
      invoices: "{shown} of {total} invoices | {shown} of {total} invoice | {shown} of {total} invoices",
      subscriptions:
        "{shown} of {total} subscriptions | {shown} of {total} subscription | {shown} of {total} subscriptions",
      payments: "{shown} of {total} payments | {shown} of {total} payment | {shown} of {total} payments",
      declined:
        "{shown} of {total} declined tries | {shown} of {total} declined try | {shown} of {total} declined tries",
      clearing:
        "{shown} of {total} bank payments clearing | {shown} of {total} bank payment clearing | {shown} of {total} bank payments clearing",
      refunds: "{shown} of {total} refunds | {shown} of {total} refund | {shown} of {total} refunds",
      creditNotes: "{shown} of {total} credit notes | {shown} of {total} credit note | {shown} of {total} credit notes",
      products: "{shown} of {total} products | {shown} of {total} product | {shown} of {total} products",
      projects: "{shown} of {total} projects | {shown} of {total} project | {shown} of {total} projects",
      emails: "{shown} of {total} emails | {shown} of {total} email | {shown} of {total} emails",
      events: "{shown} of {total} events | {shown} of {total} event | {shown} of {total} events",
      entries: "{shown} of {total} entries | {shown} of {total} entry | {shown} of {total} entries",
    },
    pages: "Pages",
    previous: "Previous page",
    next: "Next page",
    // Where pages are left out of the numbers, between the first, the one shown and the last.
    gap: "…",
  },
  // Reports: the figures behind the business, a tab to each report, each over a period and in one currency.
  reports: {
    title: "Reports",
    tabs: "Which report",
    names: {
      revenue: "Revenue",
      aging: "Aging",
      mrr: "Monthly recurring",
      methods: "By method",
      tax: "Tax collected",
      fees: "Fees collected",
      time: "Time",
    },
    // Over the tabs: the period a report is of, which Aging and Time, being of today, have none of; the currency, by
    // its code; and the report as a CSV.
    period: "Period",
    periods: {
      "this-year": "This year",
      "last-12-months": "Last 12 months",
      "this-quarter": "This quarter",
      "last-year": "Last year",
    },
    currency: "Currency",
    download: "Download CSV",
    // The period as a line ends with it: "How customers paid this year", "… in the last 12 months".
    when: {
      "this-year": "this year",
      "last-12-months": "in the last 12 months",
      "this-quarter": "this quarter",
      "last-year": "last year",
    },
    // What the row under a table by month or by quarter adds up.
    wholes: {
      "this-year": "Year",
      "last-12-months": "12 months",
      "this-quarter": "Quarter",
      "last-year": "Year",
    },
    // Under the title, each report's own line: "Billed and collected, Jan 1 to Dec 6, 2026"; "What is owed on December
    // 6, 2026, by how late it is". Tax collected says how tax is worked out, by where the customer is or at one rate, and
    // which invoices count: those paid, or those issued.
    subs: {
      revenue: "Billed and collected, {span}",
      aging: "What is owed on {day}, by how late it is",
      methods: "How customers paid {when}",
      tax: {
        paid: {
          location: "Tax by where the customer is, on the invoices paid {when}",
          one_rate: "Tax at each rate, on the invoices paid {when}",
        },
        issued: {
          location: "Tax by where the customer is, on the invoices issued {when}",
          one_rate: "Tax at each rate, on the invoices issued {when}",
        },
      },
      fees: "The processing fees customers paid, against what each provider kept",
      mrr: "What subscriptions bring in each month, and what changed {when}",
      time: "Hours logged, invoiced and still to invoice",
    },
    // A period from its first day to the last it has figures for: "Jan 1 to Dec 6, 2026".
    span: "{from} to {to}",
    // Under the tabs: the currency the report is in, by its code. Nothing is ever converted.
    inOne:
      "In {currency}, the one currency your customers are billed in. Each currency is totalled on its own, and nothing is converted.",
    inSome:
      "In {currency}, one of the currencies your customers are billed in. Each currency is totalled on its own, and nothing is converted.",
    // A period by name, as a chart's label says it: "2026", "Q4 2026", "Jan 2026 to Dec 2026"; and the line over a
    // chart by month: "2026, by month · December so far", "2026 · December so far".
    quarter: "Q{n} {year}",
    months: "{from} to {to}",
    byMonth: "{period}, by month",
    soFar: "{period}, by month · {month} so far",
    soFarAlone: "{period} · {month} so far",
    // What the figures count.
    invoices: "No invoices | {n} invoice | {n} invoices",
    openInvoices: "No open invoices | {n} open invoice | {n} open invoices",
    payments: "No payments | {n} payment | {n} payments",
    customers: "No customers | {n} customer | {n} customers",
    days: "{n} days | {n} day | {n} days",
    // The tables' words that several reports share.
    none: "—",
    noFee: "No fee",
    total: "Total",
    month: "Month",
    customer: "Customer",
    invoicesHead: "Invoices",
    amount: "Amount",
    share: "Share",
    figures: "The figures",
    feesCollected: "Fees collected",
    providersFees: "Provider's fees",
    // Under a way money came: "Through Stripe", or "Recorded by staff".
    through: "Through {provider}",
    recordedByStaff: "Recorded by staff",
    revenue: {
      billed: "Billed",
      collected: "Collected",
      // What share of what was billed was collected, and what is still open on the period's invoices.
      ofBilled: "Collected of billed",
      stillOpen: "{amount} still open",
      daysToPay: "Days to get paid",
      daysToPaySub: "On average, leaving out autopay",
      chart: "Billed and collected",
      chartLabel: "Billed and collected by month, {period}",
      top: "Top customers",
      topSub: "By what was billed {when}",
      allCustomers: "All customers",
      shareLabel: "Share of what was billed",
      openNow: "Open now",
      nothing: "Nothing was billed {when}.",
    },
    // The spans of lateness, as home names them, and as the columns by customer name them.
    ages: {
      notDue: "Not yet due",
      days30: "1–30 days",
      days60: "31–60 days",
      days90: "61–90 days",
      over90: "Over 90 days",
    },
    agesShort: {
      notDue: "Not yet due",
      days30: "1–30",
      days60: "31–60",
      days90: "61–90",
      over90: "Over 90",
    },
    aging: {
      outstanding: "Outstanding",
      overdue: "Overdue",
      // The invoice overdue the longest: "93 days", "INV-2026-0281 · Osprey Charter Services".
      oldest: "Oldest",
      oldestSub: "{number} · {customer}",
      nothingOverdue: "Nothing overdue",
      byAge: "By age",
      byAgeSub: "{amount} in {invoices}",
      byAgeLabel: "Outstanding by age",
      // A part of the bar, pointed at: "31–60 days: $4,400.00".
      ageTitle: "{age}: {amount}",
      age: "Age",
      overdueFirst: "Overdue, oldest first",
      overdueSub: "{invoices} · reminders and late fees go out on their own",
      overdueInvoices: "Overdue invoices",
      invoice: "Invoice",
      title: "Title",
      due: "Due",
      daysLate: "Days late",
      balance: "Balance",
      noneOverdue: "Nothing is overdue.",
      byCustomer: "By customer",
      byCustomerSub: "{customers} with an open balance, the most overdue first",
      noneOwed: "Nobody owes anything.",
    },
    methods: {
      collected: "Collected",
      online: "Paid online",
      onlineSub: "{share} of it, by card, bank account or PayPal",
      autopay: "By autopay",
      byStaff: "Recorded by staff",
      byStaffSub: "Checks and bank transfers",
      howPaid: "How customers paid",
      howPaidSub: "Money collected {when}, by method",
      nothing: "Nothing came in {when}.",
      brands: "Cards, by brand",
      brandsSub: "{amount} on {payments}",
      cardPayments: "no card payments | {n} card payment | {n} card payments",
      noCards: "Nothing was paid by card {when}.",
      // A card whose brand the payment provider did not say.
      otherBrand: "Other cards",
      brand: "Brand",
      byMethod: "By method",
      method: "Method",
      payments: "Payments",
      byAutopay: "By autopay",
      // Under the table: what each provider kept of what was paid through it before the fee, of the payments whose fee
      // it has said: "Of what was paid before the processing fee, Stripe kept 3.03% on cards and 0.45% on bank
      // accounts, and PayPal kept 3.69%. See fees collected."
      keptBefore: "Of what was paid before the processing fee, {kept}.",
      kept: "{provider} kept {parts}",
      keptOn: {
        card: "{rate} on cards",
        bank_account: "{rate} on bank accounts",
      },
      keptTwo: "{first}, and {second}",
      // After it: what each provider kept besides for the disputes of what was paid through it, which is no part of
      // the processing fee: "Stripe kept $15.00 more for disputes."
      disputesLine: "{kept}.",
      keptForDisputes: "{provider} kept {amount} more for disputes",
      seeFees: "See fees collected",
    },
    tax: {
      // What the figures are called by when an invoice's tax counts, as Settings › Taxes says: collected on the invoices
      // paid, or charged on those issued.
      counted: {
        paid: {
          tax: "Tax collected",
          on: "On invoices paid {when}",
          head: "Collected",
          byQuarter: "Counted when the invoice was paid",
          invoices: "Invoices paid",
        },
        issued: {
          tax: "Tax charged",
          on: "On invoices issued {when}",
          head: "Charged",
          byQuarter: "Counted when the invoice was issued",
          invoices: "Invoices issued",
        },
      },
      taxable: "Taxable sales",
      taxableSub: "of {amount} in sales",
      toCollect: "Still to collect",
      toCollectSub: "On invoices not yet paid",
      exempt: "Exempt customers",
      noneExempt: "None",
      byRegion: "By region",
      byRegionSub: "From each invoice's own tax lines: the state's or country's, and the town's where it has one",
      byRate: "By rate",
      byRateSub: "From each invoice's own tax lines",
      where: "Where",
      rate: "Rate",
      registration: "Registration",
      taxableHead: "Taxable",
      // Under a state on a phone, where the column folds away: "$102.30 still to collect".
      stillToCollect: "{amount} still to collect",
      localTax: "Local tax",
      nothing: "No tax was charged, and none is owed.",
      byQuarter: "By quarter",
      quarter: "Quarter",
      sales: "Sales",
      taxHead: "Tax",
      // How tax is worked out now: each state with its rate and its towns', "6%, plus 1% in 6 towns", each other place
      // with its taxes, "GST 5% and QST 9.975%", or each named rate; what is taxed; where each town's local tax is charged; and the customers marked exempt.
      how: "How tax is worked out",
      howByLocation: "By where the customer is",
      howOneRate: "One rate everywhere",
      plus: "{rate}, plus {towns}",
      inTowns: "{rate} in {towns}",
      towns: "no towns | {n} town | {n} towns",
      noSalesTax: "No sales tax",
      elsewhere: "Anywhere else",
      noneElsewhere: "None",
      // VAT in the European Union: each customer their own country's, or everybody the business's own, "Germany’s, 19%".
      eu: "European Union",
      // The customers who account for a tax themselves, whose list the European Union asks a business for.
      reversed: "Reverse charge",
      reversedSub: "Customers who account for the tax themselves, left out of what was taxable",
      reversedTax: "Tax",
      reversedTaxId: "Tax ID",
      reversedBilled: "Billed before tax",
      euTheirs: "Each country’s VAT",
      euOurs: "{country}’s VAT, {rate}",
      defaultRate: "{rate}, the default",
      taxed: "Taxed",
      taxedLines: "Lines marked taxable",
      notTaxed: "Not taxed",
      notTaxedLines: "Lines not marked taxable",
      chargedIn: "{state}’s local tax is charged in {towns}.",
      exemptOnFile: "Exempt, with a certificate on file:",
      exemptList: "Exempt:",
      // An exempt customer and what they were billed: "Mapleton Library Foundation, 2 invoices for $1,590.00".
      exemptBilled: "{name}, {invoices} for {amount}",
      noneExemptLine: "No customer is marked exempt.",
      certificate: "Certificate",
      settings: "Settings › Taxes",
      settingsSets: "sets the rates and where each applies.",
    },
    fees: {
      // What customers pay now: "Stripe 3% on cards, PayPal 3.5%".
      onCards: "{provider} {terms} on cards",
      onPayPal: "{provider} {terms}",
      noneCharged: "No fee is charged now",
      providersFees: "Providers' fees",
      keptBy: "What {providers} kept",
      // Payments whose fee their provider has yet to say, which count for nothing kept.
      notKnown: "every fee known | {n} payment's fee not yet known | {n} payments' fees not yet known",
      // What the providers kept besides for disputes, which is none of their fees for the payments: "$15.00 more for
      // disputes".
      forDisputes: "{amount} more for disputes",
      // The CSV's line of it.
      forDisputesHead: "Providers' fees for disputes",
      notCovered: "Not covered",
      notCoveredSub: "Providers' fees less the fees collected",
      covered: "Costs covered",
      coveredSub: "On cards and PayPal, the fees against what the providers kept",
      byMonth: "By month",
      chartLabel: "Fees collected and providers' fees by month, {period}",
      byProvider: "By provider",
      provider: "Provider",
      customersPay: "Customers pay",
      difference: "Difference",
      // A PayPal account is the one way PayPal takes.
      everyPayment: "Every payment",
      // Under the table: "Customers pay 3% on cards, 3.5% with PayPal, and nothing from a bank account; Settings ›
      // Payments sets the rates."
      customersPayLine: "Customers pay {parts};",
      payOnCards: "{terms} on cards",
      payNothingOnCards: "nothing on cards",
      payWithPayPal: "{terms} with PayPal",
      payNothingWithPayPal: "nothing with PayPal",
      payNothingFromBank: "nothing from a bank account",
      settings: "Settings › Payments",
      settingsSets: "sets the rates.",
    },
    // Monthly recurring: what the subscriptions bring in each month, and what changed it.
    mrr: {
      // The figures: monthly recurring, "3 subscriptions · 2 on autopay" under it while the period runs to today; what
      // the period gained, "New this year"; what it lost, with those cancelled that run to their end after it, "1 more
      // ends Dec 31", "2 more end by Jan 15, 2027"; and churn, what it lost of what was recurring as it began, "of the
      // $19,658 recurring on Jan 1, from 30 subscriptions".
      monthly: "Monthly recurring",
      subscriptions: "No subscriptions | {n} subscription | {n} subscriptions",
      onAutopay: "{subscriptions} · {n} on autopay",
      new: "New {when}",
      lost: "Lost or paused",
      ending: "{n} more ends {day} | {n} more end by {day}",
      lostSub: "{subscriptions} · {ending}",
      churn: "Churn",
      churnSub: "of the {amount} recurring on {day}, from {subscriptions}",
      noBase: "Nothing was recurring on {day}",
      chart: "Monthly recurring",
      chartSub: "At the end of each month, {period}",
      chartLabel: "Monthly recurring revenue at the end of each month, {period}",
      moves: "Gained and lost",
      movesSub: "Each month's change, in recurring amount",
      movesLabel: "Monthly recurring gained and lost each month, {period}",
      gained: "New",
      changed: "What changed",
      changes: "No changes {when} | {n} change {when} | {n} changes {when}",
      whatHappened: "What happened",
      subscription: "Subscription",
      eachMonth: "Each month",
      status: "Status",
      nothing: "Nothing changed {when}.",
      // What happened to a subscription, on the day it did: "Started Jan 15", "Paused Mar 3, until Jan 1, 2027",
      // "Cancelled Dec 4, ends Dec 31". A pause with no end, as autopay's last try leaves one, has no until.
      happened: {
        started: "Started {day}",
        paused: "Paused {day}",
        pausedUntil: "Paused {day}, until {until}",
        resumed: "Resumed {day}",
        changed: "Changed {day}",
        cancelled: "Cancelled {day}, ends {ends}",
        ended: "Ended {day}",
      },
      byMonth: "By month",
      recurring: "Recurring",
      subscriptionsHead: "Subscriptions",
      newHead: "New",
      lostHead: "Lost",
    },
    // Time: the week's hours, what of the time is still to invoice, what invoices billed of it and of milestones this
    // year, each project, and each person's billable share of the week.
    time: {
      logged: "Logged this week",
      // "32.75 h billable (70%)".
      loggedSub: "{hours} billable ({share})",
      notInvoiced: "Not invoiced",
      notInvoicedSub: "{hours} on hourly projects",
      fromTime: "Invoiced from time",
      fromTimeSub: "{hours} this year",
      milestones: "Milestones invoiced",
      milestonesSub: "On fixed-price projects",
      projects: "Projects",
      project: "Project",
      internal: "Internal",
      loggedHead: "Logged",
      budget: "Budget",
      used: "Used",
      notInvoicedHead: "Not invoiced",
      invoiced: "Invoiced",
      noProjects: "No projects in {currency} are under way, or were done this year.",
      share: "Billable share this week",
      shareSub: "Billable hours of each person's hours",
      // A person's share: "76% · 14 of 18.5 h", and the bar's name, "Sam Ortiz's billable share".
      shareOf: "{share} · {billable} of {hours}",
      shareLabel: "{name}'s billable share",
      nobody: "Nobody has logged time this week.",
      // The CSV's own rows and columns: the hours under the figures, and each person's.
      unbilledHours: "Hours not invoiced",
      fromTimeHours: "Hours invoiced from time",
      customer: "Customer",
      person: "Person",
      billable: "Billable",
    },
    // The CSV: a town by its state, "Burlington, Vermont"; and the file, by the report, the last day it has figures for
    // and the currency: "revenue-2026-12-06-usd.csv".
    csv: {
      local: "{town}, {state}",
      file: "{report}-{day}-{currency}.csv",
    },
  },
  // Emails: everything BillCycle sends, and what became of it.
  emails: {
    title: "Emails",
    sub: "Everything BillCycle sends, and what became of it",
    tabs: "Which emails",
    sent: "Sent",
    outbox: "Outbox",
    failed: "Failed",
    held: "Email is waiting in the outbox.",
    heldMore: "It goes out once Sending mail has a server to send it through.",
    find: "Find by subject, address or customer",
    kind: "Kind",
    everyKind: "Every kind",
    // Each kind of email, as a row says it and as the Kind filter offers it.
    kinds: {
      autopay_before: "Before an autopay charge",
      autopay_failed: "Autopay failed",
      autopay_new_card: "New card asked for",
      method_request: "Payment method asked for",
      autopay_removed: "PayPal account removed",
      autopay_paused: "Autopay paused",
      autopay_stopped: "Autopay stopped",
      invoice: "Invoice",
      credit_note: "Credit note",
      statement: "Statement",
      reminder: "Reminder",
      overdue: "Overdue reminder",
      late_fee: "Late fee",
      signin_link: "Sign-in link",
      portal_invite: "Portal invite",
      password_reset: "Password reset",
      receipt: "Receipt",
      bank_started: "Bank payment started",
      bank_returned: "Bank payment returned",
      subscription_skipped: "Subscription run skipped",
      subscription_ended: "Subscription ended",
      subscription_cancelled: "Cancellation",
      subscription_cancelled_staff: "Cancellation, to staff",
      subscription_change: "Change asked for, to staff",
      project_budget: "Budget 80% used, to its lead",
      subscription_amount: "Subscription amount changed",
      autopay_on: "Autopay on",
      support_code: "Support code",
      autopay_link: "Link to turn on autopay",
      card_expiring: "Card expiring",
      quote: "Quote",
      quote_reminder: "Quote reminder",
      quote_approved: "Quote approved",
      quote_decided: "Quote answered, to staff",
    },
    // The Kind filter's reminders are both kinds, before the due date and after; its receipts are the receipts and the
    // emails saying a bank payment started, whose receipt follows once it clears, or that the bank returned it; its
    // subscriptions are a run skipped, an end, a cancellation, with what tells staff of it and of a change asked for,
    // and a new amount; its autopay emails say it is on, carry a support code or a link to turn it on, ask for the new
    // card before a saved one runs out or for a payment method staff asked for, or are those of its charges: before
    // one, after a try the bank declined, asking for another card, and telling staff it stopped; its sign-in links are
    // those asked for or sent by staff, and the portal's invitations.
    kindsOffered: {
      invoice: "Invoices",
      reminders: "Reminders",
      receipts: "Receipts",
      autopay: "Autopay",
      subscriptions: "Subscriptions",
      quotes: "Quotes",
      support_codes: "Support codes",
      signin_links: "Sign-in links",
      staff_notices: "Staff notices",
    },
    when: "When",
    last30: "Last 30 days",
    last7: "Last 7 days",
    thisYear: "This year",
    anyTime: "Any time",
    email: "Email",
    to: "To",
    status: "Status",
    statuses: {
      queued: "Queued",
      sent: "Sent",
      failed: "Failed",
      bounced: "Bounced",
    },
    nextTry: "Next try {time}",
    waitsForServer: "Waits for a server",
    none: "No email yet",
    noneMore: "Everything BillCycle sends is listed here: when it went, who it went to, and what became of it.",
    noMatch: "No email matches these filters.",
    waiting: "Waiting to send",
    waitingAbout: "Each is tried again after a minute, then every 5 minutes.",
    nothingWaiting: "Nothing waiting to send",
    nothingWaitingMore:
      "Every email has gone to the mail server. An email waits here only while the server cannot be reached, and is tried again after a minute, then every 5 minutes.",
    couldNot: "{n} email could not be delivered. | {n} emails could not be delivered.",
    couldNotMore: "Whoever it went to does not know it failed, so fix the address or resend it.",
    couldNotCustomer: "The customer does not know it failed, so fix the address or resend it.",
    resend: "Resend",
    // Sent's warning, about the latest failure nobody has dealt with: its kind, then who it went to and when.
    failedKinds: {
      autopay_before: "An email before an autopay charge could not be delivered.",
      autopay_failed: "An email saying autopay failed could not be delivered.",
      autopay_new_card: "An email asking for another card could not be delivered.",
      method_request: "An email asking for a payment method could not be delivered.",
      autopay_removed: "An email saying autopay paused, as a PayPal account was removed, could not be delivered.",
      autopay_paused: "An email saying autopay paused, as it no longer charges their method, could not be delivered.",
      autopay_stopped: "An email telling staff autopay stopped could not be delivered.",
      invoice: "An invoice could not be delivered.",
      credit_note: "A credit note could not be delivered.",
      statement: "A statement could not be delivered.",
      reminder: "A reminder could not be delivered.",
      overdue: "A reminder could not be delivered.",
      late_fee: "An email saying a late fee was added could not be delivered.",
      signin_link: "A sign-in link could not be delivered.",
      portal_invite: "A portal invitation could not be delivered.",
      password_reset: "A password reset could not be delivered.",
      receipt: "A receipt could not be delivered.",
      bank_started: "An email saying a bank payment started could not be delivered.",
      bank_returned: "An email saying a bank payment was returned could not be delivered.",
      subscription_skipped: "An email saying a subscription's run was skipped could not be delivered.",
      subscription_ended: "An email saying a subscription ended could not be delivered.",
      subscription_cancelled: "An email saying a subscription is cancelled could not be delivered.",
      subscription_cancelled_staff: "An email telling staff of a cancellation could not be delivered.",
      subscription_change: "An email telling staff of a change asked for could not be delivered.",
      project_budget: "An email telling a project's lead its budget is 80% used could not be delivered.",
      subscription_amount: "An email saying a subscription's amount changes could not be delivered.",
      autopay_on: "An email saying autopay is on could not be delivered.",
      support_code: "A support code could not be delivered.",
      autopay_link: "A link to turn on autopay could not be delivered.",
      card_expiring: "An email saying a saved card is about to expire could not be delivered.",
      quote: "A quote could not be delivered.",
      quote_reminder: "A reminder about a quote could not be delivered.",
      quote_approved: "A signed copy of an approved quote could not be delivered.",
      quote_decided: "An email telling staff of a quote's answer could not be delivered.",
    },
    failedKind: "An email could not be delivered.",
    failedMore: "The email to {address} on {day} failed, and BillCycle stopped trying.",
    bouncedMore: "The email to {address} on {day} was sent, and came back.",
    failedOthers: "One more is waiting on Failed. | {n} more are waiting on Failed.",
    open: "Open",
    nothingFailed: "Nothing has failed",
    nothingFailedMore: "An email the mail server will not take, or one that comes back, shows here with the reason.",
    handled: "How failures are handled",
    handledDown: "The mail server out of reach, or busy:",
    handledDownMore:
      "tried again after a minute, then every 5 minutes, for as long as Sending mail says to keep trying, then marked failed.",
    handledRefused: "An address or an email the server refuses:",
    handledRefusedMore: "marked failed at once, with what the server answered.",
    handledBounced: "An email that is sent and then comes back:",
    handledBouncedMore:
      "marked failed, with the reason, where Sending mail reads the mailbox bounces go to. Otherwise it stays as sent.",
    handledLink: "A link that runs out first,",
    handledLinkMore: "such as a password reset's: marked failed when it does, since it would no longer work.",
    // Coming up, under Waiting to send: what BillCycle will send in the next 14 days.
    comingUp: "Coming up",
    comingUpAbout: "What BillCycle will send in the next 14 days, as things stand today",
    comingWhen: "When",
    comingWhat: "What",
    comingWho: "Who",
    comingEmails: "Emails",
    // What is coming up, by the kind the API gives, and for a day's reminders or a day's runs of subscriptions, how many
    // invoices they are for.
    coming: {
      invoice: "Scheduled invoice",
      reminder: "Reminder | Reminders",
      overdue: "Overdue reminder | Overdue reminders",
      runs: "New invoice | New invoices",
      quote_reminder: "Quote reminder",
      autopay_try: "Autopay try",
      autopay_before: "Before an autopay charge",
    },
    // Who and what a scheduled invoice is: "Kestrel Law, Website redesign, $2,274.12".
    comingInvoice: "{customer}, {title}, {total}",
    comingInvoiceUntitled: "{customer}, {total}",
    // Who a day's reminders are for: "Copperline Logistics, INV-2026-0402, due Dec 15", or "10 invoices due Dec 16".
    comingReminder: "{customer}, {number}, due {due}",
    comingReminders: "{n} invoices due {due}",
    // Who a quote's reminder is for: "Harbor & Pine Dental, QUO-2026-0090, valid until Dec 30".
    comingQuote: "{customer}, {number}, valid until {until}",
    // Who a day's runs of subscriptions bill, as drawn: "Juniper Ridge Veterinary's subscription, $45.00", with what its
    // invoice will come to; or "7 subscriptions".
    comingRun: "{customer}'s subscription, {total}",
    comingRuns: "{n} subscriptions | {n} subscription | {n} subscriptions",
    // A day's runs whose invoices autopay charges that day, as drawn: "Harbor & Pine Dental's subscription, $1,250.00,
    // paid by autopay with a receipt", or "7 subscriptions, 2 paid by autopay with a receipt".
    comingRunAutopay: "{customer}'s subscription, {total}, paid by autopay with a receipt",
    comingRunsAutopay: "{n} subscriptions, {k} paid by autopay with a receipt",
    // A try autopay will make, as drawn: whose and of which invoice, by its number, or for a run to come, whose invoice
    // has none yet, by the subscription and the day of its run ("Managed IT of Dec 15"), and what it emails: its receipt,
    // or for a bank account the word that the payment started, when it goes through, and a notice when it fails, as
    // Settings › Autopay says.
    comingTryRun: "{name} of {day}",
    comingTry: "{customer}, {what}: a receipt if the charge goes through, or a notice if it fails",
    comingTryReceipt: "{customer}, {what}: a receipt if the charge goes through",
    comingTryBank: "{customer}, {what}: word that the payment started if it goes through, or a notice if it fails",
    comingTryBankOnly: "{customer}, {what}: word that the payment started if it goes through",
    comingTryNotice: "{customer}, {what}: a notice if the charge fails",
    // A day's emails before autopay's charges, as drawn: "Harbor & Pine Dental and Kestrel Law, charged Dec 14".
    comingBefore: "{customers}, charged {on}",
    comingCount: "{n} emails | {n} email | {n} emails",
    nothingComing: "Nothing coming up",
    nothingComingMore:
      "An invoice scheduled to be sent, a subscription's next invoice, or a reminder to go out on its own, waits here until it goes.",
    // An email's delivery record, opened beside the list.
    record: {
      to: "To",
      name: "Name",
      kind: "Kind",
      queued: "Queued",
      sent: "Sent",
      nextTry: "Next try",
      onceServer: "Once Sending mail has a server",
      expires: "Link runs out",
      why: "Why",
      messageId: "Message-ID",
      delivery: "Delivery",
      put: "Put in the outbox",
      taken: "Taken by the mail server",
      notSent: "Not sent: {reply}",
      failed: "Failed: {reply}",
      // The blind copy to staff that Sending mail asks for, sent right after the email.
      copied: "Copied to {address}",
      notCopied: "Not copied to staff: {reply}",
      // What a mail server further on wrote back of it, read from the mailbox bounces go to.
      delayed: "Not delivered yet: {reply}",
      bounced: "Came back: {reply}",
      cameBack: "Came back",
      customer: "Customer",
      // A failure dealt with: sent again, with the email that did it, or marked handled.
      handled: "Handled",
      resentBy: "Sent again by {who}, {when}",
      handledBy: "Marked as handled by {who}, {when}",
      seeResent: "See the new email",
      resend: "Resend",
      changeAddress: "Change the address",
      markHandled: "Mark as handled",
      marked: "Marked as handled.",
      message: "The message, as it was sent",
      messageQueued: "The message, as it will be sent",
      seeMessage: "See the message",
    },
    // Resending a failed invoice email, to the same address or another, which can take the failed one's place.
    resending: {
      title: "Resend the invoice",
      body: "The email to {address} failed. Send it there again, or to another address.",
      to: "Send to",
      billing: "Make it the billing email for {customer}",
      billingHelp: "Invoices go there from now on, in place of {address}.",
      cancel: "Cancel",
      send: "Resend invoice",
      sent: "Sent {number} again, to {to}.",
    },
    // See the message: an email as it landed, written again from what was kept of it.
    message: {
      title: "The message",
      from: "From",
      to: "To",
      subject: "Subject",
      date: "Date",
      // Beside the date of an email not sent yet.
      scheduled: "Scheduled",
      number: "Number",
      link: "Link",
      notKept: "Not kept, so its button leads nowhere here.",
      // An email not sent yet: its link is made when it goes, for each address it goes to.
      comingLink:
        "Made when it goes, so its button leads nowhere here. | Made when it goes, one for each of the {n} addresses it goes to, so its button leads nowhere here.",
      // A scheduled invoice, which takes its number when it goes, as the send window says it; and a subscription's run,
      // whose invoice is made when it goes and numbered then.
      comingNumber: "It takes the next number when it goes: {number}, unless another invoice is sent first.",
      openInvoice: "Open {number}",
      openDraft: "Open the draft",
      openSubscription: "Open the subscription",
    },
  },
  // Payment events: what the payment provider told BillCycle, and what BillCycle did with it, with Replay for one that
  // ran out of tries (api/v1/admin/paymentevents).
  paymentEvents: {
    title: "Payment events",
    sub: "What Stripe and PayPal told BillCycle, and what BillCycle did with it",
    download: "Download log",
    tabs: "Payment events",
    all: "All",
    failed: "Failed",
    ignored: "Ignored",
    find: "Find by event, customer or ID",
    provider: "Provider",
    allProviders: "All providers",
    when: "When",
    whens: {
      last30: "Last 30 days",
      last7: "Last 7 days",
      thisYear: "This year",
    },
    // The card that says where the provider sends its events, how each is checked, and how they have come.
    where: "Where the providers send events",
    paymentSettings: "Payments settings",
    sendsTo: "{provider} sends events to",
    copy: "Copy {provider}'s address",
    standIn: "The stand-in hands its events to this server directly: there is no address to give it.",
    checked: {
      stripe: "Each event is checked against your Stripe signing secret",
      dev: "Each event is checked against the Stripe stand-in's own signature",
      paypal: "Each event's signature is checked with PayPal",
      dev_paypal: "Each event is checked against the PayPal stand-in's own signature",
    },
    lastEvent: "Last event {when} · {n} event since {first} | Last event {when} · {n} events since {first}",
    noEvent: "Last event none yet",
    // The alert over the list, which names the latest event that failed, and what waits on it.
    alert: "An event failed to process.",
    alertFrom: "from {provider} for {about}.",
    alertFromNobody: "from {provider}.",
    waits: {
      payment: "Until it is processed, what it says is not on the payment.",
      charge_changed: "Until it is processed, the payment may not show the fee the provider kept.",
      refunded: "Until it is processed, the refund does not show on the payment.",
      disputed: "Until it is processed, the dispute does not show on the payment.",
      dispute_closed: "Until it is processed, the payment does not show how its dispute ended.",
      card_changed: "Until it is processed, the saved card is not brought up to date.",
      method_removed: "Until it is processed, the removed method is still listed as saved.",
    },
    others: "{n} more waits on Failed. | {n} more wait on Failed.",
    open: "Open",
    // The list.
    whenColumn: "When",
    from: "From",
    event: "Event",
    about: "About",
    status: "Status",
    notUsed: "not used by BillCycle",
    replayedOn: "Replayed {day}",
    handled: "Marked handled",
    replay: "Replay",
    none: "No payment events yet",
    noneMore:
      "What Stripe and PayPal tell BillCycle about payments, refunds and disputes is listed here as it arrives.",
    noMatch: "No events match.",
    nothingFailed: "Nothing failed",
    nothingFailedMore: "Every event BillCycle uses was processed, or was dealt with.",
    statuses: {
      pending: "Pending",
      processed: "Processed",
      ignored: "Ignored",
      failed: "Failed",
    },
    // Each event in plain words, by its name with each dot and dash as an underscore. One these words do not know has
    // none.
    says: {
      payment_intent_succeeded: "A payment went through",
      payment_intent_payment_failed: "A payment was declined",
      payment_intent_processing: "A bank payment started clearing",
      payment_intent_requires_action: "A payment waits for the customer's bank to approve it",
      payment_intent_canceled: "A payment was cancelled",
      payment_method_automatically_updated: "A saved card's bank updated it",
      payment_method_updated: "A saved card was changed",
      payment_method_detached: "A saved card was removed",
      setup_intent_succeeded: "A card was saved",
      charge_refunded: "A refund went through",
      charge_updated: "A charge was updated, as with the fee {provider} kept",
      charge_dispute_created: "A customer disputed a payment",
      charge_dispute_closed: "A dispute was decided",
      charge_dispute_funds_reinstated: "Money a dispute took came back",
      customer_updated: "Customer details changed at {provider}",
      // PayPal's, by its own names for them.
      PAYMENT_CAPTURE_COMPLETED: "A PayPal payment went through",
      PAYMENT_CAPTURE_DENIED: "A PayPal payment was declined",
      PAYMENT_CAPTURE_REFUNDED: "A PayPal refund went through",
      CUSTOMER_DISPUTE_CREATED: "A customer disputed a PayPal payment",
      CUSTOMER_DISPUTE_UPDATED: "A PayPal dispute was updated",
      CUSTOMER_DISPUTE_RESOLVED: "A PayPal dispute was resolved",
      VAULT_PAYMENT_TOKEN_CREATED: "A PayPal account was saved",
      // The same, for an account the customer saved for autopay to charge.
      VAULT_PAYMENT_TOKEN_CREATEDForAutopay: "A PayPal account was saved for autopay",
      VAULT_PAYMENT_TOKEN_DELETED: "A saved PayPal account was removed",
    },
    // The providers, as a chip names them, and in a sentence. The two development stand-ins are named apart, as they
    // show side by side.
    providers: {
      stripe: "Stripe",
      dev: "Stripe stand-in",
      paypal: "PayPal",
      dev_paypal: "PayPal stand-in",
    },
    named: {
      stripe: "Stripe",
      dev: "the Stripe stand-in",
      paypal: "PayPal",
      dev_paypal: "the PayPal stand-in",
    },
    bank: "Bank",
    // One event, opened beside the list.
    panel: {
      title: "Payment event",
      openIn: "Open in {provider}",
      markHandled: "Mark as handled",
      what: "What",
      from: "From",
      payment: "Payment",
      invoices: "Invoices",
      customer: "Customer",
      received: "Received",
      caughtUp: "Found by the hourly catch-up: it never arrived by itself.",
      tries: "Tries",
      triesAt: "{n}, at {time} | {n}, the last at {time}",
      triesOn: "{n}, on {day} at {time} | {n}, the last on {day} at {time}",
      nextTry: "Next try",
      replayed: "Replayed",
      handled: "Handled",
      by: "{who}, {when}",
      event: "Event",
      happened: "What happened",
      sentIt: "As {provider} sent it",
    },
    // What happened to it, newest first: how it came, then each try, then what waits.
    happened: {
      received: "Received from {provider}, signature checked.",
      found: "Found at {provider} by the hourly catch-up.",
      first: "First try",
      second: "Second try",
      third: "Third try",
      nth: "Try {n}",
      processed: "{try} processed it.",
      ignored: "{try} ignored it: BillCycle does not use it.",
      failed: "{try} failed: {problem}",
      failedAgain: "{try} failed, the same way.",
      failedTold: "{try} failed.",
      replayProcessed: "{who} replayed it, and it was processed.",
      replayIgnored: "{who} replayed it: BillCycle does not use it.",
      replayFailed: "{who} replayed it, and it failed: {problem}",
      noMore: "No more tries until it is replayed.",
      next: "Will be tried again on its own.",
      waiting: "Waiting for its first try.",
      marked: "{who} marked it handled.",
    },
    // What a replay came to, after its word in bold, and marking one handled.
    replayed: "Replayed.",
    replayedDispute: "The dispute is now on {number}, and {customer}'s payment shows it.",
    replayedRefund: "The refund is now on {number}.",
    replayedPayment: "{number} is up to date.",
    replayedDone: "It was processed.",
    replayedIgnored: "BillCycle does not use it, so it is ignored.",
    replayedWaiting: "It is being tried.",
    failedAgain: "It failed again.",
    marked: "Marked as handled.",
    // The log, as a spreadsheet reads it: the events the filters choose.
    csv: {
      file: "payment-events-{day}.csv",
      day: "Day",
      time: "Time",
      provider: "Provider",
      event: "Event",
      type: "Type",
      what: "What",
      about: "About",
      status: "Status",
    },
  },
  // Activity: who did what, staff, customers and BillCycle itself, newest first (api/v1/admin/activity).
  activity: {
    title: "Activity",
    sub: "Who did what, staff and BillCycle itself, newest first",
    export: "Export CSV",
    // The filters. A member of staff is offered by their name; BillCycle and Customers only once they have done
    // something, and each area only once it has entries.
    filters: "Filters",
    find: "Find in activity",
    who: "Who",
    anyone: "Anyone",
    customers: "Customers",
    what: "What",
    everything: "Everything",
    when: "When",
    last7: "Last 7 days",
    last30: "Last 30 days",
    thisYear: "This year",
    anyTime: "Any time",
    clear: "Clear",
    // The line over a filtered list, from its parts: "4 entries by Sam Ortiz in the last 30 days".
    matched: "{n} entries {filters} | {n} entry {filters} | {n} entries {filters}",
    matchedBy: "by {who}",
    matchedByCustomers: "by customers",
    matchedAbout: "about {customer}",
    matchedWith: "with “{q}”",
    matchedIn: {
      sign_ins: "in sign-ins",
      settings: "in settings",
      invoices: "about invoices",
      late_fees: "about late fees",
      payments: "about payments",
      subscriptions: "about subscriptions",
      autopay: "about autopay",
      credit_notes: "about credit notes",
      quotes: "about quotes",
      customers: "about customers",
      portal: "in the portal",
      products: "about products",
    },
    matchedWhen: {
      last7: "in the last 7 days",
      last30: "in the last 30 days",
      thisYear: "this year",
    },
    none: "Nothing has happened yet",
    noneMore: "What staff do, and what BillCycle does by itself, is kept here as it happens.",
    noMatch: "Nothing here matches. Try other filters.",
    // The areas an entry can be in, as the What filter offers them and the chip beside an entry names them.
    areas: {
      sign_ins: "Sign-ins",
      settings: "Settings",
      quotes: "Quotes",
      invoices: "Invoices",
      late_fees: "Late fees",
      payments: "Payments",
      subscriptions: "Subscriptions",
      autopay: "Autopay",
      credit_notes: "Credit notes",
      customers: "Customers",
      portal: "Portal",
      projects: "Time and projects",
      products: "Products",
      other: "Other",
    },
    // An entry: who acted, in bold, and what they did.
    line: "{who} {what}",
    // What somebody did, after their name in bold: "Sam Ortiz signed in". By the action's name, as the API gives it.
    entries: {
      staff: {
        signed_in: "signed in",
        locked: "locked {name}’s account",
        password_chosen: "chose their password",
        password_changed: "changed their password",
        password_reset: "chose a new password with a reset link",
        reset_sent: "emailed {name} a link to choose a new password",
        signed_out_elsewhere: "signed out everywhere else",
        profile_changed: "changed their {fields}",
        added: "added {name} to the team",
        role_changed: "changed {name}’s role from {before} to {after}",
        temporary_password_set: "gave {name} a temporary password",
        unlocked: "unlocked {name}’s account",
        turned_off: "turned off {name}’s account",
        turned_on: "turned {name}’s account back on",
        // Somebody in a group that gives a role, signing in for the first time.
        joined: "joined the team from the directory",
        // BillCycle, giving a directory account the role its groups give at a sign-in.
        role_from_groups: "changed {name}’s role from {before} to {after}, as their directory groups give",
        role_from_groupsNone: "gave {name} the role {after}, as their directory groups give",
        no_group: "turned away {name}, who is in none of the directory groups that give a role",
        // Two-step sign-in set up at a sign-in, or on a new phone from Your profile, and backup codes made there.
        two_step_set_up: "set up two-step sign-in",
        two_step_set_upNewPhone: "set up two-step sign-in on a new phone",
        backup_codes_made: "made new backup codes",
        // An Admin resetting somebody's two-step sign-in on Team, for a lost phone.
        two_step_reset: "reset {name}’s two-step sign-in",
      },
      settings: {
        changed: "changed the {settings}",
        // Two-step sign-in turned on or off, with nothing else changed, as drawn.
        changedTwoStepOn: "turned on two-step sign-in for all staff",
        changedTwoStepOff: "turned off two-step sign-in for all staff",
        // A custom field is named as it was saved: "added the custom field “PO number”".
        field_added: "added the custom field “{name}”",
        field_changed: "changed the custom field “{name}”",
        field_removed: "removed the custom field “{name}”",
        // An email template is named as the list names its email, with the language of the version changed.
        template_changed: "changed the email template “{template}” in {language}",
        template_reset: "reset the email template “{template}” in {language} to BillCycle's own",
      },
      mail: {
        tested: "sent a test email",
      },
      customers: {
        added: "added {customer}",
        changed: "changed {customer}’s {fields}",
        archived: "archived {customer}",
        restored: "brought {customer} back",
        note_added: "wrote a note about {customer}",
        note_pinned: "pinned a note about {customer}",
        note_unpinned: "unpinned a note about {customer}",
        statement_sent: "sent {customer} a statement",
        // One of a customer's people, by their name: "added Jamie Cole to Harbor & Pine Dental’s people", with what
        // they can do there under it.
        person_added: "added {person} to {customer}’s people",
        person_changed: "changed {person}’s {fields} at {customer}",
        person_removed: "took {person} off {customer}’s people",
      },
      // How a customer's contact gets into the portal, after the name of whoever did it: the contact choosing how they
      // sign in ("Dana Whitlock chose a password for Harbor & Pine Dental’s portal"), or staff inviting them to it, or
      // sending them a sign-in link, with where it went under it.
      portal: {
        password_set: "chose a password for {customer}’s portal",
        password_removed: "took away the password for {customer}’s portal",
        signed_out_elsewhere: "signed out of {customer}’s portal everywhere else",
        invited: "invited {customer}’s contact to the portal",
        link_sent: "sent {customer}’s contact a sign-in link",
        autopay_link_sent: "sent {customer}’s contact a link to turn on autopay",
        viewed: "viewed the portal as {customer}",
        // The same, to one of the customer's people other than the contact, by their name.
        invitedPerson: "invited {person} to {customer}’s portal",
        link_sentPerson: "sent {person} a sign-in link to {customer}’s portal",
        // Settings › Customer portal's Revoke every link, with how many stopped and why under it.
        links_revoked: "revoked every link in emails",
      },
      // A quote, by the number it has from its first save, and the customer it is for: "drafted quote QUO-2026-0093
      // for Northwind Cycles", changed while it is a draft, and a draft thrown away.
      quotes: {
        draft_made: "drafted quote {number} for {customer}",
        draft_changed: "changed draft quote {number} for {customer}",
        draft_deleted: "deleted draft quote {number} for {customer}",
        sent: "sent quote {number} to {customer}",
        sent_again: "sent quote {number} to {customer} again",
        extended: "extended quote {number} for {customer} and sent it again",
        viewed: "viewed quote {number}",
        reminded: "sent {customer} a reminder for quote {number}",
        link_renewed: "asked for a fresh link to quote {number}",
        // A yes the customer gave staff, recorded with Approve for them: "approved quote QUO-2026-0090 for Harbor &
        // Pine Dental".
        approved_for: "approved quote {number} for {customer}",
        // A yes or a no the customer gave themselves, from the emailed link or in the portal: "approved quote
        // QUO-2026-0091".
        approved: "approved quote {number}",
        declined: "declined quote {number}",
      },
      // An invoice, named by whom it is to, as they are now, and once sent by its number. A customer opens one from its
      // email, or asks for a fresh link to it, by the name or the address it was sent to.
      invoices: {
        draft_made: "drafted an invoice for {customer}",
        draft_changed: "changed a draft invoice for {customer}",
        draft_deleted: "deleted a draft invoice for {customer}",
        sent: "sent invoice {number} to {customer}",
        sent_again: "sent invoice {number} to {customer} again",
        voided: "voided invoice {number}, to {customer}",
        viewed: "opened invoice {number} from its email",
        link_renewed: "asked for a fresh link to invoice {number}",
        // A draft set to be sent later, that send cancelled, and one BillCycle could not make when it fell due.
        scheduled: "scheduled an invoice for {customer} to be sent",
        unscheduled: "cancelled sending an invoice for {customer}",
        not_sent: "could not send an invoice for {customer} as scheduled",
        reminded: "reminded {customer} to pay invoice {number}",
        // A late fee added to an overdue invoice by its rule, and one staff removed, with the fee under it.
        late_fee_added: "added a late fee to invoice {number} for {customer}",
        late_fee_removed: "removed a late fee from invoice {number} for {customer}",
      },
      // A payment, by its number and whom it came from, as they are now; one paid online, or a bank payment started,
      // is the customer's own doing, and the provider's word that one cleared, or that the bank returned it, the
      // provider's.
      payments: {
        // Autopay's tries at an invoice, by the invoice's number: one the bank declined, by BillCycle or by staff who
        // tried it now; the last declined, after which autopay stops trying; and staff asking the customer for another
        // card. Autopay paused after the last try says which invoice it was.
        autopay_declined: "charged invoice {number} for {customer} by autopay, and the bank declined it",
        autopay_gave_up: "stopped trying invoice {number} for {customer} by autopay after the last try was declined",
        autopay_asked: "asked {customer} for another card for invoice {number}",
        // A PayPal account PayPal declined, and asking for another bank account, or for the PayPal account to be
        // updated, as the emails name them.
        autopay_declinedPayPal: "charged invoice {number} for {customer} by autopay, and PayPal declined it",
        autopay_askedBank: "asked {customer} for another bank account for invoice {number}",
        autopay_askedPayPal: "asked {customer} to update PayPal for invoice {number}",
        // Asking them to pay an invoice whose payment the bank, or PayPal, wanted them to approve, from its link.
        autopay_askedToPay: "asked {customer} to pay invoice {number} from its link",
        autopay_paused_declined: "paused autopay for {customer} after the last try at invoice {number} was declined",
        recorded: "recorded payment {number} from {customer}",
        refunded: "refunded payment {number} to {customer}",
        paid_online: "made payment {number} online for {customer}",
        bank_started: "started bank payment {number} for {customer}",
        // A customer's saved card or bank account staff charged, with their agreement.
        charged: "charged payment {number} to {customer}",
        cleared: "said bank payment {number} from {customer} cleared",
        returned: "said bank payment {number} from {customer} was returned",
        disputed: "said payment {number} from {customer} was disputed",
        // A dispute the card holder's bank decided for the business, which the provider told of.
        dispute_won: "said the dispute of payment {number} from {customer} was won",
        // How else a dispute ended: an inquiry closed with no chargeback, a lost dispute reversed and its money back,
        // and a dispute lost for more than was left of the payment, with what was recorded lost, or in another
        // currency, which the quiet line says.
        inquiry_closed: "said the inquiry into payment {number} from {customer} closed with no dispute",
        dispute_reversed: "said the lost dispute of payment {number} from {customer} was reversed",
        dispute_over: "said the dispute of payment {number} from {customer} was lost for more than was left of it",
        dispute_currency: "said the dispute of payment {number} from {customer} was lost in another currency",
        // A card or a bank account the customer saved to pay with, and one taken off: by them, by staff, or by the
        // provider for one removed in its own dashboard. The quiet line says which it is.
        method_saved: "saved a payment method for {customer}",
        method_removed: "removed a payment method {customer} had saved",
        // A customer's autopay: turned on, moved to another method, its charge day changed, turned off, and paused
        // when the method it charged went. The quiet line names the method.
        autopay_on: "turned on autopay for {customer}",
        // With a PayPal account, as drawn, the quiet line giving its address.
        autopay_on_paypal: "turned on autopay for {customer} with their PayPal account",
        autopay_moved: "moved autopay to another method for {customer}",
        autopay_day: "changed the day autopay charges {customer}",
        autopay_off: "turned off autopay for {customer}",
        autopay_paused: "paused autopay for {customer}, its method gone",
        // A support code emailed to the customer's account owner to read back, for staff to turn autopay on with.
        code_sent: "sent a support code to {customer} to turn on autopay",
        // The email that asks a customer's contact for the new card before a saved one runs out.
        expiry_reminded: "reminded {customer}’s contact that a saved card is about to expire",
        // Ask for a method, emailed to a customer's contact from their Payment methods tab.
        method_asked: "asked {customer}’s contact to add a payment method",
        // A customer's account credit applied to an invoice of theirs, by its number.
        credit_applied: "applied account credit to invoice {number} for {customer}",
        // Money marked to give back kept as the customer's account credit after all.
        kept_as_credit: "kept money to give back from payment {number} as credit for {customer}",
      },
      // A subscription is named as it is now, which is how its page names it: "made the subscription Managed IT for
      // Harbor & Pine Dental".
      subscriptions: {
        made: "made the subscription {subscription} for {customer}",
        changed: "changed the subscription {subscription} for {customer}",
        ended: "ended the subscription {subscription} for {customer}",
        // A run made by hand ahead of its day, and a scheduled subscription's first run made by hand, which starts it.
        ran_now: "ran the subscription {subscription} for {customer} now",
        started_now: "started the subscription {subscription} for {customer} now",
        // A pause until a day, and its end: by hand, or by BillCycle on that day. "paused the subscription Managed IT
        // for Harbor & Pine Dental until Feb 15".
        paused: "paused the subscription {subscription} for {customer} until {day}",
        // Paused by BillCycle after autopay's last try at one of its invoices was declined, until autopay has another
        // card or bank account, or staff resume it.
        pausedByAutopay:
          "paused the subscription {subscription} for {customer} after autopay's last try at invoice {number}",
        resumed: "resumed the subscription {subscription} for {customer}",
        // A run skipped by hand, by its day: "skipped the Jan 1 run of Managed IT for Harbor & Pine Dental".
        skipped: "skipped the {day} run of {subscription} for {customer}",
        // An end set for later, after the next run or on a day, by the last day it may run on.
        end_set: "set the subscription {subscription} for {customer} to end on {day}",
        // The start of what an approved quote started, moved to a later run before any run billed it: "moved the
        // start of quote QUO-2027-0004 on Managed IT for Harbor & Pine Dental to Mar 1".
        start_moved: "moved the start of quote {number} on {subscription} for {customer} to {day}",
        // A cancellation in the portal by the customer, to the last day it runs to; its undoing, by the customer or by
        // staff as the customer asked; and a change the customer asked staff for. "cancelled the subscription Online
        // store hosting for Wildflower Florist, which runs to Dec 31".
        cancelled: "cancelled the subscription {subscription} for {customer}, which runs to {day}",
        kept: "kept the subscription {subscription} for {customer} going",
        change_asked: "asked for a change to the subscription {subscription} for {customer}",
        // The morning's runs, as one entry: "BillCycle invoiced December’s subscriptions"; one that kept no day, the
        // subscriptions due.
        ran: "invoiced {month}’s subscriptions",
        ranUndated: "invoiced the subscriptions due",
      },
      // A credit note, by its number, and the customer it credits: "issued credit note CN-2026-0007 to Summit Peak
      // HOA", emailed to them again from its page, its credit given back to them as money, and voided. An invoice
      // voided gives a credit note back its share, said of the credit note with the invoice's number.
      credit_notes: {
        issued: "issued credit note {number} to {customer}",
        sent: "emailed credit note {number} to {customer} again",
        refunded: "refunded credit note {number} to {customer}",
        voided: "voided credit note {number}, to {customer}",
        given_back: "gave credit note {number} back its share of voided invoice {invoice}",
      },
      // A project is named as it is now, and called a project where its name alone could read as something else:
      // "started the project Brand refresh, phase 2", one started from a quote naming it in the entry's detail.
      projects: {
        added: "started the project {project}",
        changed: "changed {project}’s {fields}",
        done: "marked the project {project} done",
        reopened: "reopened the project {project}",
      },
      // Time is named by how long it was and the project it is on, as drawn: "logged 3 hours on Patient portal
      // integration". Somebody else's time names whose it is on the line under it.
      time: {
        logged: "logged {hours} on {project}",
        loggedNone: "logged {hours} on no project",
        changed: "changed time on {project}",
        changedNone: "changed time on no project",
        removed: "removed {hours} from {project}",
        removedNone: "removed {hours} on no project",
      },
      // A product is named as it is now, and called a product where its name alone could read as something else:
      // "added the product IT support".
      products: {
        added: "added the product {product}",
        changed: "changed {product}’s {fields}",
        archived: "archived the product {product}",
        restored: "brought back the product {product}",
      },
      // A count raised by hand: "raised the next invoice number to INV-2026-0500".
      counters: {
        raised: "raised the next {kind} number to {number}",
      },
      // An import file written: "imported billcycle-import-2026-12-04.zip: 8 customers, 18 invoices and the rest"; and
      // taken back out: "undid the import of Dec 4, 2026". An export made: "exported everything:
      // billcycle-export-2026-12-07.zip", or a period's for the accountant: "exported Nov 1 to Nov 30 for the
      // accountant"; and an export's file downloaded, by its name.
      data: {
        imported: "imported {file}: {brought}",
        import_undone: "undid the import of {importedOn}",
        exported: "exported everything: {file}",
        exportedPeriod: "exported {from} to {until} for the accountant",
        export_downloaded: "downloaded the export {file}",
      },
      taxes: {
        region_added: "listed {state} for sales tax, at {rate}",
        region_addedPlace: "listed {state} for tax, with {taxes}",
        region_changed: "changed {state}’s {fields}",
        region_rate_changed: "changed {state}’s sales tax from {before} to {after}",
        region_rate_changedPlace: "changed {state}’s {name} from {before} to {after}",
        region_removed: "took {state} off the sales tax list",
        region_removedPlace: "took {state} off the list of places taxed",
        eu_rate_reset: "put {state}’s {name} back at its standard rate",
        rate_added: "added the tax rate “{name}”, at {rate}",
        rate_changed: "changed the tax rate “{name}”",
        rate_removed: "took the tax rate “{name}” off the list",
      },
      // The first Admin, made by the setup wizard.
      setup: "set up BillCycle",
      // An action these words do not know yet, by its name.
      other: "did {action}",
    },
    // The quiet line under what somebody did.
    detail: {
      // Under an undone import, the counts that stayed as they moved since: "Invoice numbers go on from where they are,
      // as they moved since".
      countsKept: "{kinds} numbers go on from where they are, as they moved since",
      // Under the morning's runs: "28 invoices, 26 emailed, 2 kept as drafts".
      ranInvoices: "{n} invoices | {n} invoice | {n} invoices",
      ranEmailed: "{n} emailed",
      ranDrafts: "{n} kept as drafts | {n} kept as a draft | {n} kept as drafts",
      // Under an invoice a subscription's run made: "From the subscription Managed IT".
      fromSubscription: "From the subscription {name}",
      // Under an invoice or a subscription a quote's approval made or grew: "From quote QUO-2026-0090".
      fromQuote: "From quote {number}",
      // Under a quote approved for its customer, who said yes, how and when: "Approved by Dana Whitlock by email on
      // Dec 6".
      approvedBy: "Approved by {by} {how} on {day}",
      // Under a quote its customer approved themselves, the name they typed to sign it: "typed name: Hannah Lee".
      typedName: "typed name: {name}",
      // Under one answered by the link staff copied from its page, rather than by one emailed.
      staffLink: "By the link staff copied",
      given: {
        phone: "by phone",
        email: "by email",
        in_person: "in person",
        paper: "on paper",
      },
      // Under a run made by hand, the day it was due; under a pause over or a run skipped, the next; and under a run
      // skipped, whether the customer was emailed.
      runOf: "The {day} run",
      nextRun: "Next run {day}",
      customerTold: "The customer was emailed",
      // The day a change a customer asked for would start from.
      changeFrom: "From {day}",
      // Under a quote's start moved, the run it was to start with.
      startWas: "It was to start {day}",
      temporary: "With a temporary password",
      // Under a sign-in with a backup code in place of a code from the app, how many of the person's are left.
      backupCode: "With a backup code, the last one | With a backup code, one left | With a backup code, {n} left",
      until: "Until {time}",
      signedOut: "Signed out of {n} other places | Signed out of one other place | Signed out of {n} other places",
      sentBy: "Sent by {name}",
      to: "To {to}",
      // Under a statement sent, the days it covers: "Nov 1 to Dec 8, 2026".
      statementDays: "{from} to {until}",
      role: "As {role}",
      // The directory group that gave a directory account its role, by its name.
      group: "From the directory group {group}",
      // Under staff's look at a customer's portal, whom they saw it as: "As Jamie Cole sees it".
      seenAs: "As {name} sees it",
      server: "On the server",
      turnedOn: "Turned back on",
      section: "Settings › {section}",
      sent: "Sent to {to}",
      notSent: "Not sent: {problem}",
      note: "“{note}”",
      startsOn: "From {date}",
      // A product's price changed, as the product's form says the price it had: "Was $79.00, now $85.00".
      price: "Was {before}, now {after}",
      // What a draft invoice is for, beside what it comes to, and what it came to before a change.
      title: "“{title}”",
      totalChanged: "Was {before}, now {after}",
      // What a quote comes to, once and then every month: "$9,138.95 once, then $390.00 a month".
      quoteOnce: "{once} once",
      quoteMonthly: "{once} once, then {monthly} a month",
      // The numbers a raise passed over.
      skipped: "{first} to {last} skipped on purpose",
      skippedOne: "{first} skipped on purpose",
      // Why an invoice was voided, or every link revoked, and which address's link a customer opened it by.
      why: "Why: {why}",
      // Under every link revoked at once: the links to documents and the sign-in links that stopped, together.
      linksRevoked: "No link was still working | One link stopped working | {n} links stopped working",
      byLink: "By the link sent to {email}",
      // Under somebody else's time, whose it is; under time a timer logged as it was stopped, that it did: "For Lee
      // Chen · From a timer".
      timeFor: "For {name}",
      fromTimer: "From a timer",
      // Autopay turned on by staff with the support code the customer read back, by who read it.
      byCode: "with the support code {who} read back",
      // When a scheduled send goes, or was to go, by its day and time; and who scheduled one that BillCycle sent.
      sends: "Sends {when}",
      wasToSend: "Was to be sent {when}",
      scheduledBy: "Scheduled by {name}",
      // When a reminder went, as Settings › Late fees sets the days: "3 days after the due date"; or on the day, as
      // only one sent by hand does.
      daysBefore: "On the due date | {n} day before the due date | {n} days before the due date",
      daysAfter: "{n} days after the due date | {n} day after the due date | {n} days after the due date",
      // What a payment came to and how it came, and the invoices it paid: "$2,500.00 by Check 3134 · To INV-2026-0001
      // and INV-2026-0002".
      paidBy: "{amount} by {how}",
      towards: "To {invoices}",
      // What of a payment went to no invoice: "$75.00 kept as account credit".
      keptAsCredit: "{amount} kept as account credit",
      markedToGiveBack: "{amount} marked to give back",
      // Account credit applied to an invoice: how much, the payments and credit notes it came from (as from), what of
      // the customer's credit is left, and whether it came off as the invoice was sent or as a credit note was issued:
      // "$120.00 · From PAY-2026-0012 · $30.00 of credit left".
      creditLeft: "{amount} of credit left",
      atSend: "Applied as the invoice was sent",
      atIssue: "Applied as the credit note was issued",
      // What went back of a payment, the invoices it came off and why: "$50.00 · From INV-2026-0402 · Why: Customer
      // asked".
      from: "From {invoices}",
      // What a dispute's end left: the money a lost dispute reversed brought back, and that it is to record by hand
      // when the invoices changed since, "$950.00 came back · To record by hand"; what was recorded lost of one lost
      // for more than was left of the payment, which staff check at the provider, "$1,407.72 recorded lost, all that
      // was left · Stripe usually gives back what was refunded before: check the dispute there"; and what one lost in
      // another currency took, "€2,150.00, nothing taken off it".
      cameBack: "{amount} came back",
      byHand: "To record by hand",
      recordedLost: "{amount} recorded lost, all that was left",
      checkDispute: "{provider} usually gives back what was refunded before: check the dispute there",
      inCurrency: "{amount}, nothing taken off it",
      // A saved card or bank account, and the one it took the place of, or that took its place: "Visa ••4242 · In
      // place of Mastercard ••4444".
      inPlaceOf: "In place of {how}",
      replacedBy: "Replaced by {how}",
    },
    // What an import brought of each kind, as its entry counts it, and more kinds than it names.
    brought: {
      customers: "{n} customers | {n} customer | {n} customers",
      invoices: "{n} invoices | {n} invoice | {n} invoices",
      payments: "{n} payments | {n} payment | {n} payments",
      quotes: "{n} quotes | {n} quote | {n} quotes",
      subscriptions: "{n} subscriptions | {n} subscription | {n} subscriptions",
      products: "{n} products | {n} product | {n} products",
      tax_rates: "{n} tax rates | {n} tax rate | {n} tax rates",
      credit_notes: "{n} credit notes | {n} credit note | {n} credit notes",
      refunds: "{n} refunds | {n} refund | {n} refunds",
      rest: "{counts} and the rest",
    },
    // The kinds of document numbered, as a raise names them.
    numberKinds: {
      invoice: "invoice",
      quote: "quote",
      payment: "payment",
      credit_note: "credit note",
    },
    // What a change to a state listed for sales tax changed: "changed Vermont’s local rates".
    taxFields: {
      taxes: "taxes",
      registration: "registration number",
      locals: "local rates",
      reverse_charge: "reverse charge",
    },
    // What a change to a product changed: "changed Website care’s price and SKU".
    productFields: {
      name: "name",
      sku: "SKU",
      kind: "kind",
      unit: "unit",
      price: "price",
      taxable: "tax",
      description: "description",
    },
    // A change to a project names what changed: "changed Office move’s rate and milestones". A custom field is named
    // as it is.
    projectFields: {
      customer: "customer",
      name: "name",
      billing: "billing",
      rate: "rate",
      budget: "budget",
      due_on: "due date",
      lead: "lead",
      milestones: "milestones",
    },
    // A change to somebody's own profile names what changed: "changed their name and email". The time zone is the one
    // they see times in.
    profile: {
      name: "name",
      email: "email",
      time_zone: "time zone",
    },
    // Each setting, after "the": "changed the time zone and date format". By the setting's name in services/settings.
    settings: {
      business_name: "business name",
      legal_name: "legal name",
      address: "business address",
      tax_number: "tax number",
      billing_email: "billing email",
      phone: "phone number",
      website: "website",
      time_zone: "time zone",
      date_format: "date format",
      week_start: "first day of the week",
      customers_choose_currency: "currency choice for customers",
      currency: "currency",
      currencies_offered: "currencies offered",
      language: "language for new customers",
      logo: "logo",
      logo_dark: "logo for dark grounds",
      icon: "icon",
      accent: "accent colour",
      invoice_format: "invoice number’s form",
      invoice_digits: "invoice number’s digits",
      payment_format: "payment number’s form",
      payment_digits: "payment number’s digits",
      credit_note_format: "credit note number’s form",
      credit_note_digits: "credit note number’s digits",
      quote_format: "quote number’s form",
      quote_digits: "quote number’s digits",
      quote_days: "days a quote is good for",
      quote_deposit: "deposit on a new quote",
      quote_terms: "terms on quotes",
      restart_each_year: "yearly restart of invoice numbers",
      payment_terms: "payment terms for new customers",
      invoice_note: "note on invoices",
      paper_size: "paper size",
      attach_pdf: "PDF attachment",
      pdf_name: "PDF’s file name",
      stamps: "stamps on documents",
      from_name: "From name",
      from_address: "From address",
      reply_to: "Reply-To address",
      copy_to: "copy-to address",
      bounce_address: "address bounces go to",
      bounces: "reading of bounced email",
      imap_host: "mailbox server",
      imap_port: "mailbox port",
      imap_security: "mailbox security",
      imap_username: "mailbox username",
      imap_password: "mailbox password",
      imap_folder: "mailbox folder",
      smtp_host: "mail server",
      smtp_port: "mail server’s port",
      smtp_security: "mail server’s security",
      smtp_username: "mail server’s username",
      smtp_password: "mail server’s password",
      stripe_publishable_key: "Stripe’s publishable key",
      stripe_secret_key: "Stripe’s secret key",
      stripe_webhook_secret: "Stripe’s signing secret",
      stripe_account: "Stripe account",
      stripe_account_name: "Stripe account’s name",
      paypal_client_id: "PayPal’s client ID",
      paypal_secret: "PayPal’s secret",
      paypal_live: "PayPal mode",
      paypal_webhook_id: "PayPal webhook",
      paypal_account_name: "PayPal account’s name",
      paypal_account_email: "PayPal account’s email",
      paypal_vault: "saved accounts PayPal allows",
      smtp_timeout: "mail server’s timeout",
      keep_trying: "time emails are tried for",
      dkim_selector: "DKIM selector",
      log_level: "log level",
      debug_for: "length of debug logging",
      directory: "directory sign-in",
      directory_servers: "directory’s servers",
      directory_ca: "directory’s certificate",
      bind_dn: "bind DN",
      bind_password: "bind password",
      base_dn: "base DN",
      user_filter: "user filter",
      directory_groups: "directory’s groups",
      password_length: "least length of a staff password",
      refuse_common: "refusal of common passwords",
      lock_tries: "wrong tries before a lock",
      lock_minutes: "time an account is locked",
      reset_link_lasts: "length of reset links",
      two_step: "two-step sign-in",
      idle_after: "time a session may go unused",
      session_lasts: "longest time a session lasts",
      tax_by: "way tax is charged",
      tax_prices: "way prices are given",
      tax_rounding: "tax rounding",
      tax_show_rates: "rates on documents",
      tax_invoice_heading: "heading of invoices that charge tax",
      tax_counts: "day tax counts",
      tax_ask_certificate: "certificate asked of exempt customers",
      tax_late_fees: "tax on late fees",
      tax_eu_vat: "EU VAT",
      tax_eu_number: "VAT number",
      tax_eu_consumers: "VAT rate consumers in other EU countries pay",
      tax_eu_reverse_charge: "Reverse charge for a VAT number",
      remind_before: "reminder before the due date",
      remind_before_days: "days before the due date for reminders",
      remind_after: "days after the due date for reminders",
      skip_autopay: "reminders for invoices on autopay",
      skip_clearing: "reminders for invoices with a payment clearing",
      add_fees: "late fees",
      fee_percent: "late fee’s percent",
      fee_least: "smallest late fee",
      fee_after: "days after the due date for a late fee",
      fee_every: "days between late fees",
      fee_most: "most late fees on one invoice",
      tell_customer: "email to the customer of a late fee",
      offer_cards: "cards offered",
      offer_bank_accounts: "bank accounts offered",
      card_fee: "card fee",
      card_fee_percent: "card fee’s percent",
      card_fee_fixed: "card fee’s fixed amount",
      card_fee_wording: "card fee’s wording",
      offer_paypal: "PayPal offered",
      paypal_saving: "saving of PayPal accounts",
      paypal_fee: "PayPal fee",
      paypal_fee_percent: "PayPal fee’s percent",
      paypal_fee_fixed: "PayPal fee’s fixed amount",
      paypal_fee_wording: "PayPal fee’s wording",
      part_payments: "part payments",
      part_payment_least: "least part payment",
      hand_methods: "methods recorded by hand",
      support_code: "support code for staff",
      agreement: "autopay agreement",
      bank_accounts: "bank accounts on autopay",
      charge_on: "day autopay charges",
      email_before: "email before a charge",
      email_before_days: "days before a charge for its email",
      retry_days: "retry schedule",
      email_failed: "email after a failed try",
      after_last: "what happens after the last try",
      pause_subscription: "pausing the subscription after the last try",
      tell_staff: "email to staff after the last try",
      expiry_reminder: "reminder before a card expires",
      pay: "paying in the portal",
      approve: "approving quotes in the portal",
      save_methods: "saving payment methods in the portal",
      autopay: "turning autopay on and off in the portal",
      company_details: "changing company details in the portal",
      people: "adding and removing people in the portal",
      cancel: "cancelling subscriptions in the portal",
      tell_staff_at: "address staff are told of a cancellation at",
      invite: "invitation for new customers",
      link_for: "length of sign-in links",
      passwords: "customers' passwords",
      stay_for: "length of a device's sign-in",
      links_for: "length of links in emails",
      approve_from_link: "approving from a link",
      pay_from_link: "paying from a link",
      notice: "notice to customers",
      notice_from: "first day of the notice",
      notice_until: "last day of the notice",
    },
    // More settings than a sentence names: "changed the business name, time zone and 3 more settings".
    moreSettings: "{n} more settings | {n} more setting | {n} more settings",
    // How long time logged was, as the drawing's trail says it: "logged 3 hours on Patient portal integration", "1.5
    // hours", "1 hour".
    hours: "{n} hours | {n} hour | {n} hours",
    // An entry opened beside the list.
    panel: {
      entry: "Entry",
      who: "Who",
      when: "When",
      where: "Where",
      from: "From",
      // After the address, for whatever a member of staff who signed in with the directory did.
      withDirectory: "signed in with the directory",
      change: "The change",
      setting: "Setting",
      what: "What",
      role: "Role",
      name: "Name",
      rate: "Rate",
      defaultRate: "Default rate",
      price: "Price",
      total: "Total",
      nextNumber: "Next number",
      before: "Before",
      after: "After",
      on: "On",
      off: "Off",
      typed: "A new one, typed",
      removed: "Removed",
      blank: "—",
      // What a change to the days autopay tries a declined charge again did, under the change, as drawn: how many tries
      // there are now, and what becomes of the invoices autopay is retrying, which take the new days counted from their
      // first try, and are not tried again when the new days have none left for them.
      retriesNow:
        "Autopay now tries {n} times in all. Tries already made stay as they were, and each invoice autopay is retrying takes the days left of the new ones, counted from its first try.",
      retriesNone:
        "Autopay now tries once: a declined charge is not tried again, nor is an invoice autopay was retrying. Tries already made stay as they were.",
      locked: "Entries cannot be edited or deleted, by anyone.",
    },
    // The CSV's columns, and its file's name.
    csv: {
      day: "Day",
      time: "Time",
      who: "Who",
      what: "What",
      detail: "Detail",
      area: "Area",
      from: "From",
      file: "activity-{day}.csv",
    },
  },
  // Settings › Sending mail.
  mail: {
    sub: "The server BillCycle sends through, who mail is from, and what happens when it is down.",
    from: "Who mail is from",
    fromName: "From name",
    fromNameDefault: "the business name",
    fromAddress: "From address",
    fromAddressHelp: "Your domain must allow the mail server to send for it (SPF, DKIM and DMARC, below).",
    fromAddressDefault: "the billing email",
    replyTo: "Replies go to",
    replyToLabel: "Reply-to address",
    replyToDefault: "the from address",
    copyTo: "Copy to staff",
    copyToHelp:
      "A blind copy of every email to customers, but for sign-in links and codes. Its links open the page in admin.",
    copyToLabel: "Copy to",
    nobody: "Nobody",
    nobodyDefault: "nobody",
    server: "Mail server (SMTP)",
    noServer: "Until a server is set, every email waits in the outbox. Invoices can still be shared by their link.",
    serverRow: "Server",
    serverPlaceholder: "smtp.example.com",
    port: "Port",
    // The server and its port in a sentence: "Default: none, port 587".
    serverIs: "{host}, port {port}",
    serverNone: "none, port {port}",
    security: "Security",
    securities: {
      starttls: "STARTTLS",
      tls: "TLS",
      none: "None (a relay on this server)",
    },
    username: "Username",
    none: "none",
    password: "Password",
    passwordHelp:
      "Sealed when saved, and never shown again. Changing the server removes it, since it was typed for the old one.",
    passwordPlaceholder: "Password",
    // Under the password: how the one saved stands.
    sealed: "Sealed and write-only",
    sealedBy: "Sealed and write-only · saved by {who}, {when}",
    wasSealed: "the sealed password",
    removesSealed: "· removes the sealed password",
    goesWithServer: "· removed with the old server",
    cleared: "The sealed password was removed with the server it was typed for.",
    timeout: "Give up after",
    timeoutHelp: "How long to wait for the server to answer.",
    timeoutLabel: "Seconds",
    secondsUnit: "seconds",
    seconds: "{s} second | {s} seconds",
    hours: "{n} hour | {n} hours",
    days: "{n} day | {n} days",
    // The row that tries what is typed, and what came of it.
    test: {
      to: "To",
      toLabel: "Send a test to",
      send: "Send a test",
      about: "Sends with what is typed above, before anything is saved.",
      sent: "Sent.",
      sentMore: "{host} took it in {took} and answered {reply}. Look for it in {to}'s inbox.",
      logged: "Written to the server's log.",
      loggedMore: "MAIL_SENDER=log is set, so email is written to the log rather than sent.",
      nothingSaved: "Nothing was saved.",
      // What to look at, after why the server would not take it.
      hints: {
        smtp_host: "Check the server and port.",
        smtp_security: "Check the security.",
        smtp_password: "Check the username and password.",
        from_address: "Check the from address.",
        bounce_address: "Check the address bounces go to.",
        to: "Check the address it went to.",
      },
      // Under the setting the server would not take.
      unreachable: "Could not reach it",
      security: "Did not work with this server",
      refused: "Refused by the server",
    },
    // Bounced email, under the server: where other mail servers send back what they could not deliver, and the mailbox
    // BillCycle reads it from.
    bounces: {
      title: "Bounced email",
      sub: "Another mail server can take an email and send it back later, as the mailbox is full or the address is gone.",
      on: "on",
      off: "off",
      address: "Bounces go to",
      addressHelp:
        "Where other mail servers write when they cannot deliver an email. Best at {domain}, since SPF is checked for this address’s domain.",
      addressHelpNoFrom: "Where other mail servers write when they cannot deliver an email.",
      addressDefault: "the from address",
      read: "Read the mailbox",
      readHelp:
        "Every 5 minutes, BillCycle looks there for emails that came back and marks each as failed, with the reason. Nothing in the mailbox is changed.",
      readSwitch: "Find emails that came back",
      server: "Mailbox server (IMAP)",
      serverHelp: "Not one at Microsoft 365, which takes no password over IMAP.",
      serverPlaceholder: "imap.example.com",
      port: "Mailbox port",
      security: "Mailbox security",
      securities: {
        tls: "TLS",
        starttls: "STARTTLS",
        none: "None (on this server)",
      },
      username: "Mailbox username",
      password: "Mailbox password",
      passwordHelp: "Sealed when saved, and never shown again. Gmail asks for an app password here.",
      folder: "Folder",
      folderHelp: "The folder of the mailbox that bounces land in.",
      folderHint: "Check the folder.",
      noFolder: "Could not be opened",
      try: "Try the mailbox",
      about: "Signs in with what is typed above, before anything is saved.",
      signedIn: "Signed in.",
      signedInMore:
        "{host} answered in {took}, and {folder} is empty. | {host} answered in {took}, and {folder} holds {n} message. | {host} answered in {took}, and {folder} holds {n} messages.",
      blocked: "the mailbox must be tried first",
    },
    delivery: "Delivery",
    down: "When the server is down",
    downHelp: "Mail waits in the outbox and is tried again, then marked failed.",
    keepTrying: "Keep trying",
    keepTryingFor: "Keep trying for {time}",
    outbox: "The outbox",
    nothingSent: "Nothing sent yet",
    waiting: "Nothing waiting | {n} email waiting | {n} emails waiting",
    failed: "{n} failed",
    counted: "Counted from the outbox",
    // Why the save bar's changes ask for the password, when they do.
    whyServer: "the server asks you to sign in again",
    whyPassword: "the password asks you to sign in again",
    whyBoth: "the server and the password ask you to sign in again",
    whyMailbox: "the mailbox asks you to sign in again",
    whyMailboxToo: "the mail server and the mailbox ask you to sign in again",
    blocked: "a test must pass first",
    // Your domain, under Delivery: whether the domain email is from lets the mail server send for it, as the servers
    // that receive the email check it. Each of SPF, DKIM and DMARC is a line, its name in bold and then what its
    // result says, in words for each result the server names.
    domain: {
      title: "Your domain",
      help: "Whether {domain} lets this server send as {from}.",
      helpNoFrom: "Whether your domain lets this server send as the address mail is from.",
      noServer: "Checked once a server is set",
      noFrom: "Checked once there is an address to send from",
      checking: "Checking…",
      checked: "Checked {when}",
      // Under MAIL_SENDER=log a stand-in answers in place of DNS, which the source line says.
      standIn: "· a stand-in answered, not DNS",
      again: "Check again",
      selector: "DKIM selector",
      selectorLabel: "The DKIM selector, the name before ._domainkey in DNS",
      selectorNone: "None",
      names: { spf: "SPF", spfOf: "SPF of {domain}", dkim: "DKIM", dmarc: "DMARC" },
      // The server, with the address of it a result is for, when its addresses came to different results.
      at: "{server} at {address}",
      // Where the DMARC record that answered is, when it is the organization's rather than the domain's own.
      record: "({domain}’s record)",
      unanswered: "could not be looked up: {problem}",
      spf: {
        pass: "allows {server}",
        fail: "does not allow {server}: mail it sends may be refused",
        softfail: "doubts {server}: mail it sends may go to spam",
        neutral: "neither allows nor refuses {server}: mail it sends gets no help from it",
        none: "has no record: nothing says {server} may send for {domain}",
        too_many_lookups: "is broken: it takes more than 10 DNS lookups, past what receivers follow",
        too_many_void: "is broken: it looks up more than 2 names that are not there, past what receivers allow",
        two_records: "is broken: {domain} has more than one record, and receivers take none",
        broken: {
          syntax: "is broken: {domain}’s record has {term}, which receivers cannot read",
          no_record: "is broken: it leads to {domain}, which has no record",
        },
        // What the check cannot evaluate rightly, which receivers may: it says so rather than guess.
        cannot_tell: {
          macros: "cannot be checked here: {term} is filled in for each email",
          exists: "cannot be checked here: {term} asks DNS about each email",
          ptr: "cannot be checked here: {term} goes by the reverse DNS of whoever sends",
          relay: "cannot be checked: {server} is a relay, whose address on the internet is not known here",
          no_address: "cannot be checked: {server} has no address in DNS",
          // A provider's server the record does not let through: its mail may leave from addresses the record lists.
          provider:
            "does not list {server}, but a provider’s mail may leave from other addresses: check that the record includes what your provider asks for",
        },
      },
      dkim: {
        key: "signs with the key in DNS",
        no_key: "has no key at {name}: mail signed with it fails",
        revoked: "key at {name} is revoked: mail signed with it fails",
        broken: "key at {name} cannot be read: mail signed with it fails",
        no_selector: "needs the selector your mail server signs with: set it below",
      },
      dmarc: {
        none: "is p=none: mail that fails is delivered anyway",
        quarantine: "is p=quarantine: mail that fails goes to spam",
        reject: "is p=reject: mail that fails is refused",
        no_record: "has no record: receivers decide for themselves what to do with mail that fails",
        two_records: "has more than one record, so receivers ignore it",
        broken: "cannot be read, so receivers ignore it",
      },
    },
  },
  // Settings › Staff sign-in: how staff sign in to admin. Local accounts keep their password in BillCycle, held to the
  // rules here, and locked after wrong ones; Sessions say how long a sign-in lasts. Each section's settings ask for the
  // password typed lately. A row of how BillCycle always works says so under it.
  signinSettings: {
    sub: "How staff sign in: local accounts, the directory and its groups, two-step sign-in, and how long a session lasts.",
    local: "Local accounts",
    localSub:
      "A password kept by BillCycle. At least one Admin keeps one, so admin can be reached when the directory is down.",
    usernames: "Usernames",
    usernamesHelp:
      "Everyone signs in with a username and a password, on one form. BillCycle works out whether the account is local or in the directory.",
    oneForm: "One form for everyone",
    always: "How BillCycle always works",
    allowLocal: "Allow local accounts",
    localSwitch: "Local accounts",
    localAlways: "Always: the way in when the directory is down",
    length: "Passwords are at least",
    lengthLabel: "Least length",
    characters: "characters",
    // A least length, as a source line says it: "Default: 12 characters".
    charactersSaid: "{n} character | {n} characters",
    common: "Common passwords",
    commonHelp: "Checked against a list of common and leaked passwords kept on the server. Nothing is sent anywhere.",
    commonSwitch: "Refuse common passwords",
    on: "on",
    off: "off",
    wrong: "Wrong passwords",
    wrongHelp: "Every address is slowed down after a few wrong tries, too.",
    // The two boxes, as drawn: "after [5] tries", "lock [15] min".
    after: "after",
    tries: "tries",
    triesLabel: "Wrong tries before a lock",
    lock: "lock",
    minutes: "min",
    minutesLabel: "Minutes locked",
    // The lock, as a source line says it: "Default: lock for 15 minutes after 5".
    lockSaid: "lock for {length} after {tries}",
    resetLinks: "Reset links last",
    resetLinksHelp: "A reset link works once, and is stored only as a hash.",
    resetting: "Resetting a password",
    // "Team" is a link to Settings › Team.
    resettingHelp:
      "A local account can reset its own, with a link emailed to it. An Admin can send that link, or set a temporary password, on {team}. A directory password is reset in the directory.",
    team: "Team",
    emailedLink: "With an emailed link",
    temporary: "Temporary passwords",
    // How long a temporary password works, as the server says: "24 hours".
    temporaryHelp: "Set by an Admin on {team}. They work once, within {length}, and must be changed at sign-in.",
    alwaysOn: "Always on",
    alwaysSource: "Always",
    // The Two-step sign-in section: a code from an authenticator app after the password, for all staff or none.
    twoStep: {
      title: "Two-step sign-in",
      sub: "After the password, a 6-digit code from an authenticator app on the staff member's phone.",
      ask: "Ask for a code",
      askHelp: "For every staff member, local and directory alike.",
      switch: "Two-step sign-in for all staff",
      setUp: "Set up",
      // "Your profile" is a link to the profile.
      setUpHelp: "Each person sets it up at their first sign-in after it is turned on, on {profile}.",
      profile: "Your profile",
      // How many of the staff who can sign in have set it up, the count in bold: "4 of 4 staff".
      count: "{counted} staff",
      counted: "{setUp} of {of}",
      countedFrom: "Counted from the team",
      lost: "A lost phone",
      lostHelp: "An Admin resets that person's two-step on Team, and they set it up again at their next sign-in.",
      byAdmin: "Reset by an Admin",
    },
    sessions: "Sessions",
    idle: "Sign out when unused for",
    longest: "Sign out at the latest after",
    sensitive: "Sign in again for a sensitive change",
    // How long a typed password counts, as the server says: "15 minutes".
    sensitiveHelp:
      "Keys, passwords, the team and these settings ask for the password when it was not typed in the last {length}.",
    // Saving while the directory is on: the bar's words with nothing changed, and after the count with a change to the
    // directory, or with a Test that the directory did not answer for the settings as typed.
    directoryIdle: "Saving tries the directory first, so a change cannot lock you out.",
    directoryTried: "the directory is tried again first",
    directoryMustAnswer: "the directory must answer first",
    // A save that tried the directory first, by the servers that answered: "dc1", "dc1 and dc2".
    savedAnswered: "Saved: the directory answered from {servers}.",
    // The Directory section: Active Directory, or another LDAP directory, that staff sign in with.
    directory: {
      title: "Directory (AD/LDAP)",
      sub: "Staff sign in with their directory username and password, and their groups give their role.",
      use: "Sign in with the directory",
      useHelp:
        "Staff sign in with their directory account, and their groups give their role. Off: local accounts only.",
      useSwitch: "Use the directory",
      servers: "Servers",
      serversHelp: "Tried in order. LDAPS, or StartTLS on port 389.",
      server: "Server",
      backup: "Backup server",
      addBackup: "Add a backup server",
      serverPlaceholder: "ldaps://dc1.example.com",
      // The servers, as a source line says them, by the first part of each one's name: "dc1 only", "dc1 and dc2".
      serversOne: "{a} only",
      serversTwo: "{a} and {b}",
      none: "none",
      certificate: "Certificate",
      certificateHelp: "The authority that signed the directory's certificate, when it is your own.",
      // Without a certificate of the business's own, the directory's is checked against these alone.
      publicAuthorities: "the public authorities",
      publicOnly: "The public authorities",
      // A certificate that was saved, before the server says whose it is, and as a source line says that one was.
      ownCertificate: "A certificate of your own",
      ownCertificateWas: "a certificate of your own",
      // A saved certificate by whom it is for and when it stops working: "Fjord Works Root CA · until Dec 1, 2036". A
      // bundle is named by its first, and the one that stops working first.
      certificateSaid: "{subject} · until {date}",
      certificatesSaid: "{subject} and {n} more · until {date}",
      replace: "Replace",
      addCertificate: "Add a certificate",
      chooseCertificate: "Choose the authority's certificate, in PEM",
      bind: "Bind account",
      bindHelp: "A service account that may read users and groups, and nothing more.",
      bindDN: "Bind DN",
      bindDNPlaceholder: "cn=billcycle,ou=service,dc=example,dc=com",
      bindPassword: "Bind password",
      // The bind password, as a source line says it.
      sealedPassword: "the sealed password",
      // Under the bind password kept sealed: who saved it, and when.
      sealed: "Sealed and write-only",
      sealedBy: "Sealed and write-only · saved by {who}, {when}",
      // After "Not saved yet": the bind password goes only to the servers and the bind account it was typed for.
      passwordAgain: "· type the bind password again for the new server or account",
      cleared:
        "The bind password was removed: it was typed for the servers and the bind account before they changed. Type it again before turning the directory on.",
      where: "Where people are",
      whereHelp: "The base DN to search under, and how a username is found.",
      baseDN: "Base DN",
      baseDNPlaceholder: "dc=example,dc=com",
      userFilter: "User filter",
      // The braces are written as vue-i18n writes a brace that is not a variable's.
      userFilterPlaceholder: "(&(objectClass=user)(sAMAccountName={'{'}username{'}'}))",
      groups: "Groups and roles",
      groupsHelp:
        "Each group gives a role, Admin included. A directory user's role always comes from their groups, checked at every sign-in, so it is changed in the directory, never here. Members of none of these groups cannot sign in; someone in two gets the role that can do more.",
      group: "Directory group",
      role: "Role",
      // Who signed in with the role a group gives, beside it.
      signedIn: "Signed in",
      noOneYet: "No one yet",
      roleFor: "Role for {group}",
      groupDN: "Group DN",
      groupPlaceholder: "cn=billcycle-admins,ou=groups,dc=example,dc=com",
      addGroup: "Add a group",
      remove: "Remove",
      removeGroup: "Remove {group}",
      newGroup: "the new group",
      noGroups: "no groups",
      // "1 group", as a source line says the groups.
      groupsSaid: "{n} group | {n} groups",
      // The groups that make Admins, by name: "BillCycle Admins", "BillCycle Admins and Owners".
      adminsWarning:
        "Members of {groups} are Admins here, so whoever can change that group's members in the directory decides who is an Admin. Keep it to people who already are. | Members of {groups} are Admins here, so whoever can change those groups' members in the directory decides who is an Admin. Keep it to people who already are.",
      and: "{a} and {b}",
    },
    // Test with my account, at the foot of the Directory section, and what came of it: a lead in bold, and the rest.
    test: {
      title: "Test with my account",
      sub: "Signs in to the directory as you, with the settings above as typed. Nothing is saved, and the password is not kept.",
      username: "Your directory username",
      password: "Password",
      button: "Test with my account",
      // "The directory answered in 84 ms, from dc1 and from dc2."
      answered: { lead: "The directory answered in {took}", rest: ", {servers}." },
      fromServer: "from {server}",
      // "Found Alex Rivera (arivera, alex@example.com) in BillCycle Admins, so you would sign in as an Admin."
      found: "Found {name} ({who}) in {group}, so you would sign in as {role}.",
      foundUnnamed: "Found {who} in {group}, so you would sign in as {role}.",
      as: { admin: "an Admin", billing: "Billing", staff: "Staff", viewer: "a Viewer" },
      localStays: "Your local account stays as it is.",
      // A server that did not answer as a sign-in needs, which a sign-in would go past.
      passedOver: "{server} was passed over: {detail}.",
      // The backup, which failed where the first server did not, or where every server was passed over.
      backupFailed: "The backup server, {server}, failed the test: {detail}.",
      local: {
        lead: "A local account has the username {username},",
        rest: "so signing in as {username} uses it, and never reaches the directory.",
      },
      notAnswering: {
        lead: "{server} is not answering:",
        rest: "{detail}. Check the server and its port. Nothing was saved.",
      },
      notTrusted: {
        lead: "{server}'s certificate is not trusted:",
        rest: "{detail}. Check the certificate, and that the server's name is the one on its own. Nothing was saved.",
      },
      notEncrypted: {
        lead: "{server} would not encrypt the connection:",
        rest: "{detail}. Use ldaps://, or a server that takes StartTLS. Nothing was saved.",
      },
      bindRefused: {
        lead: "The directory refused the bind account:",
        rest: "{detail}. Check the bind DN and its password. Nothing was saved.",
      },
      bindOther: {
        lead: "{server} would not take the bind account:",
        rest: "{detail}. Check the bind DN. Nothing was saved.",
      },
      base: {
        lead: "{server} could not search the base DN:",
        rest: "{detail}. Check the base DN, and that the bind account may read it. Nothing was saved.",
      },
      nobody: {
        lead: "The directory has nobody with the username {username}.",
        rest: "It looked for {detail}. Check the username, the base DN and the user filter.",
      },
      several: {
        lead: "Several people in the directory have the username {username},",
        rest: "so nobody could sign in with it. It looked for {detail}. Have the user filter find one.",
      },
      personOther: { lead: "The directory could not look for {username}:", rest: "{detail}." },
      wrongPassword: { lead: "The directory refused your password:", rest: "{detail}." },
      keptOut: { lead: "The directory keeps you out:", rest: "{detail}." },
      noGroup: {
        lead: "You are in none of the groups above,",
        rest: "so you could not sign in. Add yourself to one of them in the directory, or add one of your groups here.",
      },
      groupsOther: { lead: "The directory could not say which groups you are in:", rest: "{detail}." },
      // Groups above that the directory does not have, after why someone could not sign in.
      missing: "Of the groups above, {detail}.",
      // Under the setting that a server's answer points to, while the settings are as tested.
      at: {
        notAnswering: "Not answering",
        notTrusted: "Not trusted",
        notEncrypted: "Would not encrypt",
        refused: "Refused: {detail}",
        base: "Could not search it",
      },
    },
  },
  // Settings › Server.
  server: {
    sub: "Whether everything is running, the jobs that run on their own, logging, and the server's environment.",
    // How a part or a worker stands, beside its dot.
    states: {
      ok: "Running",
      warn: "Needs a look",
      danger: "Failing",
    },
    alarm: {
      title: "Mail is failing",
      more: "since {when}. Emails wait in the outbox, and go out once the mail server answers.",
      open: "Sending mail",
    },
    health: "Health",
    version: "BillCycle {version}",
    upSince: "Up since {when}",
    database: "Database",
    engines: {
      sqlite: "SQLite",
      postgres: "PostgreSQL",
      mysql: "MySQL",
      mariadb: "MariaDB",
    },
    // "MariaDB 11.4.2 at 10.0.4.12 answered in 2 ms."
    answered: "{engine} {version} at {where} answered in {took}.",
    answeredFile: "{engine} {version} in {where} answered in {took}.",
    took: "{n} ms",
    tookUnder: "under 1 ms",
    current: "Its tables are up to date.",
    missing: "It is missing what this version needs: {missing}.",
    unanswered: "The database at {where} did not answer: {problem}",
    // What went wrong, in the server's words, and since when: "Could not reach mail.example.com:587 since 9:40 AM: it
    // did not answer in time."
    problemSince: "{problem} since {when}: {more}",
    problemSinceShort: "{problem} since {when}.",
    mail: "Mail",
    lastSent: "Last sent {when}.",
    nothingSent: "Nothing sent yet.",
    held: "Email waits in the outbox until Sending mail has a server and an address to send from.",
    logged: "Each email is written to the server's log instead of being sent, as MAIL_SENDER=log says.",
    // The payment provider's row, by the name the server gives it: "Last payment event Dec 11, 4:02 PM. All processed."
    providers: {
      stripe: "Stripe",
      dev: "Stripe stand-in",
      paypal: "PayPal",
      dev_paypal: "PayPal stand-in",
    },
    // The directory's row, while it is on: "dc1.example.com answered in 84 ms.", after each server that did not answer.
    directory: "Directory",
    directoryAnswered: "{server} answered in {took}.",
    directoryFailed: {
      notAnswering: "{server} is not answering: {detail}.",
      notTrusted: "{server} showed a certificate that is not trusted here: {detail}.",
      notEncrypted: "{server} would not encrypt the connection: {detail}.",
      bindRefused: "{server} refused the bind account: {detail}.",
      bindOther: "{server} would not take the bind account: {detail}.",
      base: "{server} could not search the base DN: {detail}.",
    },
    directoryLeftAlone: "It is asked again at {when}, not sooner, so that the directory does not lock the account out.",
    directoryUnusable: "The saved settings cannot be used: {problem}",
    lastEvent: "Last payment event {when}.",
    noEvent: "Last payment event none yet.",
    eventsFailed: "{n} event failed to process. | {n} events failed to process.",
    allProcessed: "All processed.",
    check: "Check now",
    checkAbout: "Asks each part again. The page also checks every minute on its own.",
    checkFailed: "Could not check again: {problem}",
    workers: "Workers",
    workersAbout: "The jobs that run on their own. Each records when it last ran and what it did.",
    // Each worker, by the name the server gives it: what it does, and how often. {at} is the time a daily one runs at,
    // which it keeps where the business is, written in the zone that times are shown in: "Daily at 6:00 AM."
    jobs: {
      mail: {
        name: "Mail",
        what: "Sends what is in the outbox, and tries again when the server is down. Every 10 seconds.",
      },
      // Reading the mailbox bounced email comes to, not drawn.
      bounces: {
        name: "Bounced email",
        what: "Reads the mailbox bounces go to, and marks the emails that came back as failed. Every 5 minutes.",
        // What its last look found.
        result: "Nothing new | {n} email came back | {n} emails came back",
      },
      // The check of the domain email is from, not drawn.
      domain_check: {
        name: "Domain check",
        what: "Checks that your domain lets the mail server send for it: SPF, DKIM and DMARC. Daily at {at}.",
        // What its last check found, by how many of SPF, DKIM and DMARC need a look on Sending mail.
        result: "Nothing needs a look | {n} record needs a look | {n} records need a look",
      },
      payment_events: {
        name: "Payment events",
        what: "Records what Stripe and PayPal report, and retries any that failed. As events arrive.",
        // The events that ran out of tries and wait for staff, or that none does.
        waiting: "{n} event waiting for a replay | {n} events waiting for a replay",
        processed: "All processed",
      },
      cleanup: {
        name: "Clean-up",
        what: "Removes expired sign-in links, password reset links, support codes and sessions. Every hour.",
      },
      sending: {
        name: "Scheduled sends",
        what: "Sends the invoices scheduled to be sent later, when their time comes. Every minute.",
      },
      subscriptions: {
        name: "Subscriptions",
        what: "Issues the day’s subscription invoices and emails them, and ends cancelled subscriptions when the period paid for runs out. Daily at {at}.",
        // What its last run did, by how many invoices it made.
        result: "None due | {n} invoice issued | {n} invoices issued",
      },
      // The run that makes each dated milestone of a fixed price a draft invoice on its day, not drawn.
      milestones: {
        name: "Milestones",
        what: "Drafts the invoices of the day’s milestones, for staff to send. Daily at {at}.",
        // What its last run did, by how many drafts it made.
        result: "None due | {n} invoice drafted | {n} invoices drafted",
      },
      autopay: {
        name: "Autopay",
        what: "Charges invoices on autopay, and tries again on the days set. Daily at {at}.",
        // What its last run did, by how many tries it made.
        result: "No tries due | {n} try made | {n} tries made",
        // Said after it, the day it next tries a charge, when one is to come.
        next: "next {day}",
      },
      reminders: {
        name: "Reminders and late fees",
        what: "Sends reminders and adds late fees, as Late fees sets them. Daily at {at}.",
        // What its last run did, by how many invoices it reminded.
        result: "No reminders due | {n} reminder sent | {n} reminders sent",
      },
      card_expiry: {
        name: "Card expiry",
        what: "Reminds customers whose saved card is about to expire. Daily at {at}.",
        // What its last run found: the saved cards that end this month, where the business is.
        result: "No card ends this month | {n} card ending this month | {n} cards ending this month",
      },
    },
    lastRun: "Last run",
    notRun: "Not run yet",
    late: "Late: it should have run again by now",
    failingSince: "Failing since {when}",
    waits: "mail waits in the outbox",
    sent: "Sent: {subject}",
    nothingSentShort: "Nothing sent yet",
    done: "Done",
    logging: "Logging",
    level: "Log level",
    levelHelp: "How much the server writes to its log. A change applies at once.",
    levels: {
      debug: "debug",
      info: "info",
      warn: "warn",
      error: "error",
    },
    forHowLong: "For how long",
    // How long debug lasts: in its select, and after "was debug" once it is changed.
    debugFor: {
      "1h": "Back to info after 1 hour",
      "24h": "Back to info after 1 day",
      until_changed: "Until changed",
    },
    wasDebug: {
      "1h": "debug for 1 hour",
      "24h": "debug for 1 day",
      until_changed: "debug until changed",
    },
    // When debug goes back to info on its own, once it is saved.
    endsToday: "Goes back to info at {time}.",
    endsLater: "Goes back to info on {day} at {time}.",
    debugNote: "Debug logs hold customers' names and email addresses. Keep it on only while you need it.",
    env: "From the server's environment",
    envAbout:
      "What the server needs before it reaches its database, and what a stolen admin session must not change. Read-only here.",
    notSet: "Not set",
    addr: "Listen address",
    addrHelp: "Where the server takes connections, behind the proxy.",
    publicUrl: "Public address",
    publicUrlHelp: "Links in emails and documents start with it.",
    adminUrl: "Admin's own address",
    adminUrlHelp:
      "Admin can have a listener and address of its own, to keep it off the internet. Not set: admin is at /admin on the public address.",
    // Once it is set, with where admin's listener takes connections ("127.0.0.1:8081").
    adminUrlSet: "Admin is here alone, off the public address, on a listener of its own at {addr}.",
    appEnv: "Running as",
    appEnvHelp: "Production insists on https, and refuses the development stand-ins.",
    logFormat: "Log format",
    databaseHelp: {
      sqlite: "SQLite here, in one file; PostgreSQL, MySQL and MariaDB work too.",
      postgres: "PostgreSQL here; MySQL, MariaDB and SQLite work too. The password is never shown.",
      mysql: "MySQL here; MariaDB, PostgreSQL and SQLite work too. The password is never shown.",
      mariadb: "MariaDB here; MySQL, PostgreSQL and SQLite work too. The password is never shown.",
    },
    secretKey: "Secret key",
    secretKeyHelp:
      "Seals the secrets saved in settings. It must never change once there is data: what was sealed with it could not be opened again.",
    secretKeySet: "Set · never shown",
    secretKeyDevelopment: "Not set · the published development key",
    proxies: "Trusted proxies",
    proxiesHelp: "Only these may say which address a visitor came from, which sign-in limits and the history rely on.",
    standIns: "Development stand-ins",
    standInsHelp:
      "MAIL_SENDER=log writes mail to the log, and BILLING_PROVIDER=dev stands in for Stripe and PayPal. Production refuses both.",
  },
  // Settings › Import & export: everything brought across from a BillCycle import file, after a dry run that writes
  // nothing, in four steps, and undone while nothing new has been added.
  imports: {
    sub: "Bring everything across from another system, and take everything out.",
    section: "Import everything",
    sectionAbout: "Brings everything across from a BillCycle import file, after a dry run that writes nothing.",
    // The kinds of record, as the file names them (In the file), and as BillCycle does (Becomes).
    kinds: {
      customers: "Customers",
      invoices: "Invoices",
      payments: "Payments",
      quotes: "Quotes",
      subscriptions: "Subscriptions",
      products: "Products",
      tax_rates: "Tax rates",
      projects: "Projects",
      custom_fields: "Custom fields",
      credit_notes: "Credit notes",
      refunds: "Refunds",
      time_entries: "Time entries",
    },
    becomes: {
      customers: "Customers",
      invoices: "Invoices",
      payments: "Payments",
      quotes: "Quotes",
      subscriptions: "Subscriptions",
      products: "Products",
      tax_rates: "Taxes",
      projects: "Projects",
      custom_fields: "Custom fields",
      credit_notes: "Credit notes",
      refunds: "Refunds",
      time_entries: "Time",
    },
    // How each kind comes across. Invoices keep their numbers: the first and the last that fit the form set for them.
    how: {
      customers: "With their people, notes, terms and tax exemptions",
      invoices: "Numbers kept, {first} to {last}",
      invoicesOne: "Number kept, {first}",
      invoicesNone: "Drafts, which have no number yet",
      payments: "With what each paid, and account credit",
      quotes: "With their answers, and what an approval started",
      subscriptions: "Each on its own schedule, from its next run",
      products: "SKU, name, price, unit and tax",
      tax_rates: "Kept on the invoices, quotes and credit notes that used them",
      projects: "With their tasks and milestones",
      custom_fields: "With their values",
      credit_notes: "With their taxes, and where they were applied",
      refunds: "Against the payments they gave back",
      time_entries: "With who logged it, and the invoice that billed it",
    },
    // So many of a kind, as the end of an import counts them.
    counted: {
      customers: "{n} customers | {n} customer | {n} customers",
      invoices: "{n} invoices | {n} invoice | {n} invoices",
      payments: "{n} payments | {n} payment | {n} payments",
      quotes: "{n} quotes | {n} quote | {n} quotes",
      subscriptions: "{n} subscriptions | {n} subscription | {n} subscriptions",
      products: "{n} products | {n} product | {n} products",
      tax_rates: "{n} tax rates | {n} tax rate | {n} tax rates",
      projects: "{n} projects | {n} project | {n} projects",
      custom_fields: "{n} custom fields | {n} custom field | {n} custom fields",
      credit_notes: "{n} credit notes | {n} credit note | {n} credit notes",
      refunds: "{n} refunds | {n} refund | {n} refunds",
      time_entries: "{n} time entries | {n} time entry | {n} time entries",
    },
    // How long a run took, to the second, and roughly how long one takes.
    took: {
      quick: "less than a second",
      minutes: "{n} minutes | {n} minute | {n} minutes",
      seconds: "{n} seconds | {n} second | {n} seconds",
    },
    about: {
      minutes: "about {n} minutes | about a minute | about {n} minutes",
      seconds: "about {n} seconds | about a second | about {n} seconds",
    },
    // The overview: what comes across, the last dry run, and once imported, when, with Undo.
    overview: {
      comes: "What comes across",
      came: "What came across",
      nothingYet: "Nothing read yet",
      countedFirst: "Counted at the first dry run",
      countedLast: "Counted at the last dry run",
      undone: "Nothing: the import of {date} was undone",
      undoneBy: "Undone {date} by {who}",
      importedBy: "Imported {date} by {who}",
      lastDryRun: "Last dry run",
      none: "None yet",
      noneAbout: "A dry run writes nothing; its result is kept for 30 days.",
      clean: "{date} by {who} · no problems",
      problems: "{date} by {who} · {n} problems | {date} by {who} · {n} problem | {date} by {who} · {n} problems",
      wouldCome:
        "No invoices would come across, totals matching | {n} invoice would come across, totals matching | {n} invoices would come across, totals matching",
      kept: "Kept for 30 days",
      imported: "Imported",
      importedWhen: "{date} by {who}, in {took}",
      matched: "The totals matched the file's: {list}.",
      matchedNothing: "The totals matched the file's, and nothing was outstanding.",
      undoAbout: "Removes everything it brought, while nothing new has been added.",
      noUndo: "Undo is no longer possible: {reason}.",
      start: "Start the import",
      startAbout: "Upload the file, see what was found, do a dry run, then import.",
      sample: "Download a sample file",
      onlyEmpty:
        "Another import file goes only into an empty BillCycle. Add records beside these from a CSV file, below.",
    },
    steps: {
      upload: "Upload the file",
      found: "What was found",
      dryRun: "Dry run",
      done: "Done",
    },
    // The first step: the file, where it comes from, and reading it.
    upload: {
      what: "the import file",
      hint: "A BillCycle import file (.zip), up to 64 MB.",
      chosen: "{file} · chosen",
      uploaded: "{file} · uploaded",
      another: "Drop another here, or {choose}. A BillCycle import file (.zip), up to 64 MB.",
      whereFrom: "Where from",
      fromFile: "A BillCycle import file",
      whereFromHelp: "Other importers join this list as they come.",
      howTitle: "Where an import file comes from",
      how: "For another system, a converter written for it makes one; the file's documentation says what each record holds. {sample} to see one.",
      note: "BillCycle reads the file and writes nothing until you import. The system you are leaving keeps running until you stop it. The file is deleted when the import is done or cancelled, and after 30 days at most.",
      read: "Read and count",
      cancel: "Cancel",
      asks: "Asks you to sign in again first.",
    },
    // The second step: what the file holds, and what each becomes.
    found: {
      read: "Read {file}.",
      written: "Written by {by} on {date}.",
      bring: "Bring",
      inFile: "In the file",
      count: "Found",
      becomes: "Becomes",
      how: "How",
      bringKind: {
        customers: "Bring customers",
        invoices: "Bring invoices",
        payments: "Bring payments",
        quotes: "Bring quotes",
        subscriptions: "Bring subscriptions",
        products: "Bring products",
        tax_rates: "Bring tax rates",
        projects: "Bring projects",
        custom_fields: "Bring custom fields",
        credit_notes: "Bring credit notes",
        refunds: "Bring refunds",
        time_entries: "Bring time entries",
      },
      // Under a kind that waits for a kind left out, as its box does: "Invoices need their customers and tax rates."
      needs: "{kind} need their {list}.",
      // The box under the table, shown when the file carries earlier links, which go on working for as long as the
      // import stands. Its line, while every kind that carries them is left out, names them as needs does: "Earlier
      // links need their invoices and quotes."
      keepLinks: "Keep the earlier links to invoices and quotes working",
      keepLinksHelp: "They are in customers' inboxes. After the move they open the same invoice or quote in BillCycle.",
      earlierLinks: "Earlier links",
      // The second box, as drawn, shown when someone had a login: unticked, and waiting while the customers are left
      // out, with the line "Invitations need their customers."
      invite:
        "Invite the {n} person who had a login to the portal | Invite the {n} people who had a login to the portal",
      inviteHelp:
        "Their earlier passwords are not brought across. The invitations go as the import ends, and then the import cannot be undone. You can invite them later, from Customers.",
      invitations: "Invitations",
      their: {
        customers: "customers",
        invoices: "invoices",
        payments: "payments",
        quotes: "quotes",
        subscriptions: "subscriptions",
        products: "products",
        tax_rates: "tax rates",
        projects: "projects",
        custom_fields: "custom fields",
        credit_notes: "credit notes",
        refunds: "refunds",
        time_entries: "time entries",
      },
      leftOut:
        "Not in an import file: staff (add them on {team}), settings and email templates (set them under {settings} and {templates}), files, and Stripe's and PayPal's keys (enter them under {payments}).",
      team: "Team",
      settings: "Settings",
      templates: "Email templates",
      payments: "Payments",
      dryRun: "Do a dry run",
      back: "Back",
      dryRunAbout: "Works the whole import out, and writes nothing.",
    },
    // The third step: the dry run, ready or stopped.
    dryRun: {
      ready: "Ready, and nothing written yet.",
      match: "The totals match the file's: {list}.",
      matchNothing: "The totals match the file's, and nothing is outstanding.",
      // What the open invoices come to in the first currency, and in each after it: "$5,791.65 outstanding in 4 open
      // invoices and €1,200.00 in 2".
      outstanding:
        "{amount} outstanding in no open invoices | {amount} outstanding in {n} open invoice | {amount} outstanding in {n} open invoices",
      outstandingMore: "{amount} in {n}",
      worth: "Worth knowing before you import",
      importNow: "Import now",
      takes: "Takes {about}. Undo stays possible until something new is added.",
      quick: "Takes less than a second. Undo stays possible until something new is added.",
      // The same, for an import that invites the people who had a login, which undo cannot follow.
      takesInviting: "Takes {about}. The invitations go as it ends, and then it cannot be undone.",
      quickInviting: "Takes less than a second. The invitations go as it ends, and then it cannot be undone.",
      another: "Upload another file",
      back: "Back",
      stopped: "The import stopped.",
      again: "Do a dry run again",
    },
    // What stops the import, each where it is in the file.
    problems: {
      stop: "{n} problems stop the import, and nothing was written. | {n} problem stops the import, and nothing was written. | {n} problems stop the import, and nothing was written.",
      line: "line {n}",
      more: "and {n} more",
    },
    // A run as it goes on: reading the file, the dry run, the import and undoing it, or waiting for another.
    running: {
      labels: {
        reading: "Reading the file",
        waits: "Waiting",
        dryRun: "Doing the dry run",
        importing: "Importing",
        undoing: "Undoing the import",
      },
      reading: "Reading the file…",
      waits: "Waits for the import that is running.",
      dryRun: "Doing the dry run: {percent}%.",
      dryRunLeft: "Doing the dry run: {percent}%, {left}.",
      dryRunStarting: "Doing the dry run…",
      importing: "Importing: {percent}%. Nothing is written until it ends.",
      importingLeft: "Importing: {percent}%, {left}. Nothing is written until it ends.",
      importingStarting: "Importing… Nothing is written until it ends.",
      undoing: "Undoing the import: {percent}%.",
      undoingLeft: "Undoing the import: {percent}%, {left}.",
      undoingStarting: "Undoing the import…",
      secondsLeft: "about {n} seconds left | about a second left | about {n} seconds left",
      minutesLeft: "about {n} minutes left | about a minute left | about {n} minutes left",
    },
    // The last step: what came across, and what to do next.
    done: {
      imported: "Imported in {took}.",
      brought: "{counts}.",
      broughtRest: "{counts} and the rest.",
      match: "The totals match.",
      // After the totals, when the import invited the people who had a login; and a warning when their invitations
      // could not be sent, with a link to Customers, filtered to those who never signed in.
      invited:
        "{n} person who had a login was invited to the portal. | {n} people who had a login were invited to the portal.",
      notInvited:
        "The invitations to the portal could not be sent, and the import stands: invite the {n} person who had a login from {customers}. | The invitations to the portal could not be sent, and the import stands: invite the {n} people who had a login from {customers}.",
      customers: "Customers",
      next: "Next",
      stop: "Stop the earlier system",
      stopAbout: "So it sends no more invoices or reminders of its own.",
      subscriptions: "Check the subscriptions",
      subscriptionsAbout: "Each runs from its next date, sent and charged as set.",
      invite: "Invite customers to the portal",
      inviteAbout: "From Customers, one at a time or all at once.",
      connect: "Connect Stripe and PayPal",
      connectAbout: "Their keys are not in an import file. They take cards, bank accounts and PayPal, and autopay.",
      open: "Open",
      undo: "Undo the import",
      undoAbout: "Removes everything it brought, while nothing new has been added. Asks you to sign in again.",
      undone: "The import was undone.",
    },
    // A CSV file of one kind of record, imported beside those BillCycle holds: the overview's section, as drawn, then its
    // page, whose matching is drawn for a file of customers and given the same shape for the other kinds, and the
    // import's own dry run and Done.
    csv: {
      section: "Import from another system",
      sectionAbout: "From a spreadsheet, or any system that saves CSV files.",
      row: "From a CSV file",
      rowAbout:
        "Customers, invoices, payments or products, one kind to a file. You match the file's columns to BillCycle's. Bring customers first: invoices name a customer, and payments name an invoice.",
      start: "Import a CSV file",
      samples: "Sample files:",
      // Each sample, by the kind it holds, as its link says it.
      sample: {
        customers: "customers",
        invoices: "invoices",
        payments: "payments",
        products: "products",
      },
      firstDryRun: "A dry run first, as for an import file",
      title: "Import from a CSV file",
      steps: {
        choose: "Choose the file",
        match: "Match the columns",
        dryRun: "Dry run",
        done: "Done",
      },
      holds: "What the file holds",
      kinds: {
        customers: "Customers",
        invoices: "Invoices",
        payments: "Payments",
        products: "Products",
      },
      // The file: chosen, with its rows, or not yet.
      rows: "{n} rows, under a row of column names | {n} row, under a row of column names | {n} rows, under a row of column names",
      another: "Choose another",
      none: "No file chosen yet",
      noneAbout: "A CSV file saved as UTF-8, with a first row of column names.",
      choose: "Choose a file",
      asks: "Asks you to sign in again first.",
      // The matching table: each column, its first row, and where it goes, as the drawing has it.
      match: "Match the columns",
      matched:
        "{matched} of {n} columns matched BillCycle's by their names. Check each one. A column set to Don't bring is left out. | {matched} of {n} column matched BillCycle's by its name. Check it. A column set to Don't bring is left out. | {matched} of {n} columns matched BillCycle's by their names. Check each one. A column set to Don't bring is left out.",
      inFile: "In the file",
      goesTo: "Goes to",
      empty: "Empty in the first row",
      where: "Where {column} goes",
      dontBring: "Don't bring",
      field: "Custom field: {name}",
      // BillCycle's fields a column of each kind of file can go to, by their keys, in the order they are offered.
      to: {
        customers: {
          name: "Name",
          contact: "Contact name",
          email: "Email",
          send_to: "More emails for invoices",
          phone: "Phone",
          street: "Street",
          street2: "Street, second line",
          city: "Town or city",
          region: "State or region",
          postcode: "Postcode",
          country: "Country",
          terms: "Payment terms",
          currency: "Currency",
          language: "Language",
          since: "Customer since",
          tax_exempt: "Tax exempt",
          tax_id: "VAT number",
        },
        invoices: {
          number: "Number",
          customer: "Customer",
          status: "Status",
          issued_on: "Issued on",
          due_on: "Due on",
          terms: "Payment terms",
          title: "Title",
          note: "Note",
          description: "Item",
          details: "Details",
          quantity: "Quantity",
          price: "Unit price",
          amount: "Amount",
          taxable: "Taxable",
          tax: "Tax",
          tax_rate: "Tax rate",
          total: "Total",
        },
        payments: {
          invoices: "Invoices",
          customer: "Customer",
          amount: "Amount",
          received_on: "Received on",
          method: "Method",
          reference: "Reference",
        },
        products: {
          name: "Name",
          sku: "SKU",
          kind: "Kind",
          description: "Description",
          unit: "Unit",
          price: "Price",
          currency: "Currency",
          taxable: "Taxable",
        },
      },
      // What a row whose record BillCycle holds already does, for the kinds that match one: customers by their email, as
      // drawn, and products by their SKU, else their name.
      existing: {
        customers: "When a row's email is already a customer's",
        products: "When a row's SKU or name is already a product's",
      },
      skip: {
        customers: "Leave that customer as it is, and skip the row",
        products: "Leave that product as it is, and skip the row",
      },
      update: {
        customers: "Update that customer from the row",
        products: "Update that product from the row",
      },
      updateHelp: "Empty cells change nothing.",
      dryRun: "Do a dry run",
      back: "Back",
      dryRunAbout: "Works the whole file out, and writes nothing.",
      // The dry run's cards: what the file adds, then the rows whose records BillCycle holds already.
      cards: {
        customers: "New customers",
        invoices: "New invoices",
        payments: "New payments",
        products: "New products",
        updated: "Updated",
        unchanged: "Unchanged",
        skipped: "Skipped",
      },
      // Beside Import now: undo, which a CSV file's import allows until what it wrote changes, or something new is
      // added to it.
      takes: "Takes {about}. Undo stays possible until what it writes changes, or something new is added to it.",
      quick:
        "Takes less than a second. Undo stays possible until what it writes changes, or something new is added to it.",
      // Done: what the file added and changed, as the alert counts it: "32 customers added, 6 updated and 2 unchanged".
      added: {
        customers: "{n} customers added | {n} customer added | {n} customers added",
        invoices: "{n} invoices added | {n} invoice added | {n} invoices added",
        payments: "{n} payments added | {n} payment added | {n} payments added",
        products: "{n} products added | {n} product added | {n} products added",
      },
      updated: "{n} updated",
      unchanged: "{n} unchanged",
      skipped: "{n} skipped",
      // Done's Next: the list the records are on, and the kind that names them, which comes next.
      next: {
        customers: "Check the customers",
        customersAbout: "Those added, and those updated, are on Customers.",
        invoices: "Check the invoices",
        invoicesAbout: "They are on Invoices, with their numbers kept.",
        payments: "Check the payments",
        paymentsAbout: "They are on Payments, with the invoices each paid.",
        products: "Check the products",
        productsAbout: "Those added, and those updated, are on Products.",
        thenInvoices: "Import their invoices",
        thenInvoicesAbout: "From a CSV file of invoices, each naming its customer by email or by name.",
        thenPayments: "Import their payments",
        thenPaymentsAbout: "From a CSV file of payments, each naming the invoices it paid by their numbers.",
        another: "Import another CSV file",
        anotherAbout: "Customers, invoices, payments or products, one kind to a file.",
      },
      undoAbout:
        "Removes what it added, and puts back what it changed, while none of it has changed since. Asks you to sign in again.",
    },
    // What is worth knowing before importing, each line only when it applies, in the import command's words. A line on
    // so many records has a word for one and a word for more, as there is always one at least.
    worth: {
      opt_outs: "Reminder opt-outs, per customer, per person and per invoice, come across as they are.",
      english:
        "Each customer's language comes across: the one there is is in English. | Each customer's language comes across: all {n} are in English.",
      not_english:
        "{n} customer's language is not English, which BillCycle does not write yet: they come across in English. | {n} customers' language is not English, which BillCycle does not write yet: they come across in English.",
      person_names: "{email} is {name} under one customer and {other} under another, and comes across as {name}.",
      person_namesMore:
        "{n} more person is named otherwise under another customer, and keeps the name they have first. | {n} more people are named otherwise under another customer, and keep the name they have first.",
      tax_exempt:
        "{n} customer is tax exempt: their certificate's number and expiry come across, and their copy does not. | {n} customers are tax exempt: their certificate's number and expiry come across, and their copy does not.",
      unlinked: {
        invoice_payments:
          "{n} invoice was paid by payments, which are left out: it keeps what was paid of it. | {n} invoices were paid by payments, which are left out: they keep what was paid of them.",
        invoice_credit_notes:
          "{n} invoice was paid by credit notes, which are left out: it keeps what was paid of it. | {n} invoices were paid by credit notes, which are left out: they keep what was paid of them.",
        payment_refunds:
          "{n} payment was refunded, and refunds are left out: it is left out too, as what is left of a payment is known from its refunds. | {n} payments were refunded, and refunds are left out: they are left out too, as what is left of a payment is known from its refunds.",
        payment_credit_notes:
          "{n} payment gave back credit notes' credit, and credit notes are left out: it is left out too, with its refunds. | {n} payments gave back credit notes' credit, and credit notes are left out: they are left out too, with their refunds.",
        invoice_products:
          "{n} invoice names a product, which are left out: it comes across without it. | {n} invoices name a product, which are left out: they come across without it.",
        quote_products:
          "{n} quote names a product, which are left out: it comes across without it. | {n} quotes name a product, which are left out: they come across without it.",
        subscription_products:
          "{n} subscription names a product, which are left out: it comes across without it. | {n} subscriptions name a product, which are left out: they come across without it.",
        project_products:
          "{n} project names a product, which are left out: it comes across without it. | {n} projects name a product, which are left out: they come across without it.",
        project_quotes:
          "{n} project was started from a quote, and quotes are left out: it comes across without the quote. | {n} projects were started from quotes, and quotes are left out: they come across without them.",
        invoice_projects:
          "{n} invoice names a project, which is left out: it comes across without it. | {n} invoices name a project, which is left out: they come across without it.",
        subscription_quotes:
          "{n} subscription names the quotes that started or grew it, which are left out: it comes across without them. | {n} subscriptions name the quotes that started or grew them, which are left out: they come across without them.",
        invoice_subscriptions:
          "{n} invoice was made by a subscription's run, and subscriptions are left out: it comes across as made by hand. | {n} invoices were made by subscriptions' runs, and subscriptions are left out: they come across as made by hand.",
        invoice_quotes:
          "{n} invoice was made by a quote's approval, and quotes are left out: it comes across without the quote. | {n} invoices were made by quotes' approvals, and quotes are left out: they come across without them.",
        custom_values:
          "{n} record holds values in custom fields, which are left out: it comes across without them. | {n} records hold values in custom fields, which are left out: they come across without them.",
        other:
          "{n} record names a record left out, and comes across without it. | {n} records name a record left out, and come across without it.",
      },
      autopay_off: "Customers come across with autopay off: no card or account is saved yet.",
      autopay_offCharging:
        "Subscriptions come across with charging off, and customers with autopay off: no card or account is saved yet.",
      // How many subscriptions there are, and how often they run: "9 subscriptions: 8 run monthly and 1 yearly.", or
      // for one, "1 subscription, which runs monthly."; then the runs that had passed, which run later instead, a few
      // by name, or that none had: "1 run had passed and runs later instead: Bluebird Bakery's runs Jan 1 instead of
      // Dec 1."
      subscriptions: "{n} subscription, which runs {how}. | {n} subscriptions: {list}.",
      subscriptionsRun: "{n} runs {how} | {n} run {how}",
      subscriptionsAlso: "{n} {how}",
      schedules: {
        monthly: "monthly",
        quarterly: "quarterly",
        yearly: "yearly",
        weekly: "weekly",
        other: "on a schedule of its own | on schedules of their own",
      },
      subscriptionsMoved:
        "{n} run had passed and runs later instead: {list}. | {n} runs had passed and run later instead: {list}.",
      subscriptionsMovedOne: "{customer}'s runs {to} instead of {from}",
      subscriptionsMovedMore: "{n} more",
      subscriptionsOnTime: "It runs from its next date. | Each runs from its next date.",
      subscriptions_ended: "{customer}'s “{name}” has no run left before its end on {last}, and comes across ended.",
      subscriptions_endedMore:
        "{n} more subscription has no run left before its end, and comes across ended. | {n} more subscriptions have no run left before their end, and come across ended.",
      taxesKept:
        "Invoices keep the tax they were issued with. New ones are taxed by where the customer is, as {taxes} sets.",
      taxesOneRate: "Invoices keep the tax they were issued with. New ones are taxed at the one rate {taxes} sets.",
      quote_reminders:
        "{n} pending quote runs out within a week: its reminder is taken as sent. | {n} pending quotes run out within a week: their reminder is taken as sent.",
      invitations:
        "{n} person who had a login is invited to the portal as the import ends, and then it cannot be undone. | {n} people who had a login are invited to the portal as the import ends, and then it cannot be undone.",
      milestones_passed:
        "{n} milestone fell due by today and is not drafted: invoice it from its project. | {n} milestones fell due by today and are not drafted: invoice them from their projects.",
      // The approved quotes no invoice names, by number: "QUO-2026-0005 and 2 more were approved, …".
      quotes_uninvoiced:
        "{numbers} was approved, and no invoice names it as the one its approval made: its page offers to invoice what it bills once. | {numbers} were approved, and no invoice names them as the one their approval made: their pages offer to invoice what each bills once.",
      quotes_uninvoicedMore: "{n} more",
      // What a CSV file's dry run says besides: which way round the dates written in numbers alone were read, with one
      // of the file's as the example ("12/07/2026 is read as Dec 7, 2026").
      datesMonth:
        "Dates written in numbers alone are read month first, as Settings › General writes them: {example} is read as {day}.",
      datesDay:
        "Dates written in numbers alone are read day first, as Settings › General writes them: {example} is read as {day}.",
      // The invoices the file says are paid, by number: "INV-2026-0018 and INV-2026-0020 are paid…".
      awaiting_payments:
        "{numbers} is paid, or partly paid, in the file, and comes across due, owing its total, with its reminders off: import its payments next, from a CSV file of payments. | {numbers} are paid, or partly paid, in the file, and come across due, owing their totals, with their reminders off: import their payments next, from a CSV file of payments.",
      draft_numbers:
        "{numbers} is a draft, and comes across without its number, as a draft has none until it is sent. | {numbers} are drafts, and come across without their numbers, as a draft has none until it is sent.",
      numbersMore: "{n} more",
      lines_named:
        "{n} line says nothing of what it is for, and is named for its invoice's title, or its number. | {n} lines say nothing of what they are for, and are named for their invoices' titles, or their numbers.",
      credit_left: "Line {line} leaves {amount} over, which becomes {customer}'s account credit.",
      credit_leftMore:
        "{n} more payment leaves money over, which becomes its customer's account credit. | {n} more payments leave money over, which becomes their customers' account credit.",
      other_methods: "Line {line} was paid by “{method}”, which BillCycle records as Other.",
      other_methodsMore:
        "{n} more payment was paid some other way, and is recorded as Other. | {n} more payments were paid some other way, and are recorded as Other.",
      prices_kept:
        "{n} subscription bills a product whose price the file changes: it goes on at the price it had, and nobody is emailed. | {n} subscriptions bill products whose prices the file changes: they go on at the prices they had, and nobody is emailed.",
      // The invoices and the quotes that keep their earlier links: "41 invoices and 9 quotes keep their earlier
      // links."
      earlier_links: "{list} keeps its earlier links. | {list} keep their earlier links.",
      earlier: {
        invoices: "{n} invoice | {n} invoices",
        quotes: "{n} quote | {n} quotes",
      },
      business: "Sent invoices and quotes show the business as Settings › General has it now: {business}.",
      businessNone:
        "Sent invoices and quotes show the business as Settings › General has it now, which names none yet.",
      void: "{number} comes across void: “{reason}”.",
      voidPlain: "{number} comes across void.",
      voidMore: "{n} more invoice comes across void. | {n} more invoices come across void.",
      item_amounts: "Line {line} of {number} comes to {amount}, not {quantity} × {price}: kept as written.",
      item_amountsMore:
        "{n} more line comes to other than its quantity times its price, and is kept as written. | {n} more lines come to other than their quantity times their price, and are kept as written.",
      payments_numbered:
        "{n} payment had no number, and is numbered {first}. | {n} payments had no number, and are numbered {first} to {last}, in the order they came in.",
      provider_payments:
        "{n} payment was made by {methods}. BillCycle has no record of it at the provider, so a refund of it is made by hand. | {n} payments were made by {methods}. BillCycle has no record of them at the provider, so a refund of one is made by hand.",
      methods: {
        card: "card",
        bank_account: "bank account",
        paypal: "PayPal",
      },
      // The kinds of document numbered, as the lines on their numbers name them.
      numbered: {
        invoice: "invoice",
        quote: "quote",
        payment: "payment",
        credit_note: "credit note",
      },
      next_number: "The next {kind} number goes on from {last}: {next}.",
      misfits:
        "{n} number does not fit the form set under {invoicing}: {first}. It is kept as it is, and the count goes on from those that fit. | {n} numbers do not fit the form set under {invoicing}, from {first} to {last}. They are kept as they are, and the count goes on from those that fit.",
      no_number_fits: "No {kind} number fits the form set under {invoicing}, so the next is {next}, as set.",
      users:
        "{names} is not on Team: what they did comes across as yours, {name}. | {names} are not on Team: what they did comes across as yours, {name}.",
      usersMore: "{n} more",
      links: {
        taxes: "Taxes",
        invoicing: "Invoices & quotes",
      },
      other: "{code} ({n}).",
    },
  },
  // Settings › Import & export's Export, as drawn: everything, a period for the accountant, and the exports made before,
  // each kept a day.
  exports: {
    section: "Export",
    sectionAbout: "Your records and their files, for your own copy, your accountant, or another system.",
    everything: "Everything",
    everythingAbout:
      "A ZIP of CSV files, one for each kind of record, the PDF of every invoice, quote, receipt and credit note, and " +
      "the files uploaded. Settings, email templates, the activity trail and the emails sent stay out.",
    exportEverything: "Export everything",
    onlyAdmins: "Only Admins",
    accountant: "For your accountant",
    accountantAbout: "Invoices, payments, credit notes and refunds over a period, as CSV.",
    from: "From",
    until: "Until",
    exportPeriod: "Export the period",
    thisYear: "This year so far, unless you change it",
    // One being made: the bar's name, and under it how far it has come and how long it has to go, before the server has
    // counted what there is to do and after; and who started it, when.
    making: "Making the export",
    makingStarting: "Making it… It is kept for 24 hours.",
    makingIt: "Making it: {percent}%. It is kept for 24 hours.",
    makingLeft: "Making it: {percent}%, {left}. It is kept for 24 hours.",
    startedBy: "Started by {who} {when}",
    justNow: "just now",
    earlier: "Earlier exports",
    none: "None yet",
    logged: "Each is logged under Activity",
    // An earlier export, by what it is of: an export for the accountant by its period, a month or a year by its name
    // ("For your accountant, November"). Under it, the day it was asked for, by whom, and how it stands: kept until a
    // time, with Download, expired, or failed, with why.
    named: {
      everything: "Everything",
      accountant: "For your accountant, {period}",
      period: "{from} to {until}",
    },
    listed: "{day} · {who} · {state}",
    keptUntil: "until {time}",
    keptUntilDay: "until {day}, {time}",
    expired: "expired",
    failed: "failed",
    download: "Download",
  },
  // The zones known by an everyday name (utils/zones.ts).
  zones: {
    eastern: "Eastern",
    central: "Central",
    mountain: "Mountain",
    arizona: "Arizona",
    pacific: "Pacific",
  },
  weekdays: {
    monday: "Monday",
    sunday: "Sunday",
  },
  // The languages BillCycle writes in, by their codes.
  languages: {
    en: "English",
  },
  // The currencies BillCycle bills in, by their ISO codes (utils/currency.go): each one's name as a label, then as what
  // a customer is billed in. "Euro · EUR" starts a label; "billed in euros" is in a sentence.
  currencies: {
    USD: "US dollar | US dollars",
    CAD: "Canadian dollar | Canadian dollars",
    EUR: "Euro | euros",
    GBP: "British pound | British pounds",
    AUD: "Australian dollar | Australian dollars",
    MXN: "Mexican peso | Mexican pesos",
    BRL: "Brazilian real | Brazilian reais",
    CHF: "Swiss franc | Swiss francs",
    CNY: "Chinese yuan | Chinese yuan",
    CZK: "Czech koruna | Czech korunas",
    DKK: "Danish krone | Danish kroner",
    HKD: "Hong Kong dollar | Hong Kong dollars",
    HUF: "Hungarian forint | Hungarian forints",
    ILS: "Israeli shekel | Israeli shekels",
    JPY: "Japanese yen | Japanese yen",
    KRW: "South Korean won | South Korean won",
    MYR: "Malaysian ringgit | Malaysian ringgits",
    NOK: "Norwegian krone | Norwegian kroner",
    NZD: "New Zealand dollar | New Zealand dollars",
    PHP: "Philippine peso | Philippine pesos",
    PLN: "Polish zloty | Polish zlotys",
    SEK: "Swedish krona | Swedish kronor",
    SGD: "Singapore dollar | Singapore dollars",
    THB: "Thai baht | Thai baht",
    TWD: "New Taiwan dollar | New Taiwan dollars",
  },
  // The provinces and the territories of Canada, by their postal codes (content/places.ts).
  caProvinces: {
    AB: "Alberta",
    BC: "British Columbia",
    MB: "Manitoba",
    NB: "New Brunswick",
    NL: "Newfoundland and Labrador",
    NS: "Nova Scotia",
    NT: "Northwest Territories",
    NU: "Nunavut",
    ON: "Ontario",
    PE: "Prince Edward Island",
    QC: "Quebec",
    SK: "Saskatchewan",
    YT: "Yukon",
  },
  // The states, the district and the territories of the United States, by their postal codes (content/places.ts).
  usStates: {
    AK: "Alaska",
    AL: "Alabama",
    AR: "Arkansas",
    AS: "American Samoa",
    AZ: "Arizona",
    CA: "California",
    CO: "Colorado",
    CT: "Connecticut",
    DC: "District of Columbia",
    DE: "Delaware",
    FL: "Florida",
    GA: "Georgia",
    GU: "Guam",
    HI: "Hawaii",
    IA: "Iowa",
    ID: "Idaho",
    IL: "Illinois",
    IN: "Indiana",
    KS: "Kansas",
    KY: "Kentucky",
    LA: "Louisiana",
    MA: "Massachusetts",
    MD: "Maryland",
    ME: "Maine",
    MI: "Michigan",
    MN: "Minnesota",
    MO: "Missouri",
    MP: "Northern Mariana Islands",
    MS: "Mississippi",
    MT: "Montana",
    NC: "North Carolina",
    ND: "North Dakota",
    NE: "Nebraska",
    NH: "New Hampshire",
    NJ: "New Jersey",
    NM: "New Mexico",
    NV: "Nevada",
    NY: "New York",
    OH: "Ohio",
    OK: "Oklahoma",
    OR: "Oregon",
    PA: "Pennsylvania",
    PR: "Puerto Rico",
    RI: "Rhode Island",
    SC: "South Carolina",
    SD: "South Dakota",
    TN: "Tennessee",
    TX: "Texas",
    UT: "Utah",
    VA: "Virginia",
    VI: "U.S. Virgin Islands",
    VT: "Vermont",
    WA: "Washington",
    WI: "Wisconsin",
    WV: "West Virginia",
    WY: "Wyoming",
  },
  team: {
    sub: "Who can sign in to admin, with what username and role, and how.",
    add: "Add a person",
    people: "{n} person | {n} people",
    about:
      "Everyone who can sign in to admin. Only an Admin resets a password, sets a temporary one, or makes someone an Admin. Nobody changes their own role or turns themselves off, and the last Admin stays an Admin.",
    person: "Person",
    username: "Username",
    role: "Role",
    you: "(you)",
    localAccount: "Local account",
    directoryAccount: "Directory",
    // Under a directory account's role: "from the directory group Accounting".
    fromGroup: "from the directory group {group}",
    noGroup: "No group",
    inNoGroup: "in none of the groups that give a role",
    lastSignedIn: "last signed in {when}",
    notSignedIn: "not signed in yet",
    hasTemporary: "has a temporary password to sign in with",
    needsTemporary: "needs a new temporary password",
    lockedUntil: "Locked until {time}",
    turnedOff: "Turned off",
    // The Two-step column, while two-step sign-in is on: whether each person has set it up.
    twoStep: "Two-step",
    twoStepSetUp: "Set up",
    twoStepNotYet: "Not yet",
    // Resetting somebody's two-step sign-in, for a lost phone, once asked whether to.
    resetTwoStepTitle: "Reset {name}'s two-step sign-in?",
    resetTwoStepBody:
      "{first} is signed out everywhere, and their backup codes stop working. They set two-step sign-in up again at their next sign-in, with their password. BillCycle sends no email: tell them yourself.",
    resetTwoStepSubmit: "Reset two-step",
    twoStepReset:
      "{name}'s two-step sign-in was reset. | {name}'s two-step sign-in was reset, and they were signed out of one browser. | {name}'s two-step sign-in was reset, and they were signed out of {n} browsers.",
    resetSent: "A reset link is on its way to {email}. It works once, within {length}.",
    forWhom: "For {name}",
    roleFor: "Role for {name}",
    actions: {
      profile: "Your profile",
      reset: "Reset password",
      temporary: "Set a temporary password",
      unlock: "Unlock",
      resetTwoStep: "Reset two-step",
      turnOff: "Turn off",
      turnOn: "Turn on",
    },
    // Adding a person.
    addTitle: "Add a person",
    name: "Name",
    namePlaceholder: "Full name",
    usernamePlaceholder: "jdoe",
    usernameHelp: "What they sign in with",
    email: "Email",
    emailPlaceholder: "name{'@'}example.com",
    roleOptions: {
      admin: "Admin: everything",
      billing: "Billing: customers, invoices and payments",
      staff: "Staff: customers, quotes, projects and time",
      viewer: "Viewer: can look, not change",
    },
    roleHelp: "Only an Admin can choose Admin.",
    roleHelpLink: "What each role can do",
    // How a person added signs in, asked while the directory is on.
    signsInWith: "Signs in with",
    via: {
      local: "A local account",
      localHelp: "BillCycle makes a temporary password for you to give them.",
      directory: "The directory",
      directoryHelp: "Add them to a mapped group instead; they join at their first sign-in.",
    },
    // "Staff sign-in" is a link to Settings › Staff sign-in.
    viaDirectory:
      "There is nothing to add here: once they are in a group mapped on {signin}, they join the team at their first sign-in, with the role that group gives.",
    signin: "Staff sign-in",
    // How people join from the directory, under the team.
    directory: {
      title: "From the directory",
      joining: "Joining",
      joiningHelp:
        "People in a group mapped on {signin} join the team at their first sign-in, with the role the group gives. Their role, their access and their password are changed in the directory.",
      offHelp:
        "The directory is off on {signin}, so the people who sign in with it cannot sign in. Their accounts stay, and they sign in again once it is back on.",
      off: "Off",
      // A group and the role it gives: "Accounting → Billing", the role in bold.
      gives: "{group} → {role}",
      noGroups: "No groups are mapped yet",
      source: "Set on Staff sign-in",
    },
    addSubmit: "Add and make a temporary password",
    // The temporary password, shown once.
    temporaryTitle: "{name}'s temporary password",
    temporaryGive: "Give it to {first} in person or read it out by phone. Do not email it.",
    copy: "Copy password",
    copied: "Copied",
    // How long it works, as the session's rules say it: "within 24 hours".
    temporaryOnce: "It works once, within {length}, and is not shown again.",
    temporarySignsIn: "{first} signs in as {username} and chooses a new password.",
    temporarySignedOut: "{first} is signed out everywhere else now.",
    // One that was ready only once whoever set it had gone on to another page, said there.
    temporaryUnseen: "{name}'s temporary password was not shown.",
    temporaryUnseenMore: "You left the page before it was ready. Set another on Settings › Team to give them.",
    done: "Done",
  },
  rolesPage: {
    sub: "What Admins, Billing, Staff and Viewers can do, and who holds each role.",
    team: "Team",
    fourRoles: "The four roles",
    fourRolesAbout:
      "Fixed: each person holds one. An Admin gives a local account its role on Team; a directory account's role always comes from its directory group, at sign-in.",
    // A directory group mapped on Staff sign-in, beside the role it gives.
    group: "Group: {group}",
    noOne: "No one",
    whatEachCanDo: "What each can do",
    what: "What",
    yes: "Yes",
    no: "No",
    readOnly: "Read only",
    // What each role is for, in a line.
    about: {
      admin: "Everything, the team and every setting included.",
      billing: "Customers, quotes, invoices, payments and refunds, and the billing settings.",
      staff: "Customers, quotes, projects and time. Sends quotes, not invoices.",
      viewer: "Looks at everything, changes nothing. Settings open read-only.",
    },
  },
  // The areas the permissions are grouped in, by the names the API gives them.
  areas: {
    customers: "Customers",
    documents: "Quotes and invoices",
    money: "Money",
    work: "Work",
    records: "Records",
    settings: "Settings",
  },
  // What each permission allows, by the names the API gives them: "customers.read" is permissions.customers.read.
  permissions: {
    customers: {
      read: "See customers, quotes, invoices and payments",
      edit: "Add and change customers",
      sign_ins: "Give a customer's people a sign-in to the portal",
      view_as: "View the portal as a customer",
    },
    documents: {
      write: "Write quotes and draft invoices",
    },
    quotes: {
      send: "Send quotes",
    },
    invoices: {
      send: "Send invoices, and set up subscriptions",
      void: "Void invoices, and issue credit notes",
    },
    payments: {
      record: "Record payments",
      charge: "Charge a saved card, bank account or PayPal account",
      refund: "Refund, and remove late fees",
    },
    autopay: {
      turn_on: "Turn autopay on, with the customer's support code",
    },
    time: {
      log: "Log time",
      edit_others: "Change others' time",
      invoice: "Invoice unbilled time",
    },
    projects: {
      manage: "Set up projects and tasks",
    },
    products: {
      edit: "Change products",
    },
    records: {
      read: "Reports and Activity",
      resend: "Resend emails, replay payment events",
    },
    settings: {
      read: "See settings",
      billing: "Business, invoices, taxes, late fees, fields, portal and templates",
      payments: "Payment methods, the fees and autopay",
      providers: "Payment providers' keys, and sending mail",
      team: "Team, roles, staff sign-in and two-step",
      server: "Server, and import and export",
    },
    staff: {
      reset_passwords: "Reset a local password, or set a temporary one",
      make_admins: "Make someone an Admin",
    },
  },
};
