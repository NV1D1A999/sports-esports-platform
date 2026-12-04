"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Drawer } from "../../../components/Modal";

interface RefundRow {
  id: string;
  order_id?: string;
  user_id?: string;
  user_email?: string;
  amount?: number;
  currency?: string;
  reason?: string;
  status?: string;
  created_at?: string;
  order_type?: string;
}

export default function RefundsPage() {
  const [selected, setSelected] = useState<RefundRow | null>(null);
  const [reviewNote, setReviewNote] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const { rows, loading, error, reload } = useList<RefundRow>("/api/admin/v1/refunds");

  async function review(decision: "approved" | "rejected") {
    if (!selected) return;
    setBusy(true);
    setMsg(null);
    try {
      await api.post(`/api/admin/v1/refunds/${encodeURIComponent(selected.id)}/review`, {
        decision,
        note: reviewNote.trim() || undefined,
      });
      setMsg(`退款申请已${decision === "approved" ? "通过" : "驳回"}`);
      setReviewNote("");
      await reload();
      setSelected((s) => (s ? { ...s, status: decision } : s));
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "审核失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <p className="rounded-lg border border-brand/40 bg-brand/10 px-4 py-3 text-sm text-oddblue">
        仅合法订阅订单退款，与虚拟积分无关。虚拟积分不可兑换现金，不可退款提现。
      </p>

      {msg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {msg}
        </p>
      ) : null}

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={() => void reload()} />
      ) : (
        <DataTable<RefundRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前没有退款申请。"
          onRowClick={setSelected}
          columns={[
            { key: "id", header: "退款 ID", render: (r) => <span className="font-mono text-xs">{r.id}</span> },
            { key: "order", header: "订单 ID", render: (r) => r.order_id ?? "—" },
            { key: "user", header: "用户", render: (r) => r.user_email ?? r.user_id ?? "—" },
            {
              key: "amount",
              header: "金额",
              render: (r) =>
                typeof r.amount === "number" ? `${r.amount} ${r.currency ?? ""}`.trim() : "—",
            },
            { key: "reason", header: "退款原因", render: (r) => r.reason ?? "—" },
            {
              key: "status",
              header: "状态",
              render: (r) => (
                <Badge
                  tone={
                    r.status === "approved"
                      ? "green"
                      : r.status === "rejected"
                        ? "red"
                        : "amber"
                  }
                >
                  {r.status ?? "待审核"}
                </Badge>
              ),
            },
            { key: "created", header: "申请时间", render: (r) => formatTime(r.created_at) },
          ]}
        />
      )}

      <Drawer open={!!selected} title="退款审核" onClose={() => setSelected(null)}>
        {!selected ? null : (
          <div className="space-y-5">
            <p className="rounded-lg border border-brand/40 bg-brand/10 px-3 py-2 text-sm text-oddblue">
              仅合法订阅订单退款，与虚拟积分无关。
            </p>
            <dl className="space-y-2 text-sm">
              <Row k="退款 ID" v={selected.id} />
              <Row k="订单 ID" v={selected.order_id} />
              <Row k="用户" v={selected.user_email ?? selected.user_id} />
              <Row
                k="金额"
                v={
                  typeof selected.amount === "number"
                    ? `${selected.amount} ${selected.currency ?? ""}`.trim()
                    : undefined
                }
              />
              <Row k="退款原因" v={selected.reason} />
              <Row k="状态" v={selected.status ?? "待审核"} />
              <Row k="申请时间" v={formatTime(selected.created_at)} />
            </dl>
            <div>
              <label className="block text-sm text-muted" htmlFor="review-note">
                审核备注
              </label>
              <textarea
                id="review-note"
                value={reviewNote}
                onChange={(e) => setReviewNote(e.target.value)}
                rows={3}
                placeholder="填写审核意见（可选）"
                className="mt-1.5 w-full rounded-lg border border-line bg-card px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
              />
            </div>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => void review("approved")}
                className="flex-1 rounded-lg bg-[#22C55E] py-2.5 text-sm font-medium text-white disabled:opacity-60"
              >
                通过退款
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void review("rejected")}
                className="flex-1 rounded-lg bg-danger py-2.5 text-sm font-medium text-white disabled:opacity-60"
              >
                驳回申请
              </button>
            </div>
          </div>
        )}
      </Drawer>
    </div>
  );
}

function Row({ k, v }: { k: string; v?: string | null }) {
  return (
    <div className="flex justify-between gap-4 border-b border-line/60 pb-2">
      <dt className="text-muted">{k}</dt>
      <dd className="text-right text-fog">{v ?? "—"}</dd>
    </div>
  );
}
