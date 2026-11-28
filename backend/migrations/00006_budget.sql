-- +goose Up
-- Budget tahunan per departemen atau organization-wide (department_id NULL), PRD FR-BUD-*.
CREATE TABLE budgets (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id),
  fiscal_year     integer NOT NULL CHECK (fiscal_year BETWEEN 2000 AND 2100),
  department_id   uuid,
  amount          numeric(18,2) NOT NULL CHECK (amount >= 0),
  reserved_amount numeric(18,2) NOT NULL DEFAULT 0 CHECK (reserved_amount >= 0),
  used_amount     numeric(18,2) NOT NULL DEFAULT 0 CHECK (used_amount >= 0),
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (organization_id, id),
  FOREIGN KEY (organization_id, department_id) REFERENCES departments (organization_id, id),
  -- Pagar terakhir: total reserved + terpakai tidak boleh melampaui budget (AC-09).
  CONSTRAINT budgets_not_overspent CHECK (reserved_amount + used_amount <= amount)
);
CREATE UNIQUE INDEX uq_budgets_department ON budgets (organization_id, fiscal_year, department_id)
  WHERE department_id IS NOT NULL;
CREATE UNIQUE INDEX uq_budgets_org_wide ON budgets (organization_id, fiscal_year)
  WHERE department_id IS NULL;

-- Ledger append-only; saldo di budgets dapat direkonsiliasi dari tabel ini.
CREATE TABLE budget_transactions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL,
  budget_id       uuid NOT NULL,
  type            text NOT NULL CHECK (type IN ('reserve','release','consume')),
  amount          numeric(18,2) NOT NULL CHECK (amount > 0),
  reference_type  text NOT NULL,
  reference_id    uuid NOT NULL,
  created_by      uuid,
  created_at      timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (organization_id, budget_id)  REFERENCES budgets (organization_id, id),
  FOREIGN KEY (organization_id, created_by) REFERENCES memberships (organization_id, id)
);
CREATE INDEX ix_budget_tx_budget ON budget_transactions (budget_id, created_at DESC, id DESC);
CREATE INDEX ix_budget_tx_ref ON budget_transactions (organization_id, reference_type, reference_id);
-- Satu reservation per budget per referensi (mencegah double reservation).
CREATE UNIQUE INDEX uq_budget_tx_reserve ON budget_transactions (budget_id, reference_type, reference_id)
  WHERE type = 'reserve';

-- +goose StatementBegin
CREATE FUNCTION budget_transactions_immutable() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'budget_transactions bersifat append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER budget_transactions_no_change BEFORE UPDATE OR DELETE ON budget_transactions
  FOR EACH ROW EXECUTE FUNCTION budget_transactions_immutable();
CREATE TRIGGER budget_transactions_no_truncate BEFORE TRUNCATE ON budget_transactions
  FOR EACH STATEMENT EXECUTE FUNCTION budget_transactions_immutable();

-- +goose Down
DROP TABLE budget_transactions;
DROP FUNCTION budget_transactions_immutable();
DROP TABLE budgets;
