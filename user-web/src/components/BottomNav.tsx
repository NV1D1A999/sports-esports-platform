"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useLanguage } from "../i18n/provider";
import { Icon, ICONS } from "./icons";

const NAV = [
  { href: "/", key: "nav.matches" as const, icon: ICONS.matches },
  { href: "/esports", key: "nav.esports" as const, icon: ICONS.esports },
  { href: "/simulated", key: "nav.simulated" as const, icon: ICONS.sim },
  { href: "/support", key: "nav.support" as const, icon: ICONS.support },
  { href: "/me", key: "nav.me" as const, icon: ICONS.me },
];

/** 底部导航：固定 5 个入口，iOS 安全区 + Android 手势条都留白。 */
export function BottomNav() {
  const pathname = usePathname();
  const { t } = useLanguage();
  return (
    <nav
      className="fixed inset-x-0 bottom-0 z-40 border-t border-line bg-[#05070D]/95 backdrop-blur"
      style={{ paddingBottom: "env(safe-area-inset-bottom, 0px)" }}
      aria-label="bottom navigation"
    >
      <div className="mx-auto flex h-16 max-w-2xl items-stretch">
        {NAV.map((item) => {
          const active =
            item.href === "/"
              ? pathname === "/"
              : pathname === item.href || pathname.startsWith(`${item.href}/`);
          return (
            <Link
              key={item.href}
              href={item.href}
              aria-current={active ? "page" : undefined}
              className={`flex flex-1 flex-col items-center justify-center gap-1 text-[11px] transition-colors duration-base ${
                active ? "text-brand" : "text-muted hover:text-fog"
              }`}
            >
              <Icon d={item.icon} className="h-6 w-6" />
              <span>{t(item.key)}</span>
            </Link>
          );
        })}
      </div>
    </nav>
  );
}
