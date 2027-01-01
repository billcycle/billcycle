// SPDX-License-Identifier: Apache-2.0
// The words of the customers' pages in English: the portal, the links in emails, signing in and paying, with those that
// admin's pages say alike. Every other language is translated from them, and a word one lacks is said in English. Each is
// reached by its key (t("theme.label")) and never written into a component, so that a language is a folder beside this
// one. The keys are grouped by where the words are read. What admin alone says is in admin.ts: a word a customer's page
// says goes here, so that their pages load no more than they say (i18n/__tests__/site.spec.ts sees that it is here).
//
// vue-i18n reads {, }, | and @ as its own: an address is written name{'@'}example.com, and a word with a plural is its
// forms between bars, picked by the count given (i18n/plurals.ts says how many forms each language has).

export const site = {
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
  // The select at the foot of the site's pages that reads them in another of the languages the business offers.
  language: {
    label: "Language",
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
  // What each of a customer's people can do there, by the names the API gives them (services/portal/roles.go): its title
  // and what it allows, as the People tab, its dialog, the portal and Activity say them; what it does, after a name
  // ("Jamie Cole, who pays invoices"); and what of a person a change changed ("role and emails").
  people: {
    can: {
      owner: {
        title: "Account owner",
        about: "Everything: pays, approves quotes, and manages payment methods, autopay, details and people.",
      },
      pays: {
        title: "Pays invoices",
        about: "Sees and pays invoices, and sees payments and receipts.",
      },
      quotes: {
        title: "Approves quotes",
        about: "Sees invoices and quotes, and approves or declines quotes.",
      },
      email: {
        title: "Email only",
        about: "Gets copies by email, and cannot sign in.",
      },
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
    given: {
      phone: "by phone",
      email: "by email",
      in_person: "in person",
      paper: "on paper",
    },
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
    languageAbout: "Your documents, emails and this portal are written in it.",
    // The notice once another language is chosen there; {language} is its name in itself, as "Deutsch".
    languageChosen: "Your documents, emails and this portal are written in {language} from now on.",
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
  // Days in a list, as the drawing writes them: "3, 7 and 14", with no comma before the last, where the language's own
  // list puts one. {list} is every day but the last, with the language's own comma between them.
  dayList: {
    many: "{list} and {last}",
  },

  // ---- customers: the list, one customer's page, and the form that adds or changes one
  customers: {
    subCancelled: "Cancelled, ends {day}",
    subStarts: "Starts {day}",
    subPausedUntil: "Paused until {day}",
    subPaused: "Paused",
    subEnded: "Ended {day}",
    subEndedNoDay: "Ended",
    subMore: "{what} · {n} more",
    dueOnReceipt: "Due on receipt",
    net: "Net {n}",
    // "US dollar (USD)"
    currencyNamed: "{name} ({code})",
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
      // What they get by email, in a list that starts with a capital: "Invoices, receipts, quotes and reminders".
      emails: {
        invoices: "invoices",
        receipts: "receipts",
        quotes: "quotes",
        reminders: "reminders",
      },
      getsNothing: "Nothing",
      checks: {
        invoices: "Invoices",
        receipts: "Receipts",
        quotes: "Quotes",
        reminders: "Reminders",
      },
    },
  },

  // ---- quotes: the list of them
  quotes: {
    count: "{n} quote | {n} quotes",
    // Where a quote stands, by the status the API gives.
    statuses: {
      draft: "Draft",
      pending: "Pending",
      approved: "Approved",
      declined: "Declined",
      expired: "Expired",
    },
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
  },

  // ---- invoices: the list of them, the editor a draft is written in, and the sheet it prints as
  invoices: {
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
    fromAddress: "From the customer’s address",
    // The terms in words, as an invoice prints them unless they were changed: "Payment is due within 15 days."
    termsWords: "Payment is due within {n} days. | Payment is due within {n} day. | Payment is due within {n} days.",
    termsNow: "Payment is due on receipt.",
    // The last of several ways that are all on: "card and bank account".
    and: "{first} and {last}",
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

  // ---- subscriptions
  // A subscription makes an invoice again and again on a schedule, from the same lines, for one customer.
  subscriptions: {
    // Cancelled is one its customer cancelled in the portal, which runs to the end of the period already invoiced.
    statuses: {
      active: "Active",
      scheduled: "Scheduled",
      paused: "Paused",
      cancelled: "Cancelled",
      ended: "Ended",
    },
    // What one period of a schedule is called, as a cancellation runs to the end of one; and the invoice it leaves
    // owed, by the month its run billed: "December's invoice".
    period: {
      month: "month",
      quarter: "quarter",
      year: "year",
      other: "period",
    },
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
    // An amount with what it is billed for: "$950.00 a month". {per} is one of those above.
    amountPer: "{amount} {per}",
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
  },

  // ---- payments
  payments: {
    // The Refunds tab: what this year's came to over every refund, the latest first: "$615.00 refunded this year".
    refundList: {
      // Where the money went for a payment recorded by hand.
      byHand: "By hand",
    },
    recordedBy: "Recorded by {who}",
    paidOnline: "Paid online",
    // A customer's saved card or bank account staff charged, with the customer's agreement: "Charged by Sam Ortiz".
    chargedBy: "Charged by {who}",
    // One autopay charged, by itself or when staff tried it now.
    byAutopay: "Autopay",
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
    // Giving back money from a payment, in a window over its page or its invoice's.
    refund: {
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
    },
  },
  taxes: {
    more: "{n} more",
    tax: "Tax",
    salesTax: "Sales tax",
    // An exempt customer's certificate, as far as it was given.
    certificate: "Certificate {number}",
    certificateUntil: "Certificate {number}, until {date}",
    certificateExpired: "Certificate {number}, expired {date}",
    noCertificate: "No certificate on file",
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
  // Settings › Custom fields: the business's own fields, on customers, invoices, quotes and payments, and what each
  // record holds in them wherever a page shows it.
  customFields: {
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
    // Where a field shows beyond admin, as the Shows column joins them: "PDF, portal and emails", "PDF and portal".
    staffOnly: "Staff only",
    places: {
      pdf: "PDF",
      portal: "portal",
      emails: "emails",
    },
    two: "{a} and {b}",
    three: "{a}, {b} and {c}",
    // What a record holds, as a page shows it.
    notSet: "Not set",
    yes: "Yes",
    no: "No",
    // A form's fields: beside one that may be left empty; the card that holds a customer's, under where they are set;
    // and under a yes-or-no field of the customer's that another field is required by while it is yes, a sentence for
    // each such field, with "a" or "an" before its name.
    optional: "(optional)",
    needs: {
      customer: "When yes, the customer cannot be saved without {a} {name}.",
      invoice: "When yes, an invoice cannot be sent without {a} {name}.",
      quote: "When yes, a quote cannot be sent without {a} {name}.",
      payment: "When yes, a payment cannot be recorded without {a} {name}.",
      project: "When yes, a project cannot be saved without {a} {name}.",
    },
    a: "a",
    an: "an",
    line: "{name}: {value}",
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
};
