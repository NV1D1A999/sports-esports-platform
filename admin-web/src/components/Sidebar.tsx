"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useAuth } from "../lib/auth";
import { Icon, ICONS } from "./icons";

/**
 * 注意：前端按 /auth/me 返回的 permissions 数组隐藏菜单，这只是体验优化。
 * 服务端已做权限检查，前端隐藏不是安全边界。
 */
interface NavItem {
  href: string;
  label: string;
  icon: keyof typeof ICONS;
  perm: string;
}

const NAV: NavItem[] = [
  { href: "/", label: "总览", icon: "dashboard", perm: "dashboard:view" },
  { href: "/users", label: "用户管理", icon: "users", perm: "users:view" },
  { href: "/events", label: "赛事管理", icon: "events", perm: "events:view" },
  { href: "/data", label: "数据源", icon: "data", perm: "data:view" },
  { href: "/sim", label: "虚拟积分模拟", icon: "sim", perm: "sim:view" },
  { href: "/tickets", label: "工单", icon: "tickets", perm: "tickets:view" },
  { href: "/admins", label: "管理员", icon: "admins", perm: "admins:view" },
  { href: "/audit", label: "审计日志", icon: "audit", perm: "audit:view" },
  { href: "/refunds", label: "订单退款", icon: "refunds", perm: "refunds:view" },
  { href: "/settings", label: "系统设置", icon: "settings", perm: "settings:view" },
];

export function Sidebar({ onNavigate }: { onNavigate?: () => void }) {
  const pathname = usePathname();
  const { can, me, logout } = useAuth();

  const isActive = (href: string) =>
    href === "/" ? pathname === "/" : pathname.startsWith(href);

  return (
    <div className="flex h-full flex-col bg-ink">
      <div className="flex items-center gap-3 border-b border-line px-5 py-5">
        <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-brand text-base font-bold text-white">
          B
        </span>
        <div className="min-w-0">
          <p className="truncate text-sm font-semibold text-fog">管理后台</p>
          <p className="truncate text-xs text-muted">体育 · 电竞</p>
        </div>
      </div>

      <nav className="flex-1 space-y-1 overflow-y-auto p-3" aria-label="主导航">
        {NAV.filter((item) => can(item.perm)).map((item) => (
          <Link
            key={item.href}
            href={item.href}
            onClick={onNavigate}
            className={`flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm transition-colors ${
              isActive(item.href)
                ? "bg-brand/15 font-medium text-oddblue"
                : "text-muted hover:bg-card2 hover:text-fog"
            }`}
            aria-current={isActive(item.href) ? "page" : undefined}
          >
            <Icon d={ICONS[item.icon]} className="h-5 w-5 shrink-0" />
            {item.label}
          </Link>
        ))}
      </nav>

      <div className="border-t border-line p-4">
        <p className="truncate text-sm text-fog">{me?.name ?? me?.email ?? "管理员"}</p>
        <p className="truncate text-xs text-muted">
          {(me?.roles ?? []).join(" / ") || "管理员"}
        </p>
        <button
          type="button"
          onClick={() => void logout()}
          className="mt-3 flex w-full items-center gap-2 rounded-lg border border-line px-3 py-2 text-sm text-muted hover:border-danger/50 hover:text-[#F87171]"
        >
          <Icon d={ICONS.logout} className="h-4 w-4" />
          退出登录
        </button>
      </div>
    </div>
  );
}
