"use client";

import { useEffect } from "react";

/** 注册 service worker（仅做应用壳缓存，不缓存赛事数据，避免过期数据被当成实时数据）。 */
export function ServiceWorkerRegister() {
  useEffect(() => {
    if ("serviceWorker" in navigator && process.env.NODE_ENV === "production") {
      // basePath 部署时（如 /sports）：SW 要注册在前缀路径下，作用域才正确。
      const base = process.env.NEXT_PUBLIC_BASE_PATH || "";
      navigator.serviceWorker.register(`${base}/sw.js`).catch(() => {
        // 注册失败不影响页面使用
      });
    }
  }, []);
  return null;
}
