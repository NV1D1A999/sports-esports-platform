import { Layout } from "../../components/Layout";

/**
 * 登录页在 (auth) 分组之外：它自己不套 Layout，
 * 但 AuthProvider 的守卫会放行 /login。
 * 这里的 layout 仅把非登录页包进 Layout；登录页用自己的 layout。
 */
export default function AppLayout({ children }: { children: React.ReactNode }) {
  return <Layout>{children}</Layout>;
}
