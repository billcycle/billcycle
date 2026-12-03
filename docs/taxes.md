# Tax

How BillCycle charges tax, what it prints on documents, and what it leaves
to you. Everything here is under **Settings › Taxes**, which Admins and
Billing can change.

Whether your business has to register for a tax somewhere, and what it has
to charge there, is a question for that place's tax office or your
accountant. BillCycle charges what you list, at the rates you give, and
nothing anywhere else.

- [By location, or one rate everywhere](#by-location-or-one-rate-everywhere)
- [What a customer pays](#what-a-customer-pays)
- [The United States](#the-united-states)
- [The European Union](#the-european-union)
- [Any other country](#any-other-country)
- [Customers who account for the tax themselves](#customers-who-account-for-the-tax-themselves)
- [When a rate changes](#when-a-rate-changes)
- [What is taxed](#what-is-taxed)
- [What documents say](#what-documents-say)
- [Customers who pay none](#customers-who-pay-none)
- [What was collected](#what-was-collected)
- [What BillCycle does not do](#what-billcycle-does-not-do)

## By location, or one rate everywhere

**One rate everywhere** charges every customer the same, wherever they are:
the rate named as the default under Tax rates. It suits a business whose
customers are all in one place.

**By location** charges each customer what is charged where they are. List
each place the business is registered in, and a customer whose billing
address is in none of them pays no tax.

Changing from one to the other changes no invoice already sent.

## What a customer pays

Where a customer is comes from the billing address on their page: the
country, the state or region, and the town. They pay the taxes of the most
exact place listed that the address is in:

| Listed | A customer in Montréal pays |
|---|---|
| Canada, with the GST | the GST |
| Quebec, with the GST and the QST | the GST and the QST |
| Canada with the GST, and Quebec with both | Quebec's: the GST and the QST |

So a region's taxes take the place of its country's, and are never added to
them. List every tax charged in the region, the country's own among them.

The customer's form says what an address pays as it is typed, and their page
says it from then on. An address with no country, or in the United States
with no state, pays no tax until it says where the customer is.

## The United States

**Add a state or region** lists a state with its sales tax rate and the
number the state registered the business under. A state with no sales tax can
be listed at 0.

**Local rates** are what the state's towns add. Give each town's own rate,
not the total: Burlington's 1% beside Vermont's 6% charges a customer in
Burlington 7%, on two lines. Towns are matched by the name in the address.
BillCycle does not look rates up by postal code, so a state whose districts
do not follow its towns has to be listed as close as its towns come.

## The European Union

**EU VAT** charges the customers in all 27 countries without listing any.
Turn it on and give your VAT number, which is printed on every document that
charges it. It is the number of the country your business is in, or the one
starting with EU that a business outside the Union is given for the One Stop
Shop.

Each customer then pays the standard rate of their own country. The rates
come with BillCycle, so a rate that changes is charged from its day once the
version that has it is installed. **Change** sets a country's rate yourself,
from a day you choose, and can put it back to the standard one. A reduced
rate set there is charged on everything sold in that country.

**The rate of your own country** charges everybody yours instead. It is for a
business that sells less than 10,000 euros a year to consumers in other EU
countries, and for services that are taxed where the business is. What
counts towards the 10,000 euros is on
[Your Europe](https://europa.eu/youreurope/business/taxation/vat/cross-border-vat/index_en.htm).
BillCycle does not add it up.

A region with taxes of its own, such as the Canary Islands, is listed under
Other countries, and its taxes take the place of its country's VAT.

## Any other country

**Add a country** lists a whole country, or one region of it, with each tax
charged there:

- **The tax's name** is how documents print it: VAT, GST, IVA.
- **The rate** is a percentage with up to three decimals. For Canada's
  provinces and about forty other countries the standard rate is filled in,
  with the day it was last checked. Rates change: compare it with what the
  tax office says before you add it.
- **The registration number** is the one you were given for that tax,
  written as documents should print it.

A place can charge up to five taxes. Quebec has two, the GST at 5% and the
QST at 9.975%; Ontario has one, the HST at 13%. Each is worked out on the
price before tax, and none on another.

A region outside the United States and Canada is typed, and has to be
written as it is in your customers' addresses. Capitals and accents make no
difference. List one only where it has taxes of its own, as the Canary
Islands do.

## Customers who account for the tax themselves

A business in the European Union accounts for the VAT itself on what it buys
from another EU country, and whoever sells to it charges none. This is the
**reverse charge**. With EU VAT on, BillCycle leaves the VAT to a customer
who is in an EU country other than yours, and whose Tax ID is a VAT number of
the country they are in, such as FR12345678901. Spaces and capitals make no
difference. **Business customers** turns it off.

Their documents name the tax without a rate, print both VAT numbers, and say
that the customer accounts for the VAT. Where prices include tax, they pay
the same price, and none of it is VAT.

A customer whose Tax ID is not a VAT number of their country is charged VAT
as a consumer is. The customer's form says so under the number, and their
page beside the tax.

BillCycle checks what a number looks like, and not whether it is in force.
Look each one up in the Commission's
[VIES](https://ec.europa.eu/taxation_customs/vies/) before you leave the VAT
to its owner, and keep the answer. Customers can change their Tax ID in the
portal, and Activity says when one does.

Goods sent to a business in another EU country are exempt under a rule of
their own, Article 138 of the VAT Directive, which an invoice may have to
name. Write it in the invoice's note.

Other countries have the same rule for some sales. **Reverse charge for a Tax
ID**, in a listed place's window, leaves its taxes to each customer there who
has a Tax ID, whatever the number looks like. It is off unless you turn it
on.

## When a rate changes

**Change**, beside a place, sets a new rate and the day it starts, which can
be months ahead. What is issued before that day keeps the old rate and what
is issued from it takes the new one, subscriptions' invoices included, with
nothing to do on the day. A change that has not started can be moved, or
taken back by giving the old rate for the same day.

**Edit** changes a tax's name and number, adds a tax and takes one off, from
today.

Whatever is changed, an invoice, a quote or a credit note already issued
keeps the taxes, the rates and the numbers it was issued with.

## What is taxed

Only lines marked **taxable** are taxed. Each product says whether it is,
and a line can say otherwise. A discount lowers what is taxed by the same
share as the rest.

Under **How tax is worked out**:

- **Prices** are before tax, which is then added, or include it, and the tax
  is taken out of them.
- **Rounding** is once on the invoice's taxable total, or on each line.
- **Tax on late fees** is off unless turned on. A processing fee is never
  taxed.

## What documents say

Each tax is a line of its own under the subtotal, by its name and rate, on
what it was charged on: "GST 5% on $1,000.00". **Show the rate on each line**
adds a column with the rate beside each line.

Under your address, an invoice, a quote and a credit note print the Tax ID
from Settings › General, then the number each tax they charge is collected
under: "GST number 123456789 RT0001". A number that is also the Tax ID is
printed once. A tax on nothing is not printed, and nor is its number. A US
state's registration number is for your own records, and is on no document.

The customer's own tax number, from their page, is printed under their
address. A tax they account for themselves has no rate, "VAT reverse charge on
$1,000.00", and a note says that none is charged.

Some countries, such as Australia and Singapore, want an invoice that charges
tax to be called a tax invoice. **Tax invoice** heads it so on the page, in
the portal and on its PDF, from the next one you send. An invoice with no tax
on it is still headed "Invoice".

## Customers who pay none

Mark a customer **Exempt** on their page, with their certificate's number,
the day it expires and a copy of it. They pay no tax on any line, wherever
they are. Settings › Taxes lists them all.

## What was collected

**Reports › Tax collected** adds up the tax of a period by place and by
quarter, less what the credit notes issued in it took off, with the number
each tax is collected under. It can be downloaded as a CSV, and never adds two
currencies together.

**When tax counts** sets the day an invoice's tax goes into the report. Choose
the one your tax returns go by:

- **When the invoice is paid**: the day the last of it came in. Until then its
  tax is still to collect, however much of it was paid. This is how BillCycle
  starts out, and is often called cash accounting.
- **When the invoice is issued**: the date on it, paid or not. The tax on a
  late fee counts on the day the fee was added.

The report follows the choice for every period, past ones included, so make
it before you file from it.

A void invoice counts for nothing. Counted when it is issued, one that is
voided after you file its quarter leaves that quarter's figures too, and they
no longer match your return. Give a credit note for it instead: that comes off
in the quarter the credit note is issued.

**Reverse charge**, on the same report, lists the customers who account for a
tax themselves, with the Tax ID on their invoices and what each was billed.
An EU business gives its tax office a list like it. What they were billed is
in the sales, and not in what was taxable.

## What BillCycle does not do

- File a return, or pay what was collected to anybody.
- Send invoices to a government's system, or over a network such as Peppol,
  where a country asks for that.
- Check a customer's tax number with whoever issued it.
- Charge a tax on top of another tax.
- Say an amount of tax in a second currency.
- Charge some goods at a reduced rate where the rest take the standard one.
