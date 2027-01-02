# Concept of Cashflut

## Purpose

Cashflut shows the money of a person and of their household in one place: bank accounts, balances and transactions, on a server the person or someone they trust runs.

The name plays with the ebb and flow of money on an account and with cash flow.

## Users

The people the operator admits by email address: the operator, their partner, a few others. Each signs in through an OpenID Connect provider the first time.

## What it does

- A person signs in and gets a personal space.
- A person adds a passkey, a password or an authenticator app to their account, and sets a display name and a picture. Every way to sign in works only while the operator admits the address.
- People form a household. A member invites another by address. A person is in at most one household.
- Each person can register several applications at Enable Banking and choose which one to use for each bank.
- Cashflut reads accounts, balances, and booked and pending transactions.
- A person opens a transaction, checks the details supplied by the bank and copies either IBAN when available. Amounts keep their signs. Income appears in green, spending in red and transfers between own accounts in a neutral color.
- Cashflut recognizes savings accounts, fixed-term deposits and cards from bank product labels. The manager can change the name and kind of an account and restore each bank default separately.
- An account shows the logo of its bank. The manager of an account without a bank connection chooses the bank or uploads a picture.
- The manager enters interest rates with history for savings accounts and fixed-term deposits. For savings accounts, Cashflut calculates a rate suggestion from booked interest and daily balances without a language model. Earned interest stays gross. A person and a household can separately estimate tax on future EUR payments from a combined rate and a manually entered allowance. Forecasts and goals then use net interest.
- Cashflut reads the banks on a schedule and when a person asks.
- The manager of an account imports its CAMT.053 and CSV files and can take a whole import back.
- A person keeps an account by hand, for example cash, and enters its transactions and balance.
- A person keeps a depot by hand and enters its total value, or connects their own private integration at Parqet and lets Cashflut create accounts for securities and cash. Cashflut reads the positions and values on connection and once a day.
- Each connection owns its accounts. Existing portfolio links stay in place. Possible duplicates count separately until the manager switches one account off. Switching it on restores its history.
- Cashflut suggests subscriptions and contracts from recurring outgoing payments, and a person confirms, rejects or adds them.
- Overview opens after sign-in. It shows what is left in euros until the end of the period: booked income and income still to come, minus spending, contracts still to come and savings. A switch leaves out what is still to come. The low-money notification uses the same figure. A separate page shows the money available on chosen accounts.
- A person counts by calendar month or from one salary to the next. The choice applies to the overview, the statistics and the budgets, also in the view of the household. Everything else stays on calendar months.
- Members assign a booking to a contract or recurring income in the same space. They can cover one due date or change future terms from the booking date. The record has its own optional category and a payment history.
- People add, confirm, correct or dismiss recurring income. Active estimates count once. The Contracts page compares monthly income, fixed costs and savings and exports the filtered rows as CSV.
- Cashflut shows the payments expected until the end of the month and the fixed costs per month and year, for a person and for the household.
- A person can close their account after a fresh proof. With mail enabled they first verify their address and confirm deletion by email. Another person’s shared accounts and tax records must survive.
- A person downloads their accounts and transactions as CSV and their data as JSON.
- A person marks booked transactions for their tax return, with a kind, a year, a note and receipts, and downloads the marks of a year as a ZIP with a CSV file and the receipts. Nobody else sees the marks, also not in the household.
- A person keeps documents at a contract, and every member of the household sees those of its contracts. Only the current manager can confirm a transfer of documents to a different manager. Deleting an account or profile requires confirmation of the affected documents.
- Receipts, contract documents and account pictures are sealed before Cashflut writes them to an S3 bucket or, during development, to a local folder. Without either store, Cashflut accepts no uploads of these files.
- The web app installs on a phone or computer.
- A person switches push on per device. A message goes out when a consent ends within 14 days, when the last 3 syncs of a connection failed and none succeeded for 24 hours, when a charge is more than twice the usual ones or may be booked twice, when little money is left until the end of the period, when the last day to cancel a contract is at most 14 days away, and when a fixed-term deposit or an offer interest rate ends within 14 days without a follow-up term.
- A person switches each kind of message off for all their devices.
- Every booked transaction has one category or is unsorted. Rules, transfer detection and confirmed automatic sorting can set it, and a value a person sets is never overwritten.
- An account belongs to a person or to the household. Members can add people without giving them access. Each household account has percentage shares. Members compare payments and costs in euros and see outstanding monthly contributions. Joining through a linked invitation keeps the allocation.
- Members see the accounts of the household with all transactions, and never the private accounts of each other.
- A person or household chooses an allowed operator model or its own provider and key. Sending starts only after every current member confirms the recipient.
- After all members confirm automatic sorting, the server can apply an existing category at or above the area’s adjusted score threshold. Other suggestions wait for a person. Each conversation uses one area. The server runs the queries and links the answers to transactions.
- Statistics per month or salary period show income, spending, categories, balances and counterparties for the household and each member. Members choose their share of household activity or their own contributions.
- A person can group names and IBANs across visible accounts for their own statistics. A recipient page shows the counted payments, monthly totals and an average over complete months.
- People link repayments to purchases. Each purchase costs less in its original month. Links across spaces stay private. A payer can match automatically within one space after three confirmations and explicit consent.
- A person and a household set yearly limits or limits per month or salary period for a spending category and see what is spent, what is left, what the period is expected to end at and which limit gets tight.
- A person and a household see their net worth in euros over 13 months.
- A person and a household save toward goals, from the balance of an account or an amount entered by hand, and see what each needs per month, lowered by expected interest on linked accounts, and whether what is usually left is enough.
- A person and a household group spending into projects with an optional period and budget, and see what each costs in total and per category.
- A person and a household see a forecast of their liquid money in euros over 12 months, with confirmed income and costs on their due dates, a range, expected interest and fixed-term deposits returning when their term ends.

## What it does not do

- No shared bank application of the operator: the free access of Enable Banking covers only accounts of the person who registered the application.
- No open registration: the operator decides who gets in, and Cashflut is not a public service.
- No payments: Cashflut only reads.
- Cashflut gives no tax advice. The interest estimate uses entered values and stays separate from private marks and receipts. Cashflut does not check what counts for a tax return.
- No prices of its own and no direct access to a broker: the values of a depot come from Parqet or from the person.
- No refresh of a broker: the person starts it in Parqet.
- No currency trading.
- No combined answers across areas. Each area controls who receives its data.
- A model never writes a figure. The only change its answer can trigger is a reversible assignment to an existing category.
- No visitor statistics: nobody needs them for a private tool.
- No invitations or password resets by email. Invitations appear after sign-in. The operator helps a person who lost every way to sign in.

## Basics

- A space holds accounts. Every person has one personal space. A household is a space with several members. Every account is in exactly one space.
- Every space has its own categories and rules.
- The sign-in data are in a schema of their own, which a database role without access to the finances reaches.
- PostgreSQL row-level security enforces who sees which row, behind the filters of the queries.
- Banks and depots are reached through two separate provider interfaces. Enable Banking is the first for banks, Parqet the first for depots.
- An account has one source of its value at a time. A linked depot value counts once, and the months before the link stay.
- Amounts are exact decimals. Reports use dated ECB rates to add up euros. A missing rate leaves the original amount visible and excludes the booking from totals. A delayed rate corrects the dates it covers.
- A bank entry stands for an imported row with the same day, amount and currency, so the booking is stored once. A row of a file that only resembles a stored one is imported when the person selects it.
- An imported file is read and not kept.
- A push names no amount, bank or counterparty, and the app keeps no bank data on the device.
- Bank keys, session ids, tokens of Parqet, raw bank answers, secrets of authenticator apps, receipts, contract documents and account pictures are sealed with the key of the installation.
