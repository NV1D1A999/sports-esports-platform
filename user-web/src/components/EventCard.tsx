"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { countdownTo, isStale, type EventItem } from "../lib/api";
import { formatTime } from "../lib/format";
import { useLanguage } from "../i18n/provider";
import { Icon, ICONS } from "./icons";

function TeamLogo({ name, logoUrl }: { name: string | null; logoUrl: string | null }) {
  if (logoUrl) {
    // eslint-disable-next-line @next/next/no-img-element
    return <img src={logoUrl} alt="" className="h-8 w-8 rounded-full object-cover" />;
  }
  // 无 Logo 时用队名首字占位，不编造图片。
  const initial = (name ?? "?").trim().charAt(0) || "?";
  return (
    <span className="flex h-8 w-8 items-center justify-center rounded-full bg-card2 text-sm font-semibold text-oddblue">
      {initial}
    </span>
  );
}

function TeamRow({
  team,
  score,
}: {
  team: { name: string | null; logoUrl: string | null };
  score: number | null;
}) {
  return (
    <div className="flex items-center gap-3">
      <TeamLogo name={team.name} logoUrl={team.logoUrl} />
      <span className="min-w-0 flex-1 truncate text-[15px] text-fog">
        {team.name ?? "—"}
      </span>
      <span className="w-8 text-right text-lg font-semibold tabular-nums text-fog">
        {score === null ? "" : score}
      </span>
    </div>
  );
}

export function EventCard({
  event,
  favorite,
  onToggleFavorite,
}: {
  event: EventItem;
  favorite?: boolean;
  onToggleFavorite?: (id: string) => void;
}) {
  const { t, locale } = useLanguage();
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  const isLive = event.status === "live";
  const countdown = !isLive ? countdownTo(event.startsAt, now) : null;
  const hasScore = event.homeScore !== null && event.awayScore !== null;
  const updatedStale =
    event.updatedAt !== null && isStale(event.updatedAt, now);
  const [selectedOdd, setSelectedOdd] = useState<string | null>(null);

  return (
    <Link
      href={`/events/${event.id}`}
      className="block rounded-card border border-line bg-card p-4 transition-all duration-base hover:border-brand/60 active:scale-[0.995]"
    >
      {/* 联赛行 */}
      <div className="mb-3 flex items-center gap-2 text-xs text-muted">
        <span className="flex h-5 w-5 items-center justify-center rounded bg-card2 text-oddblue">
          <Icon d={ICONS.trophy} className="h-3.5 w-3.5" />
        </span>
        <span className="min-w-0 flex-1 truncate font-medium">
          {event.leagueName ?? event.title ?? "—"}
        </span>
        {onToggleFavorite ? (
          <button
            type="button"
            onClick={(e) => {
              e.preventDefault();
              onToggleFavorite(event.id);
            }}
            aria-label={favorite ? t("list.unfavorite") : t("list.favorite")}
            aria-pressed={favorite}
            className={`rounded-full p-1 transition-colors duration-base ${
              favorite ? "text-oddblue" : "text-muted hover:text-fog"
            }`}
          >
            <Icon d={ICONS.star} className={`h-4 w-4 ${favorite ? "fill-current" : ""}`} />
          </button>
        ) : null}
        {isLive ? (
          <span className="rounded-full bg-danger/15 px-2 py-0.5 font-semibold text-danger">
            {t("list.live")}
          </span>
        ) : event.status === "finished" || event.status === "ended" ? (
          <span className="rounded-full bg-card2 px-2 py-0.5 text-muted">
            {t("list.finished")}
          </span>
        ) : (
          <span className="rounded-full bg-card2 px-2 py-0.5 text-muted">
            {formatTime(event.startsAt, locale)}
          </span>
        )}
      </div>

      {/* 对阵 */}
      <div className="space-y-2.5">
        <TeamRow team={event.homeTeam} score={hasScore ? event.homeScore : null} />
        <TeamRow team={event.awayTeam} score={hasScore ? event.awayScore : null} />
      </div>

      {/* 比分缺失 / 倒计时 */}
      {!hasScore && !isLive && countdown ? (
        <p className="mt-3 text-xs text-muted">
          {t("list.startsIn")} <span className="font-semibold tabular-nums text-oddblue">{countdown}</span>
        </p>
      ) : null}
      {!hasScore && isLive ? (
        <p className="mt-3 text-xs text-muted">{t("list.noScore")}</p>
      ) : null}

      {/* 电竞：地图比分与全场比分分离展示 */}
      {event.type === "esports" &&
      (event.homeMapScore !== null || event.awayMapScore !== null) ? (
        <p className="mt-3 text-xs text-muted">
          {t("event.mapScore")}：
          <span className="font-semibold tabular-nums text-fog">
            {event.homeMapScore ?? "—"} : {event.awayMapScore ?? "—"}
          </span>
          {event.currentMap ? ` · ${t("event.currentMap")} ${event.currentMap}` : ""}
          {event.format ? ` · ${event.format}` : ""}
        </p>
      ) : null}

      {/* 赔率：只展示接口实际返回的赔率；没有就不渲染该区域 */}
      {event.odds.length > 0 ? (
        <div className="mt-3 grid grid-cols-3 gap-2" onClick={(e) => e.preventDefault()}>
          {event.odds.slice(0, 3).map((o) => {
            const selected = selectedOdd === o.id;
            return (
              <button
                key={o.id}
                type="button"
                onClick={() => setSelectedOdd(selected ? null : o.id)}
                className={`rounded-lg border px-2 py-2 text-center transition-all duration-base ${
                  selected
                    ? "border-brand bg-brand/20 text-oddblue"
                    : "border-line bg-card2 text-oddblue hover:border-brand/50"
                }`}
                aria-pressed={selected}
              >
                <span className="block truncate text-[11px] text-muted">
                  {o.selection ?? o.market ?? "—"}
                </span>
                <span className="block text-[15px] font-semibold tabular-nums">
                  {o.odds === null ? "—" : o.odds.toFixed(2)}
                </span>
              </button>
            );
          })}
        </div>
      ) : (
        <p className="mt-3 text-xs text-muted">{t("list.noOdds")}</p>
      )}

      {/* 更新时间 + 过期提示 */}
      <div className="mt-3 flex items-center justify-between text-[11px] text-muted">
        <span>
          {t("list.updatedAt")}{" "}
          {event.updatedAt ? formatTime(event.updatedAt, locale) : "—"}
        </span>
        {updatedStale ? (
          <span className="font-medium text-warn">{t("list.stale")}</span>
        ) : null}
      </div>
    </Link>
  );
}
