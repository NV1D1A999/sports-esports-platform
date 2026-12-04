"use client";

import Link from "next/link";
import { use, useCallback, useEffect, useState } from "react";
import {
  fetchEventDetail,
  fetchSimOverview,
  isLoggedIn,
  isStale,
  placeSimBet,
  type DataStatus,
  type EventItem,
} from "../../../lib/api";
import { formatTime } from "../../../lib/format";
import { useLanguage } from "../../../i18n/provider";
import { Header } from "../../../components/Header";
import { EmptyState } from "../../../components/EmptyState";
import { DataSourceBadge } from "../../../components/DataSourceBadge";
import { Icon, ICONS } from "../../../components/icons";

type DetailTab = "overview" | "stats" | "history" | "details";

/** 赛事详情：顶部信息 + 四个 Tab；赔率附来源/更新时间/有效状态，过期标过期。 */
export default function EventDetailPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = use(params);
  const { t, locale } = useLanguage();
  const [tab, setTab] = useState<DetailTab>("overview");
  const [event, setEvent] = useState<EventItem | null>(null);
  const [status, setStatus] = useState<DataStatus>("not_configured");
  const [loading, setLoading] = useState(true);
  const [balance, setBalance] = useState<number | null>(null);
  const [stake, setStake] = useState("100");
  const [betMsg, setBetMsg] = useState<string | null>(null);
  const [betBusy, setBetBusy] = useState(false);

  const load = useCallback(async () => {
    const res = await fetchEventDetail(id);
    setEvent(res.event);
    setStatus(res.status);
    setLoading(false);
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  // Phase 4：详情页同样走真实 API 轮询（30 秒）更新比分与赔率。
  useEffect(() => {
    const timer = window.setInterval(() => {
      void load();
    }, 30000);
    return () => window.clearInterval(timer);
  }, [load]);

  useEffect(() => {
    if (!isLoggedIn()) return;
    fetchSimOverview().then((res) => setBalance(res.wallet?.balance ?? null));
  }, []);

  const tabs: { key: DetailTab; label: string }[] = [
    { key: "overview", label: t("event.tabs.overview") },
    { key: "stats", label: t("event.tabs.stats") },
    { key: "history", label: t("event.tabs.history") },
    { key: "details", label: t("event.tabs.details") },
  ];

  async function onPlaceBet(marketId: string, selection: string) {
    if (!isLoggedIn()) {
      setBetMsg(t("bet.needLogin"));
      return;
    }
    const n = Math.floor(Number(stake));
    if (!Number.isFinite(n) || n <= 0) {
      setBetMsg(t("bet.stake"));
      return;
    }
    setBetBusy(true);
    setBetMsg(null);
    const res = await placeSimBet(marketId, selection, n);
    setBetBusy(false);
    if (res.ok) {
      setBetMsg(
        `${t("bet.placed")} · ${res.bet?.selection ?? selection} @ ${res.bet?.odds ?? "—"}`,
      );
      const over = await fetchSimOverview();
      setBalance(over.wallet?.balance ?? null);
    } else {
      setBetMsg(res.message ?? t("list.loadError"));
    }
  }

  const stats = event?.stats ?? null;
  const hasStats =
    stats !== null &&
    (stats.periodScores !== null ||
      stats.mapScores !== null ||
      stats.homeRedCards !== null ||
      stats.awayRedCards !== null ||
      stats.homeYellowCards !== null ||
      stats.awayYellowCards !== null ||
      stats.homeCorners !== null ||
      stats.awayCorners !== null);

  return (
    <main>
      <Header />
      <Link
        href="/"
        className="mb-3 inline-flex items-center gap-1.5 text-sm text-muted transition-colors duration-base hover:text-fog"
      >
        <Icon d={ICONS.back} className="h-4 w-4" />
        {t("common.back")}
      </Link>
      <h2 className="mb-3 text-lg font-bold text-fog">{t("event.detail")}</h2>
      <DataSourceBadge status={status} />
      <p className="mt-1.5 text-[11px] text-muted">{t("live.polling")}</p>

      {loading ? (
        <p className="py-10 text-center text-sm text-muted">{t("list.loading")}</p>
      ) : !event ? (
        <div className="mt-3">
          <EmptyState title={t("event.noData")} hint={t("event.noDataHint")} />
        </div>
      ) : (
        <div className="mt-3 space-y-3">
          {/* 顶部 */}
          <section className="rounded-card border border-line bg-card p-4">
            <p className="text-xs text-muted">{event.leagueName ?? "—"}</p>
            <h3 className="mt-1 text-base font-bold text-fog">
              {event.homeTeam.name ?? "—"} vs {event.awayTeam.name ?? "—"}
            </h3>
            <p className="mt-1 text-sm text-muted">
              {event.startsAt ? formatTime(event.startsAt, locale) : "—"}
              {event.status ? ` · ${event.status}` : ""}
            </p>
            <p className="mt-3 text-2xl font-bold tabular-nums text-fog">
              {event.homeScore !== null && event.awayScore !== null
                ? `${event.homeScore} : ${event.awayScore}`
                : t("list.noScore")}
            </p>
            {event.type === "esports" &&
            (event.homeMapScore !== null || event.awayMapScore !== null) ? (
              <p className="mt-2 text-sm text-muted">
                {t("event.mapScore")}：{event.homeMapScore ?? "—"} : {event.awayMapScore ?? "—"}
                {event.currentMap ? ` · ${t("event.currentMap")} ${event.currentMap}` : ""}
                {event.format ? ` · ${t("event.format")} ${event.format}` : ""}
              </p>
            ) : null}
          </section>

          {/* Tab */}
          <div className="flex gap-2 overflow-x-auto pb-1" role="tablist">
            {tabs.map((tb) => (
              <button
                key={tb.key}
                type="button"
                role="tab"
                aria-selected={tab === tb.key}
                onClick={() => setTab(tb.key)}
                className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
                  tab === tb.key
                    ? "border-brand bg-brand/20 font-semibold text-oddblue"
                    : "border-line bg-card text-muted hover:text-fog"
                }`}
              >
                {tb.label}
              </button>
            ))}
          </div>

          {/* 全场：赔率 + 模拟投注 */}
          {tab === "overview" ? (
            <section className="space-y-2">
              {event.odds.length === 0 ? (
                <EmptyState title={t("list.noOdds")} hint={t("event.noDataHint")} />
              ) : (
                event.odds.map((o) => {
                  const stale = isStale(o.observedAt);
                  return (
                    <div
                      key={o.id}
                      className="flex items-center justify-between rounded-card border border-line bg-card px-4 py-3"
                    >
                      <div>
                        <p className="text-sm font-medium text-fog">
                          {o.selection ?? o.market ?? "—"}
                        </p>
                        <p className="mt-0.5 text-xs text-muted">
                          {t("event.oddsSource")}：{o.provider ?? "—"} · {t("event.oddsUpdated")}：
                          {o.observedAt ? formatTime(o.observedAt, locale) : "—"}
                        </p>
                      </div>
                      <div className="text-right">
                        <p className="text-lg font-semibold tabular-nums text-oddblue">
                          {o.odds === null ? "—" : o.odds.toFixed(2)}
                        </p>
                        <p className={`text-xs ${stale ? "text-warn" : "text-ok"}`}>
                          {stale ? t("event.oddsExpired") : t("event.oddsValid")}
                        </p>
                      </div>
                    </div>
                  );
                })
              )}

              {/* 模拟投注：只用未过期赔率；赔率以后端最新快照为准 */}
              <div className="rounded-card border border-line bg-card p-4">
                <p className="text-sm font-semibold text-fog">{t("bet.title")}</p>
                <p className="mt-0.5 text-xs text-muted">{t("app.virtualNotice")}</p>
                {balance !== null ? (
                  <p className="mt-2 text-xs text-muted">
                    {t("bet.balance")}：<span className="font-semibold text-oddblue">{balance}</span>
                  </p>
                ) : null}
                {event.odds.length === 0 ? (
                  <p className="mt-3 text-sm text-muted">{t("bet.noOdds")}</p>
                ) : !isLoggedIn() ? (
                  <p className="mt-3 text-sm text-muted">
                    {t("bet.needLogin")}（<Link href="/me" className="text-oddblue">{t("me.login")}</Link>）
                  </p>
                ) : (
                  <div className="mt-3 space-y-2">
                    <label className="flex items-center gap-2 text-sm text-muted">
                      {t("bet.stake")}
                      <input
                        type="number"
                        min={1}
                        value={stake}
                        onChange={(e) => setStake(e.target.value)}
                        className="w-28 rounded-lg border border-line bg-card2 px-2.5 py-1.5 text-sm text-fog outline-none"
                      />
                    </label>
                    <div className="flex flex-wrap gap-2">
                      {event.odds
                        .filter((o) => !isStale(o.observedAt) && o.marketId)
                        .map((o) => (
                          <button
                            key={o.id}
                            type="button"
                            disabled={betBusy}
                            onClick={() => void onPlaceBet(o.marketId as string, o.selection ?? "")}
                            className="rounded-lg border border-brand/60 bg-brand/15 px-3 py-2 text-sm font-semibold text-oddblue transition-all duration-base hover:bg-brand/25 disabled:opacity-50"
                          >
                            {o.selection ?? o.market} @ {o.odds === null ? "—" : o.odds.toFixed(2)}
                          </button>
                        ))}
                    </div>
                    {event.odds.some((o) => isStale(o.observedAt)) ? (
                      <p className="text-xs text-warn">{t("event.oddsExpired")}</p>
                    ) : null}
                  </div>
                )}
                {betMsg ? (
                  <p className="mt-3 text-sm text-oddblue">{betMsg}</p>
                ) : null}
              </div>
            </section>
          ) : null}

          {/* 主要数据：源有才显示，源没有就不显示该字段 */}
          {tab === "stats" ? (
            <section className="space-y-2">
              {!hasStats ? (
                <EmptyState title={t("event.statsEmpty")} hint={t("event.noDataHint")} />
              ) : (
                <div className="rounded-card border border-line bg-card p-4">
                  {stats?.periodScores !== null &&
                  stats?.periodScores !== undefined ? (
                    <div className="flex justify-between border-b border-line py-2 text-sm">
                      <span className="text-muted">{t("event.periodScores")}</span>
                      <span className="tabular-nums text-fog">
                        {JSON.stringify(stats.periodScores)}
                      </span>
                    </div>
                  ) : null}
                  {stats?.mapScores !== null && stats?.mapScores !== undefined ? (
                    <div className="flex justify-between border-b border-line py-2 text-sm">
                      <span className="text-muted">{t("event.mapScore")}</span>
                      <span className="tabular-nums text-fog">
                        {JSON.stringify(stats.mapScores)}
                      </span>
                    </div>
                  ) : null}
                  {[
                    ["homeRedCards", "awayRedCards", t("event.redCards")],
                    ["homeYellowCards", "awayYellowCards", t("event.yellowCards")],
                    ["homeCorners", "awayCorners", t("event.corners")],
                  ].map(([hk, ak, label]) => {
                    const h = stats?.[hk as keyof typeof stats] as number | null;
                    const a = stats?.[ak as keyof typeof stats] as number | null;
                    if (h === null && a === null) return null;
                    return (
                      <div
                        key={label}
                        className="flex justify-between border-b border-line py-2 text-sm last:border-0"
                      >
                        <span className="text-muted">{label}</span>
                        <span className="tabular-nums text-fog">
                          {h ?? "—"} : {a ?? "—"}
                        </span>
                      </div>
                    );
                  })}
                </div>
              )}
            </section>
          ) : null}

          {/* 历史记录：同对阵双方过往已结束交锋 */}
          {tab === "history" ? (
            <section className="space-y-2">
              {event.history.length === 0 ? (
                <EmptyState title={t("event.historyEmpty")} hint={t("event.noDataHint")} />
              ) : (
                event.history.map((h) => (
                  <Link
                    key={h.id}
                    href={`/events/${h.id}`}
                    className="block rounded-card border border-line bg-card px-4 py-3"
                  >
                    <p className="text-xs text-muted">
                      {h.leagueName ?? ""} · {h.startsAt ? formatTime(h.startsAt, locale) : ""}
                    </p>
                    <p className="mt-1 text-sm font-medium text-fog">
                      {h.homeTeam.name ?? "—"} {h.homeScore ?? "—"} : {h.awayScore ?? "—"}{" "}
                      {h.awayTeam.name ?? "—"}
                    </p>
                  </Link>
                ))
              )}
            </section>
          ) : null}

          {/* 比赛详情：联赛 / 项目 / 赛制 / 更新时间 */}
          {tab === "details" ? (
            <section className="rounded-card border border-line bg-card p-4">
              {[
                [t("event.league"), event.leagueName],
                [t("event.sport"), event.sport],
                [t("event.region"), event.region],
                [t("event.format"), event.format],
                [t("event.currentMap"), event.currentMap],
                [t("list.updatedAt"), event.updatedAt ? formatTime(event.updatedAt, locale) : null],
              ].map(([label, value]) =>
                value ? (
                  <div
                    key={label}
                    className="flex justify-between border-b border-line py-2 text-sm last:border-0"
                  >
                    <span className="text-muted">{label}</span>
                    <span className="text-fog">{value}</span>
                  </div>
                ) : null,
              )}
            </section>
          ) : null}
        </div>
      )}
    </main>
  );
}
