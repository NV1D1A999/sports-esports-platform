"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, useObject, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Card } from "../../../components/StatCard";

interface ProviderRow {
  id: string;
  name?: string;
  type?: string;
  status?: string;
  connected?: boolean;
  last_sync_at?: string;
}

interface ProviderLog {
  id?: string;
  level?: string;
  message?: string;
  created_at?: string;
}

interface OddRow {
  id?: string;
  event_id?: string;
  market?: string;
  selection?: string;
  odds?: number;
  value?: number;
  expires_at?: string;
  updated_at?: string;
}

interface AlertRow {
  id?: string;
  level?: string;
  message?: string;
  created_at?: string;
}

export default function DataPage() {
  const [eventId, setEventId] = useState("");
  const [oddsEventId, setOddsEventId] = useState("");
  const [selectedProvider, setSelectedProvider] = useState<ProviderRow | null>(null);
  const [testing, setTesting] = useState<string | null>(null);
  const [testMsg, setTestMsg] = useState<string | null>(null);

  const providers = useList<ProviderRow>("/api/admin/v1/providers");
  const ws = useObject<{ status?: string; connected?: boolean; clients?: number }>(
    "/api/admin/v1/ws-status",
  );
  const alerts = useList<AlertRow>("/api/admin/v1/data/alerts");
  const odds = useList<OddRow>(
    oddsEventId ? `/api/admin/v1/odds?event_id=${encodeURIComponent(oddsEventId)}` : null,
    [oddsEventId],
  );

  async function testProvider(p: ProviderRow) {
    setTesting(p.id);
    setTestMsg(null);
    try {
      const res = await api.post<{ ok?: boolean; latency_ms?: number; message?: string }>(
        `/api/admin/v1/providers/${encodeURIComponent(p.id)}/test`,
        {},
      );
      setTestMsg(`连接测试完成：${res.message ?? "成功"}`);
      await providers.reload();
    } catch (e) {
      setTestMsg(e instanceof Error ? `连接测试失败：${e.message}` : "连接测试失败");
    } finally {
      setTesting(null);
    }
  }

  return (
    <div className="space-y-6">
      <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
        手工录入赔率/比分已关闭（2026-12-04）：赔率和比分只能来自授权数据源。
        未接入授权数据源时，本页与用户端一律显示“暂无数据”，不展示任何手工或随机赔率。
      </p>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <Card title="WebSocket 状态">
          {ws.loading ? (
            <p className="text-sm text-muted">加载中…</p>
          ) : ws.error ? (
            <p className="text-sm text-[#F87171]">{ws.error}</p>
          ) : (
            <div className="space-y-2 text-sm">
              <p>
                状态：
                <Badge tone={ws.data?.connected || ws.data?.status === "connected" ? "green" : "amber"}>
                  {ws.data?.status ?? (ws.data?.connected ? "已连接" : "暂无数据")}
                </Badge>
              </p>
              <p className="text-muted">
                连接客户端数：{typeof ws.data?.clients === "number" ? ws.data.clients : "暂无数据"}
              </p>
            </div>
          )}
        </Card>

        <Card title="异常告警">
          {alerts.loading ? (
            <p className="text-sm text-muted">加载中…</p>
          ) : alerts.error ? (
            <p className="text-sm text-[#F87171]">{alerts.error}</p>
          ) : alerts.rows.length === 0 ? (
            <p className="text-sm text-muted">暂无数据</p>
          ) : (
            <ul className="space-y-2">
              {alerts.rows.map((a, i) => (
                <li key={String(a.id ?? i)} className="rounded-lg border border-line bg-page px-3 py-2 text-sm">
                  <Badge tone={a.level === "error" ? "red" : "amber"}>{a.level ?? "提醒"}</Badge>
                  <span className="ml-2 text-fog">{a.message ?? "—"}</span>
                  <span className="block text-xs text-muted">{formatTime(a.created_at)}</span>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>

      <section>
        <h2 className="mb-3 text-base font-semibold text-fog">供应商</h2>
        {testMsg ? (
          <p className="mb-3 rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
            {testMsg}
          </p>
        ) : null}
        {providers.loading ? (
          <LoadingState />
        ) : providers.error ? (
          <ErrorState message={providers.error} onRetry={() => void providers.reload()} />
        ) : (
          <DataTable<ProviderRow>
            rows={providers.rows}
            emptyTitle="暂无数据"
            emptyDescription="尚未接入任何数据源供应商。"
            onRowClick={setSelectedProvider}
            columns={[
              { key: "name", header: "供应商", render: (r) => r.name ?? r.id },
              { key: "type", header: "类型", render: (r) => r.type ?? "—" },
              {
                key: "status",
                header: "状态",
                render: (r) =>
                  r.connected || r.status === "connected" || r.status === "ok" ? (
                    <Badge tone="green">已连接</Badge>
                  ) : (
                    <Badge tone="amber">{r.status ?? "未连接"}</Badge>
                  ),
              },
              { key: "sync", header: "最近同步", render: (r) => formatTime(r.last_sync_at) },
              {
                key: "test",
                header: "连接测试",
                render: (r) => (
                  <button
                    type="button"
                    disabled={testing === r.id}
                    onClick={(e) => {
                      e.stopPropagation();
                      void testProvider(r);
                    }}
                    className="rounded-md border border-line bg-card2 px-2 py-1 text-xs text-fog hover:border-brand disabled:opacity-60"
                  >
                    {testing === r.id ? "测试中…" : "测试连接"}
                  </button>
                ),
              },
            ]}
          />
        )}
      </section>

      {selectedProvider ? (
        <ProviderLogs
          provider={selectedProvider}
          onClose={() => setSelectedProvider(null)}
        />
      ) : null}

      <section>
        <h2 className="mb-3 text-base font-semibold text-fog">赔率来源与历史</h2>
        <form
          className="mb-3 flex flex-col gap-2 sm:flex-row"
          onSubmit={(e) => {
            e.preventDefault();
            setOddsEventId(eventId.trim());
          }}
        >
          <input
            value={eventId}
            onChange={(e) => setEventId(e.target.value)}
            placeholder="输入赛事 ID 查询赔率"
            className="flex-1 rounded-lg border border-line bg-card px-3 py-2.5 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />
          <button
            type="submit"
            className="rounded-lg bg-brand px-5 py-2.5 text-sm font-medium text-white hover:bg-brand2"
          >
            查询赔率
          </button>
        </form>
        {!oddsEventId ? (
          <p className="text-sm text-muted">请输入赛事 ID 后查询赔率历史。</p>
        ) : odds.loading ? (
          <LoadingState />
        ) : odds.error ? (
          <ErrorState message={odds.error} onRetry={() => void odds.reload()} />
        ) : (
          <DataTable<OddRow>
            rows={odds.rows}
            emptyTitle="暂无数据"
            emptyDescription="该赛事暂无赔率记录。"
            columns={[
              { key: "market", header: "盘口", render: (r) => r.market ?? "—" },
              { key: "sel", header: "选项", render: (r) => r.selection ?? "—" },
              {
                key: "odds",
                header: "赔率",
                render: (r) => (
                  <span className="font-mono text-oddblue">
                    {typeof r.odds === "number" ? r.odds : (r.value ?? "—")}
                  </span>
                ),
              },
              { key: "updated", header: "更新时间", render: (r) => formatTime(r.updated_at) },
              {
                key: "exp",
                header: "有效期",
                render: (r) => {
                  const expired = r.expires_at
                    ? new Date(r.expires_at).getTime() < Date.now()
                    : false;
                  return expired ? (
                    <Badge tone="red">已过期</Badge>
                  ) : (
                    <span className="text-muted">{formatTime(r.expires_at)}</span>
                  );
                },
              },
            ]}
          />
        )}
      </section>
    </div>
  );
}

function ProviderLogs({
  provider,
  onClose,
}: {
  provider: ProviderRow;
  onClose: () => void;
}) {
  const logs = useList<ProviderLog>(
    `/api/admin/v1/providers/${encodeURIComponent(provider.id)}/logs`,
    [provider.id],
  );
  return (
    <Card
      title={`供应商日志 · ${provider.name ?? provider.id}`}
      action={
        <button
          type="button"
          onClick={onClose}
          className="rounded-lg border border-line px-3 py-1.5 text-xs text-muted hover:text-fog"
        >
          关闭
        </button>
      }
    >
      {logs.loading ? (
        <p className="text-sm text-muted">加载中…</p>
      ) : logs.error ? (
        <p className="text-sm text-[#F87171]">{logs.error}</p>
      ) : logs.rows.length === 0 ? (
        <p className="text-sm text-muted">暂无数据</p>
      ) : (
        <ul className="space-y-2">
          {logs.rows.map((l, i) => (
            <li key={String(l.id ?? i)} className="rounded-lg border border-line bg-page px-3 py-2 text-sm">
              <span className="text-muted">{formatTime(l.created_at)}</span>
              <span className="ml-2 text-fog">{l.message ?? "—"}</span>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}
