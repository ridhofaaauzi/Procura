-- +goose Up
-- Tahap 1 Subscription & Billing: katalog paket, langganan per organisasi, riwayat invoice, dan idempotensi webhook.

CREATE TABLE plans (
    code TEXT PRIMARY KEY CHECK (code IN ('starter', 'growth', 'enterprise')),
    name TEXT NOT NULL,
    price_idr BIGINT NOT NULL CHECK (price_idr >= 0),
    billing_interval TEXT NOT NULL DEFAULT 'month' CHECK (billing_interval IN ('month', 'year', 'custom')),
    max_active_members INT CHECK (max_active_members IS NULL OR max_active_members > 0),
    features JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_public BOOLEAN NOT NULL DEFAULT true,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO plans (code, name, price_idr, billing_interval, max_active_members, features, is_public, sort_order) VALUES
    (
        'starter',
        'Starter',
        0,
        'month',
        10,
        '{"workflow_override": false, "custom_rbac": false, "email_notifications": false, "budget_control": true, "quotation_multi_po": true}'::jsonb,
        true,
        1
    ),
    (
        'growth',
        'Growth',
        1490000,
        'month',
        75,
        '{"workflow_override": true, "custom_rbac": true, "email_notifications": true, "budget_control": true, "quotation_multi_po": true}'::jsonb,
        true,
        2
    ),
    (
        'enterprise',
        'Enterprise',
        0,
        'custom',
        NULL,
        '{"workflow_override": true, "custom_rbac": true, "email_notifications": true, "budget_control": true, "quotation_multi_po": true}'::jsonb,
        true,
        3
    )
ON CONFLICT (code) DO NOTHING;

CREATE TABLE organization_subscriptions (
    organization_id UUID PRIMARY KEY REFERENCES organizations(id),
    plan_code TEXT NOT NULL REFERENCES plans(code),
    status TEXT NOT NULL CHECK (status IN ('trialing', 'active', 'past_due', 'cancelled')),
    current_period_start TIMESTAMPTZ NOT NULL DEFAULT now(),
    current_period_end TIMESTAMPTZ,
    trial_ends_at TIMESTAMPTZ,
    grace_period_ends_at TIMESTAMPTZ,
    cancel_at_period_end BOOLEAN NOT NULL DEFAULT false,
    provider TEXT,
    provider_customer_id TEXT,
    provider_subscription_id TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Backfill organisasi lama agar setiap organisasi memiliki baris langganan aktif (OQ-04).
INSERT INTO organization_subscriptions (organization_id, plan_code, status)
SELECT id, 'starter', 'active' FROM organizations
ON CONFLICT (organization_id) DO NOTHING;

CREATE TABLE subscription_invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id),
    plan_code TEXT NOT NULL REFERENCES plans(code),
    invoice_number TEXT NOT NULL UNIQUE,
    amount_idr BIGINT NOT NULL CHECK (amount_idr >= 0),
    currency TEXT NOT NULL DEFAULT 'IDR',
    status TEXT NOT NULL CHECK (status IN ('open', 'paid', 'failed', 'void')),
    period_start TIMESTAMPTZ NOT NULL,
    period_end TIMESTAMPTZ NOT NULL,
    payment_url TEXT,
    paid_at TIMESTAMPTZ,
    provider TEXT,
    provider_invoice_id TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ix_sub_invoices_org_created
    ON subscription_invoices (organization_id, created_at DESC, id DESC);

CREATE TABLE billing_webhook_events (
    provider TEXT NOT NULL,
    event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);

-- +goose Down
DROP TABLE IF EXISTS billing_webhook_events;
DROP TABLE IF EXISTS subscription_invoices;
DROP TABLE IF EXISTS organization_subscriptions;
DROP TABLE IF EXISTS plans;
