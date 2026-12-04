"use client";

import type { DataStatus } from "../lib/api";
import { useLanguage } from "../i18n/provider";

const STATUS_STYLE: Record<DataStatus, string> = {
  connected: "bg-ok/15 text-ok border-ok/30",
  not_configured: "bg-warn/15 text-warn border-warn/30",
  unreachable: "bg-danger/15 text-danger border-danger/30",
  unauthorized: "bg-violet2/15 text-violet2 border-violet2/30",
};

/** 数据源状态徽标：如实反映连接状态，绝不假装已连接。 */
export function DataSourceBadge({ status }: { status: DataStatus }) {
  const { t } = useLanguage();
  const key = `common.status.${status}` as
    | "common.status.connected"
    | "common.status.notConfigured"
    | "common.status.unreachable"
    | "common.status.unauthorized";
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs ${STATUS_STYLE[status]}`}
    >
      <span className="h-1.5 w-1.5 rounded-full bg-current" />
      {t("common.dataStatus")}：{t(key)}
    </span>
  );
}
