CREATE UNIQUE INDEX imports_file_dedup_uq ON imports (user_id, account_id, file_checksum);
CREATE INDEX import_rows_decision_idx ON import_rows (user_id, import_id, decision, row_number);
