-- ============================================================================
-- 00009  admin fixes — 联调修复迁移（2026-12-04 全栈联调发现）
-- ============================================================================
-- 背景：as-shipped 的后端在真实 Postgres 17 上启动即失败：
--   `创建初始超级管理员失败: ERROR: column "role" of relation
--    "admin_users" does not exist (SQLSTATE 42703)`，进程 exit 1。
-- 原因是 Go 代码与 00008 迁移的模型不一致：代码按单角色字符串
-- （admin_users.role / disabled）、会话表 admin_sessions、审计列
-- resource_type/resource_id/details 等编写，而 00008 用的是另一套
-- 模型（status、admin_user_roles 连接表、entity_type/entity_id/detail）。
-- 本迁移只做加法（ADD COLUMN / CREATE TABLE IF NOT EXISTS），幂等可重跑，
-- 不改 00008 已有列的含义；代码侧的表名映射（providers→data_providers、
-- tickets→customer_tickets、settings→system_settings、
-- sim_settlements→simulated_settlements 等）另见后端代码修复。
-- 审计与流水不可变：用触发器强制（即使表 owner 也无法 UPDATE/DELETE），
-- 因为 REVOKE 对表 owner 无效，触发器才是真正可执行的控制。
-- ============================================================================

-- --- 管理员：代码要用的 role / disabled 列 ---------------------------------
ALTER TABLE admin_users
    ADD COLUMN IF NOT EXISTS role TEXT NOT NULL DEFAULT 'support_admin'
        CHECK (role IN ('super_admin', 'event_admin', 'data_admin', 'support_admin', 'finance_auditor'));
ALTER TABLE admin_users
    ADD COLUMN IF NOT EXISTS disabled BOOLEAN NOT NULL DEFAULT false;
-- 已有 status='disabled' 的行同步到 disabled 列（00008 种子无管理员行，此为防御性同步）。
UPDATE admin_users SET disabled = true WHERE status = 'disabled';

-- --- 管理员会话表（登录/刷新/退出都依赖它，00008 漏建）--------------------
CREATE TABLE IF NOT EXISTS admin_sessions (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id           UUID NOT NULL REFERENCES admin_users (id) ON DELETE CASCADE,
    refresh_token_hash TEXT NOT NULL,
    expires_at         TIMESTAMPTZ NOT NULL,
    revoked_at         TIMESTAMPTZ,
    ip_address         INET,
    user_agent         TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_admin_id ON admin_sessions (admin_id);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_token_hash ON admin_sessions (refresh_token_hash);

-- --- 登录日志：代码要用的 email 列 ------------------------------------------
ALTER TABLE admin_login_logs ADD COLUMN IF NOT EXISTS email TEXT;

-- --- 审计日志：代码要用的 resource_type / resource_id / details 列 ---------
ALTER TABLE admin_audit_logs ADD COLUMN IF NOT EXISTS resource_type TEXT;
ALTER TABLE admin_audit_logs ADD COLUMN IF NOT EXISTS resource_id TEXT;
ALTER TABLE admin_audit_logs ADD COLUMN IF NOT EXISTS details JSONB;

-- --- 前台用户：代码要用的 disabled 列 ---------------------------------------
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS disabled BOOLEAN NOT NULL DEFAULT false;
UPDATE users SET disabled = true WHERE status IN ('suspended', 'disabled');

-- --- 前台用户会话：代码要用的 user_agent / last_seen_at 列 ------------------
ALTER TABLE user_sessions ADD COLUMN IF NOT EXISTS user_agent TEXT;
ALTER TABLE user_sessions ADD COLUMN IF NOT EXISTS last_seen_at TIMESTAMPTZ;

-- --- 数据告警表（首页与 /data/alerts 都依赖它，00008 漏建）-----------------
CREATE TABLE IF NOT EXISTS data_alerts (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    severity    TEXT NOT NULL DEFAULT 'warning',
    message     TEXT NOT NULL,
    provider_id UUID REFERENCES data_providers (id) ON DELETE SET NULL,
    resolved    BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_data_alerts_created_at ON data_alerts (created_at DESC);

-- --- 退款：代码要用的 decision_note 列 --------------------------------------
ALTER TABLE refunds ADD COLUMN IF NOT EXISTS decision_note TEXT;

-- --- 追加式表不可变：触发器强制（owner 也无法 UPDATE/DELETE）---------------
-- 注意：日后如需 DBA 人工修正，必须先 DROP TRIGGER（并留审计记录），
-- 本迁移不写 REVOKE（00008 注释已说明原因，且 REVOKE 对表 owner 无效）。
CREATE OR REPLACE FUNCTION forbid_append_only_mutation() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'append-only table % does not allow %', TG_TABLE_NAME, TG_OP;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_admin_audit_logs_immutable ON admin_audit_logs;
CREATE TRIGGER trg_admin_audit_logs_immutable
    BEFORE UPDATE OR DELETE ON admin_audit_logs
    FOR EACH ROW EXECUTE FUNCTION forbid_append_only_mutation();

DROP TRIGGER IF EXISTS trg_virtual_ledger_immutable ON virtual_ledger;
CREATE TRIGGER trg_virtual_ledger_immutable
    BEFORE UPDATE OR DELETE ON virtual_ledger
    FOR EACH ROW EXECUTE FUNCTION forbid_append_only_mutation();
