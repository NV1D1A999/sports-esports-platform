"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import {
  fetchSimOverview,
  type DataStatus,
  type LedgerEntry,
  type SimBet,
  type SimStats,
  type SimWallet,
} from "../../lib/api";
import { formatPoints, formatTime } from "../../lib/format";
import { useLanguage } from "../../i18n/provider";
import { Header } from "../../components/Header";
import { EmptyState } from "../../components/EmptyState";
import { DataSourceBadge } from "../../components/DataSourceBadge";

/** 模拟记录：虚拟积分账户、盈亏统计、流水、模拟投注历史；全页标注虚拟积分、不可兑换现金。 */
export default function SimulatedPage() {
  const { t, locale } = useLanguage();
  const [wallet, setWallet] = useState<SimWallet | null>(null);
  const [ledger, setLedger] = useState<LedgerEntry[]>([]);
  const [bets, setBets] = useState<SimBet[]>([]);
  const [stats, setStats] = useState<SimStats | null>(null);
  const [status, setStatus] = useState<DataStatus>("not_configured");
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    fetchSimOverview().then((res) => {
      if (!alive) return;
      setWallet(res.wallet);
      setLedger(res.ledger);
      setBets(res.bets);
      setStats(res.stats);
      setStatus(res.status);
      setLoading(false);
    });
    return () => {
      alive = false;
    };
  }, []);

  const betStatusLabel = (s: string | null) => {
    switch (s) {
      case "won":
        return t("sim.betStatus.won");
      case "lost":
        return t("sim.betStatus.lost");
      case "void":
        return t("sim.betStatus.void");
      default:
        return t("sim.betStatus.open");
    }
  };

  return (
    <main>
      <Header />
      <h2 className="mb-3 text-lg font-bold text-fog">{t("sim.title")}</h2>
      <DataSourceBadge status={status} />

      <section className="mt-3 rounded-card border border-line bg-card p-4">
        <p className="text-xs text-muted">{t("sim.balance")}</p>
        <p className="mt-1 text-3xl font-bold tabular-nums text-oddblue">
          {loading ? "…" : formatPoints(wallet?.balance ?? null)}
        </p>
        <p className="mt-1 text-xs text-muted">{t("app.virtualNotice")}</p>
        {status === "unauthorized" ? (
          <p className="mt-2 text-sm text-muted">
            <Link href="/me" className="text-oddblue">
              {t("me.login")}
            </Link>
          </p>
        ) : null}
      </section>

      {stats ? (
        <section className="mt-3 rounded-card border border-line bg-card p-4">
          <p className="mb-2 text-sm font-semibold text-fog">{t("sim.stats")}</p>
          <div className="grid grid-cols-2 gap-2 text-sm">
            {[
              [t("sim.totalBets"), stats.totalBets],
              [t("sim.openBets"), stats.openBets],
              [t("sim.wonBets"), stats.wonBets],
              [t("sim.lostBets"), stats.lostBets],
              [t("sim.totalStaked"), stats.totalStaked],
              [t("sim.totalReturned"), stats.totalReturned],
              [t("sim.pnl"), stats.pnl],
            ].map(([label, value]) => (
              <div key={label} className="flex justify-between border-b border-line py-1.5 last:border-0">
                <span className="text-muted">{label}</span>
                <span className="tabular-nums font-semibold text-fog">
                  {value === null || value === undefined
                    ? "—"
                    : typeof value === "number" && value > 0 && label === t("sim.pnl")
                      ? `+${value}`
                      : `${value}`}
                </span>
              </div>
            ))}
          </div>
        </section>
      ) : null}

      <h3 className="mb-2 mt-5 text-base font-semibold text-fog">{t("sim.ledger")}</h3>
      {loading ? (
        <p className="py-6 text-center text-sm text-muted">{t("list.loading")}</p>
      ) : ledger.length === 0 ? (
        <EmptyState title={t("sim.empty")} hint={t("sim.emptyHint")} />
      ) : (
        <div className="space-y-2">
          {ledger.map((e) => (
            <div
              key={e.id}
              className="flex items-center justify-between rounded-card border border-line bg-card px-4 py-3"
            >
              <div>
                <p className="text-sm font-medium text-fog">{e.kind ?? "—"}</p>
                <p className="mt-0.5 text-xs text-muted">
                  {e.reason ?? ""}
                  {e.createdAt ? ` · ${formatTime(e.createdAt, locale)}` : ""}
                </p>
              </div>
              <p className="text-base font-semibold tabular-nums text-fog">
                {e.amount === null ? "—" : e.amount > 0 ? `+${e.amount}` : `${e.amount}`}
              </p>
            </div>
          ))}
        </div>
      )}

      <h3 className="mb-2 mt-5 text-base font-semibold text-fog">{t("sim.bets")}</h3>
      {loading ? (
        <p className="py-6 text-center text-sm text-muted">{t("list.loading")}</p>
      ) : bets.length === 0 ? (
        <EmptyState title={t("sim.empty")} hint={t("sim.emptyHint")} />
      ) : (
        <div className="space-y-2">
          {bets.map((b) => (
            <div
              key={b.id}
              className="rounded-card border border-line bg-card px-4 py-3"
            >
              <div className="flex items-center justify-between">
                <p className="text-sm font-medium text-fog">
                  {b.eventTitle ? (
                    <Link href={`/events/${b.eventId ?? ""}`} className="text-oddblue">
                      {b.eventTitle}
                    </Link>
                  ) : (
                    "—"
                  )}
                </p>
                <span className="rounded-full bg-card2 px-2 py-0.5 text-xs text-muted">
                  {betStatusLabel(b.status)}
                </span>
              </div>
              <p className="mt-1 text-xs text-muted">
                {b.market ?? ""} · {b.selection ?? "—"} @{" "}
                {b.odds === null ? "—" : b.odds.toFixed(2)} ·{" "}
                {t("bet.stake")} {b.stake ?? "—"}
                {b.resultPoints !== null ? ` · ${t("sim.totalReturned")} ${b.resultPoints}` : ""}
                {b.createdAt ? ` · ${formatTime(b.createdAt, locale)}` : ""}
              </p>
            </div>
          ))}
        </div>
      )}
    </main>
  );
}
