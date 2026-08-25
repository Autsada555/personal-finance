DROP TRIGGER IF EXISTS debt_principal_total_check ON debt_payments;
DROP FUNCTION IF EXISTS validate_debt_principal_total();
ALTER TABLE debt_payments DROP CONSTRAINT IF EXISTS debt_payment_known_allocation_check;
ALTER TABLE debts DROP COLUMN currency_code;
