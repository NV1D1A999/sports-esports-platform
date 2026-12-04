"use client";

import { locales } from "../i18n/dict";
import { useLanguage } from "../i18n/provider";

/** 顶栏：应用名 + 语言切换（文案走 i18n 字典，不硬编码）。 */
export function Header() {
  const { t, locale, setLocale } = useLanguage();
  return (
    <header className="mb-4">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold tracking-tight text-fog">
            {t("app.name")}
          </h1>
          <p className="text-xs text-muted">{t("app.tagline")}</p>
        </div>
        <div
          className="flex rounded-lg border border-line bg-card p-0.5"
          role="group"
          aria-label={t("me.language")}
        >
          {locales.map((l) => (
            <button
              key={l.code}
              type="button"
              onClick={() => setLocale(l.code)}
              aria-pressed={locale === l.code}
              className={`rounded-md px-2.5 py-1.5 text-xs transition-all duration-base ${
                locale === l.code
                  ? "bg-brand font-semibold text-white"
                  : "text-muted hover:text-fog"
              }`}
            >
              {l.code === "zh" ? "中文" : "EN"}
            </button>
          ))}
        </div>
      </div>
      <p className="mt-3 rounded-lg border border-violet2/30 bg-violet2/10 px-3 py-2 text-xs leading-relaxed text-muted">
        {t("app.virtualNotice")}
      </p>
    </header>
  );
}
