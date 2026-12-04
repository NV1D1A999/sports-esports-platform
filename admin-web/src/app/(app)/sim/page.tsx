"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Modal } from "../../../components/Modal";

interface WalletRow {
  id?: string;
  user_id?: string;
  user_email?: string;
  balance?: number;
  currency?: string;
}

interface LedgerRow {
  id?: string;
  user_id?: string;
  type?: string;
  amount?: number;
  reason?: string;
  created_at?: string;
}

interface BetRow {
  id?: string;
  user_id?: string;
  event_id?: string;
  selection?: string;
  stake?: number;
  odds?: number;
  status?: string;
  created_at?: string;
}

interface SettlementRow {
  id?: string;
  bet_id?: string;
  result?: string;
  payout?: number;
  created_at?: string;
}

function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section>
      <h2 className="mb-3 text-base font-semibold text-fog">{title}</h2>
      {children}
    </section>
  );
}

export default function SimPage() {
  const [adjustOpen, setAdjustOpen] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);

  const wallets = useList<WalletRow>("/api/admin/v1/sim/wallets");
  const ledger = useList<LedgerRow>("/api/admin/v1/sim/ledger");
  const bets = useList<BetRow>("/api/admin/v1/sim/bets");
  const settlements = useList<SettlementRow>("/api/admin/v1/sim/settlements");

  return (
    <div className="space-y-8">
      <p className="rounded-lg border border-brand/40 bg-brand/10 px-4 py-3 text-sm text-oddblue">
        虚拟积分模拟区：所有积分均为虚拟积分，不可兑换现金；不涉及真钱充值、提现或资金管理。
      </p>

      {msg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {msg}
        </p>
      ) : null}

      <Section title="虚拟积分账户">
        <div className="mb-3 flex justify-end">
          <button
            type="button"
            onClick={() => setAdjustOpen(true)}
            className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white hover:bg-brand2"
          >
            调整积分
          </button>
        </div>
        {wallets.loading ? (
          <LoadingState />
        ) : wallets.error ? (
          <ErrorState message={wallets.error} onRetry={() => void wallets.reload()} />
        ) : (
          <DataTable<WalletRow>
            rows={wallets.rows}
            emptyTitle="暂无数据"
            emptyDescription="暂无虚拟积分账户。"
            columns={[
              { key: "user", header: "用户", render: (r) => r.user_email ?? r.user_id ?? "—" },
              {
                key: "bal",
                header: "虚拟积分余额",
                render: (r) => (
                  <span className="font-mono text-oddblue">
                    {typeof r.balance === "number" ? r.balance : "—"}
                  </span>
                ),
              },
              { key: "cur", header: "单位", render: (r) => r.currency ?? "虚拟积分" },
            ]}
          />
        )}
      </Section>

      <Section title="流水">
        {ledger.loading ? (
          <LoadingState />
        ) : ledger.error ? (
          <ErrorState message={ledger.error} onRetry={() => void ledger.reload()} />
        ) : (
          <DataTable<LedgerRow>
            rows={ledger.rows}
            emptyTitle="暂无数据"
            columns={[
              { key: "user", header: "用户", render: (r) => r.user_id ?? "—" },
              { key: "type", header: "类型", render: (r) => r.type ?? "—" },
              {
                key: "amt",
                header: "金额（虚拟积分）",
                render: (r) => (
                  <span className="font-mono">{typeof r.amount === "number" ? r.amount : "—"}</span>
                ),
              },
              { key: "reason", header: "原因", render: (r) => r.reason ?? "—" },
              { key: "time", header: "时间", render: (r) => formatTime(r.created_at) },
            ]}
          />
        )}
      </Section>

      <Section title="模拟投注">
        {bets.loading ? (
          <LoadingState />
        ) : bets.error ? (
          <ErrorState message={bets.error} onRetry={() => void bets.reload()} />
        ) : (
          <DataTable<BetRow>
            rows={bets.rows}
            emptyTitle="暂无数据"
            columns={[
              { key: "user", header: "用户", render: (r) => r.user_id ?? "—" },
              { key: "event", header: "赛事", render: (r) => r.event_id ?? "—" },
              { key: "sel", header: "选项", render: (r) => r.selection ?? "—" },
              { key: "stake", header: "投注（虚拟积分）", render: (r) => r.stake ?? "—" },
              { key: "odds", header: "赔率", render: (r) => r.odds ?? "—" },
              {
                key: "status",
                header: "状态",
                render: (r) => <Badge tone="blue">{r.status ?? "—"}</Badge>,
              },
              { key: "time", header: "时间", render: (r) => formatTime(r.created_at) },
            ]}
          />
        )}
      </Section>

      <Section title="模拟结算">
        {settlements.loading ? (
          <LoadingState />
        ) : settlements.error ? (
          <ErrorState message={settlements.error} onRetry={() => void settlements.reload()} />
        ) : (
          <DataTable<SettlementRow>
            rows={settlements.rows}
            emptyTitle="暂无数据"
            columns={[
              { key: "bet", header: "投注 ID", render: (r) => r.bet_id ?? "—" },
              { key: "result", header: "结果", render: (r) => r.result ?? "—" },
              {
                key: "payout",
                header: "派奖（虚拟积分）",
                render: (r) => (typeof r.payout === "number" ? r.payout : "—"),
              },
              { key: "time", header: "时间", render: (r) => formatTime(r.created_at) },
            ]}
          />
        )}
      </Section>

      <AdjustModal
        open={adjustOpen}
        onClose={() => setAdjustOpen(false)}
        onDone={(m) => {
          setMsg(m);
          void wallets.reload();
          void ledger.reload();
        }}
      />
    </div>
  );
}

function AdjustModal({
  open,
  onClose,
  onDone,
}: {
  open: boolean;
  onClose: () => void;
  onDone: (m: string) => void;
}) {
  const [userId, setUserId] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    if (!userId.trim() || !amount.trim()) {
      setError("请填写用户 ID 与调整金额");
      return;
    }
    if (!reason.trim()) {
      setError("调整积分必须填写原因");
      return;
    }
    if (!confirmed) {
      setError("请勾选二次确认复选框");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.post("/api/admin/v1/sim/adjust", {
        user_id: userId.trim(),
        amount: Number(amount),
        reason: reason.trim(),
      });
      onDone("虚拟积分调整已提交");
      setUserId("");
      setAmount("");
      setReason("");
      setConfirmed(false);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "调整失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      open={open}
      title="调整虚拟积分"
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-line px-4 py-2 text-sm text-muted hover:text-fog"
          >
            取消
          </button>
          <button
            type="button"
            onClick={() => void submit()}
            disabled={busy}
            className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white disabled:opacity-60"
          >
            {busy ? "提交中…" : "确认调整"}
          </button>
        </>
      }
    >
      <div className="space-y-4">
        <p className="rounded-lg border border-warn/40 bg-warn/10 px-3 py-2 text-sm text-[#FBBF24]">
          调整的是虚拟积分，不可兑换现金；调整记录将写入流水与审计日志。
        </p>
        <Field label="用户 ID">
          <input
            value={userId}
            onChange={(e) => setUserId(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <Field label="调整金额（正数为增加，负数为扣减，单位：虚拟积分）">
          <input
            type="number"
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <Field label="调整原因（必填）">
          <textarea
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            rows={3}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <label className="flex items-start gap-2 text-sm text-fog">
          <input
            type="checkbox"
            checked={confirmed}
            onChange={(e) => setConfirmed(e.target.checked)}
            className="mt-0.5 h-4 w-4 accent-[#2E7DFF]"
          />
          我已确认上述调整信息无误，并知晓该操作仅涉及虚拟积分，不可兑换现金。
        </label>
        {error ? <p className="text-sm text-[#F87171]">{error}</p> : null}
      </div>
    </Modal>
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
