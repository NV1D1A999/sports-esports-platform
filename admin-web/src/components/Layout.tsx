"use client";

import { useState, type ReactNode } from "react";
import { usePathname } from "next/navigation";
import { Sidebar } from "./Sidebar";
import { Icon, ICONS } from "./icons";

const TITLES: Record<string, string> = {
  "/": "总览",
  "/users": "用户管理",
  "/events": "赛事管理",
  "/data": "数据源",
  "/sim": "虚拟积分模拟",
  "/tickets": "工单",
  "/admins": "管理员",
  "/audit": "审计日志",
  "/refunds": "订单退款",
  "/settings": "系统设置",
};

export function Layout({ children }: { children: ReactNode }) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const pathname = usePathname();
  const title =
    TITLES[pathname] ??
    Object.entries(TITLES).find(([k]) => k !== "/" && pathname.startsWith(k))?.[1] ??
    "管理后台";

  return (
    <div className="flex min-h-screen bg-page text-fog">
      {/* 桌面端左侧导航 */}
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 border-r border-line md:block">
        <Sidebar />
      </aside>

      {/* 手机端顶部导航 + 抽屉 */}
      {mobileOpen ? (
        <div className="fixed inset-0 z-40 md:hidden" role="dialog" aria-modal="true">
          <div
            className="absolute inset-0 bg-black/70"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="absolute inset-y-0 left-0 w-72 max-w-[85vw] border-r border-line">
            <Sidebar onNavigate={() => setMobileOpen(false)} />
          </aside>
        </div>
      ) : null}

      <div className="flex min-w-0 flex-1 flex-col md:pl-64">
        <header className="sticky top-0 z-20 flex items-center gap-3 border-b border-line bg-page/90 px-4 py-3 backdrop-blur md:px-6">
          <button
            type="button"
            className="rounded-lg p-2 text-muted hover:bg-card2 hover:text-fog md:hidden"
            onClick={() => setMobileOpen(true)}
            aria-label="打开导航"
          >
            <Icon d={ICONS.menu} className="h-5 w-5" />
          </button>
          <h1 className="text-lg font-semibold">{title}</h1>
          <span className="ml-auto hidden rounded-full border border-line bg-card px-3 py-1 text-xs text-muted sm:inline">
            虚拟积分，不可兑换现金
          </span>
        </header>
        <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6 md:px-6">
          {children}
        </main>
        <footer className="border-t border-line px-6 py-4 text-center text-xs text-muted">
          仅管理合法赛事信息、数据展示、虚拟积分模拟及系统运营 · 虚拟积分，不可兑换现金
        </footer>
      </div>
    </div>
  );
}
