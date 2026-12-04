"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, useObject, formatTime } from "../../../lib/useApi";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Card } from "../../../components/StatCard";
import { Badge } from "../../../components/Badge";

interface SettingsData {
  site_name?: string;
  logo_url?: string;
  announcement?: string;
  locale?: string;
  language?: string;
  home_config?: Record<string, unknown>;
  [key: string]: unknown;
}

interface SysLogRow {
  id?: string;
  level?: string;
  message?: string;
  created_at?: string;
}

const LANG_OPTIONS = [
  { value: "zh-CN", label: "简体中文" },
  { value: "zh-TW", label: "繁體中文" },
  { value: "en", label: "English" },
];

export default function SettingsPage() {
  const settings = useObject<SettingsData>("/api/admin/v1/settings");
  const logs = useList<SysLogRow>("/api/admin/v1/settings/logs");
  const health = useObject<{ status?: string; uptime?: string; version?: string }>(
    "/api/admin/v1/healthz",
  );
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const [form, setForm] = useState<SettingsData | null>(null);
  const current = form ?? settings.data ?? {};

  function set<K extends keyof SettingsData>(key: K, value: SettingsData[K]) {
    setForm({ ...current, [key]: value });
  }

  async function save() {
    setBusy(true);
    setMsg(null);
    try {
      await api.patch("/api/admin/v1/settings", current);
      setMsg("设置已保存");
      setForm(null);
      await settings.reload();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "保存失败");
    } finally {
      setBusy(false);
    }
  }

  async function backup() {
    setBusy(true);
    setMsg(null);
    try {
      await api.post("/api/admin/v1/settings/backup", {});
      setMsg("备份任务已触发，请稍后在系统日志中确认");
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "备份失败");
    } finally {
      setBusy(false);
    }
  }

  if (settings.loading) return <LoadingState />;
  if (settings.error)
    return <ErrorState message={settings.error} onRetry={() => void settings.reload()} />;

  return (
    <div className="space-y-6">
      {msg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {msg}
        </p>
      ) : null}

      <Card title="站点设置">
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <Field label="网站名称">
            <input
              value={current.site_name ?? ""}
              onChange={(e) => set("site_name", e.target.value)}
              placeholder="未设置"
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
            />
          </Field>
          <Field label="Logo URL">
            <input
              value={current.logo_url ?? ""}
              onChange={(e) => set("logo_url", e.target.value)}
              placeholder="https://…"
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
            />
          </Field>
          <Field label="多语言">
            <select
              value={current.locale ?? current.language ?? "zh-CN"}
              onChange={(e) => set("locale", e.target.value)}
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
            >
              {LANG_OPTIONS.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </select>
          </Field>
          <Field label="公告">
            <input
              value={current.announcement ?? ""}
              onChange={(e) => set("announcement", e.target.value)}
              placeholder="未设置"
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
            />
          </Field>
        </div>
        <div className="mt-5 flex flex-wrap gap-2">
          <button
            type="button"
            disabled={busy}
            onClick={() => void save()}
            className="rounded-lg bg-brand px-5 py-2.5 text-sm font-medium text-white disabled:opacity-60"
          >
            {busy ? "保存中…" : "保存设置"}
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void backup()}
            className="rounded-lg border border-line bg-card2 px-5 py-2.5 text-sm text-fog disabled:opacity-60"
          >
            备份系统
          </button>
        </div>
        <p className="mt-3 text-xs text-muted">
          首页配置随站点设置一并保存；无数据时字段留空显示“未设置”，不编造默认值。
        </p>
      </Card>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card title="运行监控">
          {health.loading ? (
            <p className="text-sm text-muted">加载中…</p>
          ) : health.error ? (
            <p className="text-sm text-[#F87171]">{health.error}</p>
          ) : (
            <div className="space-y-2 text-sm">
              <p>
                服务状态：
                <Badge tone={health.data?.status === "ok" ? "green" : "amber"}>
                  {health.data?.status ?? "暂无数据"}
                </Badge>
              </p>
              <p className="text-muted">版本：{health.data?.version ?? "暂无数据"}</p>
              <p className="text-muted">运行时间：{health.data?.uptime ?? "暂无数据"}</p>
            </div>
          )}
        </Card>

        <Card title="系统日志">
          {logs.loading ? (
            <p className="text-sm text-muted">加载中…</p>
          ) : logs.error ? (
            <p className="text-sm text-[#F87171]">{logs.error}</p>
          ) : logs.rows.length === 0 ? (
            <p className="text-sm text-muted">暂无数据</p>
          ) : (
            <ul className="max-h-64 space-y-2 overflow-y-auto">
              {logs.rows.map((l, i) => (
                <li key={String(l.id ?? i)} className="rounded-lg border border-line bg-page px-3 py-2 text-sm">
                  <span className="text-muted">{formatTime(l.created_at)}</span>
                  <span className="ml-2 text-fog">{l.message ?? "—"}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block text-sm text-muted">
      {label}
      <span className="mt-1.5 block">{children}</span>
    </label>
  );
}
