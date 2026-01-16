// SPDX-License-Identifier: Apache-2.0
// The words of the interface in English, which every other language is translated from and which a missing word falls
// back to. Each is reached by its key (t("theme.label")) and never written into a component, so that a language is a
// file beside this one. The keys are grouped by where the words are read.
//
// vue-i18n reads {, }, | and @ as its own: an address is written name{'@'}example.com, and a word with a plural is its
// forms between bars, picked by the count given.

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

  // ---- admin's frame: the rail, the bar and the account menu
  admin: {
    home: "BillCycle home",
    menu: "Menu",
    nav: "Main",
    breadcrumb: "Breadcrumb",
    settings: "Settings",
    profile: "Your profile",
    signOut: "Sign out",
  },
  // The four roles, by the names the API gives them (services/staff/roles.go).
  roles: {
    admin: "Admin",
    billing: "Billing",
    staff: "Staff",
    viewer: "Viewer",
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
    username: "Username",
    usernamePlaceholder: "Your username",
    password: "Password",
    submit: "Sign in",
    wrongLead: "That username and password do not match.",
    wrongRest: "Check both and try again.",
    wrongHelp: "Five wrong tries in a row lock the account for 15 minutes.",
    lockedLead: "This account is locked for now.",
    lockedRest:
      "Five wrong passwords were typed in a row. It unlocks by itself at {time}, or an Admin can unlock it now in Settings › Team.",
  },
  // A temporary password that was used once already, or was not used within its day.
  expired: {
    title: "This temporary password has expired",
    setBy: "{name} set it for {email} on {day}. A temporary password works once, within 24 hours.",
    // Set on the server (billcycle admins password), by nobody the page can name.
    setOnServer: "It was set for {email} on {day}. A temporary password works once, within 24 hours.",
    askThem: "Ask {name}, or another Admin, to set a new one in Settings › Team.",
    askAnAdmin: "Ask an Admin to set a new one in Settings › Team.",
    back: "Back to sign-in",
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
    mismatch: "The two copies do not match.",
    submit: "Save and go on",
    notYou: "Not you?",
    signOut: "Sign out",
  },
  // Asking for the password again, for a change that needs it typed in the last 15 minutes.
  recent: {
    title: "Type your password again",
    body: "This change asks for your password, as it was not typed in the last 15 minutes.",
    password: "Password",
    submit: "Go on",
  },

  // ---- your profile
  profile: {
    title: "Your profile",
    sub: "Signed in with a BillCycle password",
    localAccount: "Local account",
    details: "Details",
    save: "Save changes",
    saved: "Saved.",
    name: "Name",
    username: "Username",
    usernameHelp: "You sign in with it",
    email: "Email",
    emailHelp: "Where your notices and password resets go",
    password: "Password",
    changedOn: "Changed {day}",
    changedJustNow: "Changed just now",
    current: "Current password",
    newPassword: "New password",
    newHelp: "At least {n} characters. Common and leaked passwords are refused.",
    again: "Type it again",
    mismatch: "The two copies do not match.",
    change: "Change password",
    changeNote: "Signs you out everywhere else.",
    changed: "Password changed.",
    signedOutOne: "You were signed out on your {device}.",
    signedOutMany: "You were signed out on {n} other devices.",
    sessions: "Where you are signed in",
    sessionsSub: "A session ends after an hour unused, and after 12 hours at most.",
    youAreHere: "You are here",
    signedIn: "Signed in {when} · {ip}",
    signOut: "Sign out",
    signOutOthers: "Sign out everywhere else",
  },

  // ---- settings
  settings: {
    title: "Settings",
    groups: {
      business: "Business",
      system: "System",
    },
    general: "General",
    mail: "Sending mail",
    team: "Team",
    roles: "Roles",
    // Beside a section in the side nav that connects to something, for those who cannot see its dot.
    health: {
      warn: "Needs attention",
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
    taxNumberHelp: "Your sales tax account number or EIN, printed under the address when it is set.",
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
  // The zones known by an everyday name (utils/zones.ts).
  // Settings › Sending mail.
  mail: {
    sub: "The server BillCycle sends through, who mail is from, and what happens when it is down.",
    from: "Who mail is from",
    fromName: "From name",
    fromNameDefault: "the business name",
    fromAddress: "From address",
    fromAddressHelp: "Your domain must allow the mail server to send for it (SPF, DKIM and DMARC).",
    fromAddressDefault: "the billing email",
    replyTo: "Replies go to",
    replyToLabel: "Reply-to address",
    replyToDefault: "the from address",
    copyTo: "Copy to staff",
    copyToHelp: "A blind copy of every email to customers.",
    copyToLabel: "Copy to",
    nobody: "Nobody",
    nobodyDefault: "nobody",
    server: "Mail server (SMTP)",
    noServer: "Until a server is set, every email waits in the outbox.",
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
        to: "Check the address it went to.",
      },
      // Under the setting the server would not take.
      unreachable: "Could not reach it",
      security: "Did not work with this server",
      refused: "Refused by the server",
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
    blocked: "a test must pass first",
  },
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
    lastSignedIn: "last signed in {when}",
    notSignedIn: "not signed in yet",
    hasTemporary: "has a temporary password to sign in with",
    needsTemporary: "needs a new temporary password",
    lockedUntil: "Locked until {time}",
    turnedOff: "Turned off",
    forWhom: "For {name}",
    roleFor: "Role for {name}",
    actions: {
      profile: "Your profile",
      temporary: "Set a temporary password",
      unlock: "Unlock",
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
    addSubmit: "Add and make a temporary password",
    // The temporary password, shown once.
    temporaryTitle: "{name}'s temporary password",
    temporaryGive: "Give it to {first} in person or read it out by phone. Do not email it.",
    copy: "Copy password",
    copied: "Copied",
    temporaryOnce: "It works once, within 24 hours, and is not shown again.",
    temporarySignsIn: "{first} signs in as {username} and chooses a new password.",
    temporarySignedOut: "{first} is signed out everywhere else now.",
    done: "Done",
  },
  rolesPage: {
    sub: "What Admins, Billing, Staff and Viewers can do, and who holds each role.",
    team: "Team",
    fourRoles: "The four roles",
    fourRolesAbout: "Fixed: each person holds one. An Admin gives each person their role on Team.",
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
