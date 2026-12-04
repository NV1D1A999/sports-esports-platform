-- ============================================================================
-- 00008_admin.sql — 独立 Web 管理后台
-- PostgreSQL 17
-- 范围：合法赛事信息、数据展示、虚拟积分模拟及系统运营。
-- 红线：绝不做真钱博彩资金管理、提款审批、充值提现、积分兑现金、
--       规避监管功能。虚拟积分与任何支付 / 现金系统隔离。
-- 约定：
--   * 全部 CREATE TABLE IF NOT EXISTS / CREATE INDEX IF NOT EXISTS，可重跑。
--   * 枚举用 TEXT + CHECK，不用原生 ENUM（便于以后扩展取值）。
--   * 时间统一 TIMESTAMPTZ，默认 now()；ID 统一 UUID，默认 gen_random_uuid()。
--   * 种子只含角色、权限及角色-权限映射；不种子任何管理员账号，
--     不种子任何赛事 / 赔率假数据。管理员账号由应用首次启动时
--     按环境变量 ADMIN_INIT_EMAIL / ADMIN_INIT_PASSWORD 创建（见 README）。
-- ============================================================================

-- ----------------------------------------------------------------------------
-- 用户
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE CHECK (email = lower(email) AND email LIKE '%@%'),
    phone         TEXT UNIQUE,
    nickname      TEXT,
    avatar_url    TEXT,
    password_hash TEXT,
    status        TEXT NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'suspended', 'disabled')),
    language      TEXT NOT NULL DEFAULT 'zh-CN',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_users_status ON users (status);
CREATE INDEX IF NOT EXISTS idx_users_created_at ON users (created_at DESC);

CREATE TABLE IF NOT EXISTS user_sessions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT NOT NULL,
    device_info TEXT,
    ip_address  INET,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_user_sessions_user_id ON user_sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_user_sessions_token_hash ON user_sessions (token_hash);
CREATE INDEX IF NOT EXISTS idx_user_sessions_expires_at ON user_sessions (expires_at);

-- ----------------------------------------------------------------------------
-- 管理员、角色、权限（RBAC）
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS admin_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         TEXT NOT NULL UNIQUE CHECK (email = lower(email) AND email LIKE '%@%'),
    password_hash TEXT NOT NULL,
    nickname      TEXT,
    status        TEXT NOT NULL DEFAULT 'active'
                  CHECK (status IN ('active', 'disabled')),
    totp_secret   TEXT,
    totp_enabled  BOOLEAN NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_login_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_admin_users_status ON admin_users (status);

CREATE TABLE IF NOT EXISTS admin_roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT
);

CREATE TABLE IF NOT EXISTS admin_permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT
);

CREATE TABLE IF NOT EXISTS admin_role_permissions (
    role_id       UUID NOT NULL REFERENCES admin_roles (id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES admin_permissions (id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id),
    UNIQUE (role_id, permission_id)
);

CREATE TABLE IF NOT EXISTS admin_user_roles (
    admin_id UUID NOT NULL REFERENCES admin_users (id) ON DELETE CASCADE,
    role_id  UUID NOT NULL REFERENCES admin_roles (id) ON DELETE CASCADE,
    PRIMARY KEY (admin_id, role_id)
);

CREATE TABLE IF NOT EXISTS admin_login_logs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id   UUID REFERENCES admin_users (id) ON DELETE SET NULL,
    ip_address INET,
    user_agent TEXT,
    success    BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_login_logs_admin_id ON admin_login_logs (admin_id);
CREATE INDEX IF NOT EXISTS idx_admin_login_logs_created_at ON admin_login_logs (created_at DESC);

-- ----------------------------------------------------------------------------
-- 体育 / 电竞基础数据：运动、联赛、队伍、赛事、比分
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS sports (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('sports', 'esports')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS leagues (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sport_id   UUID NOT NULL REFERENCES sports (id) ON DELETE RESTRICT,
    slug       TEXT NOT NULL UNIQUE,
    name       TEXT NOT NULL,
    country    TEXT,
    logo_url   TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_leagues_sport_id ON leagues (sport_id);

CREATE TABLE IF NOT EXISTS teams (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    league_id  UUID REFERENCES leagues (id) ON DELETE SET NULL,
    name       TEXT NOT NULL,
    short_name TEXT,
    logo_url   TEXT,
    kind       TEXT NOT NULL CHECK (kind IN ('sports', 'esports')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_teams_league_id ON teams (league_id);
CREATE INDEX IF NOT EXISTS idx_teams_kind ON teams (kind);

CREATE TABLE IF NOT EXISTS events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    league_id     UUID REFERENCES leagues (id) ON DELETE SET NULL,
    home_team_id  UUID REFERENCES teams (id) ON DELETE SET NULL,
    away_team_id  UUID REFERENCES teams (id) ON DELETE SET NULL,
    title         TEXT NOT NULL,
    kind          TEXT NOT NULL CHECK (kind IN ('sports', 'esports')),
    format        TEXT CHECK (format IS NULL OR format IN ('BO1', 'BO3', 'BO5')),
    status        TEXT NOT NULL DEFAULT 'scheduled'
                  CHECK (status IN ('scheduled', 'live', 'ended', 'postponed', 'cancelled')),
    start_time    TIMESTAMPTZ NOT NULL,
    featured      BOOLEAN NOT NULL DEFAULT false,
    hidden        BOOLEAN NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_events_league_id ON events (league_id);
CREATE INDEX IF NOT EXISTS idx_events_start_time ON events (start_time);
CREATE INDEX IF NOT EXISTS idx_events_status ON events (status);
CREATE INDEX IF NOT EXISTS idx_events_kind_status ON events (kind, status);
CREATE INDEX IF NOT EXISTS idx_events_featured ON events (featured) WHERE featured = true;

CREATE TABLE IF NOT EXISTS event_scores (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id           UUID NOT NULL UNIQUE REFERENCES events (id) ON DELETE CASCADE,
    home_score         INT NOT NULL DEFAULT 0 CHECK (home_score >= 0),
    away_score         INT NOT NULL DEFAULT 0 CHECK (away_score >= 0),
    period_scores      JSONB NOT NULL DEFAULT '{}'::jsonb,
    home_red_cards     INT NOT NULL DEFAULT 0 CHECK (home_red_cards >= 0),
    away_red_cards     INT NOT NULL DEFAULT 0 CHECK (away_red_cards >= 0),
    home_yellow_cards  INT NOT NULL DEFAULT 0 CHECK (home_yellow_cards >= 0),
    away_yellow_cards  INT NOT NULL DEFAULT 0 CHECK (away_yellow_cards >= 0),
    home_corners       INT CHECK (home_corners IS NULL OR home_corners >= 0),
    away_corners       INT CHECK (away_corners IS NULL OR away_corners >= 0),
    current_map        TEXT,
    map_scores         JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ----------------------------------------------------------------------------
-- 数据供应商
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS data_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug            TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('sports', 'esports')),
    base_url        TEXT,
    api_key_ref     TEXT,
    status          TEXT NOT NULL DEFAULT 'active'
                    CHECK (status IN ('active', 'inactive', 'error')),
    last_success_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- api_key_ref 只存密钥的引用名（如 Vault / 环境变量名），绝不存密钥原文。

-- ----------------------------------------------------------------------------
-- 盘口与赔率快照（仅做数据展示，不做真钱结算）
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS markets (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id    UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    market_type TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_markets_event_id ON markets (event_id);

CREATE TABLE IF NOT EXISTS odds_snapshots (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    market_id    UUID NOT NULL REFERENCES markets (id) ON DELETE CASCADE,
    provider_id  UUID REFERENCES data_providers (id) ON DELETE SET NULL,
    selection    TEXT NOT NULL,
    decimal_odds NUMERIC(10, 4) NOT NULL CHECK (decimal_odds > 1),
    observed_at  TIMESTAMPTZ NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_odds_snapshots_market_observed
    ON odds_snapshots (market_id, observed_at DESC);
CREATE INDEX IF NOT EXISTS idx_odds_snapshots_provider_id ON odds_snapshots (provider_id);

-- ----------------------------------------------------------------------------
-- 数据供应商拉取日志（data_providers 表定义在盘口之前，
-- 因 odds_snapshots.provider_id 外键引用它）
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS provider_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider_id UUID NOT NULL REFERENCES data_providers (id) ON DELETE CASCADE,
    level       TEXT NOT NULL DEFAULT 'info',
    message     TEXT NOT NULL,
    latency_ms  INT CHECK (latency_ms IS NULL OR latency_ms >= 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_provider_logs_provider_id ON provider_logs (provider_id);
CREATE INDEX IF NOT EXISTS idx_provider_logs_created_at ON provider_logs (created_at DESC);

-- ----------------------------------------------------------------------------
-- 收藏、虚拟积分钱包 / 流水、模拟投注 / 结算
-- 虚拟积分仅用于模拟展示，与任何支付 / 现金系统隔离，不可兑现。
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS favorites (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event_id   UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, event_id)
);
CREATE INDEX IF NOT EXISTS idx_favorites_user_id ON favorites (user_id);

CREATE TABLE IF NOT EXISTS virtual_wallets (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    balance_points BIGINT NOT NULL DEFAULT 0 CHECK (balance_points >= 0),
    currency_label TEXT NOT NULL DEFAULT '虚拟积分',
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS virtual_ledger (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    wallet_id      UUID NOT NULL REFERENCES virtual_wallets (id) ON DELETE CASCADE,
    user_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind           TEXT NOT NULL
                   CHECK (kind IN ('grant', 'stake', 'payout', 'refund', 'adjustment')),
    amount_points  BIGINT NOT NULL,
    balance_after  BIGINT NOT NULL,
    reason         TEXT NOT NULL,
    operator_id    UUID,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
COMMENT ON TABLE virtual_ledger IS
    '虚拟积分流水：追加式（append-only）。应用层不提供 UPDATE / DELETE 接口；'
    '冲正只能用一笔方向相反的新流水 + 必填 reason 完成，禁止直接改余额或改历史。';
CREATE INDEX IF NOT EXISTS idx_virtual_ledger_user_created
    ON virtual_ledger (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_virtual_ledger_wallet_id ON virtual_ledger (wallet_id);

CREATE TABLE IF NOT EXISTS simulated_bets (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    event_id     UUID NOT NULL REFERENCES events (id) ON DELETE CASCADE,
    market_id    UUID REFERENCES markets (id) ON DELETE SET NULL,
    selection    TEXT NOT NULL,
    stake_points BIGINT NOT NULL CHECK (stake_points > 0),
    decimal_odds NUMERIC(10, 4) NOT NULL CHECK (decimal_odds > 1),
    status       TEXT NOT NULL DEFAULT 'open'
                 CHECK (status IN ('open', 'won', 'lost', 'void')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    settled_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_simulated_bets_user_id ON simulated_bets (user_id);
CREATE INDEX IF NOT EXISTS idx_simulated_bets_event_id ON simulated_bets (event_id);
CREATE INDEX IF NOT EXISTS idx_simulated_bets_status ON simulated_bets (status);

CREATE TABLE IF NOT EXISTS simulated_settlements (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    bet_id        UUID NOT NULL UNIQUE REFERENCES simulated_bets (id) ON DELETE CASCADE,
    result_points BIGINT NOT NULL,
    settled_by    UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ----------------------------------------------------------------------------
-- 客服工单
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS customer_tickets (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID REFERENCES users (id) ON DELETE SET NULL,
    title      TEXT NOT NULL,
    category   TEXT NOT NULL CHECK (category IN ('feedback', 'complaint', 'other')),
    status     TEXT NOT NULL DEFAULT 'open'
               CHECK (status IN ('open', 'in_progress', 'resolved', 'closed')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_customer_tickets_user_id ON customer_tickets (user_id);
CREATE INDEX IF NOT EXISTS idx_customer_tickets_status ON customer_tickets (status);

CREATE TABLE IF NOT EXISTS ticket_replies (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id  UUID NOT NULL REFERENCES customer_tickets (id) ON DELETE CASCADE,
    admin_id   UUID REFERENCES admin_users (id) ON DELETE SET NULL,
    author_kind TEXT NOT NULL CHECK (author_kind IN ('user', 'admin')),
    content    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_ticket_replies_ticket_id ON ticket_replies (ticket_id);

-- ----------------------------------------------------------------------------
-- 管理员审计日志（追加式）与系统设置
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id          BIGSERIAL PRIMARY KEY,
    admin_id    UUID REFERENCES admin_users (id) ON DELETE SET NULL,
    action      TEXT NOT NULL,
    entity_type TEXT,
    entity_id   TEXT,
    detail      JSONB,
    ip_address  INET,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
COMMENT ON TABLE admin_audit_logs IS
    '管理员审计日志：追加式（append-only），禁止 UPDATE / DELETE。'
    '部署时应对应用所用的数据库角色 REVOKE 该表的 UPDATE、DELETE 权限'
    '（见 docs/SECURITY-AUDIT.md），仅保留 INSERT / SELECT；不要在迁移里写'
    ' REVOKE 等危险语句。本表只记录操作事实，不记录密码、密钥、TOTP 明文。';
CREATE INDEX IF NOT EXISTS idx_admin_audit_logs_admin_created
    ON admin_audit_logs (admin_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_admin_audit_logs_action ON admin_audit_logs (action);

CREATE TABLE IF NOT EXISTS system_settings (
    key        TEXT PRIMARY KEY,
    value      JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ----------------------------------------------------------------------------
-- 支付资料（仅合法订阅 / 退款用）与合法订单、退款
-- 与虚拟积分完全隔离：虚拟积分不可兑现，支付资料不参与模拟投注结算。
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS payment_profiles (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         TEXT NOT NULL CHECK (kind IN ('alipay', 'bank', 'other', 'crypto')),
    display_name TEXT,
    token_ref    TEXT,
    is_verified  BOOLEAN NOT NULL DEFAULT false,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
COMMENT ON TABLE payment_profiles IS
    '支付资料：仅合法订阅 / 退款用，与虚拟积分隔离。display_name 只存脱敏后'
    '的展示值（如尾号）；token_ref 只存外部 token 引用，不存卡号 / 账号原文。';
CREATE INDEX IF NOT EXISTS idx_payment_profiles_user_id ON payment_profiles (user_id);

CREATE TABLE IF NOT EXISTS payment_profile_changes (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    profile_id UUID NOT NULL REFERENCES payment_profiles (id) ON DELETE CASCADE,
    admin_id   UUID REFERENCES admin_users (id) ON DELETE SET NULL,
    action     TEXT NOT NULL,
    detail     JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_payment_profile_changes_profile_id
    ON payment_profile_changes (profile_id);

CREATE TABLE IF NOT EXISTS legal_orders (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    order_no     TEXT NOT NULL UNIQUE,
    title        TEXT NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents >= 0),
    status       TEXT NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('paid', 'refunded', 'pending')),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_legal_orders_user_id ON legal_orders (user_id);

CREATE TABLE IF NOT EXISTS refunds (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id       UUID NOT NULL REFERENCES legal_orders (id) ON DELETE RESTRICT,
    amount_cents   BIGINT NOT NULL CHECK (amount_cents > 0),
    reason         TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'pending'
                   CHECK (status IN ('pending', 'approved', 'rejected', 'failed')),
    reviewed_by    UUID REFERENCES admin_users (id) ON DELETE SET NULL,
    reviewed_at    TIMESTAMPTZ,
    failure_reason TEXT,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_refunds_order_id ON refunds (order_id);
CREATE INDEX IF NOT EXISTS idx_refunds_status ON refunds (status);

-- ============================================================================
-- 种子：角色与权限及角色-权限映射（幂等，可重跑）
-- 不种子任何管理员账号，不种子任何赛事 / 赔率假数据。
-- ============================================================================
INSERT INTO admin_roles (name, description) VALUES
    ('super_admin',    '超级管理员：全部权限'),
    ('event_admin',    '赛事管理员：赛事上下线与展示管理'),
    ('data_admin',     '数据管理员：供应商与数据接入管理'),
    ('support_admin',  '客服管理员：用户查看与工单处理'),
    ('finance_auditor','财务审计：合法订单退款审核与审计查看')
ON CONFLICT (name) DO NOTHING;

INSERT INTO admin_permissions (name, description) VALUES
    ('dashboard.view',  '查看首页总览'),
    ('users.view',      '查看用户'),
    ('users.manage',    '管理用户（禁用 / 恢复等）'),
    ('events.view',     '查看赛事'),
    ('events.manage',   '管理赛事（新建 / 编辑 / 上下线 / 隐藏）'),
    ('data.view',       '查看数据供应商与拉取状态'),
    ('data.manage',     '管理数据供应商与手动同步'),
    ('sim.view',        '查看模拟积分与模拟投注'),
    ('sim.adjust',      '调整虚拟积分（须填原因，记审计）'),
    ('tickets.view',    '查看客服工单'),
    ('tickets.manage',  '处理客服工单（回复 / 改状态）'),
    ('admins.view',     '查看管理员与角色'),
    ('admins.manage',   '管理管理员与角色分配'),
    ('settings.view',   '查看系统设置'),
    ('settings.manage', '修改系统设置'),
    ('audit.view',      '查看审计日志'),
    ('refunds.view',    '查看合法订单退款'),
    ('refunds.review',  '审核合法订单退款（批准 / 驳回）')
ON CONFLICT (name) DO NOTHING;

-- 角色-权限映射（与 docs/PERMISSIONS.md 的矩阵保持一致；职责分离见该文档）
INSERT INTO admin_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM admin_roles r
JOIN admin_permissions p ON p.name IN (
    'dashboard.view','users.view','users.manage',
    'events.view','events.manage',
    'data.view','data.manage',
    'sim.view','sim.adjust',
    'tickets.view','tickets.manage',
    'admins.view','admins.manage',
    'settings.view','settings.manage',
    'audit.view','refunds.view','refunds.review'
)
WHERE r.name = 'super_admin'
ON CONFLICT DO NOTHING;

INSERT INTO admin_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM admin_roles r
JOIN admin_permissions p ON p.name IN (
    'dashboard.view','events.view','events.manage','data.view'
)
WHERE r.name = 'event_admin'
ON CONFLICT DO NOTHING;

INSERT INTO admin_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM admin_roles r
JOIN admin_permissions p ON p.name IN (
    'dashboard.view','data.view','data.manage','events.view'
)
WHERE r.name = 'data_admin'
ON CONFLICT DO NOTHING;

INSERT INTO admin_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM admin_roles r
JOIN admin_permissions p ON p.name IN (
    'dashboard.view','users.view','tickets.view','tickets.manage','refunds.view'
)
WHERE r.name = 'support_admin'
ON CONFLICT DO NOTHING;

INSERT INTO admin_role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM admin_roles r
JOIN admin_permissions p ON p.name IN (
    'dashboard.view','audit.view','refunds.view','refunds.review',
    'sim.view','users.view','data.view'
)
WHERE r.name = 'finance_auditor'
ON CONFLICT DO NOTHING;
