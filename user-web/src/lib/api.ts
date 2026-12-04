/**
 * 用户端数据层。
 *
 * 硬红线：没有真实授权数据源就不伪造比分、赔率和赛事。
 * - 公开用户接口基址：NEXT_PUBLIC_USER_API_BASE（Phase 3 的 /api/v1，
 *   与管理员 /api/admin/v1 完全分开，用户端绝不调用管理员接口，
 *   也绝不把管理员 token 放到用户端）。
 * - 基址未配置 / 不可达 / 返回非 2xx 时，一律返回空列表 + 状态，不抛假数据。
 * - 实时更新走真实 API 轮询（30 秒，见 EventList / 详情页），WebSocket
 *   状态取自 /api/v1/ws-status：本后端不提供 WS 服务，如实显示
 *   not_connected，不伪造实时连接。
 * - 虚拟积分：全部接口返回的都是虚拟积分，不可兑换现金。
 */

export type DataStatus =
  | "connected"
  | "not_configured"
  | "unreachable"
  | "unauthorized";

export interface TeamRef {
  id: string | null;
  name: string | null;
  logoUrl: string | null;
}

export interface OddsItem {
  id: string;
  marketId: string | null;
  market: string | null;
  selection: string | null;
  /** 十进制赔率；缺失为 null，页面不显示该字段，不用 0 填充。 */
  odds: number | null;
  provider: string | null;
  observedAt: string | null;
  isStale: boolean;
  status: string | null;
}

/** 详情页的主要数据：只有源返回的字段才出现，缺失即不显示该行。 */
export interface EventStats {
  periodScores: unknown;
  mapScores: unknown;
  homeRedCards: number | null;
  awayRedCards: number | null;
  homeYellowCards: number | null;
  awayYellowCards: number | null;
  homeCorners: number | null;
  awayCorners: number | null;
}

export interface EventItem {
  id: string;
  title: string | null;
  /** sports | esports */
  type: string | null;
  /** scheduled | live | ended | postponed | cancelled */
  status: string | null;
  leagueId: string | null;
  leagueName: string | null;
  leagueIcon: string | null;
  sport: string | null;
  region: string | null;
  homeTeam: TeamRef;
  awayTeam: TeamRef;
  startsAt: string | null;
  /** 缺失为 null：页面显示“暂无比分”，不用 0:0 填充。 */
  homeScore: number | null;
  awayScore: number | null;
  /** 电竞：地图比分与全场比分分离；缺失为 null。 */
  homeMapScore: number | null;
  awayMapScore: number | null;
  currentMap: string | null;
  format: string | null;
  featured: boolean;
  odds: OddsItem[];
  updatedAt: string | null;
  stats: EventStats | null;
  history: EventItem[];
}

export interface SimWallet {
  userId: string | null;
  balance: number | null;
  currencyLabel: string | null;
}

export interface LedgerEntry {
  id: string;
  kind: string | null;
  amount: number | null;
  balanceAfter: number | null;
  reason: string | null;
  createdAt: string | null;
}

export interface SimBet {
  id: string;
  eventId: string | null;
  eventTitle: string | null;
  marketId: string | null;
  market: string | null;
  selection: string | null;
  stake: number | null;
  odds: number | null;
  status: string | null;
  resultPoints: number | null;
  createdAt: string | null;
  settledAt: string | null;
}

export interface SimStats {
  balance: number | null;
  totalBets: number | null;
  openBets: number | null;
  wonBets: number | null;
  lostBets: number | null;
  voidBets: number | null;
  totalStaked: number | null;
  totalReturned: number | null;
  pnl: number | null;
}

export interface ListResult<T> {
  items: T[];
  total: number;
  status: DataStatus;
}

export interface ProviderStatusItem {
  id: string;
  name: string | null;
  kind: string | null;
  status: string | null;
  lastSuccessAt: string | null;
}

export interface WsStatus {
  status: string | null;
  subscriptions: number | null;
  note: string | null;
}

export interface UserProfile {
  id: string;
  email: string | null;
  nickname: string | null;
  avatarUrl: string | null;
  language: string | null;
  createdAt: string | null;
}

export interface DeviceItem {
  id: string;
  device: string | null;
  ip: string | null;
  createdAt: string | null;
  lastSeenAt: string | null;
  expiresAt: string | null;
  revoked: boolean;
}

const USER_API_BASE =
  process.env.NEXT_PUBLIC_USER_API_BASE ?? "";

/** 用户端公开接口基址是否配置。 */
export function isUserApiConfigured(): boolean {
  return USER_API_BASE !== "";
}

const TOKEN_KEY = "user-web-token";
const REFRESH_KEY = "user-web-refresh-token";

export function getUserToken(): string | null {
  try {
    return window.localStorage.getItem(TOKEN_KEY);
  } catch {
    return null;
  }
}

export function isLoggedIn(): boolean {
  return getUserToken() !== null;
}

function saveTokens(access: string, refresh: string) {
  try {
    window.localStorage.setItem(TOKEN_KEY, access);
    window.localStorage.setItem(REFRESH_KEY, refresh);
  } catch {
    // 忽略
  }
}

export function clearTokens() {
  try {
    window.localStorage.removeItem(TOKEN_KEY);
    window.localStorage.removeItem(REFRESH_KEY);
  } catch {
    // 忽略
  }
}

interface ApiError extends Error {
  status: number;
  code?: string;
}

function apiError(status: number, message: string, code?: string): ApiError {
  const err = new Error(message) as ApiError;
  err.status = status;
  err.code = code;
  return err;
}

async function fetchJson<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { cache: "no-store", ...init });
  const body = (await res.json().catch(() => null)) as {
    ok?: boolean;
    data?: T;
    error?: { code?: string; message?: string };
  } | null;
  if (!res.ok) {
    throw apiError(
      res.status,
      body?.error?.message ?? `HTTP ${res.status}`,
      body?.error?.code,
    );
  }
  return (body?.data ?? body) as T;
}

async function authedJson<T>(path: string, init?: RequestInit): Promise<T> {
  const token = getUserToken();
  if (!token) throw apiError(401, "未登录");
  return fetchJson<T>(`${USER_API_BASE}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
      ...(init?.headers ?? {}),
    },
  });
}

function statusFromError(err: unknown): DataStatus {
  const status = (err as { status?: number } | null)?.status;
  if (status === 401 || status === 403) return "unauthorized";
  return "unreachable";
}

interface PageEnvelope<T> {
  ok?: boolean;
  data?: { items?: T[]; total?: number } | T[] | null;
  items?: T[];
  total?: number;
}

function unwrapPage<T>(body: PageEnvelope<T>): { items: T[]; total: number } {
  if (Array.isArray(body)) return { items: body, total: body.length };
  const data = body.data;
  if (Array.isArray(data)) return { items: data, total: data.length };
  if (data && typeof data === "object") {
    const items = Array.isArray(data.items) ? data.items : [];
    return { items, total: data.total ?? items.length };
  }
  if (Array.isArray(body.items)) {
    return { items: body.items, total: body.total ?? body.items.length };
  }
  return { items: [], total: 0 };
}

function toNumberOrNull(v: unknown): number | null {
  if (typeof v === "number" && Number.isFinite(v)) return v;
  if (typeof v === "string" && v.trim() !== "" && Number.isFinite(Number(v)))
    return Number(v);
  return null;
}

function toStringOrNull(v: unknown): string | null {
  return typeof v === "string" && v.trim() !== "" ? v : null;
}

function normalizeOdds(o: Record<string, unknown>): OddsItem {
  return {
    id: String(o.id ?? ""),
    marketId: toStringOrNull(o.market_id ?? o.marketId),
    market: toStringOrNull(o.market ?? o.market_name),
    selection: toStringOrNull(o.selection),
    odds: toNumberOrNull(o.odds ?? o.decimal_odds ?? o.decimalOdds),
    provider: toStringOrNull(o.provider ?? o.provider_name),
    observedAt: toStringOrNull(o.observed_at ?? o.observedAt),
    isStale: o.is_stale === true || o.isStale === true || o.status === "expired",
    status: toStringOrNull(o.status),
  };
}

function normalizeStats(raw: unknown): EventStats | null {
  if (!raw || typeof raw !== "object") return null;
  const s = raw as Record<string, unknown>;
  return {
    periodScores: s.period_scores ?? s.periodScores ?? null,
    mapScores: s.map_scores ?? s.mapScores ?? null,
    homeRedCards: toNumberOrNull(s.home_red_cards),
    awayRedCards: toNumberOrNull(s.away_red_cards),
    homeYellowCards: toNumberOrNull(s.home_yellow_cards),
    awayYellowCards: toNumberOrNull(s.away_yellow_cards),
    homeCorners: toNumberOrNull(s.home_corners),
    awayCorners: toNumberOrNull(s.away_corners),
  };
}

/** 把后端事件行归一化为 EventItem；所有可能缺失的字段都保持 null。 */
export function normalizeEvent(raw: Record<string, unknown>): EventItem {
  const home = (raw.home_team ?? raw.homeTeam ?? {}) as Record<string, unknown>;
  const away = (raw.away_team ?? raw.awayTeam ?? {}) as Record<string, unknown>;
  const league = (raw.league ?? {}) as Record<string, unknown>;
  const score = (raw.score ?? {}) as Record<string, unknown>;
  return {
    id: String(raw.id ?? ""),
    title: toStringOrNull(raw.title ?? raw.name),
    type: toStringOrNull(raw.type ?? raw.kind),
    status: toStringOrNull(raw.status),
    leagueId: toStringOrNull(raw.league_id ?? raw.leagueId),
    leagueName:
      toStringOrNull(raw.league_name ?? raw.leagueName) ??
      toStringOrNull(league.name),
    leagueIcon: toStringOrNull(raw.league_icon ?? league.icon_url ?? league.iconUrl),
    sport: toStringOrNull(raw.sport ?? raw.sport_key ?? raw.sportKey),
    region: toStringOrNull(raw.region ?? raw.country),
    homeTeam: {
      id: toStringOrNull(raw.home_team_id ?? raw.homeTeamId ?? home.id),
      name: toStringOrNull(raw.home_team_name ?? raw.homeTeamName ?? home.name),
      logoUrl: toStringOrNull(raw.home_team_logo ?? home.logo_url ?? home.logoUrl),
    },
    awayTeam: {
      id: toStringOrNull(raw.away_team_id ?? raw.awayTeamId ?? away.id),
      name: toStringOrNull(raw.away_team_name ?? raw.awayTeamName ?? away.name),
      logoUrl: toStringOrNull(raw.away_team_logo ?? away.logo_url ?? away.logoUrl),
    },
    startsAt: toStringOrNull(raw.starts_at ?? raw.start_time ?? raw.startsAt),
    homeScore: toNumberOrNull(raw.home_score ?? raw.homeScore ?? score.home),
    awayScore: toNumberOrNull(raw.away_score ?? raw.awayScore ?? score.away),
    homeMapScore: toNumberOrNull(raw.home_map_score ?? raw.homeMapScore),
    awayMapScore: toNumberOrNull(raw.away_map_score ?? raw.awayMapScore),
    currentMap: toStringOrNull(raw.current_map ?? raw.currentMap),
    format: toStringOrNull(raw.format ?? raw.bo),
    featured: raw.featured === true,
    odds: Array.isArray(raw.odds)
      ? (raw.odds as Record<string, unknown>[]).map(normalizeOdds)
      : [],
    updatedAt: toStringOrNull(raw.updated_at ?? raw.updatedAt ?? raw.observed_at),
    stats: normalizeStats(raw.stats),
    history: Array.isArray(raw.history)
      ? (raw.history as Record<string, unknown>[]).map(normalizeEvent)
      : [],
  };
}

export interface EventQuery {
  type?: "sports" | "esports";
  status?: "live" | "upcoming" | "finished";
  sport?: string;
  leagueId?: string;
  region?: string;
  favoritesOnly?: boolean;
  date?: string; // YYYY-MM-DD
  q?: string;
}

/** 取赛事列表。无公开接口时返回空列表 + 状态，绝不返回假赛事。 */
export async function fetchEvents(
  q: EventQuery = {},
): Promise<ListResult<EventItem>> {
  if (!USER_API_BASE) {
    return { items: [], total: 0, status: "not_configured" };
  }
  const params = new URLSearchParams();
  // Phase 3 公开接口参数：kind + status(live|upcoming|ended)。
  if (q.type) params.set("kind", q.type);
  if (q.status) {
    params.set(
      "status",
      q.status === "finished" ? "ended" : q.status,
    );
  }
  if (q.sport) params.set("sport", q.sport);
  if (q.leagueId) params.set("league", q.leagueId);
  if (q.region) params.set("region", q.region);
  if (q.date) params.set("date", q.date);
  if (q.q) params.set("q", q.q);
  try {
    const body = await fetchJson<PageEnvelope<Record<string, unknown>>>(
      `${USER_API_BASE}/api/v1/events?${params.toString()}`,
    );
    const { items, total } = unwrapPage(body);
    return { items: items.map(normalizeEvent), total, status: "connected" };
  } catch (err) {
    return { items: [], total: 0, status: statusFromError(err) };
  }
}

/** 取单个赛事详情（含赔率、主要数据、历史记录）；无数据返回 null + 状态。 */
export async function fetchEventDetail(id: string): Promise<{
  event: EventItem | null;
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { event: null, status: "not_configured" };
  try {
    const body = await fetchJson<{ ok?: boolean; data?: Record<string, unknown> }>(
      `${USER_API_BASE}/api/v1/events/${encodeURIComponent(id)}`,
    );
    const raw = (body.data ?? body) as Record<string, unknown>;
    if (!raw || !raw.id) return { event: null, status: "connected" };
    return { event: normalizeEvent(raw), status: "connected" };
  } catch (err) {
    return { event: null, status: statusFromError(err) };
  }
}

/** 取赛事赔率（最新快照，附来源与有效状态）。 */
export async function fetchEventOdds(id: string): Promise<{
  odds: OddsItem[];
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { odds: [], status: "not_configured" };
  try {
    // 注意：fetchJson 已解开一层 envelope，返回的就是 data 本体。
    const d = await fetchJson<{ items?: Record<string, unknown>[] }>(
      `${USER_API_BASE}/api/v1/events/${encodeURIComponent(id)}/odds`,
    );
    const items = d.items ?? [];
    return { odds: items.map(normalizeOdds), status: "connected" };
  } catch (err) {
    return { odds: [], status: statusFromError(err) };
  }
}

/** 赔率数据源框架状态：未配置授权源时为 not_configured，页面据此显示暂无数据。 */
export interface ProviderFramework {
  name: string | null;
  configured: boolean;
  reason: string | null;
}

/** 取供应商状态（公开只读）。 */
export async function fetchProvidersStatus(): Promise<{
  overall: string | null;
  items: ProviderStatusItem[];
  framework: ProviderFramework | null;
  status: DataStatus;
}> {
  if (!USER_API_BASE) {
    return {
      overall: "not_configured",
      items: [],
      framework: { name: "noop", configured: false, reason: "no data provider configured" },
      status: "not_configured",
    };
  }
  try {
    // 注意：fetchJson 已解开一层 envelope，返回的就是 data 本体。
    const d = await fetchJson<{
      status?: string;
      items?: Record<string, unknown>[];
      framework?: Record<string, unknown>;
    }>(`${USER_API_BASE}/api/v1/providers/status`);
    const items = (d.items ?? []).map((p) => ({
      id: String(p.id ?? ""),
      name: toStringOrNull(p.name),
      kind: toStringOrNull(p.kind),
      status: toStringOrNull(p.status),
      lastSuccessAt: toStringOrNull(p.last_success_at),
    }));
    const fw = (d.framework ?? {}) as Record<string, unknown>;
    return {
      overall: d.status ?? null,
      items,
      framework: {
        name: toStringOrNull(fw.name),
        configured: fw.configured === true,
        reason: toStringOrNull(fw.reason),
      },
      status: "connected",
    };
  } catch (err) {
    return { overall: null, items: [], framework: null, status: statusFromError(err) };
  }
}

/** 取 WebSocket 状态：如实返回，后端无 WS 服务时为 not_connected。 */
export async function fetchWsStatus(): Promise<{
  ws: WsStatus | null;
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { ws: null, status: "not_configured" };
  try {
    // 注意：fetchJson 已解开一层 envelope，返回的就是 data 本体。
    const d = await fetchJson<Record<string, unknown>>(
      `${USER_API_BASE}/api/v1/ws-status`,
    );
    return {
      ws: {
        status: toStringOrNull(d.status),
        subscriptions: toNumberOrNull(d.subscriptions),
        note: toStringOrNull(d.note),
      },
      status: "connected",
    };
  } catch (err) {
    return { ws: null, status: statusFromError(err) };
  }
}

// ---- 用户账户（Phase 5）----

export interface AuthResult {
  ok: boolean;
  message: string | null;
}

async function postAuth(
  path: string,
  body: Record<string, unknown>,
): Promise<{ access_token?: string; refresh_token?: string }> {
  if (!USER_API_BASE) throw apiError(0, "未配置用户接口");
  const data = await fetchJson<{
    access_token?: string;
    refresh_token?: string;
  }>(`${USER_API_BASE}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return data;
}

export async function registerUser(
  email: string,
  password: string,
  nickname?: string,
): Promise<AuthResult> {
  try {
    const data = await postAuth("/api/v1/auth/register", {
      email,
      password,
      nickname: nickname ?? "",
    });
    if (data.access_token && data.refresh_token) {
      saveTokens(data.access_token, data.refresh_token);
      return { ok: true, message: null };
    }
    return { ok: false, message: "注册失败" };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export async function loginUser(
  email: string,
  password: string,
): Promise<AuthResult> {
  try {
    const data = await postAuth("/api/v1/auth/login", { email, password });
    if (data.access_token && data.refresh_token) {
      saveTokens(data.access_token, data.refresh_token);
      return { ok: true, message: null };
    }
    return { ok: false, message: "登录失败" };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export async function logoutUser(): Promise<void> {
  const refresh = (() => {
    try {
      return window.localStorage.getItem(REFRESH_KEY);
    } catch {
      return null;
    }
  })();
  try {
    await authedJson("/api/v1/auth/logout", {
      method: "POST",
      body: JSON.stringify({ refresh_token: refresh ?? "" }),
    });
  } catch {
    // 退出失败也不留 token 在本地
  }
  clearTokens();
}

export async function fetchMe(): Promise<{
  profile: UserProfile | null;
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { profile: null, status: "not_configured" };
  if (!getUserToken()) return { profile: null, status: "unauthorized" };
  try {
    const d = await authedJson<Record<string, unknown>>("/api/v1/me");
    return {
      profile: {
        id: String(d.id ?? ""),
        email: toStringOrNull(d.email),
        nickname: toStringOrNull(d.nickname),
        avatarUrl: toStringOrNull(d.avatar_url),
        language: toStringOrNull(d.language),
        createdAt: toStringOrNull(d.created_at),
      },
      status: "connected",
    };
  } catch (err) {
    return { profile: null, status: statusFromError(err) };
  }
}

export async function updateMe(
  patch: { nickname?: string; avatarUrl?: string; language?: string },
): Promise<AuthResult> {
  try {
    const body: Record<string, unknown> = {};
    if (patch.nickname !== undefined) body.nickname = patch.nickname;
    if (patch.avatarUrl !== undefined) body.avatar_url = patch.avatarUrl;
    if (patch.language !== undefined) body.language = patch.language;
    await authedJson("/api/v1/me", { method: "PATCH", body: JSON.stringify(body) });
    return { ok: true, message: null };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export async function changeMyPassword(
  oldPassword: string,
  newPassword: string,
): Promise<AuthResult> {
  try {
    await authedJson("/api/v1/auth/change-password", {
      method: "POST",
      body: JSON.stringify({ old_password: oldPassword, new_password: newPassword }),
    });
    return { ok: true, message: null };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export async function forgotPassword(email: string): Promise<AuthResult> {
  try {
    const d = await fetchJson<{ data?: { note?: string } }>(
      `${USER_API_BASE}/api/v1/auth/forgot-password`,
      {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email }),
      },
    );
    return { ok: true, message: toStringOrNull(d.data?.note) };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export async function fetchMyDevices(): Promise<DeviceItem[]> {
  try {
    const body = await authedJson<PageEnvelope<Record<string, unknown>>>(
      "/api/v1/me/devices",
    );
    return unwrapPage(body).items.map((d) => ({
      id: String(d.id ?? ""),
      device: toStringOrNull(d.device),
      ip: toStringOrNull(d.ip),
      createdAt: toStringOrNull(d.created_at),
      lastSeenAt: toStringOrNull(d.last_seen_at),
      expiresAt: toStringOrNull(d.expires_at),
      revoked: d.revoked === true,
    }));
  } catch {
    return [];
  }
}

export async function fetchMyFavorites(): Promise<EventItem[]> {
  try {
    const body = await authedJson<PageEnvelope<Record<string, unknown>>>(
      "/api/v1/me/favorites",
    );
    return unwrapPage(body).items.map(normalizeEvent);
  } catch {
    return [];
  }
}

export async function addFavorite(eventId: string): Promise<boolean> {
  try {
    await authedJson("/api/v1/me/favorites", {
      method: "POST",
      body: JSON.stringify({ event_id: eventId }),
    });
    return true;
  } catch {
    return false;
  }
}

export async function removeFavorite(eventId: string): Promise<boolean> {
  try {
    await authedJson(`/api/v1/me/favorites/${encodeURIComponent(eventId)}`, {
      method: "DELETE",
    });
    return true;
  } catch {
    return false;
  }
}

// ---- 虚拟积分模拟（Phase 5）----

export async function fetchSimOverview(): Promise<{
  wallet: SimWallet | null;
  ledger: LedgerEntry[];
  bets: SimBet[];
  stats: SimStats | null;
  status: DataStatus;
}> {
  const empty = {
    wallet: null,
    ledger: [],
    bets: [],
    stats: null,
  };
  if (!USER_API_BASE) return { ...empty, status: "not_configured" };
  if (!getUserToken()) return { ...empty, status: "unauthorized" };
  try {
    const [wallet, ledgerBody, betsBody, stats] = await Promise.all([
      authedJson<Record<string, unknown>>("/api/v1/sim/wallet"),
      authedJson<PageEnvelope<Record<string, unknown>>>("/api/v1/sim/ledger"),
      authedJson<PageEnvelope<Record<string, unknown>>>("/api/v1/sim/bets"),
      authedJson<Record<string, unknown>>("/api/v1/sim/stats"),
    ]);
    return {
      wallet: {
        userId: toStringOrNull(wallet.user_id),
        balance: toNumberOrNull(wallet.balance_points),
        currencyLabel: toStringOrNull(wallet.currency_label),
      },
      ledger: unwrapPage(ledgerBody).items.map((e) => ({
        id: String(e.id ?? ""),
        kind: toStringOrNull(e.kind),
        amount: toNumberOrNull(e.amount ?? e.amount_points),
        balanceAfter: toNumberOrNull(e.balance_after),
        reason: toStringOrNull(e.reason),
        createdAt: toStringOrNull(e.created_at),
      })),
      bets: unwrapPage(betsBody).items.map((b) => ({
        id: String(b.id ?? ""),
        eventId: toStringOrNull(b.event_id),
        eventTitle: toStringOrNull(b.event_title),
        marketId: toStringOrNull(b.market_id),
        market: toStringOrNull(b.market),
        selection: toStringOrNull(b.selection),
        stake: toNumberOrNull(b.stake_points),
        odds: toNumberOrNull(b.decimal_odds),
        status: toStringOrNull(b.status),
        resultPoints: toNumberOrNull(b.result_points),
        createdAt: toStringOrNull(b.created_at),
        settledAt: toStringOrNull(b.settled_at),
      })),
      stats: {
        balance: toNumberOrNull(stats.balance_points),
        totalBets: toNumberOrNull(stats.total_bets),
        openBets: toNumberOrNull(stats.open_bets),
        wonBets: toNumberOrNull(stats.won_bets),
        lostBets: toNumberOrNull(stats.lost_bets),
        voidBets: toNumberOrNull(stats.void_bets),
        totalStaked: toNumberOrNull(stats.total_staked),
        totalReturned: toNumberOrNull(stats.total_returned),
        pnl: toNumberOrNull(stats.pnl_points),
      },
      status: "connected",
    };
  } catch (err) {
    return { ...empty, status: statusFromError(err) };
  }
}

/** 下模拟投注：赔率以后端最新快照为准，客户端不传赔率。 */
export async function placeSimBet(
  marketId: string,
  selection: string,
  stake: number,
): Promise<{ ok: boolean; message: string | null; bet?: SimBet }> {
  try {
    const d = await authedJson<Record<string, unknown>>("/api/v1/sim/bets", {
      method: "POST",
      body: JSON.stringify({
        market_id: marketId,
        selection,
        stake_points: stake,
      }),
    });
    return {
      ok: true,
      message: null,
      bet: {
        id: String(d.id ?? ""),
        eventId: toStringOrNull(d.event_id),
        eventTitle: null,
        marketId: toStringOrNull(d.market_id),
        market: null,
        selection: toStringOrNull(d.selection),
        stake: toNumberOrNull(d.stake_points),
        odds: toNumberOrNull(d.decimal_odds),
        status: toStringOrNull(d.status),
        resultPoints: null,
        createdAt: null,
        settledAt: null,
      },
    };
  } catch (err) {
    return { ok: false, message: (err as Error).message };
  }
}

export interface TicketReply {
  id: string;
  authorKind: string | null;
  adminId: string | null;
  userId: string | null;
  content: string | null;
  createdAt: string | null;
}

export interface SupportTicket {
  id: string;
  title: string | null;
  /** 工单内容（与后端 body 同义）。 */
  content: string | null;
  contact: string | null;
  category: string | null;
  /** open | in_progress | resolved | closed */
  status: string | null;
  /** 待处理 | 处理中 | 已回复 | 已关闭 */
  statusLabel: string | null;
  createdAt: string | null;
  updatedAt: string | null;
  replyCount: number | null;
  replies: TicketReply[];
}

/** 工单状态中文标签（与后端映射一致）。 */
export function ticketStatusLabel(status: string | null): string {
  switch (status) {
    case "open":
      return "待处理";
    case "in_progress":
      return "处理中";
    case "resolved":
      return "已回复";
    case "closed":
      return "已关闭";
    default:
      return status ?? "—";
  }
}

function normalizeTicket(raw: Record<string, unknown>): SupportTicket {
  const replies = Array.isArray(raw.replies)
    ? (raw.replies as Record<string, unknown>[]).map((r) => ({
        id: String(r.id ?? ""),
        authorKind: toStringOrNull(r.author_kind ?? r.authorKind),
        adminId: toStringOrNull(r.admin_id ?? r.adminId),
        userId: toStringOrNull(r.user_id ?? r.userId),
        content: toStringOrNull(r.content ?? r.body),
        createdAt: toStringOrNull(r.created_at ?? r.createdAt),
      }))
    : [];
  return {
    id: String(raw.id ?? ""),
    title: toStringOrNull(raw.title ?? raw.subject),
    content: toStringOrNull(raw.body ?? raw.content),
    contact: toStringOrNull(raw.contact),
    category: toStringOrNull(raw.category),
    status: toStringOrNull(raw.status),
    statusLabel: toStringOrNull(raw.status_label ?? raw.statusLabel) ?? ticketStatusLabel(toStringOrNull(raw.status)),
    createdAt: toStringOrNull(raw.created_at ?? raw.createdAt),
    updatedAt: toStringOrNull(raw.updated_at ?? raw.updatedAt),
    replyCount: toNumberOrNull(raw.reply_count ?? raw.replyCount),
    replies,
  };
}

// ---- 客服工单（2026-12-04 做真）----
// 鉴权规则：创建/查看工单必须登录（用户 JWT kind=user）。
// 未登录时后端一律返回 401，没有游客创建流程；用户只能看到自己的工单。

export async function createTicket(
  title: string,
  content: string,
  contact?: string,
): Promise<{ ok: boolean; message: string | null; ticket?: SupportTicket }> {
  try {
    const d = await authedJson<Record<string, unknown>>("/api/v1/me/tickets", {
      method: "POST",
      body: JSON.stringify({ title, content, contact: contact ?? "" }),
    });
    return { ok: true, message: null, ticket: normalizeTicket(d) };
  } catch (err) {
    const e = err as { status?: number };
    if (e.status === 401)
      return { ok: false, message: "创建工单需要登录，未登录时会被拒绝（401），请先去“我的”页登录" };
    return { ok: false, message: (err as Error).message };
  }
}

export async function fetchMyTickets(): Promise<{
  tickets: SupportTicket[];
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { tickets: [], status: "not_configured" };
  if (!getUserToken()) return { tickets: [], status: "unauthorized" };
  try {
    const body = await authedJson<PageEnvelope<Record<string, unknown>>>(
      "/api/v1/me/tickets",
    );
    return { tickets: unwrapPage(body).items.map(normalizeTicket), status: "connected" };
  } catch (err) {
    return { tickets: [], status: statusFromError(err) };
  }
}

export async function fetchMyTicket(id: string): Promise<{
  ticket: SupportTicket | null;
  status: DataStatus;
}> {
  if (!USER_API_BASE) return { ticket: null, status: "not_configured" };
  if (!getUserToken()) return { ticket: null, status: "unauthorized" };
  try {
    const d = await authedJson<Record<string, unknown>>(
      `/api/v1/me/tickets/${encodeURIComponent(id)}`,
    );
    return { ticket: normalizeTicket(d), status: "connected" };
  } catch (err) {
    return { ticket: null, status: statusFromError(err) };
  }
}

/** 用户追加回复（2026-12-05）：只能给自己的工单追加；已关闭的工单后端拒绝。 */
export async function replyTicket(
  id: string,
  content: string,
): Promise<{ ok: boolean; message: string | null; status?: string | null }> {
  try {
    const d = await authedJson<Record<string, unknown>>(
      `/api/v1/me/tickets/${encodeURIComponent(id)}/replies`,
      { method: "POST", body: JSON.stringify({ content }) },
    );
    return { ok: true, message: null, status: toStringOrNull(d.status) };
  } catch (err) {
    const e = err as { status?: number };
    if (e.status === 401) return { ok: false, message: "追加回复需要登录，请先去“我的”页登录" };
    if (e.status === 404) return { ok: false, message: "工单不存在" };
    return { ok: false, message: (err as Error).message };
  }
}

/** 倒计时：返回“HH:MM:SS”；已开赛返回 null。 */
export function countdownTo(startsAt: string | null, nowMs: number): string | null {
  if (!startsAt) return null;
  const diff = new Date(startsAt).getTime() - nowMs;
  if (!Number.isFinite(diff) || diff <= 0) return null;
  const s = Math.floor(diff / 1000);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(h)}:${pad(m)}:${pad(sec)}`;
}

/** 是否过期：observed_at 超过 10 分钟即过期（与后端的赔率规则一致）。 */
export function isStale(observedAt: string | null, nowMs = Date.now()): boolean {
  if (!observedAt) return true;
  const t = new Date(observedAt).getTime();
  if (!Number.isFinite(t)) return true;
  return nowMs - t > 10 * 60 * 1000;
}
