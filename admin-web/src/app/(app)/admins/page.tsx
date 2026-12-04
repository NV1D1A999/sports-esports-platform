"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState, EmptyState } from "../../../components/EmptyState";
import { Drawer, Modal } from "../../../components/Modal";

interface AdminRow {
  id: string;
  email?: string;
  name?: string;
  roles?: string[];
  status?: string;
  disabled?: boolean;
  created_at?: string;
}

interface LoginRow {
  id?: string;
  ip?: string;
  user_agent?: string;
  success?: boolean;
  created_at?: string;
}

const ROLE_OPTIONS = ["super_admin", "admin", "operator", "support", "viewer"];

export default function AdminsPage() {
  const [selected, setSelected] = useState<AdminRow | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const { rows, loading, error, reload } = useList<AdminRow>("/api/admin/v1/admins");

  async function disableAdmin(a: AdminRow) {
    setBusy(true);
    setMsg(null);
    try {
      await api.patch(`/api/admin/v1/admins/${encodeURIComponent(a.id)}/disable`, {});
      setMsg("管理员已停用");
      await reload();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "停用失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <button
          type="button"
          onClick={() => setCreateOpen(true)}
          className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white hover:bg-brand2"
        >
          创建管理员
        </button>
      </div>

      {msg ? (
        <p className="rounded-lg border border-line bg-card px-3 py-2 text-sm text-muted">
          {msg}
        </p>
      ) : null}

      {loading ? (
        <LoadingState />
      ) : error ? (
        <ErrorState message={error} onRetry={() => void reload()} />
      ) : (
        <DataTable<AdminRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前没有管理员账号。"
          onRowClick={setSelected}
          columns={[
            { key: "name", header: "姓名", render: (r) => r.name ?? "—" },
            { key: "email", header: "邮箱", render: (r) => r.email ?? "—" },
            {
              key: "roles",
              header: "角色",
              render: (r) => (
                <span className="flex flex-wrap gap-1">
                  {(r.roles ?? []).length === 0 ? (
                    <span className="text-muted">—</span>
                  ) : (
                    r.roles!.map((role) => (
                      <Badge key={role} tone="violet">
                        {role}
                      </Badge>
                    ))
                  )}
                </span>
              ),
            },
            {
              key: "status",
              header: "状态",
              render: (r) =>
                r.disabled || r.status === "disabled" ? (
                  <Badge tone="red">已停用</Badge>
                ) : (
                  <Badge tone="green">正常</Badge>
                ),
            },
            { key: "created", header: "创建时间", render: (r) => formatTime(r.created_at) },
            {
              key: "op",
              header: "操作",
              render: (r) => (
                <button
                  type="button"
                  disabled={busy || Boolean(r.disabled)}
                  onClick={(e) => {
                    e.stopPropagation();
                    void disableAdmin(r);
                  }}
                  className="rounded-md border border-line bg-card2 px-2 py-1 text-xs text-fog hover:border-danger disabled:opacity-50"
                >
                  停用
                </button>
              ),
            },
          ]}
        />
      )}

      <CreateAdminModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onDone={(m) => {
          setMsg(m);
          void reload();
        }}
      />
      <AdminDrawer admin={selected} onClose={() => setSelected(null)} onMsg={setMsg} onReload={() => void reload()} />
    </div>
  );
}

function CreateAdminModal({
  open,
  onClose,
  onDone,
}: {
  open: boolean;
  onClose: () => void;
  onDone: (m: string) => void;
}) {
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState("operator");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function submit() {
    if (!email.trim() || !password.trim()) {
      setError("请填写邮箱与初始密码");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.post("/api/admin/v1/admins", {
        email: email.trim(),
        name: name.trim() || undefined,
        password,
        roles: [role],
      });
      onDone("管理员已创建");
      setEmail("");
      setName("");
      setPassword("");
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : "创建失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      open={open}
      title="创建管理员"
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-line px-4 py-2 text-sm text-muted hover:text-fog"
          >
            取消
          </button>
          <button
            type="button"
            onClick={() => void submit()}
            disabled={busy}
            className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white disabled:opacity-60"
          >
            {busy ? "创建中…" : "创建"}
          </button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="邮箱">
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <Field label="姓名">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <Field label="初始密码">
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          />
        </Field>
        <Field label="初始角色">
          <select
            value={role}
            onChange={(e) => setRole(e.target.value)}
            className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
          >
            {ROLE_OPTIONS.map((r) => (
              <option key={r} value={r}>
                {r}
              </option>
            ))}
          </select>
        </Field>
        {error ? <p className="text-sm text-[#F87171]">{error}</p> : null}
      </div>
    </Modal>
  );
}

function AdminDrawer({
  admin,
  onClose,
  onMsg,
  onReload,
}: {
  admin: AdminRow | null;
  onClose: () => void;
  onMsg: (m: string) => void;
  onReload: () => void;
}) {
  const logins = useList<LoginRow>(
    admin ? `/api/admin/v1/admins/${encodeURIComponent(admin.id)}/logins` : null,
    [admin?.id],
  );
  const [role, setRole] = useState("operator");
  const [busy, setBusy] = useState(false);

  async function assignRoles() {
    if (!admin) return;
    setBusy(true);
    try {
      await api.post(`/api/admin/v1/admins/${encodeURIComponent(admin.id)}/roles`, {
        roles: [role],
      });
      onMsg("角色已分配");
      onReload();
    } catch (e) {
      onMsg(e instanceof Error ? e.message : "分配角色失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Drawer open={!!admin} title="管理员详情" onClose={onClose}>
      {!admin ? null : (
        <div className="space-y-5">
          <dl className="space-y-2 text-sm">
            <Row k="姓名" v={admin.name} />
            <Row k="邮箱" v={admin.email} />
            <Row k="角色" v={(admin.roles ?? []).join(", ") || "—"} />
            <Row k="创建时间" v={formatTime(admin.created_at)} />
          </dl>

          <div>
            <h3 className="mb-2 text-sm font-medium text-fog">分配角色</h3>
            <div className="flex gap-2">
              <select
                value={role}
                onChange={(e) => setRole(e.target.value)}
                className="flex-1 rounded-lg border border-line bg-card px-3 py-2 text-sm text-fog outline-none focus:border-brand"
              >
                {ROLE_OPTIONS.map((r) => (
                  <option key={r} value={r}>
                    {r}
                  </option>
                ))}
              </select>
              <button
                type="button"
                disabled={busy}
                onClick={() => void assignRoles()}
                className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white disabled:opacity-60"
              >
                分配
              </button>
            </div>
          </div>

          <div>
            <h3 className="mb-2 text-sm font-medium text-fog">登录记录</h3>
            {logins.loading ? (
              <p className="text-sm text-muted">加载中…</p>
            ) : logins.error ? (
              <p className="text-sm text-[#F87171]">{logins.error}</p>
            ) : logins.rows.length === 0 ? (
              <EmptyState title="暂无登录记录" />
            ) : (
              <ul className="space-y-2">
                {logins.rows.map((l, i) => (
                  <li key={String(l.id ?? i)} className="rounded-lg border border-line bg-card px-3 py-2 text-sm">
                    <p className="text-fog">
                      {l.ip ?? "—"}{" "}
                      <Badge tone={l.success === false ? "red" : "green"}>
                        {l.success === false ? "失败" : "成功"}
                      </Badge>
                    </p>
                    <p className="truncate text-xs text-muted">{l.user_agent ?? ""}</p>
                    <p className="text-xs text-muted">{formatTime(l.created_at)}</p>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}
    </Drawer>
  );
}

function Row({ k, v }: { k: string; v?: string | null }) {
  return (
    <div className="flex justify-between gap-4 border-b border-line/60 pb-2">
      <dt className="text-muted">{k}</dt>
      <dd className="text-right text-fog">{v ?? "—"}</dd>
    </div>
  );
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <label className="block text-sm text-muted">
      {label}
      <span className="mt-1.5 block">{children}</span>
    </label>
  );
}
