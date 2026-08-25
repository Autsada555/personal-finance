# Tax Engine

> Status: the deterministic schema-`1.0` engine and estimate persistence are implemented. No jurisdiction rule set is bundled, externally verified, active, or claimed legally current; see [Implementation Status](implementation-status.md).

This document is the source of truth for tax-estimation architecture, rule selection, calculations, configuration, verification, testing, and disclaimers. General ledger and monetary behavior belongs in [Financial Rules](financial-rules.md); deployment and service boundaries belong in [System Architecture](architecture.md).

## Scope and Safety

The tax engine estimates personal tax from user-classified inputs. The initial intended jurisdiction is Thailand, but this document deliberately contains no Thai rates, caps, allowances, or other claims of current law. A jurisdiction may become available only after its rule set is sourced, independently reviewed, dated, and activated.

The engine does not file a return, determine legal residency, give legal/tax advice, invent a classification, or silently treat every transaction as taxable. It produces a reproducible estimate with jurisdiction, tax year, rule version, source metadata, verification date, input assumptions, exclusions, and a bracket-by-bracket explanation.

The UI and every exported estimate must display this Thai disclaimer:

> ผลการคำนวณเป็นเพียงการประมาณการ<br>
> ไม่ถือเป็นคำแนะนำทางภาษี กฎหมาย หรือการเงินจากผู้เชี่ยวชาญ<br>
> โปรดตรวจสอบข้อมูลกับหน่วยงานหรือผู้เชี่ยวชาญที่เกี่ยวข้องก่อนยื่นภาษีจริง

English presentation must carry the equivalent meaning: the calculation is an estimate, is not professional tax/legal/financial advice, and must be checked with the relevant authority or a qualified professional before filing.

## Architecture

Changing tax law is data, not application branching. Application code supplies a small, stable evaluation vocabulary; versioned `TaxRuleSet` configuration supplies jurisdiction-specific values and composition.

```mermaid
flowchart LR
    UI[Tax UI / API client] --> APP[Tax application service]
    APP --> SELECT[Rule-set selector]
    APP --> INPUT[Input classifier and validator]
    SELECT --> RULES[(Immutable versioned rule sets)]
    INPUT --> ENGINE[Deterministic decimal evaluator]
    RULES --> ENGINE
    ENGINE --> RESULT[Calculation trace and estimate]
    RESULT --> SNAP[(Immutable estimate snapshot)]
    RESULT --> UI
    EVIDENCE[(Private evidence storage)] --> INPUT
```

The implemented tax module contains an authenticated application service, active-rule repository, strict selector/validator, pure decimal evaluator, and immutable estimate snapshots. The broader target boundaries are:

- **Application service:** authorizes the current user, selects the rule set, freezes inputs, runs the evaluator, and persists the result.
- **Rule-set registry:** validates schemas, enforces immutability/version uniqueness, and resolves one eligible rule version deterministically.
- **Input classifier:** the current API accepts explicit pre-classified code/value maps and rejects codes absent from the rule document. Persistent user-confirmed mappings from ledger records are future work.
- **Evaluator:** performs ordered decimal operations using allow-listed expression primitives. It has no network, filesystem, clock, or database access.
- **Explanation builder:** the current result emits stage totals, bracket slices, rule provenance, configured rounding, completeness, and the disclaimer. Per-input inclusion/exclusion traces and warnings are future schema work.
- **Repository:** stores rule metadata/configuration, user inputs, evidence references, and immutable estimate snapshots.

The tax module does not currently read ledger records or supporting documents. A future integration may read user-confirmed totals but cannot reinterpret ordinary transactions without an explicit mapping; evidence upload remains disabled until the storage security boundary in [System Architecture](architecture.md) is implemented.

## Jurisdiction Model

A jurisdiction identity is a structured key, not free text:

| Field | Meaning |
| --- | --- |
| `country_code` | ISO 3166-1 alpha-2 country code, initially `TH` |
| `authority_code` | National or subnational tax authority code |
| `tax_regime` | Personal-income or another explicitly supported regime |
| `residency_class` | User-confirmed class used by the rules |
| `filing_status` | Optional rule-defined status |

The user selects/confirms jurisdiction and required statuses for each tax year. The engine does not infer tax residence from profile timezone, nationality, IP address, account currency, or current location. If a rule requires facts the user has not supplied, calculation stops or returns an explicitly incomplete scenario; it never guesses.

Joint, household, expatriate, treaty, or multiple-jurisdiction behavior is unsupported until represented by a verified rule-set schema and dedicated tests. Separate estimates must not be summed as if they were an official combined liability.

## Tax-Year Selection

Tax year is a required input. It is determined from the tax event's legally relevant date under the selected rule set, usually the user's local income/entitlement date—not the date the estimate is run or the transaction is imported.

Selection order:

1. Accept the user-confirmed jurisdiction, regime, residency/filing facts, and tax year.
2. Find rule sets with exactly those identity fields and `tax_year`.
3. Require the relevant event dates to fall within the rule set's effective coverage when that rule uses effective dates.
4. Exclude `draft`, `retired`, invalid, unverified, or future-activation rule sets from production selection.
5. If the caller pins a version, use that exact active version or fail.
6. Otherwise select the active version with the highest semantic version according to the registry's activation record, not file order or upload time.
7. If zero or multiple equally eligible versions remain, do not calculate; return a configuration error for review.

An estimate is permanently linked to the exact rule-set ID and content checksum. Rerunning after a rule update creates a new estimate version and shows the difference; it does not mutate the earlier estimate.

**Example:** An estimate run in 2028 for income legally recognized in tax year 2026 selects the verified 2026 rules, not the latest 2028 rules.

## Rule-Set Lifecycle and Versioning

`TaxRuleSet` includes:

```text
id
schema_version
country_code
authority_code
tax_regime
residency_class / filing_status applicability
tax_year
effective_from / effective_to
semantic_version
status: draft | verified | active | retired
currency_code
rules_document
content_checksum
source_references[]
verified_at
verified_by
approved_at
approved_by
supersedes_rule_set_id
change_summary
created_at
```

Published rule sets are immutable. A legal clarification, source correction, or software-compatible value change creates a new semantic version. A schema change increments `schema_version` and requires a migration/compatibility adapter. Content checksums cover a canonical serialized rule document and source metadata.

Lifecycle:

```mermaid
stateDiagram-v2
    [*] --> Draft
    Draft --> Verified: source review + tests pass
    Verified --> Active: independent approval
    Active --> Retired: superseded or withdrawn
    Draft --> Draft: revision creates new draft content
    Active --> Active: estimates remain pinned to immutable version
```

The system never edits an active document in place. Retiring a rule prevents new unpinned estimates but preserves every historical estimate and its reproducibility.

## Rule Configuration Format

Rule documents are validated JSON (YAML may be an authoring format but must compile to canonical JSON). Configuration is declarative and limited to a versioned expression vocabulary such as `sum`, `subtract`, `multiply`, `min`, `max`, `clamp`, `lookup`, `progressive_brackets`, and explicit rounding. Arbitrary code, SQL, template execution, or network lookups are forbidden.

The following non-operative `ZZ-DEMO` example illustrates structure only; it is fictional and must never be activated as law:

```json
{
  "schema_version": "1.0",
  "jurisdiction": {
    "country_code": "ZZ",
    "authority_code": "DEMO",
    "tax_regime": "personal_income",
    "tax_year": 2099
  },
  "version": "1.0.0",
  "currency": "ZZD",
  "effective_period": {
    "from": "2099-01-01",
    "to": "2099-12-31"
  },
  "rounding": {
    "intermediate_scale": 18,
    "final_scale": 2,
    "mode": "half_even"
  },
  "income_categories": [
    {"code": "EMPLOYMENT", "treatment": "assessable"}
  ],
  "expense_deductions": [
    {
      "code": "EMPLOYMENT_EXPENSE",
      "basis": "income:EMPLOYMENT",
      "calculation": {"type": "rate_with_cap", "rate": "0.10", "cap": "1000.00"}
    }
  ],
  "allowances": [
    {"code": "PERSONAL_DEMO", "calculation": {"type": "fixed", "amount": "500.00"}}
  ],
  "deductions": [],
  "brackets": [
    {"lower_inclusive": "0.00", "upper_exclusive": "10000.00", "rate": "0.00"},
    {"lower_inclusive": "10000.00", "upper_exclusive": null, "rate": "0.10"}
  ],
  "credits": [],
  "withholding": {"eligible_codes": ["EMPLOYMENT_WITHHOLDING"]},
  "sources": [
    {
      "title": "Fictional demo source",
      "publisher": "Example authority",
      "url": "https://invalid.example/rules",
      "published_at": "2098-12-01",
      "accessed_at": "2098-12-02",
      "locator": "section demo",
      "checksum": "sha256:..."
    }
  ]
}
```

### Implemented compiled rule document schema 1.0

The illustrative authoring shape above is not loaded directly. The implemented registry reads jurisdiction, effective period, semantic version, status, currency, checksum, reviewer, and verification date from `tax_rule_sets` columns. It requires the column `schema_version` and the document's `schema_version` to both equal `1.0`. `source_references` is a separate JSON array; every active source must have non-empty title, publisher, URL/reference, locator, and checksum.

The compiled `rules_document` uses this exact shape. This example remains fictional:

```json
{
  "schema_version": "1.0",
  "rounding": {"final_scale": 2, "mode": "half_even"},
  "income_codes": ["EMPLOYMENT"],
  "withholding_codes": ["EMPLOYMENT_WITHHOLDING"],
  "expense_rules": [
    {"code": "EMPLOYMENT_EXPENSE", "income_code": "EMPLOYMENT", "rate": "0.10", "cap": "1000.00"}
  ],
  "allowances": [
    {"code": "PERSONAL_DEMO", "amount": "500.00"}
  ],
  "deduction_caps": {"DEMO_DEDUCTION": "1000.00"},
  "brackets": [
    {"lower_inclusive": "0.00", "upper_exclusive": "10000.00", "rate": "0.00"},
    {"lower_inclusive": "10000.00", "upper_exclusive": null, "rate": "0.10"}
  ],
  "non_refundable_credits": {"DEMO_CREDIT": "100.00"},
  "refundable_credits": {"DEMO_REFUNDABLE": "50.00"}
}
```

Schema `1.0` validates strict numeric `major.minor.patch` versions, contiguous ordered brackets with one open final bracket, unique classification/rule codes, configured cross-references, non-negative caps/amounts, rates from zero through one, effective-period order, source metadata, verification metadata, and supported rounding. Accepted rounding modes are `half_even`, `half_up`, and `truncate`, with scale `0` through `8`. Every submitted income, deduction, credit, and withholding code must be declared by the selected rule; unknown codes fail rather than being silently included or ignored.

The richer expression vocabulary, shared/group caps, actual-expense evidence, foreign-currency conversion policy, per-input trace, field-level source links, approval signatures, and classification UI described elsewhere in this document are target capabilities, not part of compiled schema `1.0`.

## Source and Reference Metadata

Every substantive rule value must be traceable to one or more sources. Prefer primary authority material: enacted legislation, official gazette, official revenue authority publications, and official forms/instructions. Secondary professional summaries may assist review but cannot be the sole source for activation when a primary source is available.

Each source record includes title, issuing authority, canonical URL or private archive reference, publication/effective dates, retrieval timestamp, document language, exact section/page/paragraph locator, content checksum, and reviewer notes. A rule field may carry `source_ids` so a reviewer can trace a particular bracket, cap, allowance, or credit.

`verified_at` means a named reviewer checked the configured values against the cited source on that date. It does not guarantee the law is still current. The product must display both `verified_at` and a stale-verification warning based on policy. Missing source, locator, checksum, reviewer, or verification date keeps the rule set out of `active` state.

## Tax Inputs and Classification

Supported input families include salary, bonus, freelance, business, interest, dividends, rental, and other explicitly mapped income; actual/standard expenses; allowances; deductions; credits; and withholding. Rule configuration defines available codes and required evidence metadata.

- Source financial transactions are not taxable merely because they are income in a cash-flow report.
- Users explicitly classify or approve mapping rules for tax treatment.
- Transfers, loan proceeds, refunds, and balance adjustments default to `unclassified`, not taxable or deductible.
- Negative inputs are rejected unless a named rule explicitly supports corrections and defines their limits.
- Duplicate source linkage is prohibited: one source item cannot contribute twice to the same stage/estimate.
- Evidence metadata does not establish eligibility by itself. Eligibility follows the selected rule and user-confirmed facts.
- Missing classification remains an itemized exclusion/warning and makes completeness visible.

Each estimate snapshots normalized inputs with source IDs, original currency, conversion provenance, classification code, claimed amount, eligible amount, and exclusion reason.

## Calculation Pipeline

The evaluator processes ordered stages and returns exact decimal results plus a trace:

```mermaid
flowchart TD
    A[Classified gross inputs] --> B[Assessable income by category]
    B --> C[Allowed category expense deductions]
    C --> D[Net assessable income]
    D --> E[Allowances and deductions with caps]
    E --> F[Taxable income, floored at zero]
    F --> G[Progressive brackets]
    G --> H[Tax before credits]
    H --> I[Non-refundable and refundable credits]
    I --> J[Estimated tax liability]
    J --> K[Eligible withholding/prepayments]
    K --> L[Estimated amount due or refund]
```

The general model is:

```text
assessable_income
  = Σ included gross income amounts after rule-defined exemptions/inclusions

allowed_expenses
  = Σ min(rule_calculated_expense, category_cap, remaining_shared_cap)

net_assessable_income
  = max(assessable_income - allowed_expenses, 0)

allowed_deductions
  = Σ min(eligible_claim, item_cap, remaining_group_cap, remaining_income_limit)

taxable_income
  = max(net_assessable_income - allowances - allowed_deductions, 0)

tax_before_credits
  = progressive_tax(taxable_income) + configured_surcharges

non_refundable_credit_used
  = min(eligible_non_refundable_credits, tax_before_credits)

tax_after_non_refundable_credits
  = tax_before_credits - non_refundable_credit_used

estimated_settlement
  = tax_after_non_refundable_credits
    - eligible_refundable_credits
    - eligible_withholding
```

`estimated_settlement > 0` is estimated due; `< 0` is estimated refund magnitude; `= 0` is no estimated settlement. Configuration may define additional ordered stages, but every stage must name its inputs and output and use an allow-listed operation. Final rounding occurs exactly where the rule set specifies.

### Allowances, deductions, and expense deductions

An **expense deduction** reduces a configured category's assessable income under a standard-rate, fixed, actual-expense, or rule-defined method. An **allowance** is a rule-determined reduction based on user facts. A **deduction** is a claimed eligible amount, often subject to item/group/percentage caps.

For a rate-with-cap expense:

```text
calculated = eligible_category_income × configured_rate
allowed = min(calculated, configured_cap)
```

For an actual-or-standard choice, the rule configuration states whether the engine chooses the greater/lesser method or requires explicit user election. Shared caps consume capacity in a configured, deterministic priority order. Cap application returns claimed, eligible-before-cap, allowed, disallowed, and reason values.

**Edge cases:** a deduction cannot reduce the applicable base below zero unless the rule explicitly defines carryforward/refundability. Unused amounts do not carry to another year unless a verified rule defines duration, ordering, and source tracking. Unsupported documents or missing facts mark the claim incomplete rather than eligible.

## Progressive Tax Brackets

Brackets are ordered intervals with inclusive lower bound, exclusive upper bound (or no upper bound for the final bracket), and decimal rate.

For taxable income `T` and bracket `i`:

```text
width_i = upper_i - lower_i
taxable_slice_i = max(min(T - lower_i, width_i), 0)
tax_i = taxable_slice_i × rate_i
progressive_tax(T) = Σ tax_i
```

For the open-ended final bracket, `taxable_slice = max(T - lower, 0)`. Income exactly at an upper boundary is not taxed in the next bracket. Brackets must be contiguous unless the configuration explicitly models a gap as a zero-rate bracket.

## Credits and Withholding Tax

Non-refundable credits can reduce tax only to zero. Refundable credits may reduce the final settlement below zero only when explicitly marked refundable by the selected rules. Credits may have their own caps, ordering, eligibility predicates, and shared groups.

Withholding records include income source link, gross amount, withholding amount, date, payer metadata, document reference, currency/rate provenance, and classification code. Withholding is a prepayment/credit against settlement; it does not reduce taxable income and is not an expense. Only eligible, non-duplicate withholding within the tax year is applied.

**Invariant:** withholding changes estimated due/refund but not `tax_before_credits` or bracket allocation.

## Effective Tax Rate

The displayed effective tax rate uses tax liability after non-refundable credits but before withholding/prepayments:

```text
effective_tax_rate
  = tax_after_non_refundable_credits / assessable_income × 100
```

The denominator and numerator labels must be shown. When assessable income is zero or negative, the rate is `null`/not applicable. Refundable credits and withholding are excluded from the numerator because they are settlement items; an additional net-settlement ratio may be shown only under a distinct label.

## Exchange Rates and Rounding

Tax inputs retain original currency and use a rule-approved conversion policy. The rule set must specify permitted rate sources, relevant date, fallback behavior, and rounding stage. The engine uses the canonical rate convention and exact decimal behavior in [Financial Rules](financial-rules.md).

A missing required historical rate makes the estimate incomplete. The engine does not use today's rate silently. Updating a rate creates a new input/estimate snapshot; it does not mutate a filed or historical estimate.

Compiled schema `1.0` applies its configured mode/scale to each bracket's tax, non-refundable credit used, tax after credits, refundable-credit total, withholding total, and final settlement. It returns the rounding mode and scale, but not yet every pre-rounded intermediate. A future schema that changes rounding boundaries must increment the schema version and add golden boundary tests; it must not reinterpret historical snapshots.

## Calculation Examples

All values below use the fictional `ZZ-DEMO` structure above. They illustrate engine behavior only and are not rules for Thailand or any real jurisdiction.

### Progressive bracket example

Assume assessable income `20,000.00 ZZD`, allowed expense `1,000.00`, allowance `500.00`, no other deduction, a zero rate through `10,000.00`, and `10%` thereafter.

```text
net assessable income = 20,000 - 1,000 = 19,000
taxable income = 19,000 - 500 = 18,500
first bracket tax = 10,000 × 0% = 0
second bracket tax = (18,500 - 10,000) × 10% = 850
tax before credits = 850.00 ZZD
```

With non-refundable credit `100.00` and withholding `300.00`:

```text
tax after non-refundable credit = 850 - 100 = 750
estimated settlement = 750 - 300 = 450 due
effective tax rate = 750 / 20,000 × 100 = 3.75%
```

### Deduction-cap example

If an eligible claimed deduction is `1,500.00` and its cap is `1,000.00`, the trace records claimed `1,500.00`, allowed `1,000.00`, disallowed `500.00`, and reason `ITEM_CAP`. The calculation never alters the original claim.

### Zero-income example

With no assessable income and no rule-defined refundable credit, taxable income and tax are zero, effective tax rate is not applicable, and withholding (if valid) appears as an estimated refund/prepayment result rather than negative tax. The result remains marked incomplete if required income classifications are unresolved.

## Result Contract and Auditability

The target result contract requires:

- estimate ID and calculation timestamp;
- jurisdiction, tax regime, tax year, residency/filing assumptions;
- rule-set ID, semantic/schema versions, content checksum, status, and last verified date;
- input snapshot checksum and per-input classification/provenance;
- assessable income, allowed expenses, allowances, deductions, taxable income;
- tax by bracket, tax before credits, each credit, withholding, and estimated due/refund;
- effective tax rate with numerator/denominator definition;
- rounding/rate provenance, exclusions, warnings, completeness state, and disclaimer.

Compiled schema `1.0` currently returns estimate ID/time, rule-set ID, jurisdiction/regime/residency/filing status, tax year, schema and semantic versions, active status, content checksum, verification date, currency, stage totals, bracket slices, credits, withholding, settlement, effective rate, rounding mode/scale, completeness, and disclaimer. Per-input provenance, exclusions/warnings, exchange-rate provenance, and a dedicated tax UI/export rendering remain future work.

Every calculation creates a new input/result snapshot linked to the exact rule-set ID; it does not mutate an older estimate. Any future rule-management write path must add audit events without copying sensitive documents or unnecessary values into operational logs.

## Update Process When Tax Laws Change

1. **Monitor:** identify a primary-source legal or administrative change and record publication/effective dates.
2. **Scope:** determine affected jurisdictions, years, statuses, configuration fields, forms, calculations, and user disclosures.
3. **Draft:** copy the prior rule set into a new immutable draft version; update values and field-level source links. Never patch an active version.
4. **Validate:** run schema, semantic, bracket continuity, reference, checksum, effective-date, and migration checks.
5. **Test:** add source-derived boundary/golden cases and run the complete historical rule-version regression suite.
6. **Review:** have a second qualified reviewer compare every changed value and interpretation with primary sources. Record `verified_by` and `verified_at`.
7. **Approve:** a separate authorized approver signs the checksum and schedules activation. Four-eyes review is required for production.
8. **Stage:** calculate anonymized/synthetic comparisons against the previous version and inspect unexpected differences.
9. **Activate:** activate only for its eligible tax year/effective interval; retain the previous version for pinned historical calculations.
10. **Communicate:** show affected users the new version, verification date, change summary, and option to rerun an estimate.
11. **Audit:** archive source copies/checksums, approval records, test evidence, and rollback instructions.

If a published rule is discovered to be wrong, deactivate it for new calculations, publish a corrected version, flag affected estimates, and invite recalculation. Do not rewrite old result snapshots. If current law cannot be verified, the tax feature for that rule remains unavailable or visibly draft; core finance remains usable.

## Test Strategy

### Unit and property tests

- Zero, negative-invalid, and extremely large inputs within storage limits.
- Every lower/upper bracket boundary, one smallest unit below/above, and the open-ended highest bracket.
- Expense rate/fixed/actual methods, item caps, percentage caps, shared caps, priority ordering, and zero remaining capacity.
- Allowance and deduction interactions; taxable-income floor at zero.
- Non-refundable credit floor, refundable credits, withholding below/equal/above liability, and duplicate withholding rejection.
- Effective-rate zero denominator and rounding at every configured boundary.
- Currency conversion, missing/stale rate, inverse rate, and stored rate provenance.
- Invariants such as monotonic tax before credits for increasing taxable income under non-negative marginal rates.

### Configuration and version tests

- Schema compatibility, unknown expression rejection, unique codes, valid references, bracket order/continuity, non-overlap, effective dates, and checksum stability.
- Exact selection by jurisdiction/year/status/version; no eligible version; ambiguous version; pinned retired historical version; future rule not selected.
- Published rule immutability and estimate reproducibility after a new rule becomes active.
- Source metadata, reviewer separation, verification timestamp, and activation gates.

### Golden, integration, and security tests

- Golden cases transcribed from official examples for each activated rule version, with source locator and expected trace. No rule can activate without them.
- API integration from user input through snapshot persistence/export and deterministic rerun.
- User A cannot read/change User B's inputs, documents, rules-private metadata, estimates, or exports.
- Documents reject invalid MIME, excessive size, path traversal, and unauthorized download.
- Historical snapshots remain unchanged after configuration, rate, or source updates.

### Independent verification

Before production activation, compare representative cases and every boundary with an independently implemented spreadsheet/calculator or qualified manual computation. Record the tool/version, reviewer, cases, tolerances, and discrepancies. A third-party calculator is corroboration, not the source of law.

## Required UI Disclosures

Every estimate view—not only a help page—shows:

```text
Jurisdiction
Tax year used
Rule version
Last verified date
Estimate completeness and missing classifications
Rate/rounding assumptions when relevant
Required disclaimer
```

If verification is missing/stale, show a prominent warning. Wording such as “official,” “guaranteed,” “legally current,” or “ready to file” is prohibited unless a future, separately approved legal/compliance process explicitly supports that claim.
