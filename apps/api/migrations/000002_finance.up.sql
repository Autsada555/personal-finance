CREATE TABLE accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    account_type TEXT NOT NULL CHECK (account_type IN ('cash','bank','savings','current','digital_wallet','credit_card','investment','loan','other')),
    balance_side TEXT NOT NULL CHECK (balance_side IN ('asset','liability')),
    currency_code VARCHAR(8) NOT NULL,
    opening_balance NUMERIC(28,8) NOT NULL,
    opening_date DATE NOT NULL,
    institution TEXT,
    account_identifier_masked TEXT,
    notes TEXT,
    icon TEXT,
    color TEXT,
    allow_negative BOOLEAN NOT NULL DEFAULT false,
    is_archived BOOLEAN NOT NULL DEFAULT false,
    version BIGINT NOT NULL DEFAULT 1 CHECK (version > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);

CREATE INDEX accounts_user_active_idx ON accounts (user_id, is_archived, created_at);

CREATE TABLE categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    parent_id UUID,
    kind TEXT NOT NULL CHECK (kind IN ('income','expense','both')),
    name TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    icon TEXT,
    category_group TEXT,
    is_builtin BOOLEAN NOT NULL DEFAULT false,
    is_archived BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (user_id, kind, name),
    FOREIGN KEY (parent_id, user_id) REFERENCES categories(id, user_id) ON DELETE RESTRICT
);

CREATE INDEX categories_user_active_idx ON categories (user_id, is_archived, kind);

CREATE TABLE merchants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    suggested_category_id UUID,
    notes TEXT,
    logo_object_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (user_id, normalized_name),
    FOREIGN KEY (suggested_category_id, user_id) REFERENCES categories(id, user_id) ON DELETE RESTRICT
);

CREATE TABLE tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    normalized_name TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    UNIQUE (user_id, normalized_name)
);

CREATE TABLE transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    primary_account_id UUID,
    transaction_type TEXT NOT NULL CHECK (transaction_type IN ('income','expense','transfer','refund','adjustment')),
    amount NUMERIC(28,8) NOT NULL CHECK (amount > 0),
    currency_code VARCHAR(8) NOT NULL,
    category_id UUID,
    merchant_id UUID,
    transaction_date DATE NOT NULL,
    posted_at TIMESTAMPTZ,
    description TEXT NOT NULL DEFAULT '',
    notes TEXT,
    reference TEXT,
    status TEXT NOT NULL CHECK (status IN ('pending','posted','void')),
    source TEXT NOT NULL DEFAULT 'manual',
    original_transaction_id UUID,
    transfer_group_id UUID,
    exchange_rate NUMERIC(38,18),
    exchange_rate_date DATE,
    exchange_rate_provider TEXT,
    voided_at TIMESTAMPTZ,
    void_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (primary_account_id, user_id) REFERENCES accounts(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (category_id, user_id) REFERENCES categories(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (merchant_id, user_id) REFERENCES merchants(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (original_transaction_id, user_id) REFERENCES transactions(id, user_id) ON DELETE RESTRICT,
    CHECK ((status = 'posted' AND posted_at IS NOT NULL) OR status <> 'posted'),
    CHECK (exchange_rate IS NULL OR exchange_rate > 0)
);

CREATE INDEX transactions_user_date_idx ON transactions (user_id, transaction_date DESC, id DESC);
CREATE INDEX transactions_user_account_date_idx ON transactions (user_id, primary_account_id, transaction_date DESC);
CREATE INDEX transactions_user_category_date_idx ON transactions (user_id, category_id, transaction_date DESC);
CREATE INDEX transactions_user_status_idx ON transactions (user_id, status, transaction_date DESC);
CREATE INDEX transactions_transfer_group_idx ON transactions (transfer_group_id) WHERE transfer_group_id IS NOT NULL;
CREATE INDEX transactions_original_idx ON transactions (original_transaction_id) WHERE original_transaction_id IS NOT NULL;

CREATE TABLE transaction_postings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL,
    user_id UUID NOT NULL,
    account_id UUID NOT NULL,
    natural_effect NUMERIC(28,8) NOT NULL CHECK (natural_effect <> 0),
    currency_code VARCHAR(8) NOT NULL,
    posting_role TEXT NOT NULL CHECK (posting_role IN ('primary','source','destination','fee','adjustment')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (transaction_id, posting_role, account_id),
    FOREIGN KEY (transaction_id, user_id) REFERENCES transactions(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (account_id, user_id) REFERENCES accounts(id, user_id) ON DELETE RESTRICT
);

CREATE INDEX transaction_postings_account_idx ON transaction_postings (user_id, account_id, transaction_id);

CREATE TABLE transaction_splits (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    transaction_id UUID NOT NULL,
    user_id UUID NOT NULL,
    category_id UUID NOT NULL,
    amount NUMERIC(28,8) NOT NULL CHECK (amount > 0),
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, transaction_id),
    FOREIGN KEY (transaction_id, user_id) REFERENCES transactions(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (category_id, user_id) REFERENCES categories(id, user_id) ON DELETE RESTRICT
);

CREATE INDEX transaction_splits_category_idx ON transaction_splits (user_id, category_id, transaction_id);

CREATE OR REPLACE FUNCTION validate_transaction_split_total(target_transaction UUID)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    parent_amount NUMERIC(28,8);
    split_count INTEGER;
    split_total NUMERIC(28,8);
BEGIN
    SELECT amount INTO parent_amount FROM transactions WHERE id = target_transaction;
    IF parent_amount IS NULL THEN RETURN; END IF;
    SELECT count(*), COALESCE(sum(amount),0) INTO split_count, split_total
    FROM transaction_splits WHERE transaction_id = target_transaction;
    IF split_count > 0 AND (split_count < 2 OR split_total <> parent_amount) THEN
        RAISE EXCEPTION 'transaction splits must contain at least two rows and sum exactly to parent amount';
    END IF;
END;
$$;

CREATE OR REPLACE FUNCTION validate_transaction_splits_trigger()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM validate_transaction_split_total(COALESCE(NEW.transaction_id, OLD.transaction_id));
    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER transaction_splits_total_check
AFTER INSERT OR UPDATE OR DELETE ON transaction_splits
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION validate_transaction_splits_trigger();

CREATE TABLE transaction_tags (
    transaction_id UUID NOT NULL,
    tag_id UUID NOT NULL,
    user_id UUID NOT NULL,
    PRIMARY KEY (transaction_id, tag_id),
    FOREIGN KEY (transaction_id, user_id) REFERENCES transactions(id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (tag_id, user_id) REFERENCES tags(id, user_id) ON DELETE CASCADE
);

CREATE TABLE idempotency_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    operation TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash BYTEA NOT NULL,
    resource_id UUID,
    response_status INTEGER,
    response_body JSONB,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, operation, idempotency_key)
);

CREATE INDEX idempotency_expiry_idx ON idempotency_keys (expires_at);

CREATE TABLE recurring_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    template JSONB NOT NULL,
    frequency TEXT NOT NULL CHECK (frequency IN ('daily','weekly','monthly','yearly','custom')),
    timezone TEXT NOT NULL,
    start_date DATE NOT NULL,
    next_run_date DATE NOT NULL,
    last_run_date DATE,
    end_date DATE,
    status TEXT NOT NULL CHECK (status IN ('active','paused','completed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id)
);

CREATE INDEX recurring_due_idx ON recurring_transactions (status, next_run_date);

CREATE TABLE recurrence_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    recurring_transaction_id UUID NOT NULL,
    user_id UUID NOT NULL,
    scheduled_local_date DATE NOT NULL,
    transaction_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (recurring_transaction_id, scheduled_local_date),
    FOREIGN KEY (recurring_transaction_id, user_id) REFERENCES recurring_transactions(id, user_id) ON DELETE RESTRICT,
    FOREIGN KEY (transaction_id, user_id) REFERENCES transactions(id, user_id) ON DELETE RESTRICT
);

CREATE TABLE budgets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    category_id UUID,
    name TEXT NOT NULL,
    budget_amount NUMERIC(28,8) NOT NULL CHECK (budget_amount >= 0),
    currency_code VARCHAR(8) NOT NULL,
    period_type TEXT NOT NULL CHECK (period_type IN ('weekly','monthly','annual','custom')),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    rollover_mode TEXT NOT NULL CHECK (rollover_mode IN ('none','positive','full')),
    alert_threshold NUMERIC(7,4) NOT NULL DEFAULT 80 CHECK (alert_threshold >= 0),
    is_archived BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, user_id),
    FOREIGN KEY (category_id, user_id) REFERENCES categories(id, user_id) ON DELETE RESTRICT,
    CHECK (end_date >= start_date)
);

CREATE INDEX budgets_user_period_idx ON budgets (user_id, start_date, end_date);

CREATE TABLE goals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL, goal_type TEXT NOT NULL, target_amount NUMERIC(28,8) NOT NULL CHECK (target_amount > 0),
    opening_amount NUMERIC(28,8) NOT NULL DEFAULT 0, currency_code VARCHAR(8) NOT NULL, target_date DATE,
    priority SMALLINT NOT NULL DEFAULT 0, status TEXT NOT NULL CHECK (status IN ('active','completed','paused','archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id)
);

CREATE TABLE goal_contributions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), goal_id UUID NOT NULL, user_id UUID NOT NULL,
    transaction_id UUID, amount NUMERIC(28,8) NOT NULL CHECK (amount <> 0), currency_code VARCHAR(8) NOT NULL,
    contribution_date DATE NOT NULL, notes TEXT, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (goal_id,user_id) REFERENCES goals(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE bills (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL, amount NUMERIC(28,8) NOT NULL CHECK (amount > 0), currency_code VARCHAR(8) NOT NULL,
    due_date DATE NOT NULL, account_id UUID, category_id UUID, recurrence TEXT, autopay BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL CHECK (status IN ('upcoming','due','paid','overdue','skipped')), paid_transaction_id UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id),
    FOREIGN KEY (account_id,user_id) REFERENCES accounts(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (category_id,user_id) REFERENCES categories(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (paid_transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT
);

CREATE INDEX bills_due_idx ON bills (user_id,status,due_date);

CREATE TABLE subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    provider TEXT NOT NULL, plan TEXT, amount NUMERIC(28,8) NOT NULL CHECK (amount >= 0), currency_code VARCHAR(8) NOT NULL,
    billing_cycle TEXT NOT NULL, next_billing_date DATE, payment_account_id UUID, category_id UUID,
    status TEXT NOT NULL CHECK (status IN ('active','paused','cancelled','trial')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id),
    FOREIGN KEY (payment_account_id,user_id) REFERENCES accounts(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (category_id,user_id) REFERENCES categories(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE debts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    account_id UUID, name TEXT NOT NULL, debt_type TEXT NOT NULL, original_principal NUMERIC(28,8) NOT NULL CHECK (original_principal >= 0),
    interest_rate NUMERIC(18,12), payment_amount NUMERIC(28,8), payment_frequency TEXT, start_date DATE,
    expected_end_date DATE, status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','paid','archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id),
    FOREIGN KEY (account_id,user_id) REFERENCES accounts(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE debt_payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), debt_id UUID NOT NULL, user_id UUID NOT NULL, transaction_id UUID,
    total_amount NUMERIC(28,8) NOT NULL CHECK (total_amount > 0), principal_amount NUMERIC(28,8),
    interest_amount NUMERIC(28,8), fee_amount NUMERIC(28,8), payment_date DATE NOT NULL, allocation_known BOOLEAN NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (debt_id,user_id) REFERENCES debts(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT,
    CHECK (NOT allocation_known OR principal_amount + interest_amount + fee_amount = total_amount)
);

CREATE TABLE assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL, category TEXT NOT NULL, purchase_value NUMERIC(28,8), current_estimated_value NUMERIC(28,8) NOT NULL,
    currency_code VARCHAR(8) NOT NULL, valuation_date DATE NOT NULL, valuation_source TEXT NOT NULL DEFAULT 'manual',
    notes TEXT, is_archived BOOLEAN NOT NULL DEFAULT false, created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id)
);

CREATE TABLE securities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    symbol TEXT NOT NULL, name TEXT NOT NULL, asset_type TEXT NOT NULL, currency_code VARCHAR(8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id), UNIQUE (user_id,symbol,currency_code)
);

CREATE TABLE investment_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    account_id UUID NOT NULL, security_id UUID, event_type TEXT NOT NULL CHECK (event_type IN ('buy','sell','dividend','interest','fee','deposit','withdrawal','split_adjustment')),
    quantity NUMERIC(38,18), unit_price NUMERIC(28,8), gross_amount NUMERIC(28,8), fees NUMERIC(28,8) NOT NULL DEFAULT 0,
    tax_withheld NUMERIC(28,8) NOT NULL DEFAULT 0, currency_code VARCHAR(8) NOT NULL, transaction_date DATE NOT NULL,
    linked_transaction_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id),
    FOREIGN KEY (account_id,user_id) REFERENCES accounts(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (security_id,user_id) REFERENCES securities(id,user_id) ON DELETE RESTRICT,
    FOREIGN KEY (linked_transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT
);

CREATE INDEX investment_transactions_security_idx ON investment_transactions (user_id,security_id,transaction_date,id);

CREATE TABLE exchange_rates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    base_currency VARCHAR(8) NOT NULL, quote_currency VARCHAR(8) NOT NULL, rate NUMERIC(38,18) NOT NULL CHECK (rate > 0),
    rate_at TIMESTAMPTZ NOT NULL, provider TEXT NOT NULL, is_manual BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (user_id,base_currency,quote_currency,rate_at,provider),
    CHECK (base_currency <> quote_currency)
);

CREATE TABLE imports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    account_id UUID NOT NULL, file_name TEXT NOT NULL, file_checksum BYTEA NOT NULL, profile JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('uploaded','previewed','confirmed','failed')),
    total_count INTEGER NOT NULL DEFAULT 0, successful_count INTEGER NOT NULL DEFAULT 0,
    failed_count INTEGER NOT NULL DEFAULT 0, duplicate_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), confirmed_at TIMESTAMPTZ, UNIQUE (id,user_id),
    FOREIGN KEY (account_id,user_id) REFERENCES accounts(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE import_rows (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), import_id UUID NOT NULL, user_id UUID NOT NULL, row_number INTEGER NOT NULL,
    raw_row JSONB NOT NULL, normalized_row JSONB, decision TEXT NOT NULL CHECK (decision IN ('valid','invalid','duplicate','review','excluded','imported')),
    error_code TEXT, transaction_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (import_id,row_number),
    FOREIGN KEY (import_id,user_id) REFERENCES imports(id,user_id) ON DELETE CASCADE,
    FOREIGN KEY (transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE tax_rule_sets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), country_code CHAR(2) NOT NULL, authority_code TEXT NOT NULL,
    tax_regime TEXT NOT NULL, residency_class TEXT NOT NULL, filing_status TEXT, tax_year INTEGER NOT NULL,
    effective_from DATE NOT NULL, effective_to DATE NOT NULL, schema_version TEXT NOT NULL, semantic_version TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('draft','verified','active','retired')), currency_code VARCHAR(8) NOT NULL,
    rules_document JSONB NOT NULL, content_checksum BYTEA NOT NULL, source_references JSONB NOT NULL,
    verified_at TIMESTAMPTZ, verified_by TEXT, approved_at TIMESTAMPTZ, approved_by TEXT,
    supersedes_rule_set_id UUID REFERENCES tax_rule_sets(id) ON DELETE RESTRICT, change_summary TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (country_code,authority_code,tax_regime,residency_class,filing_status,tax_year,semantic_version),
    CHECK (effective_to >= effective_from),
    CHECK (status NOT IN ('verified','active') OR (verified_at IS NOT NULL AND verified_by IS NOT NULL))
);

CREATE TABLE tax_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    tax_year INTEGER NOT NULL, record_type TEXT NOT NULL, classification_code TEXT NOT NULL, amount NUMERIC(28,8) NOT NULL,
    currency_code VARCHAR(8) NOT NULL, event_date DATE NOT NULL, source_transaction_id UUID, metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id),
    FOREIGN KEY (source_transaction_id,user_id) REFERENCES transactions(id,user_id) ON DELETE RESTRICT
);

CREATE TABLE tax_estimates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    rule_set_id UUID NOT NULL REFERENCES tax_rule_sets(id) ON DELETE RESTRICT, tax_year INTEGER NOT NULL,
    input_snapshot JSONB NOT NULL, input_checksum BYTEA NOT NULL, result_document JSONB NOT NULL,
    completeness TEXT NOT NULL CHECK (completeness IN ('complete','incomplete')),
    calculated_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (id,user_id)
);

CREATE TABLE jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    job_type TEXT NOT NULL, payload_version INTEGER NOT NULL, payload JSONB NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('queued','running','completed','failed')),
    attempt_count INTEGER NOT NULL DEFAULT 0, max_retries INTEGER NOT NULL DEFAULT 5,
    last_error TEXT, next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(), locked_until TIMESTAMPTZ,
    idempotency_key TEXT NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT now(), completed_at TIMESTAMPTZ,
    UNIQUE (job_type,idempotency_key)
);

CREATE INDEX jobs_claim_idx ON jobs (status,next_attempt_at) WHERE status IN ('queued','running');

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(), user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notification_type TEXT NOT NULL, title TEXT NOT NULL, body TEXT NOT NULL, scheduled_at TIMESTAMPTZ,
    delivered_at TIMESTAMPTZ, read_at TIMESTAMPTZ, idempotency_key TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(), UNIQUE (user_id,idempotency_key)
);
