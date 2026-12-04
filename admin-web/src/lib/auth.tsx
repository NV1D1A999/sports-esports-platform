"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { usePathname, useRouter } from "next/navigation";
import { api, clearTokens, getAccessToken, saveTokens } from "./api";

export interface Me {
  id: string;
  email?: string;
  name?: string;
  roles?: string[];
  /** 权限数组；前端仅按它隐藏菜单以优化体验。 */
  permissions?: string[];
  totp_enabled?: boolean;
}

interface AuthState {
  me: Me | null;
  loading: boolean;
  /** 是否拥有某权限（无权限列表时默认放行显示，服务端仍会拦截）。 */
  can: (perm: string) => boolean;
  login: (email: string, password: string, totp?: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshMe: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [loading, setLoading] = useState(true);
  const router = useRouter();
  const pathname = usePathname();

  const refreshMe = useCallback(async () => {
    if (!getAccessToken()) {
      setMe(null);
      return;
    }
    try {
      const data = await api.get<Me>("/api/admin/v1/auth/me");
      setMe(data);
    } catch {
      setMe(null);
    }
  }, []);

  useEffect(() => {
    (async () => {
      await refreshMe();
      setLoading(false);
    })();
  }, [refreshMe]);

  // 未登录守卫：不在登录页且无 token / 无 me 时跳 /login。
  useEffect(() => {
    if (loading) return;
    if (pathname === "/login") return;
    if (!getAccessToken() || !me) router.replace("/login");
  }, [loading, me, pathname, router]);

  const login = useCallback(
    async (email: string, password: string, totp?: string) => {
      const data = await api.postAnon<{
        access_token: string;
        refresh_token?: string;
        admin?: Me;
      }>("/api/admin/v1/auth/login", {
        email,
        password,
        ...(totp ? { totp_code: totp } : {}),
      });
      saveTokens(data.access_token, data.refresh_token ?? null);
      if (data.admin) setMe(data.admin);
      else await refreshMe();
      router.replace("/");
    },
    [refreshMe, router],
  );

  const logout = useCallback(async () => {
    try {
      await api.post("/api/admin/v1/auth/logout", {});
    } catch {
      // 登出失败也清理本地 token，不阻塞退出。
    }
    clearTokens();
    setMe(null);
    router.replace("/login");
  }, [router]);

  const can = useCallback(
    (perm: string) => {
      if (!me?.permissions) return true;
      return me.permissions.includes(perm) || me.permissions.includes("*");
    },
    [me],
  );

  const value = useMemo(
    () => ({ me, loading, can, login, logout, refreshMe }),
    [me, loading, can, login, logout, refreshMe],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth 必须在 AuthProvider 内使用");
  return ctx;
}
