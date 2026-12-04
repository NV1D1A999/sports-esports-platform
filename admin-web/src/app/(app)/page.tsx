"use client";

import { useObject } from "../../lib/useApi";
import { StatCard, Card } from "../../components/StatCard";
import { ErrorState, LoadingState } from "../../components/EmptyState";
import { Badge } from "../../components/Badge";

interface Overview {
  total_users?: number;
  today_registrations?: number;
  online_users?: number;
  sports_events?: number;
  esports_events?: number;
  data_source_status?: string;
  alerts_count?: number;
  service_status?: string;
}

export default function DashboardPage() {
  const { data, loading, error, reload } = useObject<Overview>(
    "/api/admin/v1/dashboard/overview",
  );

  if (loading) return <LoadingState label="正在加载总览…" />;
  if (error) return <ErrorState message={error} onRetry={() => void reload()} />;

  const o = data ?? {};
  const num = (v?: number) => (typeof v === "number" ? String(v) : "0");
  const text = (v?: string) => v || "暂无数据";

  return (
    <div className="space-y-6">
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label="总用户数" value={num(o.total_users)} icon="users" />
        <StatCard label="今日注册" value={num(o.today_registrations)} icon="users" />
        <StatCard label="在线用户" value={num(o.online_users)} icon="users" accent />
        <StatCard label="体育赛事数" value={num(o.sports_events)} icon="events" />
        <StatCard label="电竞赛事数" value={num(o.esports_events)} icon="events" />
        <StatCard
          label="数据源状态"
          value={text(o.data_source_status)}
          icon="data"
          accent
        />
        <StatCard label="异常提醒" value={num(o.alerts_count)} icon="audit" />
        <StatCard
          label="服务状态"
          value={text(o.service_status)}
          icon="settings"
          accent
        />
      </div>

      <Card title="服务健康">
        <HealthCheck />
      </Card>

      <p className="text-xs text-muted">
        虚拟积分，不可兑换现金。本页数据全部来自后端接口；无数据时显示 0 或“暂无数据”，不编造数字。
      </p>
    </div>
  );
}

function HealthCheck() {
  const { data, loading, error } = useObject<{ status?: string }>(
    "/api/admin/v1/healthz",
  );
  if (loading) return <p className="text-sm text-muted">检查中…</p>;
  if (error) return <p className="text-sm text-[#F87171]">健康检查失败：{error}</p>;
  return (
    <div className="flex items-center gap-2 text-sm">
      <Badge tone={data?.status === "ok" ? "green" : "amber"}>
        {data?.status ?? "暂无数据"}
      </Badge>
      <span className="text-muted">后端健康检查接口 /healthz</span>
    </div>
  );
}
