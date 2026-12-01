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
- [Any other country](#any-other-country)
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
address.

## Customers who pay none

Mark a customer **Exempt** on their page, with their certificate's number,
the day it expires and a copy of it. They pay no tax on any line, wherever
they are. Settings › Taxes lists them all.

## What was collected

**Reports › Tax collected** adds up the tax on the invoices paid in a period,
less what credit notes took off, by place and by quarter, with the number
each tax is collected under. It can be downloaded as a CSV. It counts an
invoice when it is paid, and never adds two currencies together.

## What BillCycle does not do

- File a return, or pay what was collected to anybody.
- Send invoices to a government's system, or over a network such as Peppol,
  where a country asks for that.
- Check a customer's tax number with whoever issued it.
- Charge a tax on top of another tax.
- Say an amount of tax in a second currency.
- Charge some goods at a reduced rate where the rest take the standard one.
