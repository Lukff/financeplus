-- Synthetic ledger at the baseline schema, with at least one row in every table. Every migration
-- added after the baseline must carry these rows over. A new table gets its rows in the same change,
-- in a file of its own applied at the version that creates it.

INSERT INTO meta (key, value) VALUES
    ('ledger_id', '00000000-0000-4000-8000-000000000001'),
    ('display_name', 'Livro de teste');

-- Roots 1 to 5: assets, liabilities, income, expenses, equity.
INSERT INTO accounts (id, parent_id, name, type, subtype, placeholder, closing_day, due_day, currency) VALUES
    (10, 1, 'Banco', 'asset', 'bank', 0, NULL, NULL, 'BRL'),
    (11, 1, 'Carteira em dólar', 'asset', 'cash', 0, NULL, NULL, 'USD'),
    (12, 2, 'Cartão', 'liability', 'credit_card', 0, 3, 10, 'BRL');

INSERT INTO payees (id, name) VALUES (1, 'Padaria');

INSERT INTO tags (id, parent_id, name, color_slot) VALUES (1, NULL, 'Casa', 1), (2, 1, 'Mercado', NULL);

INSERT INTO import_profiles (id, name, settings, layout_key, last_account_id) VALUES (1, 'Planilha', '{}', 'data;valor', 10);

INSERT INTO import_batches (id, source, file_name, file_sha256, account_id, created_count, matched_count, profile_id) VALUES
    (1, 'csv', 'extrato.csv', 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 10, 1, 0, 1);

INSERT INTO installment_plans (id, account_id, purchase_date, count, total, description, payee_id) VALUES
    (1, 12, '2026-01-05', 2, 3000, 'Compra parcelada', 1);

INSERT INTO scheduled_transactions (id, name, description, kind, from_account_id, to_account_id, amount_state, amount, payee_id, rule) VALUES
    (1, 'Aluguel', 'Aluguel', 'expense', 10, 4, 'fixed', 100000, 1, '{}');

INSERT INTO transactions (id, date, time, description, payee_id, status, import_batch_id, installment_plan_id, installment_no, schedule_id, schedule_nominal) VALUES
    (1, '2026-01-02', '08:30', 'Padaria', 1, 'posted', 1, NULL, NULL, NULL, NULL),
    (2, '2026-01-05', NULL, 'Compra parcelada', 1, 'posted', NULL, 1, 1, NULL, NULL),
    (3, '2026-02-05', NULL, 'Aluguel', 1, 'forecast', NULL, NULL, NULL, 1, '2026-02-05'),
    (4, '2026-01-08', NULL, 'Compra de dólar', NULL, 'posted', NULL, NULL, NULL, NULL, NULL),
    (5, '2026-01-10', NULL, 'Pagamento do cartão', NULL, 'posted', NULL, NULL, NULL, NULL, NULL);

INSERT INTO splits (id, transaction_id, account_id, amount, quantity) VALUES
    (1, 1, 10, -1500, -1500),
    (2, 1, 4, 1500, 1500),
    (3, 2, 12, -1500, -1500),
    (4, 2, 4, 1500, 1500),
    (5, 3, 10, -100000, -100000),
    (6, 3, 4, 100000, 100000),
    (7, 4, 10, -5000, -5000),
    (8, 4, 11, 5000, 1000),
    (9, 5, 10, -1500, -1500),
    (10, 5, 12, 1500, 1500);

INSERT INTO split_tags (split_id, tag_id) VALUES (2, 2);

INSERT INTO import_lines (id, batch_id, line_no, date, amount, description, fingerprint, outcome, transaction_id, assigned_payee_id, suggested_tag_id, suggestion_source, suggestion_confidence) VALUES
    (1, 1, 1, '2026-01-02', -1500, 'PADARIA', 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', 'created', 1, 1, 2, 'rule', 'high');

INSERT INTO import_account_refs (source, account_id, external_account_id) VALUES ('ofx', 10, '0001');
INSERT INTO import_line_links (line_id, split_id, previous_account_id, previous_payee_id) VALUES (1, 1, 4, 1);
INSERT INTO import_line_link_tags (line_id, tag_id) VALUES (1, 2);
INSERT INTO import_line_tags (line_id, tag_id) VALUES (1, 2);
INSERT INTO import_promotions (transaction_id, batch_id, original_date, original_description, split_a_id, split_a_amount, split_b_id, split_b_amount) VALUES
    (1, 1, '2026-01-01', 'Prevista', 1, -1400, 2, 1400);
INSERT INTO import_created_plans (plan_id, batch_id) VALUES (1, 1);

INSERT INTO payee_aliases (pattern, match_type, payee_id, created_from_batch_id) VALUES ('padaria', 'contains', 1, 1);
INSERT INTO categorization_rules (id, name, priority, description_op, description_value, set_payee_id) VALUES (1, 'Padaria', 1, 'contains', 'padaria', 1);
INSERT INTO categorization_rule_tags (rule_id, tag_id) VALUES (1, 2);

INSERT INTO card_statements (account_id, closing_month, closing_date, due_date) VALUES (12, '2026-01', '2026-01-03', '2026-01-10');
INSERT INTO card_statement_payments (account_id, closing_month, transaction_id) VALUES (12, '2026-01', 5);

INSERT INTO installment_plan_tags (plan_id, tag_id) VALUES (1, 2);
INSERT INTO scheduled_transaction_tags (schedule_id, tag_id) VALUES (1, 1);
INSERT INTO scheduled_skips (schedule_id, nominal) VALUES (1, '2026-03-05');
INSERT INTO schedule_suggestion_dismissals (key, label) VALUES ('padaria', 'Padaria');

INSERT INTO report_filter_sets (id, tab, name, period, is_default) VALUES (1, 'gastos', 'Casa', 'este-mes', 1);
INSERT INTO report_filter_set_tags (set_id, tag_id) VALUES (1, 1);
INSERT INTO report_filter_set_accounts (set_id, account_id) VALUES (1, 10);

INSERT INTO budgets (id, month, tag_id, amount) VALUES (1, NULL, 1, 50000);
INSERT INTO budget_accounts (budget_id, account_id) VALUES (1, 10);

INSERT INTO prices (date, currency, num, den) VALUES ('2026-01-08', 'USD', 5, 1);
