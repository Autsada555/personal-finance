# Financial Rules

> Status: authoritative product rules for implementations and tests. Core ledger, reporting, planning, portfolio, import, and calculator paths enforce the implemented subset; exact coverage and remaining behaviors are tracked in [Implementation Status](implementation-status.md).

This document defines how financial data behaves. It is the source of truth for ledger semantics, calculations, edge cases, and financial invariants. System structure belongs in [System Architecture](architecture.md); tax calculations belong in [Tax Engine](tax-engine.md).

## Conventions

### Ownership, time, and terminology

- Every financial record belongs to exactly one `user_id`. References may connect only records owned by that same user.
- A **posted** transaction affects balances and reports. A **pending** transaction is shown separately and affects only an explicitly labeled projected/available figure. A **void** transaction has no financial effect but remains auditable.
- `transaction_date` is the user's effective local financial date. `posted_at`, `created_at`, and `updated_at` are UTC instants. Period reports group by `transaction_date` in the user's timezone, not by a UTC date derived later.
- An **asset account** has a natural positive balance representing value owned. A **liability account** has a natural positive balance representing value owed.
- `side_multiplier` is `+1` for an asset and `-1` for a liability. An account's contribution to net worth is `natural_balance × side_multiplier`.
- A transaction's public `amount` is a positive magnitude. Direction is determined by transaction type, account side, and posting role. Only explicit adjustment effects and low-level ledger postings may be signed.
- All examples omit exchange conversion unless stated and use exact decimal arithmetic.

### Monetary precision and rounding

Authoritative monetary amounts are stored as `NUMERIC(28,8)`. Rates and investment quantities use `NUMERIC(38,18)`. Domain code uses an arbitrary-precision decimal type; binary floating point is forbidden for authoritative calculations.

Each supported currency has versioned metadata containing its code and allowed minor-unit exponent from `0` through `8`. A posted amount must be exactly representable at that currency's exponent. For example, if THB metadata specifies exponent `2`, `10.25 THB` is valid and `10.257 THB` is not.

Rounding rules:

- Never silently truncate input or imported values.
- User-entered ledger amounts with excess precision are rejected. A UI may offer an explicit rounded value for the user to accept.
- Multiplication, division, allocation, rate conversion, interest, and percentage calculations retain at least 18 fractional digits internally.
- A value is quantized only at a named posting or presentation boundary. The default mode is round-half-to-even unless a versioned domain configuration (such as a tax rule set) requires another mode.
- Allocation residuals are assigned deterministically: sort eligible rows by descending unrounded remainder, then stable UUID, and distribute one smallest currency unit at a time. Allocated values must sum exactly to the source value.
- Display formatting never changes stored values.

**Invariant:** For any allocation, `sum(rounded_parts) = original_amount` exactly.

**Example:** Splitting `10.00 THB` equally three ways produces `3.34`, `3.33`, and `3.33 THB` in deterministic order, not three independently rounded `3.33` values that total `9.99`.

## Accounts and Balances

An account requires a name, type, currency, balance side, opening balance, and opening local date. Supported initial types are cash, bank, savings, current, digital wallet, credit card, investment, loan, and other. Credit-card and loan accounts use liability balance side; other types default to asset but must be validated against allowed type/side combinations.

The ledger is authoritative. `current_balance`, if materialized for performance, is a cache that must carry a ledger version/as-of marker and be reconcilable.

### Calculated balance

**Inputs:** opening natural balance, all non-void posted effects on or before the as-of date, and account currency.

**Formula:**

```text
calculated_natural_balance(as_of)
  = opening_balance
  + Σ posted_account_effects(as_of)
```

An account effect increases or decreases the account's natural balance. Examples: an asset-account deposit is positive, an asset-account withdrawal is negative, a credit-card purchase is positive, and a credit-card payment is negative.

**Edge cases:**

- Pending and void transactions are excluded.
- A transaction before the opening date is rejected unless the opening event is deliberately re-dated in the same command.
- Accounts may have negative asset balances (for example an overdraft) only when the account configuration permits it. Liabilities may become negative only when overpayment/credit balance is allowed.
- A balance query in a currency other than the account currency is a converted report, never a mutation of the account balance.
- Backdated posted changes recompute affected snapshots and caches from that date forward.

**Invariants:**

- A direct API operation may not set `current_balance`.
- Replaying the same idempotent command cannot change a balance twice.
- Reconciliation must prove cached balance equals opening balance plus authoritative posted effects.

**Example:** A THB bank account opens at `1,000.00`, receives posted income of `500.00`, has a pending expense of `200.00`, and a posted expense of `100.00`. Calculated balance is `1,400.00 THB`; a separately labeled projected balance may be `1,200.00 THB`.

## Income and Expenses

Income and expenses use positive magnitudes. Their natural account effects are chosen so the net-worth effect is consistent across asset and liability accounts:

```text
income account_effect  = +amount × side_multiplier
expense account_effect = -amount × side_multiplier
net_worth_effect       = account_effect × side_multiplier
```

Thus income increases net worth and expense decreases net worth whether recorded against an asset or a liability account. Income paid into an asset increases that asset; an expense charged to a credit card increases the liability.

**Inputs:** positive amount, currency matching the account, account, effective date, category, status, and optional merchant/tags.

**Edge cases:** zero and negative public amounts, unsupported currency, NaN/infinity, excess precision, and a currency different from the account are rejected. Foreign-currency purchases on a domestic account must record the actual account-currency posting plus optional original amount and exchange metadata.

**Invariants:** posted income has net-worth effect `+amount`; posted expense has net-worth effect `-amount`; pending/void items have zero realized effect.

**Example:** A `750.00 THB` grocery purchase from a bank account changes the asset natural balance by `-750.00`. The same purchase on a credit card changes the liability natural balance by `+750.00`. Both change net worth by `-750.00`.

## Transfers

A transfer is one logical record with at least two account postings: a source effect and a destination effect. Both accounts must be distinct, active for posting, owned by the same user, and written atomically. Transfers are neither income nor expense.

For a same-currency transfer of amount `A`:

```text
source_effect      = -A × source.side_multiplier
destination_effect = +A × destination.side_multiplier
```

This handles asset-to-asset movement, debt payments, and borrowing while keeping the principal movement neutral to net worth.

**Inputs:** source account/amount, destination account/amount, date, optional rate metadata, and optional fee.

**Formula and invariants:**

```text
principal_net_worth_change
  = source_effect × source.side_multiplier
  + destination_effect × destination.side_multiplier
  = -A + A
  = 0
```

- Both sides share one immutable `transfer_group_id` and commit or roll back together.
- The same account cannot be both source and destination.
- A transfer principal is excluded from income, expense, savings, and spending budgets.
- A fee is a separate linked expense posting and therefore reduces net worth.

**Multi-currency edge case:** source and destination magnitudes may differ, but the command must store the quoted rate, rate convention, date/time, source, and both original amounts. Principal invariance is evaluated in the user's base currency using the stored transfer rate. Any explicit spread or fee is categorized separately; no rate is inferred silently.

**Example:** Paying `5,000.00 THB` from a bank asset to a credit-card liability gives bank effect `-5,000.00` and card effect `-5,000.00`. Net-worth change is `-5,000 - (-5,000) = 0`. A `20.00 THB` fee adds a separate expense and makes total net-worth change `-20.00`.

## Refunds

A refund is a positive magnitude that reverses all or part of a posted expense and should reference that original transaction. It uses the original account, category, merchant, budget, and tax classification by default, with an auditable override if the real refund settles elsewhere.

```text
refund account_effect = +amount × account.side_multiplier
expense_net_for_period = gross_expense - eligible_refunds
```

**Edge cases:**

- A refund may occur in a later reporting or budget period; it reduces expense in the refund's period while retaining a link to the original period.
- Sum of non-void refunds must not exceed the original expense unless an explicit over-refund adjustment with reason is recorded.
- A foreign-currency refund records the actual settlement amount/rate. It does not rewrite the original exchange rate; any difference remains visible as an exchange difference.
- Refunding a split expense allocates against specified original splits. Unspecified partial refunds use the deterministic allocation rule.

**Invariants:** a full same-currency refund has the exact opposite account and net-worth effect of the original expense; it is not income; voiding either record preserves the audit link.

**Example:** A `1,000.00 THB` expense in January and `400.00 THB` refund in February leave lifetime net expense `600.00`. January remains gross expense `1,000.00`; February reports refund `400.00` and net expense `-400.00` for that category, clearly labeled.

## Adjustments

An adjustment corrects a verified opening balance, reconciliation discrepancy, valuation, or data error when no original transaction can be reversed. It requires a signed account effect, reason code, explanation, effective date, and audit actor.

- **Equity adjustment:** affects one account and net worth; used for a documented correction.
- **Reclassification adjustment:** has balanced linked postings and no net-worth change.
- **Investment corporate-action adjustment:** changes quantity/cost-basis metadata under the investment rules, not ordinary cash income/expense.

Adjustments are excluded from income, expense, savings, and budget totals unless explicitly classified by a rule designed for that report. An adjustment must never be an unlabeled shortcut for editing a balance.

**Invariant:** the post-adjustment balance is still opening balance plus ledger effects; no hidden mutable balance delta exists.

## Split Transactions

Splits categorize one parent transaction; they are not additional account postings. Every split has the same currency as the parent and a positive amount.

**Inputs:** parent amount and two or more category/amount allocations.

**Formula:** `Σ split.amount = parent.amount` at exact stored precision.

**Edge cases:** an unsplit remainder, zero/negative split, different currency, duplicate split ID, or over-allocation is rejected. Refunds against a split identify the affected split(s). Editing a posted split is an audited correction and recalculates affected budgets/reports.

**Invariants:** splits never change the parent account effect; report queries count either the parent or its splits, never both; database constraints and application validation protect exact equality within one transaction.

**Examples:** `600 + 300 + 100 = 1,000` is valid. `600 + 300 + 200 = 1,100` for a `1,000` parent is rejected.

## Recurring Transactions

A recurring transaction is a template and schedule, not a financial event. It affects balances only after a concrete occurrence is materialized and posted (or left pending under the user's configuration).

Schedules support daily, weekly, monthly, yearly, and validated custom intervals with `start`, `next_run`, optional `end`, timezone, and status. For a missing calendar day, the default is the last valid day of that month; the occurrence retains the intended local date.

**Invariant:** `(recurring_template_id, scheduled_local_date)` is unique. Worker retries return the already-created occurrence. Pausing prevents future materialization; it does not void past occurrences. Changes apply prospectively unless the user explicitly edits existing occurrences.

**Example:** Monthly rent scheduled for the 31st creates a February occurrence on February's last day. Retrying that job creates no second rent transaction.

## Budgets

A budget defines a currency amount for an overall or category scope and a local-date period. Posted expense splits count on their transaction date; linked refunds reduce spending. Income, transfers, void/pending transactions, ordinary adjustments, and investment principal movements do not count.

For a budget period `p`:

```text
spent(p) = Σ eligible_expenses(p) - Σ eligible_refunds(p)
effective_budget(p) = base_budget(p) + rollover_in(p)
remaining(p) = effective_budget(p) - spent(p)
usage_percent(p) = spent(p) / effective_budget(p) × 100
```

When `effective_budget = 0`, usage percent is `0%` if spent is zero and is undefined/over-budget if spent is positive; the UI must not display infinity. Negative net spending is allowed after refunds and produces remaining above the effective budget.

Overall and category budgets may overlap for display, but must not be summed into a single allowance. A split contributes its split amount to its category budget and the parent total once to an overall budget.

**Example:** A `6,000.00 THB` food budget with `4,250.00` expenses and `200.00` refunds has spent `4,050.00`, remaining `1,950.00`, and usage `67.5%`.

### Budget rollover

Let `prior_remaining = prior_effective_budget - prior_spent` after the prior period is closed:

```text
none:     rollover_in = 0
positive: rollover_in = max(prior_remaining, 0)
full:     rollover_in = prior_remaining
```

Full rollover carries both underspend and overspend; therefore it may reduce the next effective budget. Rollover is calculated in the same currency and within one continuous budget series. The prior result used for rollover is snapshotted at close. A backdated edit reopens/recalculates that period and all later dependent rollover snapshots in one ordered process.

**Invariant:** one closed period contributes to a given next period exactly once.

**Example:** A base budget of `6,000` with prior remaining `1,000` yields next effective budget `6,000` for none and `7,000` for positive/full. If prior remaining is `-500`, none and positive yield `6,000`, while full yields `5,500`.

### Deterministic budget forecast

The baseline forecast is labeled an estimate:

```text
daily_run_rate = spent_to_date / elapsed_days
projected_spending = daily_run_rate × total_days
projected_variance = effective_budget - projected_spending
```

Elapsed days includes the report's local as-of day. Before the first day or with zero elapsed days, no projection is produced. Later historical-pattern models must expose their inputs/version and must not replace actual spending.

## Savings and Savings Rate

Savings measures earned net inflow, not movement among owned accounts.

**Inputs:** posted income and net posted expenses in a reporting period, converted consistently to the report currency using stored historical rates.

```text
net_expenses = gross_expenses - refunds
savings = income - net_expenses
savings_rate = savings / income × 100
```

Transfers, balance adjustments, loan principal, investment purchases/sales, and unrealized valuation changes are excluded. Interest, dividends, and realized investment income are included only when mapped to income under the user's reporting policy; the policy must be consistent within a comparison.

**Edge cases:** if income is zero, savings rate is `null`/not applicable, not infinity or `0%`. Negative income (a correction exceeding income) also yields no rate and is surfaced for review. Negative savings is valid.

**Example:** Income `50,000`, expenses `32,000`, and refunds `2,000 THB` give net expenses `30,000`, savings `20,000`, and savings rate `40%`.

## Goals

A goal has target amount/currency, target date, priority, and status. `current_amount` is derived from posted contribution records, not freely edited.

```text
current_amount = opening_goal_amount + Σ contributions - Σ withdrawals
remaining = max(target_amount - current_amount, 0)
progress_percent = current_amount / target_amount × 100
```

For a zero or negative target, creation is rejected. Progress may exceed `100%` but display can cap the progress bar while retaining the actual percentage. Contributions must use the goal currency or store an explicit historical conversion. A linked transfer to a savings account and a goal contribution are two views of one action; reports must not treat the goal record as an extra cash flow.

Expected completion based on a contribution rate is undefined when the rate is non-positive. Completing/archiving a goal does not alter its linked ledger records.

**Example:** Target `120,000 THB`, opening amount `10,000`, contributions `20,000` and `5,000`, and withdrawal `2,000` produce current `33,000`, remaining `87,000`, and progress `27.5%`.

An emergency-fund suggestion is `average essential monthly expenses × selected target months`. It is a configurable simulation, not mandatory financial advice.

## Bills

A bill is an obligation/reminder template. It has no ledger effect until marked paid through a linked posted transaction. Status is derived where possible:

- `paid` when linked eligible payments meet or exceed amount due;
- `overdue` when unpaid after the local due date;
- `due` on the due date;
- `upcoming` before the due date;
- `skipped` only by explicit user action.

Partial payments sum exactly in the bill currency or use stored conversions. Mark-paid creates/links the transaction and updates bill state atomically with an idempotency key. Autopay is descriptive; the application does not initiate a real payment. Reminder uniqueness is `(bill_occurrence_id, reminder_offset, channel)`.

## Subscriptions

A subscription is a recurring obligation with active, paused, cancelled, or trial state. It affects balances only through linked transactions. Paused/cancelled subscriptions are excluded from future-cost totals after their effective end but remain in history.

For a subscription amount `A`:

```text
monthly_equivalent:
  monthly = A
  yearly  = A / 12
  weekly  = A × 52 / 12
  daily   = A × 365.2425 / 12

annualized_cost = monthly_equivalent × 12
```

Custom cycles use `A × 365.2425 / cycle_days` for annualization and are labeled estimates. Totals in base currency use a declared as-of rate and expose data staleness. Trial entries with no committed price are excluded or reported as unknown, never as zero cost without a label.

## Credit Cards

A credit card is a liability account. Purchases increase natural outstanding balance; refunds and payments reduce it.

```text
current_outstanding = opening_balance + posted_purchases + fees + interest - payments - refunds - credits
available_credit = credit_limit - current_outstanding
statement_remaining = max(statement_balance - eligible_statement_payments, 0)
```

Pending authorizations are excluded from current outstanding but may reduce a separately labeled projected available credit. Available credit may be negative when over limit. A negative outstanding balance represents a card credit when allowed. Payment principal is an internal transfer and does not become an expense; interest and fees are expenses. Minimum payment is metadata and must not be presented as a recommendation.

**Example:** Limit `50,000`, posted outstanding `12,000`, pending purchase `1,000`: current available credit is `38,000`; projected available credit is `37,000`.

## Debts and Debt Payments

A debt's remaining principal derives from its opening principal and posted principal movements:

```text
remaining_principal = original_principal + additional_draws - Σ principal_paid - principal_adjustments
payment_total = principal_component + interest_component + fee_component
```

Principal payment is a transfer-like reduction in liability and does not reduce net worth by itself. Interest and fees are expenses. Components must sum exactly to the payment. If the split is unknown, record the total as unapplied/unknown allocation and do not fabricate principal, interest, or fees.

Negative interest rates, overpayments, capitalization, variable rates, late fees, and forgiven debt require explicit events. Remaining principal cannot silently fall below zero; an overpayment becomes a separate credit/refund state.

### Amortization simulation

For fixed-rate end-of-period payments:

```text
periodic_rate r = nominal_annual_rate / periods_per_year
payment = P × r × (1 + r)^n / ((1 + r)^n - 1)
interest_k = opening_balance_k × r
principal_k = payment_k - interest_k
closing_balance_k = opening_balance_k - principal_k
```

When `r = 0`, `payment = P / n`. The final payment is adjusted by the smallest currency units necessary to make closing principal exactly zero. Unsupported compounding conventions, irregular periods, variable rates, or fees must be explicit inputs or the calculator must decline the simulation. Results are labeled **Simulation only**.

Snowball orders eligible debts by smallest balance, avalanche by highest effective rate, and custom by a user-defined stable order. Minimum obligations are paid first; extra payment follows the chosen order. Ties use stable UUID order. Simulations never mutate actual debt records.

## Assets and Liabilities

Tracked non-account assets store category, purchase value, current estimated value, currency, valuation date, and source. Tracked liabilities store the amount owed with the same valuation metadata. Estimated values are labeled and are not presented as liquid cash.

For as-of reporting, use the latest non-future valuation at or before the as-of instant. Missing or stale valuations are reported as unknown/stale according to a configurable threshold; they are not silently carried forward as current.

Account-backed cash, debt, and investment value must be linked to or excluded from manual assets/liabilities so net worth does not double count the same economic item.

## Investments

Investment activity tracks portfolios; it never executes trades. Supported events include buy, sell, dividend, interest, fee, cash deposit/withdrawal, and split adjustment. Quantity, price, fees, trade currency, settlement currency, and date are exact decimals with recorded conversion where needed.

### Holdings and FIFO cost basis

FIFO is the authoritative initial disposal method. Each buy creates a lot:

```text
lot_quantity = bought_quantity
lot_total_cost = bought_quantity × unit_price + allocated_buy_fees
lot_unit_cost = lot_total_cost / lot_quantity
```

A sell consumes oldest available lots first:

```text
cost_basis_sold = Σ(consumed_quantity × source_lot_unit_cost)
net_proceeds = sell_quantity × sell_price - allocated_sell_fees
realized_gain_loss = net_proceeds - cost_basis_sold
remaining_quantity = Σ unconsumed_lot_quantity
remaining_cost_basis = Σ unconsumed_lot_cost
average_cost_display = remaining_cost_basis / remaining_quantity
```

**Edge cases:** a sell exceeding available quantity is rejected unless a separately supported short position exists. Zero quantity is rejected. Partial lots preserve unrounded unit cost. Corporate splits multiply quantities and divide unit costs so total basis is unchanged, subject only to an explicit cash-in-lieu event. Changing cost-basis methodology is a future migration, not a reinterpretation of historical results.

**Example:** Buy 10 shares at `100` plus `10` fee (basis `1,010`), then 5 at `120` plus `5` fee (basis `605`). Sell 12 at `150` with `12` fee. FIFO basis sold is `1,010 + 2 × 121 = 1,252`; net proceeds are `1,788`; realized gain is `536`. Three shares remain with basis `363`.

### Valuation and gains

```text
current_value = quantity_held × selected_price
unrealized_gain_loss = current_value - remaining_cost_basis
```

The price record must include currency, timestamp, and source. Manual prices are valid and labeled. Stale prices are never labeled real-time. Cross-currency valuation uses the selected historical/as-of exchange rate and exposes its timestamp.

### Dividends

```text
net_dividend = gross_dividend - tax_withheld - fees
```

All components share a currency or carry explicit conversion data. Gross dividend is investment income for gross-income reports; withholding is a tax prepayment/credit only if the selected tax rules and user classification make it eligible. Net cash received changes the settlement account. Reinvested dividends record both the dividend and a buy so income and basis remain auditable without double-counting cash.

## Cash Flow

Cash flow covers cash and cash-equivalent asset accounts selected by policy. It is not identical to savings or profit.

```text
opening_cash = Σ selected account balances immediately before period
external_inflows = Σ posted external receipts into selected accounts
external_outflows = Σ posted external payments from selected accounts
closing_cash = opening_cash + external_inflows - external_outflows
```

Transfers between selected owned accounts are eliminated. A transfer across the selection boundary appears once as an inflow or outflow, clearly identified as an internal-boundary movement. Investment buys/sells, loan proceeds/principal, and asset purchases are classified as investing/financing cash flow, while income and expenses are operating cash flow. The categories must reconcile to the change in selected cash.

**Invariant:** `opening_cash + net_cash_flow = closing_cash` after currency conversion and explicit rounding residuals.

**Example:** Move `5,000 THB` from Bank A to Bank B, both selected cash accounts: cash-flow effect is zero. Move it to an unselected brokerage cash account: selected cash flow shows one `5,000` investing outflow.

## Net Worth

Net worth at an as-of instant includes each economic item exactly once:

```text
account_net_value = Σ(asset natural balances) - Σ(liability natural balances)
manual_net_value = Σ(non-account asset values) - Σ(non-account liability values)
net_worth = account_net_value + manual_net_value
```

Investment account value uses cash plus latest eligible security valuations, without also adding duplicate manual holdings. All values are converted to the report base currency using the rate policy below.

**Edge cases:** missing rates or valuations produce an incomplete result with excluded-item details; they do not become zero. Pending transactions are excluded unless the report is explicitly projected. Archived records remain included historically and currently if they retain value. Voids are excluded.

**Invariants:** an internal transfer of principal between accounts owned by the same user does not change total net worth; asset/liability links prevent double counting; a historical snapshot preserves its valuation and rate provenance.

**Example:** Assets `200,000 THB`, card debt `20,000`, loan `80,000`, and a separately tracked vehicle estimated at `300,000` give net worth `400,000 THB`, provided the vehicle is not already represented by another asset record.

## Multi-Currency and Exchange Rates

Every monetary record stores its original amount and ISO-style currency code. Converted analytics additionally store or reference rate, rate date/time, provider/manual source, and rate convention. No rate is silently assumed, including `1.0` between distinct currencies.

The canonical convention is:

```text
rate(base, quote) = quote currency units for 1 base currency unit
quote_amount = base_amount × rate(base, quote)
base_amount = quote_amount / rate(base, quote)
```

Rates must be positive. Same-currency conversion uses exact `1` and needs no provider. If only an inverse rate exists, invert using high precision before final quantization. Triangulation is allowed only when the complete path and timestamps are stored; prefer the shortest verified path and reject cycles.

### Rate selection

- Transaction reports use the immutable rate captured for that transaction/date.
- As-of balance/net-worth reports use the latest eligible rate at or before the as-of cutoff, subject to staleness policy.
- A manual rate is acceptable and labeled `manual`.
- A missing or stale rate yields an incomplete calculation warning and itemized exclusions; it never falls back invisibly to a current rate.
- Historical reports do not change when a provider later publishes a new rate. Revaluation is an explicit new report/snapshot version.

**Example:** With `rate(USD, THB) = 35.50`, `100.00 USD` converts to `3,550.00 THB`. The report stores `100.00 USD`, rate `35.50`, result `3,550.00 THB`, rate timestamp, and source.

## Archived and Corrected Financial Data

Accounts and categories with history are archived, not physically deleted. Archived accounts reject new ordinary postings but remain in balances and historical reports; controlled correction/reversal operations remain possible. Archived categories remain on historical splits and are unavailable for new entries unless restored.

Posted transaction deletion is implemented as voiding or a linked reversal with an audit record. If a transaction has downstream links (refund, transfer, bill payment, goal contribution, tax mapping), the correction command must update or invalidate those links atomically. Physical erasure is reserved for legally required account deletion under a documented retention process and must not leave inconsistent aggregates.

**Invariant:** archiving never changes a historical total by itself.

## Duplicate Transactions

Exact duplicates are prevented with a scoped unique source identity such as `(user_id, account_id, source, external_transaction_id)`. Commands that can be retried also use an idempotency key scoped to user and operation.

When no stable source ID exists, a duplicate fingerprint may include normalized account, local date, exact amount/currency, external reference, and normalized description. Similarity is evidence, not proof.

- Exact, trusted identity collision: do not insert; return the existing record/result.
- High-confidence heuristic match: mark `suspected_duplicate` and require confirmation.
- Ambiguous match: import preview shows both rows; never delete or merge automatically.
- A user-confirmed legitimate repeat stores an explicit override linked to the candidate pair so later scans do not repeatedly flag it.

Duplicates are excluded only if they were never committed or are explicitly voided; a suspicion flag alone does not alter balances.

## CSV Import Behavior

CSV import is a staged, atomic-per-confirmed-batch workflow:

```text
upload → parse → map → normalize → preview → validate → deduplicate → confirm → commit
```

### Inputs and mapping

The user maps date, description, and either a signed amount or debit/credit columns; optional fields include balance, reference, and source transaction ID. An import profile stores institution-specific mapping, delimiter, encoding, date format, decimal separator, sign convention, header handling, timezone, and account—not credentials.

### Validation and normalization

- Preserve the original file checksum and immutable raw row text/number for audit, subject to retention policy.
- Parse decimals and dates according to the confirmed profile; do not guess an ambiguous `01/02/2026` date or decimal convention without preview confirmation.
- If signed amount and debit/credit are both mapped, they must agree. A row with both non-zero debit and credit is rejected unless the profile explicitly defines that format.
- Amount `0`, NaN/infinity, unsupported currency, excess precision, missing required fields, invalid date, and dates outside allowed bounds are row errors.
- CSV formulas are treated as text on input, and exported spreadsheet-like files escape cells beginning with `=`, `+`, `-`, or `@` to prevent formula injection.
- Uploaded balance columns are reconciliation hints, never direct balance writes.

### Confirmation and atomicity

Preview performs no ledger writes. On confirmation, valid selected rows are inserted through the normal transaction application service. The batch records total, successful, failed, skipped, and duplicate counts plus per-row decisions.

The default commit mode is atomic for all selected valid rows: any unexpected database failure rolls back the batch. Known invalid rows must be resolved or explicitly excluded before confirmation. Repeating confirmation with the same `(import_id, row_number)` uniqueness keys creates no duplicate transactions.

**Example:** A 100-row file contains 96 valid new rows, two exact source-ID duplicates, one ambiguous likely duplicate, and one invalid decimal. Preview shows all decisions. The user must resolve/exclude the ambiguous and invalid rows; confirming the 96 selected rows creates exactly 96 transactions, while retrying confirmation creates zero additional records.

## Cross-Cutting Financial Invariants

The following must be enforced in domain services and backed by database constraints wherever possible:

1. Authoritative money calculations never use binary floating point.
2. A posted ledger effect belongs to the same user and currency context as its account and parent transaction.
3. Internal transfer principal does not change net worth, income, expense, savings, or overall budget spending.
4. Both sides of a transfer and its audit/idempotency records commit atomically.
5. Split totals equal the parent exactly and create no additional account effect.
6. A full refund exactly reverses the eligible economic effect of its original expense.
7. Pending and void transactions do not affect realized balances or realized reports.
8. Archived records remain in historical reports.
9. Cached totals can be rebuilt from authoritative records and reconciled.
10. Missing rates, prices, or classifications are surfaced as incomplete data rather than guessed.
11. Recurring jobs, imports, reminders, bill payments, and retried commands cannot create duplicate financial effects.
12. All dashboard and report totals call shared domain calculation services; handlers and frontend components do not reimplement formulas.

Changes to any rule in this document require corresponding domain tests and, when the implementation exists, an update to [Implementation Status](implementation-status.md). Tax-only behavior remains governed by [Tax Engine](tax-engine.md).
