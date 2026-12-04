"use client";

import { useState, type FormEvent } from "react";
import { useAuth } from "../../lib/auth";

export default function LoginPage() {
  const { login } = useAuth();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [totp, setTotp] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await login(email.trim(), password, totp.trim() || undefined);
    } catch (err) {
      // 只显示后端返回的错误，不透露账号是否存在。
      setError(err instanceof Error ? err.message : "登录失败，请稍后重试");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-ink px-4">
      <div className="w-full max-w-md">
        <div className="mb-8 text-center">
          <span className="mx-auto mb-4 flex h-12 w-12 items-center justify-center rounded-xl bg-brand text-xl font-bold text-white">
            B
          </span>
          <h1 className="text-xl font-semibold text-fog">管理后台登录</h1>
          <p className="mt-1 text-sm text-muted">体育 · 电竞平台 · 仅限授权管理员</p>
        </div>

        <form
          onSubmit={onSubmit}
          className="rounded-card border border-line bg-card p-6 shadow-2xl"
        >
          <label className="block text-sm text-muted" htmlFor="email">
            邮箱
          </label>
          <input
            id="email"
            type="email"
            required
            autoComplete="username"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="admin@example.com"
            className="mt-1.5 w-full rounded-lg border border-line bg-page px-3 py-2.5 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />

          <label className="mt-4 block text-sm text-muted" htmlFor="password">
            密码
          </label>
          <input
            id="password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="请输入密码"
            className="mt-1.5 w-full rounded-lg border border-line bg-page px-3 py-2.5 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />

          <label className="mt-4 block text-sm text-muted" htmlFor="totp">
            TOTP 验证码（6 位，如已开启）
          </label>
          <input
            id="totp"
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={6}
            pattern="[0-9]{6}"
            value={totp}
            onChange={(e) => setTotp(e.target.value.replace(/\D/g, ""))}
            placeholder="123456"
            className="mt-1.5 w-full rounded-lg border border-line bg-page px-3 py-2.5 text-sm tracking-[0.3em] text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />

          {error ? (
            <p role="alert" className="mt-4 rounded-lg border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-[#F87171]">
              {error}
            </p>
          ) : null}

          <button
            type="submit"
            disabled={submitting}
            className="mt-6 w-full rounded-lg bg-brand py-2.5 text-sm font-medium text-white transition-colors hover:bg-brand2 disabled:opacity-60"
          >
            {submitting ? "登录中…" : "登录"}
          </button>
        </form>

        <p className="mt-6 text-center text-xs leading-relaxed text-muted">
          本后台仅管理合法赛事信息、数据展示、虚拟积分模拟及系统运营。
          <br />
          虚拟积分，不可兑换现金。
        </p>
      </div>
    </div>
  );
}
