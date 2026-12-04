"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  addFavorite,
  fetchEvents,
  fetchProvidersStatus,
  fetchWsStatus,
  isLoggedIn,
  removeFavorite,
  type DataStatus,
  type EventItem,
  type ProviderStatusItem,
} from "../lib/api";
import { todayStr } from "../lib/format";
import { useLanguage } from "../i18n/provider";
import { EventCard } from "./EventCard";
import { EmptyState } from "./EmptyState";
import { DataSourceBadge } from "./DataSourceBadge";
import { Icon, ICONS } from "./icons";

export type StatusTab = "all" | "live" | "upcoming" | "finished";
export type KindTab = "sports" | "esports";

const FAV_KEY = "user-web-favorites";

function loadFavorites(): Set<string> {
  try {
    const raw = window.localStorage.getItem(FAV_KEY);
    return new Set(raw ? (JSON.parse(raw) as string[]) : []);
  } catch {
    return new Set();
  }
}

/**
 * 赛事列表（含顶部 Tab + 筛选）。进行中的排前面，其次即将开始，最后已结束。
 * 联赛/国家选项从接口实际返回的数据派生，不写死联赛列表。
 */
export function EventList({
  kind,
  sport,
  initialStatus = "all",
}: {
  kind?: KindTab;
  sport?: string;
  initialStatus?: StatusTab;
}) {
  const { t } = useLanguage();
  const [statusTab, setStatusTab] = useState<StatusTab>(initialStatus);
  const [dateFilter, setDateFilter] = useState<"all" | "today" | "tomorrow" | "custom">("all");
  const [customDate, setCustomDate] = useState("");
  const [leagueFilter, setLeagueFilter] = useState("");
  const [regionFilter, setRegionFilter] = useState("");
  const [favoritesOnly, setFavoritesOnly] = useState(false);
  const [favorites, setFavorites] = useState<Set<string>>(new Set());
  const [events, setEvents] = useState<EventItem[]>([]);
  const [status, setStatus] = useState<DataStatus>("not_configured");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState(false);
  const [wsStatus, setWsStatus] = useState<string | null>(null);
  const [providers, setProviders] = useState<ProviderStatusItem[]>([]);

  useEffect(() => {
    setFavorites(loadFavorites());
    // Phase 4：WS 状态如实取自 /api/v1/ws-status；本后端无 WS 服务，
    // 页面显示 not_connected，实时更新走下面的 30 秒轮询。
    fetchWsStatus().then((res) => {
      setWsStatus(res.ws?.status ?? null);
    });
    fetchProvidersStatus().then((res) => {
      setProviders(res.items);
    });
  }, []);

  const toggleFavorite = useCallback((id: string) => {
    setFavorites((prev) => {
      const next = new Set(prev);
      const adding = !next.has(id);
      if (adding) next.add(id);
      else next.delete(id);
      try {
        window.localStorage.setItem(FAV_KEY, JSON.stringify([...next]));
      } catch {
        // 忽略
      }
      // 登录后收藏同步到服务端（/api/v1/me/favorites）；未登录只存本地。
      if (isLoggedIn()) {
        if (adding) void addFavorite(id);
        else void removeFavorite(id);
      }
      return next;
    });
  }, []);

  const load = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    setError(false);
    const date =
      dateFilter === "today"
        ? todayStr(0)
        : dateFilter === "tomorrow"
          ? todayStr(1)
          : dateFilter === "custom"
            ? customDate || undefined
            : undefined;
    const res = await fetchEvents({
      type: kind,
      sport,
      status:
        statusTab === "live"
          ? "live"
          : statusTab === "upcoming"
            ? "upcoming"
            : statusTab === "finished"
              ? "finished"
              : undefined,
      date,
      leagueId: leagueFilter || undefined,
      region: regionFilter || undefined,
      favoritesOnly: favoritesOnly || undefined,
    });
    setStatus(res.status);
    if (res.status === "unreachable" || res.status === "unauthorized") {
      setError(true);
      setEvents([]);
    } else {
      setEvents(res.items);
    }
    if (!quiet) setLoading(false);
  }, [kind, sport, statusTab, dateFilter, customDate, leagueFilter, regionFilter, favoritesOnly]);

  useEffect(() => {
    load();
  }, [load]);

  // Phase 4：实时更新走真实 API 轮询（30 秒），不用假 WS 连接。
  useEffect(() => {
    const timer = window.setInterval(() => {
      void load(true);
    }, 30000);
    return () => window.clearInterval(timer);
  }, [load]);

  const leagues = useMemo(() => {
    const map = new Map<string, string>();
    for (const e of events) {
      if (e.leagueId && e.leagueName) map.set(e.leagueId, e.leagueName);
    }
    return [...map.entries()];
  }, [events]);

  const regions = useMemo(() => {
    const set = new Set<string>();
    for (const e of events) if (e.region) set.add(e.region);
    return [...set];
  }, [events]);

  const visible = useMemo(() => {
    let list = events;
    if (favoritesOnly) list = list.filter((e) => favorites.has(e.id));
    if (leagueFilter) list = list.filter((e) => e.leagueId === leagueFilter);
    if (regionFilter) list = list.filter((e) => e.region === regionFilter);
    const rank = (e: EventItem) =>
      e.status === "live" ? 0 : e.status === "scheduled" ? 1 : 2;
    return [...list].sort((a, b) => {
      const r = rank(a) - rank(b);
      if (r !== 0) return r;
      return (a.startsAt ?? "").localeCompare(b.startsAt ?? "");
    });
  }, [events, favoritesOnly, favorites, leagueFilter, regionFilter]);

  const tabs: { key: StatusTab; label: string }[] = [
    { key: "all", label: t("filter.all") },
    { key: "live", label: t("tab.live") },
    { key: "upcoming", label: t("tab.upcoming") },
    { key: "finished", label: t("tab.finished") },
  ];

  return (
    <div className="space-y-3">
      {/* 状态 Tab */}
      <div className="flex gap-2 overflow-x-auto pb-1" role="tablist">
        {tabs.map((tab) => (
          <button
            key={tab.key}
            type="button"
            role="tab"
            aria-selected={statusTab === tab.key}
            onClick={() => setStatusTab(tab.key)}
            className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
              statusTab === tab.key
                ? "border-brand bg-brand/20 font-semibold text-oddblue"
                : "border-line bg-card text-muted hover:text-fog"
            }`}
          >
            {tab.label}
          </button>
        ))}
      </div>

      {/* 筛选 */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex rounded-lg border border-line bg-card p-0.5">
          {(
            [
              { key: "all", label: t("filter.all") },
              { key: "today", label: t("filter.today") },
              { key: "tomorrow", label: t("filter.tomorrow") },
            ] as const
          ).map((d) => (
            <button
              key={d.key}
              type="button"
              onClick={() => setDateFilter(d.key)}
              className={`rounded-md px-3 py-1.5 text-sm transition-all duration-base ${
                dateFilter === d.key ? "bg-brand text-white" : "text-muted hover:text-fog"
              }`}
            >
              {d.label}
            </button>
          ))}
        </div>
        <label className="flex items-center gap-1.5 rounded-lg border border-line bg-card px-2.5 py-1.5 text-sm text-muted">
          <Icon d={ICONS.calendar} className="h-4 w-4" />
          <input
            type="date"
            aria-label={t("filter.date")}
            value={customDate}
            onChange={(e) => {
              setCustomDate(e.target.value);
              setDateFilter("custom");
            }}
            className="bg-transparent text-sm text-fog outline-none"
          />
        </label>
        <select
          aria-label={t("filter.league")}
          value={leagueFilter}
          onChange={(e) => setLeagueFilter(e.target.value)}
          className="rounded-lg border border-line bg-card px-2.5 py-2 text-sm text-fog outline-none"
        >
          <option value="">{t("filter.league")}</option>
          {leagues.map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
        <select
          aria-label={t("filter.region")}
          value={regionFilter}
          onChange={(e) => setRegionFilter(e.target.value)}
          className="rounded-lg border border-line bg-card px-2.5 py-2 text-sm text-fog outline-none"
        >
          <option value="">{t("filter.region")}</option>
          {regions.map((r) => (
            <option key={r} value={r}>
              {r}
            </option>
          ))}
        </select>
        <button
          type="button"
          onClick={() => setFavoritesOnly((v) => !v)}
          aria-pressed={favoritesOnly}
          className={`flex items-center gap-1.5 rounded-lg border px-2.5 py-2 text-sm transition-all duration-base ${
            favoritesOnly
              ? "border-brand bg-brand/20 text-oddblue"
              : "border-line bg-card text-muted hover:text-fog"
          }`}
        >
          <Icon d={ICONS.star} className="h-4 w-4" />
          {t("filter.favorites")}
        </button>
        <button
          type="button"
          onClick={() => void load()}
          className="ml-auto flex items-center gap-1.5 rounded-lg border border-line bg-card px-2.5 py-2 text-sm text-muted transition-colors duration-base hover:text-fog"
        >
          <Icon d={ICONS.refresh} className="h-4 w-4" />
          {t("common.refresh")}
        </button>
      </div>

      <DataSourceBadge status={status} />
      <p className="text-[11px] text-muted">
        {t("live.polling")}
        {wsStatus ? ` · ${wsStatus === "not_connected" ? t("live.wsNotConnected") : t("live.wsConnected")}` : ""}
      </p>
      {providers.length > 0 ? (
        <p className="text-[11px] text-muted">
          {t("live.providers")}：{providers.map((p) => `${p.name ?? "—"}（${p.status ?? "—"}）`).join(" · ")}
        </p>
      ) : (
        <p className="text-[11px] text-muted">{t("live.providers")}：{t("live.noProviders")}</p>
      )}

      {/* 列表 */}
      {loading ? (
        <p className="py-10 text-center text-sm text-muted">{t("list.loading")}</p>
      ) : error ? (
        <EmptyState title={t("list.loadError")} hint={t("list.emptyHint")} onRetry={load} retryLabel={t("common.retry")} />
      ) : visible.length === 0 ? (
        <EmptyState title={t("list.empty")} hint={t("list.emptyHint")} />
      ) : (
        <div className="space-y-3">
          {visible.map((e) => (
            <EventCard
              key={e.id}
              event={e}
              favorite={favorites.has(e.id)}
              onToggleFavorite={toggleFavorite}
            />
          ))}
        </div>
      )}
    </div>
  );
}
