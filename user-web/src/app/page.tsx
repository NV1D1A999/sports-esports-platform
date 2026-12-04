"use client";

import { useState } from "react";
import { Header } from "../components/Header";
import { EventList, type KindTab } from "../components/EventList";
import { useLanguage } from "../i18n/provider";

/** 首页：顶部 体育/电竞 切换 + 赛事列表（状态 Tab 与筛选在 EventList 内）。 */
export default function HomePage() {
  const { t } = useLanguage();
  const [kind, setKind] = useState<KindTab>("sports");
  return (
    <main>
      <Header />
      <div
        className="mb-3 grid grid-cols-2 gap-2 rounded-card border border-line bg-card p-1"
        role="tablist"
        aria-label="kind"
      >
        {(
          [
            { key: "sports", label: t("tab.sports") },
            { key: "esports", label: t("tab.esports") },
          ] as const
        ).map((tab) => (
          <button
            key={tab.key}
            type="button"
            role="tab"
            aria-selected={kind === tab.key}
            onClick={() => setKind(tab.key)}
            className={`rounded-lg px-3 py-2.5 text-[15px] font-semibold transition-all duration-base ${
              kind === tab.key ? "bg-brand text-white" : "text-muted hover:text-fog"
            }`}
          >
            {tab.label}
          </button>
        ))}
      </div>
      <EventList kind={kind} />
    </main>
  );
}
