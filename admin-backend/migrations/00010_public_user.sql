-- ============================================================================
-- 00010  public user API — 第三 / 五阶段
-- ============================================================================
-- 只做加法，幂等可重跑。不种子任何赛事 / 赔率 / 用户假数据。
-- 新增：
--   * user_password_resets：用户找回密码 token（只存 SHA-256 摘要，
--     1 小时有效，用后作废；token 原文绝不入库、不记日志）。
--   * system_settings['sim.initial_grant_points']：新用户注册初始虚拟积分，
--     默认 1000（虚拟积分，不可兑换现金）。
-- 公开接口本身不建新表：复用 users / user_sessions / favorites /
-- virtual_wallets / virtual_ledger / simulated_bets /
-- simulated_settlements / events / event_scores / markets /
-- odds_snapshots / leagues / data_providers。
-- ============================================================================

CREATE TABLE IF NOT EXISTS user_password_resets (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_user_password_resets_user_id
    ON user_password_resets (user_id);
CREATE INDEX IF NOT EXISTS idx_user_password_resets_token_hash
    ON user_password_resets (token_hash);

-- 新用户注册初始虚拟积分（默认 1000 分；管理员可在系统设置里改）。
INSERT INTO system_settings (key, value)
VALUES ('sim.initial_grant_points', '1000'::jsonb)
ON CONFLICT (key) DO NOTHING;
