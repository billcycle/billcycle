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

* [CHANGE] Production needs `SECRET_KEY`, base64 of at least 32 bytes such as `openssl rand -base64 32` makes, to seal the secrets saved in the database. Keep it with your backups: without it they cannot be opened.
* [FEATURE] `billcycle admins` adds an Admin, or gives somebody a temporary password, on the server.
* [FEATURE] Staff sign in to admin with a username and password. Five wrong passwords in a row lock the account for 15 minutes, and a session ends after an hour unused or 12 hours at most.
* [FEATURE] Somebody given a temporary password chooses their own at their first sign-in, against rules checked as they type.
* [FEATURE] Your profile: your name and email, your password, and where you are signed in, with a way to sign out anywhere else.
* [FEATURE] Settings › Team adds people with a role and a temporary password, changes roles, unlocks and turns accounts off; Settings › Roles shows what each role can do.
* [FEATURE] Settings › General keeps the business's name, address and tax number, how customers reach it, its time zone and how dates are written, and whether customers are billed in one currency or choose from those offered. Each setting says who last changed it, and a new time zone says what moves with it before it is saved.
* [FEATURE] Settings › Sending mail sets who email is from, the server it goes through and how long an email is tried again. Send a test tries what is typed before it is saved, and the server's password is kept sealed and never shown again.
* [FEATURE] Emails lists everything BillCycle sends, what waits to be sent and what failed, with each email's delivery record.
* [FEATURE] Forgot your password? on the sign-in page emails a link to choose a new password, which works once, within 15 minutes. An Admin can send one from Settings › Team, and an expired temporary password offers one.
* [FEATURE] Settings › Server says whether BillCycle, the database and mail are running, when each worker last ran and how it fared, and what the server's environment set. An Admin can change the log level there, and debug logging goes back to the default level on its own after an hour or a day, as chosen.
* [FEATURE] Home is where signing in lands. On the first day an Admin sees what is left to set up, each step with the button that takes it there.
* [FEATURE] Setup: on a new install, the setup page makes the first Admin, names the business and sets up mail, for 30 minutes after BillCycle starts. Once they are up, it says how to open it again.
* [FEATURE] `billcycle setup` asks the setup page's questions on the server, and makes the first Admin with a temporary password.
* [FEATURE] Customers: everybody the business bills, found by name, contact or email, in name order or the newest first. Each customer's page shows their details, what has happened to them and the notes staff keep about them, which can be pinned to the top.
* [FEATURE] A customer needs only a name and an email. Invoices can go to other addresses as well, the address is written in its parts, and a name or email another customer already has is caught as it is typed, with a link to that customer.
* [FEATURE] Archiving a customer takes them off the lists and keeps everything about them. They can be brought back from the Archived tab.
* [FEATURE] The bar's New menu makes a customer, and C does it while the menu is open.
* [FEATURE] Activity lists what staff and BillCycle itself did, newest first and by day, found by its words and narrowed by who did it, what it touched and when. An entry about a customer leads to their page; any other opens beside the list with who did it, when, where and from, and each value before and after.
* [FEATURE] Export CSV on Activity gives every entry the filters choose, in the page's words, ready for a spreadsheet.
* [FEATURE] Settings › Taxes charges sales tax by where each customer is, or one rate everywhere. By location, it lists each US state the business collects in, with its registration number and the local rates its towns add; a state's rate changes from a day, today or later, and invoices issued before keep the rate they had. One rate everywhere keeps named rates, one of them the default.
* [FEATURE] Settings › Taxes also sets whether prices are given before or including tax, whether tax is rounded on the invoice's total or on each line, whether each line shows its rate, and whether staff are asked for an exempt customer's certificate number.
* [FEATURE] A customer's form says what their address pays as it is typed, and marks a customer exempt, with their certificate's number and the day it runs out. Their page says what they pay, or that they are exempt.
* [FEATURE] Products: the price list invoice lines are filled in from, found by name or SKU and narrowed by kind. Each product opens in a window over the list, at an address of its own, with its name, SKU, kind, unit, price, whether it is taxed and the description printed under its line. A name or SKU another product has is refused, with a link to that product.
* [FEATURE] Archiving a product takes it off the price list and keeps it: Show archived lists it again, to bring it back.
* [FEATURE] Settings › Invoices & quotes sets the form invoice numbers take, with the year and the number's place in the count written in as many digits as chosen, and whether the count starts again each year, in the business's time. It also keeps the payment terms new customers start on, saying how many customers are on each, the note at the foot of every invoice, and the PDF's paper, file name and stamps, and whether it is attached to emails.
* [FEATURE] The next invoice number can be raised from Settings › Invoices & quotes, never lowered, so that no number is given twice. Activity records the numbers a raise skips, and the page says how many were skipped this year.
* [FEATURE] Invoices are written as drafts: the customer and the addresses it goes to, a title, the issue date and terms, with the due day they make, and lines filled in from the price list or typed, with discounts of a percent or an amount off everything above them. The customer's address sets the tax, worked out as the lines are typed, and Preview shows the invoice as the customer will read it.
* [FEATURE] A draft is saved at an address of its own and has no number yet, so deleting one skips no number.
* [FEATURE] Invoices lists this year's invoices, the latest first, with All and Drafts and their counts, found by number, title, customer or total and narrowed by customer and period.
* [FEATURE] New invoice is on the Invoices list, Home's first day and the bar's New menu, where I does it while the menu is open.
* [FEATURE] A customer's page lists their invoices on its Invoices tab, with New invoice to write them another.
* [FEATURE] Send emails a draft to the addresses it goes to, each with a link that opens the invoice, and gives it the next number. The send window holds the email as the customer's template writes it, to change before it goes, and Preview shows that email beside the invoice. If the number goes to another invoice while the window is open, the window writes the new one into the email and asks for it to be checked first.
* [FEATURE] A sent invoice has a page of its own, at its number: the invoice as it was sent, stamped due, overdue or void; what is owed, by when or how many days late; the link that opens it for the customer, with Copy; and its history, with who opened it. Send emails it again, each address with a fresh link.
* [FEATURE] Void, under More on an invoice's page, keeps the invoice with why it was voided, and its number stays used. The customer's link then shows it as void, with nothing owed.
* [FEATURE] The link in an invoice's email opens it without signing in, for 90 days, with what is owed and by when. A link that has run out says so, and on request emails a fresh one to the address it went to.
* [FEATURE] Invoices has Due, Overdue and Void tabs, with how many days late each overdue invoice is, and the rail counts the overdue invoices.
* [FEATURE] Send later, in the send window, sends a draft tomorrow morning, on Monday morning, or at a day and time chosen, where the business is. It takes the next number when it goes, and its email names that number. Until then the draft is badged Scheduled on its page and the list, and stays as it is until the send is cancelled. A send that cannot be made, such as to a customer archived since, is kept with why, and the draft says so.
* [FEATURE] Emails' Outbox lists what BillCycle will send in the next 14 days, each scheduled invoice with when it goes, and leads to its draft.
* [FEATURE] A failed email is dealt with from Emails. Resend sends an invoice again, to the address it failed at or another, which can become the customer's billing email from then on; Change the address opens the customer's form; and Mark as handled takes it off Failed. Its record then says who dealt with it and when, and leads to the email sent in its place.
* [FEATURE] See the message shows an email as it was sent, or as it will be sent, with who it is from and to, and when. An invoice's button leads nowhere there, since its link is not kept, so the page leads to the invoice instead.
* [FEATURE] A sent invoice is a PDF: PDF on its page opens it in a new tab, and Download PDF on the customer's link saves it. It is the invoice as its page shows it, on the paper, under the file name and with the stamp Settings › Invoices & quotes gives, and runs onto as many pages as it needs, each saying which of how many it is.
* [FEATURE] An invoice's email carries its PDF, as Settings › Invoices & quotes says, or as Attach the PDF in the send window says for that email; a send scheduled for later keeps what its window said. See the message ends with the file it carried, by name and pages, which opens the PDF.
* [FEATURE] Statement, on a customer's Invoices tab, opens their statement of account as a PDF: from the start of last month, what they owed then and each invoice since, with the balance after each; what they owe by how late it is; and which invoices are late, stamped overdue when any is.
* [FEATURE] The invoices list has boxes for choosing several, or every one listed at once, and Download PDFs in the bar over them saves the PDFs of those sent in one zip, each under its file's name. A draft chosen beside them adds nothing, as it has no PDF yet.
* [FEATURE] Settings › Late fees sets when payment reminders go: one before the due date, a day, three days or a week ahead, and up to three after it, by default 3, 7 and 14 days after.
* [FEATURE] Reminders go out on their own each morning at 7:00, where the business is, on the days Settings › Late fees sets: a reminder before an invoice is due, and an overdue email after, which carries the PDF when Settings › Invoices & quotes attaches it. Each goes to every address the invoice went to, with a fresh link, once a day at most, and Activity, the customer's timeline and the invoice's history say so.
* [FEATURE] A customer can be left out of reminders on their form, and a single invoice in the editor, which says so when its customer is left out. The customer's page says whether their reminders are on.
* [FEATURE] Send a reminder, on an open invoice's page, sends the email that fits the day there and then: before the due date the reminder, which on the day says the invoice is due today, and after it the overdue email. It goes even to an invoice or customer left out of reminders, and the invoice's history says who sent it. The reminders that go on their own skip an invoice reminded earlier that day.
* [FEATURE] Send reminders, in the bar over invoices chosen on the list, sends each one owed the email that fits the day. Like the morning's reminders, it passes over invoices left out of reminders and those reminded already that day, and says how many went and what it passed over.
* [FEATURE] The Overdue tab says what is overdue across every invoice, in each currency it is owed in, and on which days after the due date reminders go out on their own, with Change the rules. Remind all now sends every overdue invoice a reminder there and then, passing over those left out of reminders and those reminded already that day.
* [FEATURE] Emails › Coming up lists the reminders that go out on their own in the next 14 days, as things stand today, beside the scheduled invoices: a row for each day's reminders before the due date and each day's overdue emails, at 7:00, naming the invoice when there is one, counting them when there are several, and saying how many emails go.
* [FEATURE] A reminder of one invoice on Emails › Coming up opens the email as it will be sent, with today's figures: who it will be from and to, its subject, when it goes, the PDF an overdue email will carry, and how many addresses it goes to, each with a link of its own made when it goes.
* [FEATURE] Customers sign in to the portal with a link emailed to them, which works once, within 15 minutes, or with a password they have chosen. The page never says whether an address has an account. Five wrong passwords in a row lock the password for 15 minutes, while an emailed link still works, and a customer stays signed in for 30 days from their last visit.
* [FEATURE] The portal's overview shows a signed-in customer what they owe and how many invoices that is, when the next is due or since when any is late, their balance over the last twelve months as a chart, and the invoices to pay, the soonest due first. A customer not yet sent an invoice is welcomed and told their invoices will show there. They sign out from the menu by their name.
* [FEATURE] The portal's Invoices lists what a signed-in customer has to pay, the soonest due first, with what it comes to and when the next is due or since when any is late; finds an invoice by its number, what it is for or its amount; and offers their statement as a PDF. Each invoice opens on a page of its own, saying what is due and when, with the invoice as it was sent, its PDF to download and the other invoices still open. The overview leads to all of them, and the portal's menu counts the invoices to pay.
* [FEATURE] The portal's Company details lets a signed-in customer change the name, address, Tax ID and phone their invoices print, seen beside the form as an invoice will print them, and saved together; invoices already sent keep what they said, and staff see each change on the customer's Activity. The customer adds and removes the addresses their invoices go to (the last one stays), and chooses their currency before their first invoice when the business lets customers choose. It is in the portal's menu and its account menu.
* [FEATURE] The portal's Signing in shows a signed-in customer how they sign in, and where. Beside the emailed link, which always works, they add a password, ticking off its rules as they type it (at least 12 characters, not a common one, not their email address), change it, or take it away. Each device they are signed in on is listed by its browser and system, with the address it signed in from and when it was last used, and is signed out of with a click, or every device but this one at once. Staff see each password chosen or taken away, and each sign-out everywhere else, on the customer's Activity. It is in the portal's menu and its account menu.
* [FEATURE] The portal's Emails shows a signed-in customer what they get by email, and lists the last 10 emails sent to their company, newest first: when each went, who it went to and whether it was sent. The customer turns reminders off and on, and stops or starts invoices coming to their own address while another address gets them; sign-in links always go. Each email opens as it landed, leading to the invoice it carried. Staff see each change on the customer's Activity. It is in the portal's menu and its account menu.
* [FEATURE] A new customer's contact is invited to the portal when the customer is saved, unless the form's switch is turned off: the invitation's link works once, within 7 days. A customer's form says who signs in and how far they have come, with Send a sign-in link, and Customers shows and filters by who has visited the portal, who was invited and who never signed in.
* [ENHANCEMENT] An invoice opened from its email leads to the customers' sign-in from its bar and from under what is owed, the page an expired link opens offers Sign in to see all your invoices, and staff's sign-in points a customer who has come to it the right way.
* [CHANGE] A scheduled invoice on Emails › Coming up opens the email it will be sent with, as the send would write it now: the subject and message it was scheduled with, naming the number it would take now, over today's totals, with Open the draft for those who may change it. Until now it opened the draft, and only for them.
* [ENHANCEMENT] Emails' Sent tab says when an email could not be delivered, with Open to deal with it, and how many more wait on Failed.
* [ENHANCEMENT] Emails finds an email by its customer as well as by its subject and address, and names the customer under each address.
* [ENHANCEMENT] `MAIL_SENDER=log` refuses an address at `.invalid`, as a mail server would, so that a failed email can be tried in development.
* [ENHANCEMENT] A customer's Notes lead to everything Activity holds about them.
* [ENHANCEMENT] Emails lists the sign-in links sent to customers, and its Kind filter finds them.
* [ENHANCEMENT] Activity says what was added to the price list or changed in it, with a price's before and after, and leads to the product.
* [ENHANCEMENT] Activity and a customer's timeline say when a draft invoice was made, changed or deleted, what it was for and what it came to. Activity leads to the draft, for those who write invoices.
* [ENHANCEMENT] Activity and a customer's timeline say when an invoice was sent, sent again, opened and by whom, or voided and why, and when a customer asked for a fresh link. Activity leads to the invoice by its number.
* [ENHANCEMENT] Activity, a customer's timeline and an invoice's history say when a send was scheduled, cancelled or could not be made, and who scheduled an invoice BillCycle sent.
* [ENHANCEMENT] Settings › Sending mail says that, until a mail server is set, invoices can still be shared by their link.
* [ENHANCEMENT] Settings › Server lists the scheduled sends' worker, with when it last looked.
* [ENHANCEMENT] Emails says which emails are invoices, and its Kind filter finds them.
* [ENHANCEMENT] Settings › General says how many customers use each currency and language.
* [ENHANCEMENT] A page somebody's role does not open says so, who they are signed in as and what their role allows, rather than saying the page was not found.
* [ENHANCEMENT] Signing in, setup and the system's own pages end as drawn, with the business's name and how to reach it or which BillCycle runs, and a single button for the colour mode. Staff sign-in says whose billing it is, admin's rail ends with the version, and admin's account menu holds the colour mode.
* [ENHANCEMENT] Settings › Server lists the reminders' worker, with how many reminders its last run sent.
* [ENHANCEMENT] Emails says which emails are reminders, and its Kind filter finds them.
* [ENHANCEMENT] Resending a failed invoice email to another address puts that address in place of the one that failed among those the invoice goes to, so that its reminders go there too.

## 0.1.0 / 2026-12-07

* [FEATURE] Initial release.
