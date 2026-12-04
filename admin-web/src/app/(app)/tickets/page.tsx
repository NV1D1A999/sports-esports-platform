"use client";

import { useEffect, useState } from "react";
import { api } from "../../../lib/api";
import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Drawer } from "../../../components/Modal";

interface TicketReply {
  id: string;
  author_kind?: string;
  admin_id?: string | null;
  content?: string;
  created_at?: string;
}

interface TicketRow {
  id: string;
  subject?: string;
  title?: string;
  user_id?: string;
  user_email?: string;
  status?: string;
  status_label?: string;
  category?: string;
  contact?: string;
  created_at?: string;
  updated_at?: string;
  content?: string;
  body?: string;
  reply_count?: number;
  replies?: TicketReply[];
}

/** 库内状态 → 中文（与后端映射一致：待处理/处理中/已回复/已关闭）。 */
const STATUS_LABEL: Record<string, string> = {
  open: "待处理",
  in_progress: "处理中",
  resolved: "已回复",
  closed: "已关闭",
};

const STATUS_FLOW = ["open", "in_progress", "resolved", "closed"];

export default function TicketsPage() {
  const [statusFilter, setStatusFilter] = useState("");
  const [selected, setSelected] = useState<TicketRow | null>(null);
  const [detail, setDetail] = useState<TicketRow | null>(null);
  const [detailError, setDetailError] = useState<string | null>(null);
  const [reply, setReply] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const path =
    "/api/admin/v1/tickets" + (statusFilter ? `?status=${statusFilter}` : "");
  const { rows, loading, error, reload } = useList<TicketRow>(path, [statusFilter]);

  // 选中工单后拉详情（含全部回复），列表行本身不带 replies。
  useEffect(() => {
    if (!selected) {
      setDetail(null);
      return;
    }
    setDetail(selected);
    setDetailError(null);
    let cancelled = false;
    api
      .get<TicketRow>(`/api/admin/v1/tickets/${encodeURIComponent(selected.id)}`)
      .then((d) => {
        if (!cancelled) setDetail(d);
      })
      .catch((e) => {
        if (!cancelled)
          setDetailError(e instanceof Error ? e.message : "详情加载失败");
      });
    return () => {
      cancelled = true;
    };
  }, [selected]);

  async function sendReply() {
    if (!selected || !reply.trim()) return;
    setBusy(true);
    setMsg(null);
    try {
      const res = await api.post<{ status?: string; status_label?: string }>(
        `/api/admin/v1/tickets/${encodeURIComponent(selected.id)}/reply`,
        { content: reply.trim() },
      );
      setMsg(
        `回复已发送${res.status_label ? `，工单状态变为 ${res.status_label}` : ""}（已记审计）`,
      );
      setReply("");
      await reload();
      // 刷新详情以显示新回复与新状态。
      const d = await api.get<TicketRow>(
        `/api/admin/v1/tickets/${encodeURIComponent(selected.id)}`,
      );
      setDetail(d);
      setSelected((s) => (s && res.status ? { ...s, status: res.status } : s));
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "回复失败");
    } finally {
      setBusy(false);
    }
  }

  async function changeStatus(status: string) {
    if (!selected) return;
    setBusy(true);
    setMsg(null);
    try {
      const res = await api.patch<{ status?: string; status_label?: string }>(
        `/api/admin/v1/tickets/${encodeURIComponent(selected.id)}/status`,
        { status },
      );
      setMsg(`工单状态已更新为 ${res.status_label ?? status}（已记审计）`);
      await reload();
      setSelected((s) => (s ? { ...s, status: res.status ?? status } : s));
      setDetail((d) =>
        d ? { ...d, status: res.status ?? status, status_label: res.status_label } : d,
      );
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "状态更新失败");
    } finally {
      setBusy(false);
    }
  }

  const shown = detail ?? selected;

  return (
    <div className="space-y-4">
      {msg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {msg}
        </p>
      ) : null}

      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor="ticket-status-filter" className="text-sm text-muted">
          状态筛选
        </label>
        <select
          id="ticket-status-filter"
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value)}
          className="rounded-lg border border-line bg-card px-3 py-1.5 text-sm text-fog outline-none"
        >
          <option value="">全部</option>
          {STATUS_FLOW.map((s) => (
            <option key={s} value={s}>
              {STATUS_LABEL[s]}
            </option>
          ))}
        </select>
        <span className="text-xs text-muted">
          只有客服管理员与超级管理员能回复/改状态，其他角色调用会被拒绝（403）。
        </span>
      </div>

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={() => void reload()} />
      ) : (
        <DataTable<TicketRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前没有工单。"
          onRowClick={setSelected}
          columns={[
            { key: "id", header: "工单 ID", render: (r) => <span className="font-mono text-xs">{r.id}</span> },
            { key: "subject", header: "标题", render: (r) => r.subject ?? r.title ?? "—" },
            { key: "user", header: "用户", render: (r) => r.user_email ?? r.user_id ?? "—" },
            { key: "contact", header: "联系方式", render: (r) => r.contact ?? "—" },
            { key: "replies", header: "回复数", render: (r) => String(r.reply_count ?? 0) },
            {
              key: "status",
              header: "状态",
              render: (r) => (
                <Badge tone={r.status === "closed" || r.status === "resolved" ? "green" : "amber"}>
                  {STATUS_LABEL[r.status ?? ""] ?? r.status ?? "—"}
                </Badge>
              ),
            },
            { key: "created", header: "创建时间", render: (r) => formatTime(r.created_at) },
          ]}
        />
      )}

      <Drawer open={!!selected} title="工单详情" onClose={() => setSelected(null)}>
        {!shown ? null : (
          <div className="space-y-5">
            <div>
              <h3 className="text-base font-medium text-fog">
                {shown.subject ?? shown.title ?? "—"}
              </h3>
              <p className="mt-1 text-xs text-muted">
                {shown.id} · {formatTime(shown.created_at)} · 用户：
                {shown.user_email ?? shown.user_id ?? "—"}
                {shown.contact ? ` · 联系方式：${shown.contact}` : ""}
                {shown.category ? ` · 分类：${shown.category}` : ""}
              </p>
              <p className="mt-3 whitespace-pre-wrap rounded-lg border border-line bg-card px-3 py-2 text-sm text-fog">
                {shown.content ?? shown.body ?? "暂无内容"}
              </p>
            </div>

            <div>
              <h4 className="mb-2 text-sm font-medium text-fog">
                回复记录（{shown.replies?.length ?? 0}）
              </h4>
              {detailError ? (
                <p className="text-xs text-muted">{detailError}</p>
              ) : !shown.replies || shown.replies.length === 0 ? (
                <p className="text-xs text-muted">暂无回复。</p>
              ) : (
                <ul className="space-y-2">
                  {shown.replies.map((rp) => (
                    <li
                      key={rp.id}
                      className="rounded-lg border border-line bg-card px-3 py-2"
                    >
                      <p className="whitespace-pre-wrap text-sm text-fog">
                        {rp.content ?? "—"}
                      </p>
                      <p className="mt-1 text-xs text-muted">
                        {rp.author_kind === "admin" ? "管理员回复" : "用户回复"} ·{" "}
                        {formatTime(rp.created_at)}
                      </p>
                    </li>
                  ))}
                </ul>
              )}
            </div>

            <div>
              <h4 className="mb-2 text-sm font-medium text-fog">状态流转</h4>
              <div className="flex flex-wrap gap-2">
                {STATUS_FLOW.map((s) => (
                  <button
                    key={s}
                    type="button"
                    disabled={busy || shown.status === s}
                    onClick={() => void changeStatus(s)}
                    className={`rounded-lg border px-3 py-1.5 text-xs disabled:opacity-50 ${
                      shown.status === s
                        ? "border-brand bg-brand/15 text-oddblue"
                        : "border-line text-muted hover:text-fog"
                    }`}
                  >
                    {STATUS_LABEL[s]}
                  </button>
                ))}
              </div>
            </div>

            <div>
              <h4 className="mb-2 text-sm font-medium text-fog">回复工单</h4>
              <textarea
                value={reply}
                onChange={(e) => setReply(e.target.value)}
                rows={5}
                placeholder="输入回复内容…"
                className="w-full rounded-lg border border-line bg-card px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
              />
              <button
                type="button"
                disabled={busy || !reply.trim()}
                onClick={() => void sendReply()}
                className="mt-2 w-full rounded-lg bg-brand py-2.5 text-sm font-medium text-white disabled:opacity-60"
              >
                {busy ? "发送中…" : "发送回复"}
              </button>
              <p className="mt-2 text-xs text-muted">
                回复后工单若为“待处理”会自动变为“处理中”，并记入审计日志。
              </p>
            </div>
          </div>
        )}
      </Drawer>
    </div>
  );
}
