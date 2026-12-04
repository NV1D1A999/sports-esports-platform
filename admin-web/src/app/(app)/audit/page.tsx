"use client";

import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { ErrorState, LoadingState } from "../../../components/EmptyState";

interface AuditRow {
  id?: string;
  admin_id?: string;
  admin_email?: string;
  action?: string;
  target_type?: string;
  target_id?: string;
  detail?: string;
  ip?: string;
  created_at?: string;
}

export default function AuditPage() {
  const { rows, loading, error, reload } = useList<AuditRow>("/api/admin/v1/audit-logs");

  return (
    <div className="space-y-4">
      <p className="rounded-lg border border-line bg-card px-4 py-3 text-sm text-muted">
        审计日志为只读记录，用于追溯管理员操作；本页不提供删除、修改功能。
      </p>
      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={() => void reload()} />
      ) : (
        <DataTable<AuditRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前没有审计日志记录。"
          columns={[
            { key: "time", header: "时间", render: (r) => formatTime(r.created_at) },
            { key: "admin", header: "操作人", render: (r) => r.admin_email ?? r.admin_id ?? "—" },
            { key: "action", header: "操作", render: (r) => r.action ?? "—" },
            {
              key: "target",
              header: "对象",
              render: (r) =>
                r.target_type || r.target_id ? `${r.target_type ?? ""} ${r.target_id ?? ""}`.trim() : "—",
            },
            { key: "detail", header: "详情", render: (r) => r.detail ?? "—" },
            { key: "ip", header: "IP", render: (r) => r.ip ?? "—" },
          ]}
        />
      )}
    </div>
  );
}
