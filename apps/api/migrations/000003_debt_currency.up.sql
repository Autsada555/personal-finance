ALTER TABLE debts ADD COLUMN currency_code VARCHAR(8);

UPDATE debts
SET currency_code = COALESCE(
    (SELECT a.currency_code FROM accounts a WHERE a.id = debts.account_id AND a.user_id = debts.user_id),
    (SELECT u.default_currency FROM users u WHERE u.id = debts.user_id)
);

ALTER TABLE debts ALTER COLUMN currency_code SET NOT NULL;

ALTER TABLE debt_payments ADD CONSTRAINT debt_payment_known_allocation_check CHECK (
    (NOT allocation_known AND principal_amount IS NULL AND interest_amount IS NULL AND fee_amount IS NULL)
    OR
    (allocation_known AND principal_amount IS NOT NULL AND interest_amount IS NOT NULL AND fee_amount IS NOT NULL
        AND principal_amount >= 0 AND interest_amount >= 0 AND fee_amount >= 0
        AND principal_amount + interest_amount + fee_amount = total_amount)
);

CREATE OR REPLACE FUNCTION validate_debt_principal_total()
RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE
    original NUMERIC(28,8);
    paid NUMERIC(28,8);
BEGIN
    SELECT original_principal INTO original FROM debts WHERE id = COALESCE(NEW.debt_id, OLD.debt_id);
    SELECT COALESCE(sum(principal_amount),0) INTO paid FROM debt_payments
    WHERE debt_id = COALESCE(NEW.debt_id, OLD.debt_id) AND allocation_known;
    IF paid > original THEN
        RAISE EXCEPTION 'known debt principal payments cannot exceed original principal';
    END IF;
    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER debt_principal_total_check
AFTER INSERT OR UPDATE OR DELETE ON debt_payments
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION validate_debt_principal_total();
