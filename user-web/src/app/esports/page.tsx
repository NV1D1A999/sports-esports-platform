"use client";

import { useState } from "react";
import { Header } from "../../components/Header";
import { EventList } from "../../components/EventList";
import { useLanguage } from "../../i18n/provider";
import type { DictKey } from "../../i18n/dict";

const GAMES: { key: string; labelKey: DictKey }[] = [
  { key: "cs2", labelKey: "esports.cs2" },
  { key: "valorant", labelKey: "esports.valorant" },
  { key: "dota2", labelKey: "esports.dota2" },
  { key: "lol", labelKey: "esports.lol" },
];

/** 电竞页：项目 chips + 赛事列表。地图比分与全场比分在卡片与详情页分离展示。 */
export default function EsportsPage() {
  const { t } = useLanguage();
  const [game, setGame] = useState<string>("");
  return (
    <main>
      <Header />
      <h2 className="mb-3 text-lg font-bold text-fog">{t("esports.title")}</h2>
      <div className="mb-3 flex gap-2 overflow-x-auto pb-1">
        <button
          type="button"
          onClick={() => setGame("")}
          aria-pressed={game === ""}
          className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
            game === ""
              ? "border-brand bg-brand/20 font-semibold text-oddblue"
              : "border-line bg-card text-muted hover:text-fog"
          }`}
        >
          {t("filter.all")}
        </button>
        {GAMES.map((g) => (
          <button
            key={g.key}
            type="button"
            onClick={() => setGame(g.key)}
            aria-pressed={game === g.key}
            className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
              game === g.key
                ? "border-brand bg-brand/20 font-semibold text-oddblue"
                : "border-line bg-card text-muted hover:text-fog"
            }`}
          >
            {t(g.labelKey)}
          </button>
        ))}
      </div>
      <EventList kind="esports" sport={game || undefined} />
    </main>
  );
}
