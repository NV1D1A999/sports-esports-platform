-- ============================================================================
-- 00011  support tickets — 客服工单做真（2026-12-04）
-- ============================================================================
-- 背景：00008 建的 customer_tickets 只有 title/category/status，没有工单
-- 正文（body）与联系方式（contact），ticket_replies 也没有 user_id；
-- user-web /support 提交只是本地演示提示，不会真的创建工单。
-- 本迁移只做加法（ADD COLUMN / CREATE INDEX IF NOT EXISTS），幂等可重跑，
-- 不改旧表结构、不删列、不改已有列含义。
-- 新增：
--   * customer_tickets.body：工单内容（必填，创建时由用户填写）。
--   * customer_tickets.contact：联系方式（可选，如邮箱/电话/QQ）。
--   * ticket_replies.user_id：回复人是用户时的用户 id（管理员回复时
--     为 NULL，仍用 admin_id；与 author_kind 配合区分回复方）。
-- 状态沿用 00008 的 open/in_progress/resolved/closed，对应中文
-- 待处理/处理中/已回复/已关闭（映射见后端 tickets.go 与用户端 api.ts）。
-- 鉴权规则（与代码一致）：用户工单只认用户 JWT（kind=user），未登录
-- 创建一律 401，无游客流程；用户只能看到自己的工单；管理员侧复用
-- 现有 RBAC（tickets.view / tickets.manage），只有 support_admin 与
-- super_admin 能回复/改状态。
-- ============================================================================

ALTER TABLE customer_tickets
    ADD COLUMN IF NOT EXISTS body TEXT NOT NULL DEFAULT '';

ALTER TABLE customer_tickets
    ADD COLUMN IF NOT EXISTS contact TEXT;

ALTER TABLE ticket_replies
    ADD COLUMN IF NOT EXISTS user_id UUID REFERENCES users (id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_customer_tickets_user_created
    ON customer_tickets (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ticket_replies_user_id
    ON ticket_replies (user_id);
