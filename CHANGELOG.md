# Changelog

Entries use the Prometheus format. Each release heading is `## <version> / <date>`
and must match the VERSION file when develop is merged into master.

Each entry is one line, starting with one of these tags:
- `[CHANGE]` is anything a user must act on (breaking).
- `[FEATURE]` is new capability.
- `[ENHANCEMENT]` improves existing capability.
- `[BUGFIX]` fixes a bug.

Only write changes a user will notice. Internal changes appear in the generated
release notes from pull request labels, not here.

## main / unreleased

## 1.0.0 / 2027-01-01

The first release.

* [FEATURE] Invoices, with discounts, taxes and fields of your own, numbered with no gaps. They go out by email now or on a day you choose, each with its PDF and a link that opens it without signing in.
* [FEATURE] Payments online through Stripe and PayPal: cards, Apple Pay, Google Pay, US bank accounts and PayPal, with a processing fee if you charge one. Checks, transfers and cash are recorded by hand.
* [FEATURE] Receipts, refunds, credit notes and account credit, and Stripe's and PayPal's events and disputes as they come in.
* [FEATURE] Quotes your customers accept or decline online, which then become invoices.
* [FEATURE] Subscriptions that make and send their own invoices, with changes planned ahead, pauses, and cancelling by the customer where you allow it.
* [FEATURE] Autopay from a card, bank account or PayPal account the customer saved, tried again after a decline, with a reminder before a card runs out.
* [FEATURE] Reminders before and after an invoice is due, late fees, and statements of account for one customer or several at once.
* [FEATURE] A portal where customers see their invoices, quotes, payments and subscriptions, pay, save ways to pay, and let others in, such as a bookkeeper. They sign in with an emailed link, or a password if they want one.
* [FEATURE] Tax in any country: by state, county and town in the United States, VAT across the European Union with the reverse charge, exempt customers, and a report of what was collected.
* [FEATURE] Projects by the hour or at a fixed price, with tasks, milestones, timers and time sheets, invoiced when you choose.
* [FEATURE] Products, custom fields, your logo and colour on everything a customer sees, and the whole HTML of every email yours to change.
* [FEATURE] Reports of revenue, aging, recurring income, taxes, fees and time, each with a CSV; a search over everything; and Activity, which says who did what, and when.
* [FEATURE] Moving in from another system: a documented import file, or CSV files of customers, products, invoices and payments, tried out first and undone if need be. Links to earlier invoices go on working.
* [FEATURE] Export of everything as CSV files, PDFs and an import file, or of a period for your accountant.
* [FEATURE] Staff with four roles, two-step sign-in, and sign-in through Active Directory or another LDAP directory.
* [FEATURE] Email through your own mail server, with every message sent listed, a check of your domain's SPF, DKIM and DMARC, and bounced mail noticed.
* [FEATURE] Eleven languages, for staff and customers alike: English, German, Spanish, French, Italian, Dutch, Polish, Brazilian Portuguese, Korean, Japanese and simplified Chinese.
* [FEATURE] One program with nothing to install beside it, for Linux, macOS, FreeBSD and Windows, and a container image. It keeps its data in an SQLite file, or in PostgreSQL, MySQL or MariaDB, a Galera cluster too.
* [FEATURE] Admin at an address of its own, if you want it off the internet, and examples for nginx, Apache, Caddy, HAProxy and Traefik in front.
