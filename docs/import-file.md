# The BillCycle import file

A BillCycle import file brings a business's records into BillCycle in one
go: its customers with their people and notes, its products, its
invoices, payments and credit notes with their numbers, the refunds it
gave, its quotes with their answers, its subscriptions, its projects with
their tasks and milestones, the time worked, and the custom fields its
records hold, as they stand. BillCycle reads the whole file and checks it
before anything is written, does a dry run that works the whole import
out and writes nothing, and then imports it, in one transaction. Until
something new is added, the import can be undone.

Export everything on another BillCycle holds one, named
`billcycle-import.zip`. For any other system, a converter written for it
makes one: this document says what each record holds and how BillCycle
reads it. A sample, with invented records, is offered under Settings ›
Import & export as "Download a sample file", and its members are in the
source, in
[`services/imports/sample/`](https://github.com/billcycle/billcycle/tree/master/services/imports/sample).

An import file goes only into an empty BillCycle: one that holds no
customers, products, documents, payments, subscriptions or projects yet.
Settings, staff, taxes and custom fields set by hand before it are fine,
though no field the file brings may share a name with one of them
([custom_fields.jsonl](#custom_fieldsjsonl)).

## The file

The file is a ZIP holding `manifest.json` and one file of JSON lines for
each kind of record:

| Member | Holds |
|---|---|
| `manifest.json` | what the file is, who wrote it and when, and what its records come to |
| `customers.jsonl` | customers, with their people and notes |
| `products.jsonl` | products and services |
| `tax_rates.jsonl` | the tax rates documents' taxes name |
| `custom_fields.jsonl` | custom fields, which records hold values in |
| `invoices.jsonl` | invoices, with their lines and taxes |
| `payments.jsonl` | payments, with what each paid |
| `credit_notes.jsonl` | credit notes, with their taxes and where they were applied |
| `refunds.jsonl` | refunds of payments, with what each came off |
| `quotes.jsonl` | quotes, with their lines, taxes and answers |
| `subscriptions.jsonl` | subscriptions, with their lines |
| `projects.jsonl` | projects, with their tasks and milestones |
| `time_entries.jsonl` | time worked, with the lines of invoices that billed it |

A kind with no records may be left out. The file holds nothing else: a
member BillCycle does not read, a folder included, is a problem, as is a
member given twice. It comes to 512 MB at most unpacked. The page uploads
it whole, so there it is 64 MB at most packed; the import command takes a
larger one ([Importing on the server](#importing-on-the-server)).

Each line of a `.jsonl` member is one record: a JSON object, in UTF-8,
with no byte order mark, of 1 MB at most. A blank line is passed over.

## Values

Every field is one of these types. Each field's row below says which.

| Type | Written as |
|---|---|
| `id` | text of 1 to 64 characters, unique among the records of its kind |
| `ref(kind)` | the id of a record of that kind in the same file |
| `text N` | text of at most N bytes in UTF-8, which is N characters of plain English |
| `chars N` | text of at most N characters, however many bytes each takes in UTF-8, as BillCycle counts what it keeps there |
| `email` | an email address, of 254 characters at most |
| `list of email` | a list of them: `["office@example.com"]` |
| `list of text` | a list of text: `["Backups", "Phones"]` |
| `list of path` | a list of paths, each as an address has it after its host, starting with `/`, with its query if it has one: `["/billing/invoices/view/7f3a9c2e41b8"]`. Each is 2,000 characters at most, every `%` in it starts an escape of two hexadecimal digits, and a list holds five at most |
| `list of hash` | a list of earlier links' hashes, as BillCycle keeps them: each the SHA-256 of a path as [Earlier links](#earlier-links) compares it, written as 64 lowercase hexadecimal digits. A list holds five at most |
| `int` | a whole number, without quotes: `30` |
| `bool` | `true` or `false` |
| `day` | a day as `2026-12-04`, in the business's time zone |
| `instant` | a moment in RFC 3339, with its offset: `"2026-12-04T10:15:00-05:00"` |
| `money` | an amount as a decimal string in the currency's units: `"1234.50"`, with no more places than the currency has (two, or none for the yen), and below zero (`"-10.00"`) only where the field says so |
| `qty` | a quantity as a decimal string, with 3 places at most: `"1.5"` |
| `pct` | a percentage from 0 to 100 as a decimal string, with 3 places at most: `"6.25"` |
| `user` | a member of staff, by their username |
| `one of` | one of the words its row lists |
| `object` | a JSON object, whose fields have a table of their own |
| `list` | a list of JSON objects, whose fields have a table of their own |
| `fields` | a JSON object of what a record holds in custom fields, by each field's id, as [custom_fields.jsonl](#custom_fieldsjsonl) says |

Reading is strict:

- A field this BillCycle does not read, a value of another type, and a
  required field left out are each a problem, naming the file, the line
  and the field. A field within a list is named by its place, counting
  from 1: `lines[2].amount`.
- `null` is the field left out.
- Money is never a JSON number, so that nothing between the two systems
  rounds it.

A **user** is matched to Team without regard to case. A username that is
not on Team becomes the Admin who imports the file, and the dry run names
each such username. What keeps only a name, as "sent by" does, takes that
person's name.

## manifest.json

The manifest is one JSON object, which may span several lines.

```json
{
  "format": "billcycle-import",
  "version": 1,
  "written_by": "The converter for our old system, 2.3",
  "written_at": "2026-12-04T10:15:00-05:00",
  "counts": {"customers": 40, "products": 12, "tax_rates": 2, "invoices": 435, "payments": 410},
  "totals": {
    "invoices": {"USD": {"total": "512300.00", "outstanding": "15866.30", "open": 22}},
    "payments": {"USD": {"amount": "496433.70", "unapplied": "0.00"}}
  }
}
```

<!-- importfile: Manifest -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `format` | text 64 | yes | `billcycle-import`, and nothing else |
| `version` | int | yes | the file's version. This BillCycle reads version 1; one newer is refused, until BillCycle is updated |
| `written_by` | text 255 | yes | what wrote the file, as the import's first step shows it: "Written by {written_by} on {day}" |
| `written_at` | instant | yes | when it was written |
| `counts` | object | yes | how many records each kind's member holds, by the kind's name: `customers`, `products`, `tax_rates`, `custom_fields`, `invoices`, `payments`, `credit_notes`, `refunds`, `quotes`, `subscriptions`, `projects` and `time_entries`. Each must equal the lines its member holds, and every kind the file holds must be counted |
| `totals` | object | yes | what the records come to, below. `{}` when the file holds no invoices, payments, credit notes, refunds, quotes or subscriptions |

### totals

Once the import has written the records, BillCycle adds them up its own
way, in the import's transaction, and each total must equal the file's. A
total that differs is a problem, and nothing is written. Each kind is
given by currency, by its ISO code. A currency left out is taken as
nothing at all in it. Time is in no currency: its total is its minutes,
and left out, it is none.

<!-- importfile: Totals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `invoices` | object | no | the invoices' totals, by currency |
| `payments` | object | no | the payments' totals, by currency |
| `credit_notes` | object | no | the credit notes' totals, by currency |
| `refunds` | object | no | the refunds' totals, by currency |
| `quotes` | object | no | the quotes' totals, by currency |
| `subscriptions` | object | no | the subscriptions' totals, by currency |
| `time_entries` | object | no | the time entries' total, below |

<!-- importfile: InvoiceTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `total` | money | yes | the totals of the invoices sent and not void: due and paid |
| `outstanding` | money | yes | what is still owed on the invoices due |
| `open` | int | yes | how many invoices are due |

<!-- importfile: PaymentTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `amount` | money | yes | the payments' amounts |
| `unapplied` | money | yes | what of them went to no invoice: the customers' account credit, and the money to give back to them |

<!-- importfile: CreditNoteTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `total` | money | yes | the totals of the credit notes not void |
| `unused` | money | yes | what of them their customers still hold |

<!-- importfile: RefundTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `amount` | money | yes | what the refunds gave back, of payments' own money, as their `amount`s say, the card fee given back with it left out, and of credit notes' credit, but for the money of lost disputes that came back |

<!-- importfile: QuoteTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `total` | money | yes | the totals of the quotes sent: pending, approved and declined |

<!-- importfile: SubscriptionTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `amount` | money | yes | what a run of each subscription bills before tax, added up, whatever its status: the import may end one, or resume one, below |

<!-- importfile: TimeTotals -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `minutes` | int | yes | the minutes of every entry, added up |

## customers.jsonl

<!-- importfile: Customer -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `name` | text 255 | yes | unique among the file's customers, compared without regard to case or accents |
| `contact` | object | yes | the person the customer's documents are addressed to, below. They become the first of its people, an owner |
| `people` | list | no | more of the customer's people, below |
| `send_to` | list of email | no | where the customer's invoices and reminders go, 20 at most; the contact's email alone if left out |
| `phone` | text 64 | no | |
| `tax_id` | text 64 | no | their tax number, as their documents print it |
| `address` | object | no | where they are, below |
| `terms_days` | int | yes | how many days they have to pay, from 0 (due on receipt) to 365 |
| `currency` | text 3 | yes | what they are billed in, by its ISO code: the currency Settings › General bills every customer in, or, where customers choose theirs, one of those it offers. The import never changes those settings |
| `language` | text 16 | no | what they are written to in, by its tag: `en`, `de`, `es`, `fr`, `it`, `nl`, `pl`, `pt-BR`, `ko`, `ja` or `zh-CN`. A customer without one, or in a language BillCycle has no words in, which the dry run says, gets the language for new customers, set under Settings › General |
| `since` | day | no | the day they became a customer; the day of the import if left out |
| `tax_exempt` | bool | no | they pay no tax on documents made from now on. The documents in the file keep the taxes they hold |
| `exemption_number` | text 64 | no | an exempt customer's certificate number |
| `exemption_expires` | day | no | the last day an exempt customer's certificate holds. A copy of the certificate does not come across |
| `reminders_off` | bool | no | none of their invoices is reminded |
| `late_fees_off` | bool | no | none of their invoices takes a late fee |
| `fees_off` | bool | no | their payments online take no processing fee |
| `archived_at` | instant | no | when they were archived; left out for a customer who is not |
| `created_at` | instant | no | when they were added; the moment of the import if left out |
| `added_by` | user | no | who added them; the importing Admin if left out |
| `notes` | list | no | what staff wrote down about them, below |
| `fields` | fields | no | what they hold in custom fields on customers |

No two customers share a name, or a contact's email; the problem names
both records.

### contact

<!-- importfile: Contact -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `name` | text 255 | yes | their name |
| `email` | email | yes | their address, which sign-in links and notices go to |
| `title` | text 255 | no | what they do there: "Office manager" |
| `had_login` | bool | no | they could sign in to the system the file comes from. Their password never comes across: the import can invite them to BillCycle's portal as it ends ([People who had a login](#people-who-had-a-login)) |
| `receipts_off` | bool | no | they are sent no receipts |
| `quotes_off` | bool | no | they are sent no quotes |
| `reminders_off` | bool | no | they are sent no reminders |

### people

Each of the customer's other people: as the contact, with their role.
One address under several customers is one person, who signs in once for
all of them; a person named otherwise under another customer keeps the
name they were first given, which the dry run says. A person is one of a
customer's people once, the contact included.

<!-- importfile: Person -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `name` | text 255 | yes | their name |
| `email` | email | yes | their address |
| `title` | text 255 | no | what they do there |
| `had_login` | bool | no | as the contact's |
| `receipts_off` | bool | no | they are sent no receipts |
| `quotes_off` | bool | no | they are sent no quotes |
| `reminders_off` | bool | no | they are sent no reminders |
| `role` | one of | yes | `owner`: everything a customer can do in the portal; `pays`: sees and pays invoices, and sees payments and receipts; `quotes`: sees invoices and quotes, and answers quotes; `email`: gets copies by email, and does not sign in |

### address

Each part is as the customer's form keeps it. A US state may be given by
its name or its postal code, and is kept by its code.

<!-- importfile: Address -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `line1` | text 255 | no | the street |
| `line2` | text 255 | no | the suite, floor or building |
| `city` | text 128 | no | |
| `region` | text 64 | no | the state or province |
| `postcode` | text 32 | no | |
| `country` | text 2 | no | the country by its ISO 3166 code: `US` |

### notes

<!-- importfile: Note -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `body` | text 4000 | yes | what was written |
| `pinned` | bool | no | it is kept at the top of the customer's notes |
| `author` | user | no | who wrote it; the importing Admin if left out |
| `written_at` | instant | yes | when |

## products.jsonl

<!-- importfile: Product -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `name` | text 255 | yes | unique among the file's products, compared as customers' names are |
| `sku` | text 64 | no | unique among the file's products where given |
| `kind` | one of | yes | `product`, `service`, `time` or `recurring` |
| `unit` | text 64 | no | what its price is for: "hour", "seat / month" |
| `price` | money | yes | its price, from 0 |
| `currency` | text 3 | yes | its currency, as a customer's is allowed |
| `taxable` | bool | yes | lines billing it are taxed, where the customer's taxes say so |
| `description` | text 2000 | no | |
| `archived_at` | instant | no | when it was archived |
| `created_at` | instant | no | when it was added; the moment of the import if left out |

## tax_rates.jsonl

A tax rate writes nothing of its own. Each tax a document holds names one,
and keeps its name and rate, as BillCycle's own named rates are kept.
Settings › Taxes is set by hand, and says how documents made from now on
are taxed.

<!-- importfile: TaxRate -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `name` | text 255 | yes | the tax as documents name it: "Vermont sales tax" |
| `rate` | pct | yes | its rate |

## custom_fields.jsonl

A custom field is something records of one kind hold that BillCycle has
no place for of its own, as a purchase order number on invoices.
Settings › Custom fields lists it, the records' forms ask for it, and it
shows on their documents, in the portal and in emails as its row says.
Each is written by an email template as its variable, which its name
makes: `PO number` on invoices is `{{invoice.po_number}}`.

Fields set by hand before the import stay as they are, and those the
file brings are listed after them. A field the file brings is a problem
when another on the same records is called the same, as customers' names
are compared, or makes the same variable: one set by hand, or another in
the file. Undoing the import takes away the fields it brought, with what
records hold in them, and leaves those set by hand; it is no longer
possible once an email template writes one of the fields it brought.

Sent invoices and quotes keep their own fields, and their customer's that
a customer is shown, as they stood when the import wrote them, as a
document BillCycle sends does.

<!-- importfile: CustomField -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | what records' `fields` name it by |
| `record` | one of | yes | the records it is on: `customer`, `invoice`, `quote` or `payment` |
| `name` | chars 100 | yes | what it is called, which makes its variable |
| `kind` | one of | yes | what it holds, as below: `text`, `number`, `date`, `yes_no`, `one_of` or `several_of` |
| `choices` | list of text | no | what `one_of` and `several_of` offer, in their order: 1 to 100, each of 100 characters at most, and none twice. Given on those alone |
| `on_pdf` | bool | no | it is printed on the records' documents |
| `in_portal` | bool | no | the portal shows it |
| `in_emails` | bool | no | an email template may write it |
| `customer_edits` | bool | no | the customer may change it in the portal: on a field on customers that the portal shows alone |
| `required` | bool | no | staff fill it in whenever they save one of the records. What the file's records hold is taken as it is |
| `required_when` | ref(custom_fields) | no | the `yes_no` field on customers, other than itself, whose yes alone makes it required: on a record whose customer holds yes there. Given with `required` alone |
| `added_by` | user | no | who added it; the importing Admin if left out |

A record's `fields` hold what it holds in custom fields, each by the
field's id, as the field's kind takes it. Each names a field on its own
kind of record. A field left out, or `null`, holds nothing, and a
`yes_no` left out is no.

| Kind | Written as |
|---|---|
| `text` | text of 500 characters at most, kept on one line |
| `number` | a number as a decimal string, with 8 places at most: `"12"`, `"-3.5"` |
| `date` | a day: `"2026-12-04"` |
| `yes_no` | `true` or `false` |
| `one_of` | one of its choices, as text |
| `several_of` | a list of its choices: `["Backups", "Phones"]` |

A customer's, for example:

```json
"fields": {"cf-po-required": true, "cf-account-manager": "Sam Ortiz", "cf-services": ["Backups", "Phones"]}
```

## invoices.jsonl

Lines, taxes and late fees are taken as written, and never worked out
again. They must add up exactly:

- the lines add up to `subtotal`, or, where the prices included the tax,
  to `total` less the late fees standing on it;
- the taxes add up to `tax`;
- `subtotal`, `tax` and the late fees standing on it add up to `total`.

An item whose amount is not its quantity times its price, rounded, is
kept as written, and the dry run says so.

What an invoice has been paid is what the allocations of payments and of
credit notes brought it, less what refunds took off it. Each status must
agree with it:

| Status | Must have |
|---|---|
| `draft` | no number and no `sent_at`, and nothing paid |
| `due` | a number and `sent_at`, and paid less than its total |
| `paid` | a number and `sent_at`, and paid its total |
| `void` | a number, `sent_at`, `voided_at` and `void_reason`, and nothing paid |

Whether an invoice is overdue BillCycle works out itself. An invoice
sent keeps the business as Settings › General has it at the import, and
the customer as imported, as one BillCycle sends does. It takes no late
fee but those it comes with and those its rule adds once it is here, and
no reminder is sent for a reminder's day before the import.

An invoice sent comes with the late fees added to it (`late_fees`), those
staff removed since among them, as BillCycle keeps them: its page, its
PDF, the customer's statement and the reports show each on the day it
was added. Those standing, 12 at most, are part of its `total`, as they
are of what it owes, and of none of its other sums; a fee removed is
part of none. A draft has none.

An invoice sent under a late fee's rule comes with it (`late_fee_rule`),
as its terms stated it. The customer's statement says the rule beside
each fee it added, and while the invoice stays unpaid it takes the next
by that rule, whatever Settings › Late fees says of the rule since, as
long as the settings add late fees and neither the invoice nor its
customer is left out of them: the portal and the statement tell the
customer when, and what it will be. An invoice sent under none takes
none.

An invoice a subscription's run made names the subscription and the day
of the run (`run_on`), and the subscription's page lists it among its
runs. The run is its customer's, on a day from the subscription's
`starts_on`, before its `next_run_on`, or, once it has none, no later
than the day it ended or its cancellation ran to. A run makes one
invoice, which the subscription's `runs` counts; a scheduled one has
made none. Which runs the file brings is its own to say.

An invoice a quote's approval made names the quote, and the quote's
page lists it: one approved, for the same customer, that bills
something once. The invoice bills all of that, and a quote makes one,
whether on its approval, later, or with a subscription's run, which
names both; none while a subscription still bills that part with its
next run, as a line billed `once`. An approved quote that bills
something once with an invoice, or later, and that no invoice names,
offers staff to invoice it on its page: the dry run names each.

An invoice that bills a project's work names the project, and the
project's page lists it: one of the invoice's own customer, as an
internal project bills nobody. An invoice bills one project's work, as a
draft BillCycle adds it to does.

<!-- importfile: Invoice -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | yes | who it bills |
| `status` | one of | yes | `draft`, `due`, `paid` or `void`, as above |
| `number` | text 64 | no | its number, kept as written, and unique among the file's invoices; none on a draft |
| `title` | text 255 | no | |
| `issued_on` | day | yes | |
| `due_on` | day | yes | on or after `issued_on` |
| `terms_days` | int | yes | from 0 to 365 |
| `currency` | text 3 | yes | its customer's currency |
| `send_to` | list of email | no | where it goes, 20 at most; where its customer's invoices go if left out |
| `note` | text 1000 | no | printed on it |
| `terms_text` | text 1000 | no | its terms, printed on it |
| `lines` | list | yes | from 1 to 213, below: 200 of its own, as its editor allows, and room for one for the deposit it takes off, as BillCycle's export of everything writes it, and for one for each of 12 late fees, as it wrote them before files had `late_fees` |
| `taxes` | list | no | below, in the order they apply |
| `subtotal` | money | yes | |
| `tax` | money | yes | |
| `total` | money | yes | from 0: what it comes to, the late fees standing on it among it |
| `sent_at` | instant | no | when it was sent: given on every invoice but a draft |
| `sent_by` | user | no | who sent it |
| `voided_at` | instant | no | when it was voided: given on a void invoice alone |
| `voided_by` | user | no | who voided it |
| `void_reason` | text 1000 | no | why: given on a void invoice alone |
| `reminders_off` | bool | no | it is never reminded |
| `late_fees_off` | bool | no | it never takes a late fee |
| `ways_off` | list of text | no | the ways to pay turned off for it, some of `card`, `paypal`, `bank_account` and `by_hand` (a check or a bank transfer); every other way Settings › Payments offers pays it |
| `parts_off` | bool | no | it is paid online all at once, though Settings › Payments lets customers pay a part |
| `created_by` | user | no | who made it; the importing Admin if left out |
| `created_at` | instant | no | when it was made; the moment of the import if left out |
| `subscription` | ref(subscriptions) | no | the subscription whose run made it, as above; given with `run_on` |
| `run_on` | day | no | the day of that run; given with `subscription` |
| `quote` | ref(quotes) | no | the quote whose approval made it, as above |
| `project` | ref(projects) | no | the project whose work it bills, as above |
| `earlier_links` | list of path | no | the paths the system the file comes from emailed it at, which go on opening it ([Earlier links](#earlier-links)); none on a draft |
| `earlier_link_hashes` | list of hash | no | earlier links by their hashes alone, as BillCycle keeps them and its export of everything gives them, which go on opening it as the paths would ([Earlier links](#earlier-links)); none on a draft |
| `late_fee_rule` | object | no | the late fee's rule it was sent under, below; none on a draft |
| `late_fees` | list | no | the late fees added to it, below, the first added first; none on a draft |
| `fields` | fields | no | what it holds in custom fields on invoices. A sent invoice keeps them, and its customer's, as one BillCycle sends does |

### lines

<!-- importfile: Line -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `kind` | one of | yes | `item`, or `discount`: an amount, or a share, off the lines above it |
| `product` | ref(products) | no | the product an item bills |
| `description` | text 255 | no | what the line is for: given on every item |
| `details` | text 2000 | no | printed under it |
| `quantity` | qty | no | an item's quantity, above 0 and a million at most: given on every item alone |
| `unit_price` | money | no | an item's price, from 0: given on every item alone |
| `taxable` | bool | yes | the line is taxed |
| `discount_percent` | pct | no | a discount's share of the lines above it, above 0 |
| `discount_amount` | money | no | a discount's amount, above 0. A discount gives one of `discount_percent` and `discount_amount` |
| `amount` | money | yes | what the line comes to: from 0 on an item, and 0 or below on a discount |

### taxes

<!-- importfile: Tax -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `tax_rate` | ref(tax_rates) | yes | the rate, whose name and rate the tax keeps |
| `base` | money | yes | what it is on, from 0 |
| `amount` | money | yes | what it comes to, from 0 |

### late_fee_rule

The rule is as Settings › Late fees had it when the invoice was sent, and
as the settings allow one: a percent of what the invoice owes, never less
than the smallest fee, or the smallest fee alone; the first fee so many
days after the due date, and the next so many days after the last.

<!-- importfile: LateFeeRule -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `rate` | pct | no | the percent of what the invoice owes, less the late fees standing on it, from 0 to 25, to two places at most |
| `smallest` | money | no | the smallest fee, from 0 to 100,000 of the currency's smallest unit, 1000.00 US dollars. `rate` or `smallest` is above 0 |
| `after` | int | yes | the days after the due date the first fee is added, from 1 to 365 |
| `every` | int | yes | the days after the last fee, removed or not, the next is added, from 1 to 365 |
| `most` | int | yes | the most fees standing on the invoice, from 1 to 12: it comes with no more standing than this |

### late_fees

Each late fee was added once the invoice was overdue, by the rule it was
sent under, and is numbered by its place among the invoice's, from 1,
those removed counted, as the next fee is numbered after them. A fee
staff removed is kept, with when and by whom, and adds nothing to the
invoice from then on. No more than 12 stand on an invoice.

<!-- importfile: LateFee -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `number` | int | yes | its place among the invoice's late fees, from 1, those removed counted: the first is 1, and each after it one more |
| `added_on` | day | yes | the day it was added, which the invoice and the customer's statement print beside it |
| `added_at` | instant | no | when it was added; the start of `added_on` if left out, never before the invoice was sent |
| `base` | money | no | what `rate` was a percent of, from 0: what the invoice owed that day, less the late fees standing then |
| `rate` | pct | no | the percent of `base` it was worked out by, as the rule said it |
| `smallest` | money | no | the smallest fee it was worked out by, from 0, as the rule said it |
| `amount` | money | yes | the fee before the tax on it, above 0: where prices include the tax, the fee less that tax |
| `tax` | money | no | the tax on it, from 0: what its `taxes` come to |
| `taxes` | list | no | the rates it was taxed at, below |
| `total` | money | yes | what it added to the invoice: `amount` and `tax` together |
| `removed_at` | instant | no | when staff removed it, after which it adds nothing to the invoice |
| `removed_by` | user | no | who removed it: given with `removed_at` alone |

Each of a late fee's `taxes`:

<!-- importfile: LateFeeTax -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `tax_rate` | ref(tax_rates) | yes | the rate, whose name and rate the fee's tax keeps |
| `amount` | money | yes | what it came to, from 0 |

## payments.jsonl

A payment by card, bank account or PayPal comes across as one made that
way, with no record of it at the payment provider: a refund of it is made
by hand, as the dry run says. One by card or with PayPal brings the
processing fee its customer paid on top of its amount, which went to no
invoice, with the terms it was worked out by, as its receipt names it.
Its status says how much of it went back, as its refunds in
`refunds.jsonl` do: `succeeded` when none of it did, `part_refunded` when
some, and `refunded` when all of it did, its fee too. What the provider
kept of it as its own fee, and for its disputes, comes across with it,
each in the currency the provider kept it in, which can be other than
the payment's: a cost, shown on the payment's page, which takes nothing
off the payment or its invoices. As it came through no payment provider
of this BillCycle, Payments' figures and the reports, which add fees up
by provider, leave its fees out.

<!-- importfile: Payment -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | yes | who paid |
| `number` | text 64 | no | its number, kept as written, and unique among the file's payments. A payment without one is numbered by the import, in the order the payments came in, as Settings › Invoices & quotes writes a payment's number, in the year it came in |
| `method` | one of | yes | `check`, `transfer`, `cash`, `other`, `card`, `bank_account` or `paypal` |
| `reference` | text 200 | no | the check's number, or the transfer's reference |
| `amount` | money | yes | above 0 |
| `currency` | text 3 | yes | its customer's currency |
| `received_on` | day | yes | the day it came in: for a bank payment that cleared, the day it cleared |
| `status` | one of | yes | `succeeded`, `part_refunded` or `refunded`, as its refunds say |
| `recorded_by` | user | no | who recorded it; the importing Admin if left out |
| `created_at` | instant | no | when it was recorded; the moment of the import if left out |
| `allocations` | list | no | what it paid, below |
| `started_on` | day | no | the day a `bank_account` payment that cleared started, on or before `received_on`, as its page and its receipt say both days; left out, it came in as it started |
| `cleared_at` | instant | no | when it cleared, with `started_on`; the start of `received_on` if left out, never before `created_at` |
| `give_back` | money | no | what of the money that went to no invoice staff marked to give back to the customer as they recorded it, rather than keep as their account credit, less what its refunds gave back of it since, which take it first: at most what is left of that money. It is no credit, and Payments' Refunds lists it until a refund takes it. Given, even as 0.00 once all of it went back, the payment's receipt says that money is to be given back; left out, all of it is account credit |
| `fee` | money | no | the processing fee the customer paid on top of `amount`, from 0, on a payment by `card` or `paypal` alone: no invoice's, and no account credit |
| `fee_rate` | pct | no | the percent `fee` was worked out by, as Settings › Payments set it when it was paid. Given with a `fee` above 0 alone, which gives `fee_rate` or `fee_fixed` above 0 |
| `fee_fixed` | money | no | the fixed part `fee` was worked out by, from 0. Given with a `fee` above 0 alone |
| `provider_fee` | money | no | what the payment provider kept of the payment as its own fee, from 0, in `provider_fee_currency`. Given with `provider_fee_currency` alone |
| `provider_fee_currency` | text 3 | no | the currency `provider_fee` is in, its ISO 4217 code: the provider's balance's, which can be other than the payment's |
| `dispute_fee` | money | no | what the payment provider kept for the payment's disputes, from 0, in `dispute_fee_currency`: what is left of their fees once any given back on a dispute won. Given with `dispute_fee_currency` alone |
| `dispute_fee_currency` | text 3 | no | the currency `dispute_fee` is in, its ISO 4217 code: the provider's balance's, which can be other than the payment's |
| `fields` | fields | no | what it holds in custom fields on payments |

### allocations

What of a payment went to each invoice. Together they come to the
payment's amount at most, and to an invoice's total at most. Each names
an invoice of the payment's customer, which is not a draft, nor void
unless refunds took all of it back. What is left of the payment is its
customer's account credit, which pays their next invoices, but for what
`give_back` says is to go back to them.

<!-- importfile: Allocation -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `invoice` | ref(invoices) | yes | the invoice it paid |
| `amount` | money | yes | above 0 |
| `from_credit` | bool | no | it was the payment's account credit, applied to the invoice later |
| `applied_on` | day | no | the day credit was applied, on or after `received_on`: given with `from_credit` alone |
| `applied_by` | user | no | who applied it |

An invoice is paid on the day the last of its money came in: the latest
`received_on`, or `applied_on` for credit, among the allocations of
payments and of credit notes that paid it.

## credit_notes.jsonl

A credit note is credit given to a customer against what they were
billed. Its amount, taxes and total are taken as written: the taxes add
up to `tax`, and `amount` and `tax` to `total`. The credit is its
customer's until it is used: applied to their invoices, as its
allocations say. What is left of it they still hold, and their next
invoice takes it as BillCycle sends it, as it takes the credit of a
credit note issued in BillCycle. What is left of it can also go back to
the customer as money: a refund in `refunds.jsonl` that names it. Each
status must agree with what is left:

| Status | Must have |
|---|---|
| `open` | some of its total left |
| `applied` | none of it left, and allocations: the last of it was applied |
| `refunded` | none of it left, and refunds: the last of it went back |
| `void` | `voided_on`, and some of it left when it was voided, which voiding took back; what was used before stays used |

A credit note keeps nothing frozen, and is drawn as it is, as one issued
in BillCycle is. No email carried it from BillCycle: staff email it from
its page.

A credit note for part of an invoice, applied to that invoice, names the
invoice twice: as the one it is for, and in its allocation. Here 100.00
of a 450.00 invoice, which is then due with 350.00 owed:

```json
{"id": "cn-0002", "customer": "cus-0003", "invoice": "inv-0016", "number": "CN-2026-0002", "status": "applied",
 "reason": "The cabling took one visit, not the two quoted.", "issued_on": "2026-12-03", "currency": "USD",
 "amount": "100.00", "tax": "0.00", "total": "100.00",
 "allocations": [{"invoice": "inv-0016", "amount": "100.00", "applied_on": "2026-12-03"}]}
```

<!-- importfile: CreditNote -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | yes | who it credits |
| `invoice` | ref(invoices) | no | the invoice it was issued for: one of its customer's, and not a draft. It comes to that invoice's total at most |
| `number` | text 64 | yes | its number, kept as written, and unique among the file's credit notes |
| `status` | one of | yes | `open`, `applied`, `refunded` or `void`, as above |
| `reason` | chars 1000 | yes | why the credit was given, as the customer reads it on the credit note |
| `issued_on` | day | yes | the day it is dated |
| `currency` | text 3 | yes | its customer's currency |
| `amount` | money | yes | the credit before tax, above 0 |
| `taxable` | bool | no | the customer's sales tax on the amount was credited too |
| `taxes` | list | no | the taxes credited, as an invoice's: given on a taxable credit note alone |
| `tax` | money | yes | from 0 |
| `total` | money | yes | `amount` and `tax`: the credit given |
| `issued_by` | user | no | who issued it; the importing Admin if left out |
| `issued_at` | instant | no | when it was issued; the moment of the import if left out |
| `allocations` | list | no | where its credit went, below |
| `voided_on` | day | no | the day it was voided, on or after `issued_on`: given on a void credit note alone |
| `voided_by` | user | no | who voided it; the importing Admin if left out |

### allocations

What of a credit note's credit went to each invoice. Together, with
what of it went back, they come to its total at most. Each names an
invoice of its customer's, which is neither a draft nor void, and with
what else paid that invoice comes to its total at most.

<!-- importfile: CreditNoteAllocation -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `invoice` | ref(invoices) | yes | the invoice it paid |
| `amount` | money | yes | above 0 |
| `applied_on` | day | yes | the day it was applied, on or after `issued_on`, and on or before `voided_on` |
| `applied_by` | user | no | who applied it |

## refunds.jsonl

A refund is money given back from a payment, as it was given. What it
gave back of the payment's own money came off the invoices the payment
paid, as its allocations say, each of which is owed that much again, and
the rest off the account credit the payment left. A refund that names a
credit note gave back that credit note's credit through the payment: it
comes off no invoice, and the credit note holds that much less.

Together, a payment's refunds come to its amount at most, and what they
gave back of the card fee it carried on top, which came off nothing, to
that fee at most: a refund of the fee alone has an `amount` of 0.00.
What comes off an invoice comes to what the payment paid it at most, and
what comes off its credit to what it left. What comes off invoices and
what credit notes' credit took come, together, to what the payment paid
invoices at most, as BillCycle gives a credit note's credit back only
through money that paid an invoice.

Money given back for a credit note names the credit note, and goes back
through a payment of its customer's, as the payment that paid the
credited invoice. Here the 120.00 of a credit note for an invoice that a
payment of 1800.00 paid, which is then `part_refunded`, while the credit
note is `refunded`:

```json
{"id": "ref-0001", "payment": "pay-0002", "amount": "120.00", "reason": "credit_note",
 "credit_note": "cn-0001", "refunded_on": "2026-02-06"}
```

A dispute lost and then decided for the business after all, by a late
win or a dispute withdrawn late, gave its money back: the refund its loss
made is kept, as a statement shows the money going on the day it went
and coming back on the day it came back, and says that day as
`reversed_on`. It comes off no invoice and gives nothing back of the
payment: the payment's status, what can still go back of it and the
refunds' totals count it for nothing. Here a payment of 950.00 whose
dispute took all of it, won back late, which is `succeeded`:

```json
{"id": "ref-0002", "payment": "pay-0003", "amount": "950.00", "reason": "dispute_lost",
 "refunded_on": "2026-03-02", "reversed_on": "2026-04-20"}
```

<!-- importfile: Refund -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `payment` | ref(payments) | yes | the payment it gave back from, or through |
| `amount` | money | yes | what it gave back of the payment's own money, above 0; 0 on a refund of the card fee alone |
| `fee` | money | no | what it gave back besides of the card fee the payment carried on top, from 0: none on a credit note's refund |
| `reason` | one of | yes | why: `billed_by_mistake`, `not_delivered`, `customer_asked` or `other`; `dispute_lost` for money a payment's dispute took back, the card holder's bank having decided for them; `credit_note` for a credit note's credit, and for that alone; and `at_provider` for one made in the payment provider's own dashboard, as BillCycle records those |
| `note` | text 1000 | no | what was written with it: given with `other`. A credit note's refund takes the credit note's reason if left out |
| `refunded_on` | day | yes | the day it was given back: on or after the payment's `received_on`, and for a credit note's refund on or after its `issued_on` and on or before its `voided_on` |
| `refunded_by` | user | no | who gave it; the importing Admin if left out |
| `created_at` | instant | no | when it was recorded; the moment of the import if left out |
| `credit_note` | ref(credit_notes) | no | the credit note whose credit it gave back: one of the payment's customer's |
| `allocations` | list | no | what came off each invoice the payment paid, below: none on a credit note's refund, nor on a lost dispute's money that came back |
| `reversed_on` | day | no | the day a lost dispute's money came back: for `dispute_lost` alone, on or after `refunded_on` |
| `reversed_at` | instant | no | when its coming back was recorded, with `reversed_on`; the moment of the import if left out |

### allocations

What of a refund came off each invoice its payment paid, which is owed
that much again: what the payment paid it at most, less what its earlier
refunds took off it.

<!-- importfile: RefundAllocation -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `invoice` | ref(invoices) | yes | an invoice the payment paid |
| `amount` | money | yes | above 0 |

## quotes.jsonl

A quote's lines and taxes are taken as written, as an invoice's are. The
lines billed once add up to `subtotal`, or to `total` where the prices
included the tax, and the taxes to `tax`; those billed every month add up
to `monthly_total`, before tax, as each invoice that bills them is taxed
on its own day. Each status must agree with what the quote says:

| Status | Must have |
|---|---|
| `draft` | no `sent_at` and no `decision`: it was never offered |
| `pending` | `sent_at`, and no `decision`: it waits on its customer |
| `approved` | `sent_at` and an approving `decision` |
| `declined` | `sent_at` and a declining `decision` |

Whether a pending quote has run out BillCycle works out itself, from
`valid_until`. A quote sent keeps the business as Settings › General has
it at the import, and the customer as imported, as one BillCycle sends
does. BillCycle has made no link to it but the one its earlier links
lead to ([Earlier links](#earlier-links)): staff remind the customer of
a pending one, which sends one. A quote that asked for a deposit comes
across without one.

What an approved quote billed every month started a subscription of its
own, or was added to one the customer had: the subscription names the
quote, as the one whose approval started it or added its lines
([subscriptions.jsonl](#subscriptionsjsonl)), and the quote's page links
to it. What it billed once was invoiced: the invoice names the quote
([invoices.jsonl](#invoicesjsonl)), and the quote's page lists it. A pending quote that adds what it bills every month to one of the
customer's subscriptions comes without naming it: approving it starts
one of its own, unless staff choose the subscription in its editor
first.

A pending quote is reminded of a week before `valid_until`. One whose
reminder's day is the day of the import or before it is taken as
reminded already, as the system it came from had that day to remind its
customer: the morning after the import sends nothing for it. The dry run
counts them. One whose day comes later is reminded on that day.

<!-- importfile: Quote -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | yes | who it is offered to |
| `number` | text 64 | yes | its number, kept as written, and unique among the file's quotes: a draft has one too |
| `status` | one of | yes | `draft`, `pending`, `approved` or `declined`, as above |
| `title` | text 255 | no | |
| `note` | text 1000 | no | printed on it |
| `issued_on` | day | yes | the day it is dated |
| `valid_until` | day | yes | its last day, on or after `issued_on` |
| `currency` | text 3 | yes | its customer's currency |
| `send_to` | list of email | no | where it went, 20 at most; where a new quote to its customer goes if left out |
| `prepared_by` | user | no | who it is from, as it prints them; the importing Admin if left out |
| `lines` | list | yes | from 1 to 200, below |
| `taxes` | list | no | the taxes on the lines billed once, as an invoice's, in the order they apply |
| `subtotal` | money | yes | the lines billed once |
| `tax` | money | yes | |
| `total` | money | yes | from 0 |
| `monthly_total` | money | yes | the lines billed every month, before tax, from 0 |
| `one_time_as` | one of | no | what approving it does with what it bills once: `invoice`, an invoice for all of it; `later`, nothing yet, staff invoicing it when they choose; `subscription`, billed with the first invoice of the subscription its monthly lines start. `invoice` if left out |
| `monthly_as` | one of | no | what approving it does with what it bills every month: `own`, a subscription of its own; `add`, added to one of the customer's. `own` if left out |
| `sent_at` | instant | no | when it was last sent: given on every quote but a draft |
| `sent_by` | user | no | who sent it |
| `viewed_at` | instant | no | when its customer first opened it after it was last sent |
| `decision` | object | no | its answer: given on an approved or declined quote alone, below |
| `created_by` | user | no | who wrote it; the importing Admin if left out |
| `created_at` | instant | no | when it was written; the moment of the import if left out |
| `earlier_links` | list of path | no | the paths the system the file comes from emailed it at, which go on opening it ([Earlier links](#earlier-links)); none on a draft |
| `earlier_link_hashes` | list of hash | no | earlier links by their hashes alone, as BillCycle keeps them and its export of everything gives them, which go on opening it as the paths would ([Earlier links](#earlier-links)); none on a draft |
| `fields` | fields | no | what it holds in custom fields on quotes. A sent quote keeps them, and its customer's, as one BillCycle sends does |

### lines

As an invoice's lines, with one more field.

<!-- importfile: QuoteLine -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `kind` | one of | yes | `item`, or `discount`: an amount, or a share, off the lines above it |
| `product` | ref(products) | no | the product an item bills |
| `description` | text 255 | no | what the line is for: given on every item |
| `details` | text 2000 | no | printed under it |
| `quantity` | qty | no | an item's quantity, above 0 and a million at most: given on every item alone |
| `unit_price` | money | no | an item's price, from 0: given on every item alone |
| `taxable` | bool | yes | the line is taxed |
| `discount_percent` | pct | no | a discount's share of the lines above it, above 0 |
| `discount_amount` | money | no | a discount's amount, above 0. A discount gives one of `discount_percent` and `discount_amount` |
| `amount` | money | yes | what the line comes to: from 0 on an item, and 0 or below on a discount |
| `monthly` | bool | no | it is billed every month once the quote is approved; billed once if left out |

### decision

Who answered the quote, and how. A yes or a no given online, by the
emailed link or in the portal, keeps what it was signed with and where
it came from; one given to staff keeps how, and who recorded it. A proof
or a signed copy does not come across.

<!-- importfile: Decision -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `by_name` | text 255 | yes | who answered, by name |
| `came_through` | one of | yes | `link`, the emailed link; `portal`; or `staff`, given to staff, who recorded it |
| `given_as` | one of | no | how it was given to staff: `phone`, `email`, `in_person` or `paper`. Given when it came through staff alone |
| `given_on` | day | yes | the day it was given |
| `decided_at` | instant | yes | when it was given, or recorded |
| `recorded_by` | user | no | who recorded it: given when it came through staff alone; the importing Admin if left out then |
| `typed_name` | text 255 | no | the name typed to sign a yes given online |
| `terms` | text 16000 | no | the terms a yes given online agreed to |
| `reason` | chars 1000 | no | why it was declined: given on a declined quote alone |
| `ip_address` | text 45 | no | the address an answer given online came from |
| `user_agent` | text 255 | no | the browser it came from |

## subscriptions.jsonl

A subscription makes an invoice on a schedule, from lines taken as
written, as an invoice's are. Those billed at each run add up to
`amount`, before tax: each invoice it makes is taxed as its customer is
on the day it is made. A line billed `once` is billed by one run alone,
and counts in no `amount`. Each status must agree with what the
subscription says:

| Status | Must have |
|---|---|
| `scheduled` | no run made yet: `next_run_on` is `starts_on`, and `runs` is 0 |
| `active` | `next_run_on`, after `starts_on`; none once its customer cancelled it, below |
| `paused` | `next_run_on`, after `starts_on`, with `paused_on` and `paused_until` |
| `ended` | `ended_on`, and no `next_run_on` |

A subscription its customer cancelled, active until its last day or
ended since, says when (`cancelled_at`), who cancelled it
(`cancelled_by`) and the last day it runs to (`cancel_ends_on`). It ends
on `ends_on`, or once it has made `ends_after` invoices, or neither: it
makes no run after `ends_on`, and one that made its last invoice has
ended. What happened to a subscription happened by the day of the
import: the day it started, was paused, was cancelled or ended has come.

Each comes across as BillCycle would have it on the day of the import
had it run the subscription all along, without the runs that passed:
those were the system's it came from to make, and their invoices come
as invoices. So that the morning after the import makes no run, ends no
cancellation and resumes no pause that was due before it:

- a next run on the day of the import or before it moves to the first
  run after that day, along the schedule; one scheduled starts then;
- a pause whose `paused_until` is the day of the import or before it is
  over, and the subscription runs again from its first run on or after
  that day;
- a cancellation whose last day was before the day of the import has
  ended, the day after it;
- an end that comes before the next run has ended the subscription.

The dry run lists each run that moves and each subscription the import
ends. Every subscription comes across charging nothing itself, as
autopay is off for every customer imported: no card or account is saved
yet.

Reports › Monthly recurring adds up what each subscription bills a
month, from the day it started: a run every three months adds a third
of what it bills, a run every year a twelfth. The import writes that
history from the subscription's days, at what it bills now: started on
`starts_on`, paused on `paused_on`, cancelled on the day of
`cancelled_at`, and ended on `ended_on`, or as the import ends it. An
ended subscription that never made an invoice has none.

<!-- importfile: Subscription -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | yes | who it bills |
| `name` | text 255 | yes | what it is called, on its page and in lists |
| `status` | one of | yes | `scheduled`, `active`, `paused` or `ended`, as above |
| `currency` | text 3 | yes | its customer's currency |
| `every_count` | int | yes | how many of `every_unit` its runs are apart, from 1 to 99 |
| `every_unit` | one of | yes | `days`, `weeks`, `months` or `years` |
| `on_day` | int | no | the day of the month a schedule in months or years runs on, from 1 to 31, or the month's last day when it has fewer: given on those alone |
| `starts_on` | day | yes | the day of its first run |
| `next_run_on` | day | no | the day of its next run: given unless it has ended or its customer cancelled it |
| `ends_on` | day | no | the last day it may run on, not before `starts_on` |
| `ends_after` | int | no | how many invoices it makes in all, from 1 to 999. It gives one of `ends_on` and `ends_after`, or neither |
| `terms_days` | int | yes | the days each invoice it makes gives to pay, from 0 to 365 |
| `send_itself` | bool | yes | it sends each invoice it makes; staff send them if false |
| `note` | text 1000 | no | printed on each invoice it makes |
| `lines` | list | yes | from 1 to 200, below |
| `amount` | money | yes | what each run bills before tax: its lines billed at each run, from 0 |
| `runs` | int | no | how many invoices it has made |
| `paused_on` | day | no | the day it was paused: given on a paused one alone |
| `paused_until` | day | no | the day it runs again from, after `paused_on`: given on a paused one alone |
| `paused_by` | user | no | who paused it; the importing Admin if left out of a paused one |
| `ended_on` | day | no | the day it ended: given on an ended one alone |
| `cancelled_at` | instant | no | when its customer cancelled it |
| `cancelled_by` | text 255 | no | who cancelled it, by name |
| `cancel_reason` | text 500 | no | why, as they said |
| `cancel_ends_on` | day | no | the last day it runs to, once cancelled |
| `quote` | ref(quotes) | no | the quote whose approval started it: approved, to the same customer, billing something every month, and starting a subscription of its own (`monthly_as` `own`) |
| `created_by` | user | no | who made it; the importing Admin if left out |
| `created_at` | instant | no | when it was made; the moment of the import if left out |

### lines

As an invoice's lines, with three more fields.

<!-- importfile: SubscriptionLine -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `kind` | one of | yes | `item`, or `discount`: an amount, or a share, off the lines above it |
| `product` | ref(products) | no | the product an item bills |
| `description` | text 255 | no | what the line is for: given on every item |
| `details` | text 2000 | no | printed under it |
| `quantity` | qty | no | an item's quantity, above 0 and a million at most: given on every item alone |
| `unit_price` | money | no | an item's price, from 0: given on every item alone |
| `taxable` | bool | yes | the line is taxed |
| `discount_percent` | pct | no | a discount's share of the lines above it, above 0 |
| `discount_amount` | money | no | a discount's amount, above 0. A discount gives one of `discount_percent` and `discount_amount` |
| `amount` | money | yes | what the line comes to: from 0 on an item, and 0 or below on a discount |
| `once` | bool | no | it is billed by one run alone, the first that bills it, and then taken off. Billed at each run if left out |
| `starts_on` | day | no | the day of the first run that bills it, the runs before it leaving it out; from the next run if left out |
| `quote` | ref(quotes) | no | the quote whose approval added it: the subscription's own `quote`, or another of its customer's, approved, billing something every month, and adding it to a subscription (`monthly_as` `add`). Each quote started or grew one subscription |

## projects.jsonl

A project is work done for a customer, billed by the hour at its rate or
at a fixed price paid in milestones, or the business's own work,
`internal`, which bills nobody: it has no customer, rate or milestones,
and is in the currency Settings › General sets. Its tasks are what there
is to do, each ticked off once done. Whoever the file names as its lead
leads it, whatever their role on Team is now, as a project keeps its lead
when that changes.

A fixed price is paid in its milestones, each invoiced on its day or,
when it waits for something to happen, by hand once it has. One that an
invoice billed names the invoice and the line of it that did: that line
is the milestone's, and the project's page shows the milestone drafted,
invoiced or paid as the invoice is. A milestone no invoice billed yet
comes across waiting, and BillCycle drafts its invoice on its day, at 6
in the morning where the business is, as it drafts every milestone's.
One whose day's drafting had come by the import is not drafted: the
system it came from had that day to bill it. The dry run counts those,
for staff to invoice from their projects.

<!-- importfile: Project -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `customer` | ref(customers) | no | who the work is for: given on every project but an internal one |
| `name` | text 255 | yes | what it is called |
| `billing` | one of | yes | `hourly`, `fixed` or `internal`, as above |
| `currency` | text 3 | no | its customer's currency: given on every project but an internal one |
| `rate` | money | no | what an hour costs, above 0: given on a project billed by the hour alone |
| `product` | ref(products) | no | the product its hours are billed as on the lines that bill them; none on an internal project |
| `budget_minutes` | int | no | the time the work is expected to take, in minutes, above 0 and a hundred thousand hours at most |
| `due_on` | day | no | when the work is due |
| `started_on` | day | yes | the day it started, by the day of the import |
| `lead` | user | no | who leads it |
| `status` | one of | yes | `active`, or `done` |
| `done_at` | instant | no | when it was marked done: given on a done one alone; the moment of the import if left out of one |
| `quote` | ref(quotes) | no | the quote it started from: one to the same customer, waiting for an answer or approved, on a project billed by the hour. A quote starts one project at most |
| `tasks` | list | no | up to 500, below |
| `milestones` | list | no | from 1 to 50, below: given on a project at a fixed price alone |
| `created_by` | user | no | who added it; the importing Admin if left out |
| `created_at` | instant | no | when it was added; the moment of the import if left out |

### tasks

<!-- importfile: Task -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | unique among its project's tasks |
| `name` | text 255 | yes | what there is to do |
| `done` | bool | no | it is ticked off |
| `done_at` | instant | no | when it was: given on a task done alone; the moment of the import if left out of one |

### milestones

<!-- importfile: Milestone -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | unique among the file's milestones |
| `name` | text 255 | yes | what it is for |
| `amount` | money | yes | its part of the price, above 0 |
| `due_on` | day | no | the day it is invoiced on |
| `waits_for` | text 255 | no | what it waits for, in words, when it has no day. It gives one of `due_on` and `waits_for` |
| `invoice` | ref(invoices) | no | the invoice that billed it: one not void, that names the project; given with `invoice_line` |
| `invoice_line` | int | no | the line of that invoice that billed it, from 1: an item billing this milestone alone; given with `invoice` |

## time_entries.jsonl

Time is what somebody worked on one day, in whole minutes: on a project,
and there on one of its tasks or a fixed price's milestones, or on no
project at all, as customers' calls are. Whether it is billable is as
its project has it: time by the hour is as the file says, a fixed
price's always is, in its price, and time internal or on no project
never is.

Time by the hour that an invoice billed names the invoice and the line
of it that did. The entries one line billed share a reference with it,
as the time BillCycle invoices does: the project's page counts them
invoiced, they are never offered to invoice again, and voiding the
invoice frees them. The line is kept as it is written, its hours not
worked out again from the entries'.

A project's lead is emailed once its time reaches 80% of its budget. A
project whose time had reached that by the import is taken as told, so
the time logged next sends nothing; its lead is told again once its
budget is raised and reached. A timer still running is not carried:
stop it before the file is written, and its time comes as an entry.

<!-- importfile: TimeEntry -->
| Field | Type | Required | What it holds |
|---|---|---|---|
| `id` | id | yes | |
| `staff` | user | yes | who worked |
| `project` | ref(projects) | no | the project it was worked on; none for time on no project |
| `task` | id | no | the `id` of the task of its project it was worked on |
| `milestone` | id | no | the `id` of the milestone of its project it was worked on, on a project at a fixed price alone |
| `worked_on` | day | yes | the day it was worked, by the day of the import |
| `minutes` | int | yes | how long, from 1 to 1440, a day |
| `note` | chars 500 | no | what was done, in a few words |
| `billable` | bool | yes | whether it is billable, as above: `true` on a fixed price's time, and `false` on time internal or on no project |
| `invoice` | ref(invoices) | no | the invoice that billed it: one not void, that names its project, billed by the hour; given with `invoice_line` |
| `invoice_line` | int | no | the line of that invoice that billed it, from 1: an item, billing no milestone; given with `invoice` |
| `created_by` | user | no | who logged it; who worked it if left out |
| `created_at` | instant | no | when it was logged; the moment of the import if left out |

## Numbers

Numbers are kept as written. The counts of Settings › Invoices & quotes
go on from them:

- A number fits when it is written as the form set there writes one, for
  some year where the form holds `{year}`.
- The next number goes on from the highest that fits, this year's where
  the counts start again each year. The numbers this year below it that
  no document holds are counted as skipped.
- A number that does not fit is kept as it is, and leaves the count
  alone. The dry run names them.

## Earlier links

The links the system the file comes from emailed customers to their
invoices and quotes can go on working once the import is done. An
invoice's or a quote's `earlier_links` are the paths it was sent at, each
as the address had it after its host, with its query if it had one:
`/billing/invoices/view/7f3a9c2e41b8` for
`https://billing.example.com/billing/invoices/view/7f3a9c2e41b8`. Once the
earlier host name points at BillCycle, a browser that asks for one of them
on any host name BillCycle answers is sent on to the document's own link,
which BillCycle makes for its customer's contact as the import writes it.
The link opens the document as the link in one of BillCycle's emails
does, as it now stands: paid, void, declined or run out.

- They work for as long as the import stands, as the emails they are in
  stay in customers' inboxes. The link one leads to runs out as a link in
  one of BillCycle's emails does, once Settings › Customer portal says
  links in emails stop working; from then on the earlier link leads to a
  fresh link to the same document, for the same contact, which BillCycle
  makes as it is opened.
- Revoke every link stops them for good, those whose links had run out
  among them: the page they open then says the link has expired, and
  offers to email a fresh one to the customer's contact.
- Once one has opened its document, the import can no longer be undone,
  as a customer has used BillCycle. Revoking every link, or making links
  last less, leaves it as undoable as it was.
- They are kept unless the import leaves them out: What was found asks,
  with its box ticked to begin with, and the command leaves them out with
  `--no-earlier-links`. Left out, they open nothing in BillCycle, and the
  dry run finds no problem in them.
- The dry run counts the invoices and quotes that keep them.
- A path is compared as a browser sends it: an escape and the letter,
  digit or `-._~` it stands for are one; a `#` and what follows it are
  never sent; and `.` and `..` segments are resolved. Its case, and what
  its query holds, count as they are.
- No two paths in the file are one, as each leads to one document. A
  document carries five at most, as the system the file comes from may
  have sent it at more than one over the years.
- A draft carries none: it was never sent, and BillCycle opens no draft by
  a link.
- None is a path BillCycle answers itself: `/`, and any path whose first
  segment, in any case, is one of `api`, `admin`, `brand`, `health`,
  `metrics`, `swagger`, `i`, `q`, `r`, `assets`, the interface's files
  (`index.html`, `admin.html`, `favicon.ico`, `favicon.svg`,
  `apple-touch-icon.png`, `icon-192.png`, `icon-512.png`,
  `icon-512-maskable.png`, `robots.txt` and `site.webmanifest`), or its
  pages (`invoices`, `quotes`, `pay`, `subscriptions`, `payments`,
  `payment-methods`, `account`, `accounts`, `people`, `signing-in`,
  `emails`, `paid`, `sign-in` and `stand-in`).

A path opens its document to whoever has it, without signing in, as a
password would: BillCycle keeps its hash alone, and never says it back. A
problem with one names the record, and the path by its place in the
list: `earlier_links[2]`. The server's log says "(withheld)" in place of
any address the site is asked for that is not one of BillCycle's own, as
it may be an earlier link.

As BillCycle keeps an earlier link's hash alone, its export of everything
gives the earlier links it keeps as `earlier_link_hashes`: the SHA-256 of
each path, as it is compared above. An import keeps a hash as it keeps
the hash of a path, and a browser that asks for the path is sent on to
the document's link. What is said above of paths holds for hashes, but
that a hash cannot be checked for a path BillCycle answers itself: no
hash is that of a path in the file, or another hash it gives.

## People who had a login

A contact or a person with `had_login` could sign in to the system the
file comes from. Their password never comes across. The import can
invite them to BillCycle's portal as it ends: What was found asks, with
its box unticked to begin with, and the command invites them with
`--invite`.

- Each is invited once, however many customers name them, for the first
  customer in the file that is not archived and where they can sign in:
  as an owner, or one who pays or answers quotes. One who only gets
  copies by email is not invited, nor are an archived customer's people.
- The invitation is the one staff send from a customer's People tab: an
  email with a link to sign in, which works for a week, and an entry on
  the customer's Activity, as the importing Admin's.
- The dry run counts them, and sends nothing.
- The invitations go as the import ends, all of them or none. Once they
  have gone, the import can no longer be undone. Should they fail, the
  import stands without them, and says so where it ends: invite them from
  Customers, where the list's Portal filter finds those who never signed
  in, and Invite them to the portal invites each one's billing contact
  at once.

## Problems and warnings

Everything that stops an import is a problem, and the import writes
nothing until there are none. Each names the file, the line and the
record's id: "invoices.jsonl, line 12, inv-0012: its lines come to 99.99,
not its subtotal of 100.00." The first 200 are listed, with how many more
there were. Problems are:

- the file: not a ZIP; no manifest; another format, or a newer version; a
  member it should not hold, or holds twice; too big;
- counts or totals that differ from the manifest's;
- a line: not JSON, a field not read, a value of the wrong type or too
  long, a word not allowed, a required field left out, an id given
  twice, a ref to no record;
- money with more places than its currency has;
- sums that do not add up, and a status that disagrees with them;
- allocations and refunds that pass what they may, and a payment's or a
  credit note's status that disagrees with what is left of it;
- a currency Settings › General does not allow, or a record in another
  currency than its customer's;
- two customers with one name or one contact's email, and numbers given
  twice;
- a quote whose status disagrees with its sending or its answer;
- a subscription whose schedule, end or status does not fit its days,
  whose lines do not come to its amount, or that names a quote that
  could not have started it or added its lines;
- an invoice that names a run or a quote that could not have made it, or
  a project that is not its customer's;
- a project whose customer, currency, rate, milestones or status do not
  fit how it is billed, that names a quote that could not have started
  it, or whose milestone names an invoice that did not bill it;
- time on a task or a milestone not its project's, billable where its
  project has it otherwise, or naming an invoice that did not bill it;
- a custom field called as another on the same records is, or making the
  same variable, and a value its field does not take;
- an earlier link that is another's, on a draft, or that BillCycle
  answers itself;
- a BillCycle that is not empty.

What is worth knowing does not stop the import, and the dry run lists it
before you import: usernames not on Team, customers not in English, items
whose amount is not their quantity times their price, numbers that do not
fit, the payments the import numbers, the subscriptions' runs that move
and those the import ends, the approved quotes no invoice names, the
milestones no invoice billed whose day's drafting had come, and the
like.

## An export of everything

Settings › Import & export's Export everything makes a ZIP of the
records BillCycle holds and their files: a CSV file of each kind of
record, in the lists' columns; the PDF of every invoice, quote, receipt
and credit note sent, in a folder for each kind, each named as the PDF's
file name under Settings › Invoices & quotes says; the files uploaded,
under `files/`: the brand's pictures in `files/brand`, the copy of each
customer's tax exemption certificate in `files/tax-certificates`, named
after the customer, and the proof of each approval given to staff in
`files/quote-proofs`, named after its quote; and `billcycle-import.zip`,
the import file of them all, which imports into a fresh BillCycle whole.
Settings, email templates, the activity trail and the emails sent stay
out of it. The records are read as they stood at one moment, what the
lists show beside them too; each PDF is drawn after, as its document
stands then, and each file is read after. The import file holds every
record as this document says one does, and the manifest's totals are
what they come to. What the file has no place for of its own comes as
BillCycle would have it:

- the deposit an invoice took off is a discount line of it, "Deposit,
  INV-2026-0101"; a deposit still a draft, waiting on its quote's
  answer, is left out, as the quote comes without its deposit: its
  `one_time_as` is `invoice`, and its one-time lines are billed whole,
  on an invoice of their own, once it is approved;
- a payment still clearing, or one that failed, brought no money and is
  left out; a bank payment that cleared is received on the day it
  cleared, and started on its `started_on`; a payment under dispute is
  written as it stood before the dispute, as the file has no place for
  one, so what of it went to no invoice comes back as account credit, or
  to give back as staff marked it: it is best to settle disputes before
  moving;
- a refund made in Stripe's or PayPal's dashboard is `at_provider`;
- a custom field on projects is left out, with what projects hold in
  it, as the file has no place for projects: `projects.csv` holds those
  values, a column for each field;
- a field required only while a customer's yes-or-no field says yes
  names that field in `required_when`; one whose condition names no
  such field comes as not required;
- a choice a record holds that its custom field no longer offers is
  listed again, after the field's own choices;
- an earlier link is carried by its hash, `earlier_link_hashes`, as
  BillCycle keeps no earlier link's path ([Earlier links](#earlier-links));
- who did something is named by their username on Team, and a name
  nobody on Team has now is left out, as the import then reads it.

It leaves out what anyone signs in with: password hashes, sessions and
the links documents were sent with. It leaves out Stripe's and PayPal's
keys and their IDs for customers, payments and refunds, the cards and
bank accounts saved, and what a payment was made with beyond its
method. It leaves out mail, sent and waiting; the time a draft was to be
sent at, as it comes as a draft; and each subscription's history, which
the import works out again from the days it was paused, ended and
cancelled. Nor does it carry what [What does not come
across](#what-does-not-come-across) names.

## What does not come across

The file holds the records alone. Staff are added on Team; settings and
email templates are set under Settings and Email templates; files, as
logos and certificates' copies, are not carried, though an export of
everything holds them beside the file; and Stripe's and PayPal's keys
are entered under Settings › Payments. Nothing the import
writes sends an email or makes a charge, but for the invitations it can
send as it ends ([People who had a login](#people-who-had-a-login)).

## Importing on the server

A file larger than the page takes, or one to import while BillCycle is
stopped, is imported on the server, recorded as the Admin `--as` names:

```bash
billcycle import --dry-run billcycle-import.zip
billcycle import --as alex billcycle-import.zip
```

The command chooses as the page's boxes begin: the earlier links are
kept unless `--no-earlier-links` leaves them out, and the people who had
a login are invited only with `--invite`.

The import is its own dry run: it keeps nothing unless it finds no
problem, and `--dry-run` writes nothing at all. It says what the file
holds, what is worth knowing and what stops the import, as the page does,
and exits 0 once the file is imported or its dry run is clean, 1 when
something stops it, and 2 when it is asked wrongly. Settings › Import &
export shows the import once it is kept, and can undo it. `--as` is needed
when there is more than one Admin.

On SQLite, stop BillCycle first: the import holds the database for as
long as it writes.
