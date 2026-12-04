/**
 * API 封装：统一 JSON { ok, data, error }。
 * 基址取环境变量 NEXT_PUBLIC_ADMIN_API_URL，默认 http://localhost:8080。
 * token 存 localStorage admin_access_token，refresh token 存 admin_refresh_token。
 * 401 时调 POST /api/admin/v1/auth/refresh 换 token，仍失败则跳登录页。
 */

export const API_BASE =
  process.env.NEXT_PUBLIC_ADMIN_API_URL ?? "http://localhost:8080";

export interface ApiEnvelope<T> {
  ok: boolean;
  data: T | null;
  error?: string | null;
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

const ACCESS_KEY = "admin_access_token";
const REFRESH_KEY = "admin_refresh_token";

export function getAccessToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(ACCESS_KEY);
}

export function getRefreshToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(REFRESH_KEY);
}

export function saveTokens(access: string, refresh?: string | null): void {
  window.localStorage.setItem(ACCESS_KEY, access);
  if (refresh) window.localStorage.setItem(REFRESH_KEY, refresh);
}

export function clearTokens(): void {
  window.localStorage.removeItem(ACCESS_KEY);
  window.localStorage.removeItem(REFRESH_KEY);
}

function redirectToLogin(): void {
  if (typeof window !== "undefined" && window.location.pathname !== "/login") {
    window.location.href = "/login";
  }
}

let refreshPromise: Promise<boolean> | null = null;

async function tryRefresh(): Promise<boolean> {
  if (refreshPromise) return refreshPromise;
  refreshPromise = (async () => {
    const refresh = getRefreshToken();
    if (!refresh) return false;
    try {
      const res = await fetch(`${API_BASE}/api/admin/v1/auth/refresh`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ refresh_token: refresh }),
      });
      const body: ApiEnvelope<{ access_token?: string; refresh_token?: string }> =
        await res.json().catch(() => ({ ok: false, data: null }));
      if (!res.ok || !body.ok || !body.data?.access_token) return false;
      saveTokens(body.data.access_token, body.data.refresh_token ?? null);
      return true;
    } catch {
      return false;
    } finally {
      refreshPromise = null;
    }
  })();
  return refreshPromise;
}

export interface RequestOptions extends Omit<RequestInit, "body"> {
  body?: unknown;
  /** 不带 Authorization（登录 / 刷新用） */
  anonymous?: boolean;
}

export async function apiFetch<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const { body, anonymous, headers, ...rest } = options;

  const doFetch = async (token: string | null): Promise<Response> => {
    const h: Record<string, string> = {
      "Content-Type": "application/json",
      ...(headers as Record<string, string> | undefined),
    };
    if (!anonymous && token) h["Authorization"] = `Bearer ${token}`;
    return fetch(`${API_BASE}${path}`, {
      ...rest,
      headers: h,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  };

  let res = await doFetch(anonymous ? null : getAccessToken());

  if (res.status === 401 && !anonymous && !path.includes("/auth/refresh")) {
    const refreshed = await tryRefresh();
    if (!refreshed) {
      clearTokens();
      redirectToLogin();
      throw new ApiError(401, "登录已过期，请重新登录");
    }
    res = await doFetch(getAccessToken());
  }

  const payload: ApiEnvelope<T> = await res
    .json()
    .catch(() => ({ ok: false, data: null, error: "响应解析失败" }));

  if (!res.ok || payload.ok === false) {
    const message = payload.error || `请求失败（HTTP ${res.status}）`;
    if (res.status === 401) {
      clearTokens();
      redirectToLogin();
    }
    throw new ApiError(res.status, message);
  }
  return payload.data as T;
}

export const api = {
  get: <T,>(path: string) => apiFetch<T>(path, { method: "GET" }),
  post: <T,>(path: string, body?: unknown) =>
    apiFetch<T>(path, { method: "POST", body }),
  patch: <T,>(path: string, body?: unknown) =>
    apiFetch<T>(path, { method: "PATCH", body }),
  put: <T,>(path: string, body?: unknown) =>
    apiFetch<T>(path, { method: "PUT", body }),
  del: <T,>(path: string) => apiFetch<T>(path, { method: "DELETE" }),
  postAnon: <T,>(path: string, body?: unknown) =>
    apiFetch<T>(path, { method: "POST", body, anonymous: true }),
};

/** 列表类接口常用分页结构；后端未返回时页面以空数组兜底。 */
export interface PageResult<T> {
  items: T[];
  total?: number;
  page?: number;
  page_size?: number;
}

export function toList<T>(data: unknown): T[] {
  if (Array.isArray(data)) return data as T[];
  if (data && typeof data === "object" && Array.isArray((data as PageResult<T>).items)) {
    return (data as PageResult<T>).items;
  }
  return [];
}
