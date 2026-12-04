"use client";

import { useState } from "react";
import { api, toList } from "../../../lib/api";
import { useList, useObject, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState, EmptyState } from "../../../components/EmptyState";
import { Drawer } from "../../../components/Modal";
import { Icon, ICONS } from "../../../components/icons";

interface UserRow {
  id: string;
  email?: string;
  phone?: string;
  nickname?: string;
  created_at?: string;
  status?: string;
  disabled?: boolean;
  last_login_at?: string;
}

interface SessionRow {
  id?: string;
  ip?: string;
  user_agent?: string;
  created_at?: string;
  last_seen_at?: string;
}

export default function UsersPage() {
  const [query, setQuery] = useState("");
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<UserRow | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [acting, setActing] = useState(false);

  const path = search
    ? `/api/admin/v1/users?q=${encodeURIComponent(search)}`
    : "/api/admin/v1/users";
  const { rows, loading, error, reload } = useList<UserRow>(path, [search]);

  async function toggleDisable(user: UserRow, disable: boolean) {
    setActing(true);
    setActionMsg(null);
    try {
      await api.post(
        `/api/admin/v1/users/${encodeURIComponent(user.id)}/${disable ? "disable" : "enable"}`,
        {},
      );
      setActionMsg(disable ? "已禁用该用户" : "已恢复该用户");
      await reload();
      setSelected((s) => (s ? { ...s, disabled: disable } : s));
    } catch (e) {
      setActionMsg(e instanceof Error ? e.message : "操作失败");
    } finally {
      setActing(false);
    }
  }

  return (
    <div className="space-y-4">
      <form
        className="flex flex-col gap-2 sm:flex-row"
        onSubmit={(e) => {
          e.preventDefault();
          setSearch(query.trim());
        }}
      >
        <div className="relative flex-1">
          <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted">
            <Icon d={ICONS.search} className="h-4 w-4" />
          </span>
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索手机号 / 邮箱 / 用户 ID"
            className="w-full rounded-lg border border-line bg-card py-2.5 pl-10 pr-3 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />
        </div>
        <button
          type="submit"
          className="rounded-lg bg-brand px-5 py-2.5 text-sm font-medium text-white hover:bg-brand2"
        >
          搜索
        </button>
        {search ? (
          <button
            type="button"
            onClick={() => {
              setQuery("");
              setSearch("");
            }}
            className="rounded-lg border border-line bg-card px-4 py-2.5 text-sm text-muted hover:text-fog"
          >
            清除
          </button>
        ) : null}
      </form>

      {actionMsg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {actionMsg}
        </p>
      ) : null}

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={() => void reload()} />
      ) : (
        <DataTable<UserRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前没有符合条件的用户。"
          onRowClick={setSelected}
          columns={[
            { key: "id", header: "用户 ID", render: (r) => <span className="font-mono text-xs">{r.id}</span> },
            { key: "nick", header: "昵称", render: (r) => r.nickname ?? "—" },
            { key: "email", header: "邮箱", render: (r) => r.email ?? "—" },
            { key: "phone", header: "手机号", render: (r) => r.phone ?? "—" },
            { key: "created", header: "注册时间", render: (r) => formatTime(r.created_at) },
            {
              key: "status",
              header: "状态",
              render: (r) =>
                r.disabled || r.status === "disabled" ? (
                  <Badge tone="red">已禁用</Badge>
                ) : (
                  <Badge tone="green">正常</Badge>
                ),
            },
          ]}
        />
      )}

      <UserDrawer
        user={selected}
        onClose={() => setSelected(null)}
        onToggle={toggleDisable}
        acting={acting}
      />
    </div>
  );
}

function UserDrawer({
  user,
  onClose,
  onToggle,
  acting,
}: {
  user: UserRow | null;
  onClose: () => void;
  onToggle: (u: UserRow, disable: boolean) => void;
  acting: boolean;
}) {
  const detail = useObject<UserRow>(
    user ? `/api/admin/v1/users/${encodeURIComponent(user.id)}` : null,
    [user?.id],
  );
  const sessions = useList<SessionRow>(
    user ? `/api/admin/v1/users/${encodeURIComponent(user.id)}/sessions` : null,
    [user?.id],
  );
  const u = detail.data ?? user;
  const disabled = Boolean(u?.disabled || u?.status === "disabled");

  return (
    <Drawer open={!!user} title="用户详情" onClose={onClose}>
      {!u ? (
        <EmptyState title="暂无数据" />
      ) : (
        <div className="space-y-5">
          <dl className="space-y-2 text-sm">
            <Row k="用户 ID" v={u.id} mono />
            <Row k="昵称" v={u.nickname} />
            <Row k="邮箱" v={u.email} />
            <Row k="手机号" v={u.phone} />
            <Row k="注册时间" v={formatTime(u.created_at)} />
            <Row k="最近登录" v={formatTime(u.last_login_at)} />
            <Row
              k="安全状态"
              v={disabled ? "已禁用" : "正常"}
            />
          </dl>

          <div>
            <h3 className="mb-2 text-sm font-medium text-fog">登录历史</h3>
            {sessions.loading ? (
              <p className="text-sm text-muted">加载中…</p>
            ) : sessions.error ? (
              <p className="text-sm text-[#F87171]">{sessions.error}</p>
            ) : sessions.rows.length === 0 ? (
              <EmptyState title="暂无登录记录" />
            ) : (
              <ul className="space-y-2">
                {sessions.rows.map((s, i) => (
                  <li
                    key={String(s.id ?? i)}
                    className="rounded-lg border border-line bg-card px-3 py-2 text-sm"
                  >
                    <p className="text-fog">{s.ip ?? "—"}</p>
                    <p className="truncate text-xs text-muted">{s.user_agent ?? ""}</p>
                    <p className="text-xs text-muted">
                      {formatTime(s.last_seen_at ?? s.created_at)}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <button
            type="button"
            disabled={acting}
            onClick={() => onToggle(u, !disabled)}
            className={`w-full rounded-lg py-2.5 text-sm font-medium text-white disabled:opacity-60 ${
              disabled ? "bg-[#22C55E] hover:opacity-90" : "bg-danger hover:opacity-90"
            }`}
          >
            {acting ? "处理中…" : disabled ? "恢复用户" : "禁用用户"}
          </button>
        </div>
      )}
    </Drawer>
  );
}

function Row({ k, v, mono }: { k: string; v?: string | null; mono?: boolean }) {
  return (
    <div className="flex justify-between gap-4 border-b border-line/60 pb-2">
      <dt className="text-muted">{k}</dt>
      <dd className={`text-right text-fog ${mono ? "font-mono text-xs" : ""}`}>
        {v ?? "—"}
      </dd>
    </div>
  );
}
