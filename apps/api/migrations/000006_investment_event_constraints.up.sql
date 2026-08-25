ALTER TABLE investment_transactions ADD CONSTRAINT investment_event_shape_check CHECK (
    (event_type IN ('buy','sell') AND security_id IS NOT NULL AND quantity > 0 AND unit_price >= 0
        AND gross_amount > 0 AND gross_amount = quantity * unit_price)
    OR (event_type = 'dividend' AND security_id IS NOT NULL AND gross_amount > 0
        AND fees >= 0 AND tax_withheld >= 0 AND fees + tax_withheld <= gross_amount)
    OR (event_type = 'split_adjustment' AND security_id IS NOT NULL AND quantity > 0
        AND unit_price IS NULL AND gross_amount IS NULL)
    OR (event_type IN ('interest','fee','deposit','withdrawal') AND gross_amount > 0)
);
