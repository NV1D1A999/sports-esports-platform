"use client";

import { useState } from "react";
import { Header } from "../../components/Header";
import { EventList } from "../../components/EventList";
import { useLanguage } from "../../i18n/provider";
import type { DictKey } from "../../i18n/dict";

const SPORTS: { key: string; labelKey: DictKey }[] = [
  { key: "football", labelKey: "sports.football" },
  { key: "nba", labelKey: "sports.nba" },
  { key: "cba", labelKey: "sports.cba" },
  { key: "basketball", labelKey: "sports.basketball" },
  { key: "tennis", labelKey: "sports.tennis" },
  { key: "volleyball", labelKey: "sports.volleyball" },
  { key: "table-tennis", labelKey: "sports.tableTennis" },
  { key: "badminton", labelKey: "sports.badminton" },
  { key: "ice-hockey", labelKey: "sports.iceHockey" },
];

/** 体育页：项目 chips + 赛事列表。项目 key 透传给接口作筛选；接口无此项目数据时返回空。 */
export default function SportsPage() {
  const { t } = useLanguage();
  const [sport, setSport] = useState<string>("");
  return (
    <main>
      <Header />
      <h2 className="mb-3 text-lg font-bold text-fog">{t("sports.title")}</h2>
      <div className="mb-3 flex gap-2 overflow-x-auto pb-1">
        <button
          type="button"
          onClick={() => setSport("")}
          aria-pressed={sport === ""}
          className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
            sport === ""
              ? "border-brand bg-brand/20 font-semibold text-oddblue"
              : "border-line bg-card text-muted hover:text-fog"
          }`}
        >
          {t("filter.all")}
        </button>
        {SPORTS.map((s) => (
          <button
            key={s.key}
            type="button"
            onClick={() => setSport(s.key)}
            aria-pressed={sport === s.key}
            className={`whitespace-nowrap rounded-full border px-3.5 py-1.5 text-sm transition-all duration-base ${
              sport === s.key
                ? "border-brand bg-brand/20 font-semibold text-oddblue"
                : "border-line bg-card text-muted hover:text-fog"
            }`}
          >
            {t(s.labelKey)}
          </button>
        ))}
      </div>
      <EventList kind="sports" sport={sport || undefined} />
    </main>
  );
}
