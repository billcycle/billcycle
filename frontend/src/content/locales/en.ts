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
      system: "System",
    },
    team: "Team",
    roles: "Roles",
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
