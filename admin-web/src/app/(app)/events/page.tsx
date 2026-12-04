"use client";

import { useState } from "react";
import { api } from "../../../lib/api";
import { useList, formatTime } from "../../../lib/useApi";
import { DataTable } from "../../../components/DataTable";
import { Badge } from "../../../components/Badge";
import { ErrorState, LoadingState } from "../../../components/EmptyState";
import { Modal } from "../../../components/Modal";

interface EventRow {
  id: string;
  title?: string;
  name?: string;
  type?: string;
  category?: string;
  league_id?: string;
  league_name?: string;
  home_team?: string;
  away_team?: string;
  start_time?: string;
  status?: string;
  visible_on_home?: boolean;
  featured?: boolean;
}

interface LeagueRow {
  id: string;
  name?: string;
  sport?: string;
  type?: string;
}

interface TeamRow {
  id: string;
  name?: string;
  league_id?: string;
}

type Tab = "sports" | "esports";

export default function EventsPage() {
  const [tab, setTab] = useState<Tab>("sports");
  const [manage, setManage] = useState<"leagues" | "teams" | null>(null);
  const [msg, setMsg] = useState<string | null>(null);

  const path = `/api/admin/v1/events?type=${tab}`;
  const { rows, loading, error, reload } = useList<EventRow>(path, [tab]);

  async function toggleVisibility(ev: EventRow) {
    setMsg(null);
    try {
      await api.post(
        `/api/admin/v1/events/${encodeURIComponent(ev.id)}/visibility`,
        { visible_on_home: !(ev.visible_on_home ?? ev.featured) },
      );
      setMsg("首页展示状态已更新");
      await reload();
    } catch (e) {
      setMsg(e instanceof Error ? e.message : "操作失败");
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex rounded-lg border border-line bg-card p-1">
          {(
            [
              ["sports", "体育"],
              ["esports", "电竞"],
            ] as [Tab, string][]
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setTab(key)}
              className={`rounded-md px-4 py-2 text-sm ${
                tab === key ? "bg-brand font-medium text-white" : "text-muted hover:text-fog"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <div className="ml-auto flex gap-2">
          <button
            type="button"
            onClick={() => setManage("leagues")}
            className="rounded-lg border border-line bg-card px-4 py-2 text-sm text-fog hover:border-brand"
          >
            联赛管理
          </button>
          <button
            type="button"
            onClick={() => setManage("teams")}
            className="rounded-lg border border-line bg-card px-4 py-2 text-sm text-fog hover:border-brand"
          >
            球队管理
          </button>
          <CreateEventButton onDone={() => void reload()} onMsg={setMsg} />
        </div>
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
        <DataTable<EventRow>
          rows={rows}
          emptyTitle="暂无数据"
          emptyDescription="当前分类下暂无赛事。"
          columns={[
            { key: "title", header: "赛事", render: (r) => r.title ?? r.name ?? "—" },
            {
              key: "teams",
              header: "对阵",
              render: (r) =>
                r.home_team || r.away_team
                  ? `${r.home_team ?? "—"} vs ${r.away_team ?? "—"}`
                  : "—",
            },
            { key: "league", header: "联赛", render: (r) => r.league_name ?? r.league_id ?? "—" },
            { key: "time", header: "开始时间", render: (r) => formatTime(r.start_time) },
            {
              key: "status",
              header: "状态",
              render: (r) => <Badge tone={statusTone(r.status)}>{r.status ?? "—"}</Badge>,
            },
            {
              key: "home",
              header: "首页展示",
              render: (r) => (
                <button
                  type="button"
                  onClick={() => void toggleVisibility(r)}
                  className="rounded-md border border-line bg-card2 px-2 py-1 text-xs text-fog hover:border-brand"
                >
                  {r.visible_on_home ?? r.featured ? "展示中 · 点击关闭" : "未展示 · 点击开启"}
                </button>
              ),
            },
          ]}
        />
      )}

      <ManageModal kind={manage} onClose={() => setManage(null)} onMsg={setMsg} />
    </div>
  );
}

function statusTone(status?: string): "green" | "amber" | "blue" | "muted" | "red" {
  switch ((status ?? "").toLowerCase()) {
    case "live":
    case "ongoing":
    case "进行中":
      return "green";
    case "upcoming":
    case "scheduled":
    case "未开始":
      return "blue";
    case "finished":
    case "ended":
    case "已结束":
      return "muted";
    case "cancelled":
    case "canceled":
    case "已取消":
      return "red";
    default:
      return "amber";
  }
}

function CreateEventButton({
  onDone,
  onMsg,
}: {
  onDone: () => void;
  onMsg: (m: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [type, setType] = useState("sports");
  const [startTime, setStartTime] = useState("");
  const [busy, setBusy] = useState(false);

  async function submit() {
    if (!title.trim()) {
      onMsg("请填写赛事名称");
      return;
    }
    setBusy(true);
    try {
      await api.post("/api/admin/v1/events", {
        title: title.trim(),
        type,
        start_time: startTime || undefined,
      });
      onMsg("赛事已创建");
      setOpen(false);
      setTitle("");
      setStartTime("");
      onDone();
    } catch (e) {
      onMsg(e instanceof Error ? e.message : "创建失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white hover:bg-brand2"
      >
        新建赛事
      </button>
      <Modal
        open={open}
        title="新建赛事"
        onClose={() => setOpen(false)}
        footer={
          <>
            <button
              type="button"
              onClick={() => setOpen(false)}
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
          <Field label="赛事名称">
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
            />
          </Field>
          <Field label="类型">
            <select
              value={type}
              onChange={(e) => setType(e.target.value)}
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
            >
              <option value="sports">体育</option>
              <option value="esports">电竞</option>
            </select>
          </Field>
          <Field label="开始时间">
            <input
              type="datetime-local"
              value={startTime}
              onChange={(e) => setStartTime(e.target.value)}
              className="w-full rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none focus:border-brand"
            />
          </Field>
        </div>
      </Modal>
    </>
  );
}

function ManageModal({
  kind,
  onClose,
  onMsg,
}: {
  kind: "leagues" | "teams" | null;
  onClose: () => void;
  onMsg: (m: string) => void;
}) {
  const leagues = useList<LeagueRow>(kind === "leagues" ? "/api/admin/v1/leagues" : null, [kind]);
  const teams = useList<TeamRow>(kind === "teams" ? "/api/admin/v1/teams" : null, [kind]);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);

  async function create() {
    if (!name.trim()) return;
    setBusy(true);
    try {
      if (kind === "leagues") {
        await api.post("/api/admin/v1/leagues", { name: name.trim() });
        await leagues.reload();
      } else {
        await api.post("/api/admin/v1/teams", { name: name.trim() });
        await teams.reload();
      }
      setName("");
      onMsg(kind === "leagues" ? "联赛已创建" : "球队已创建");
    } catch (e) {
      onMsg(e instanceof Error ? e.message : "创建失败");
    } finally {
      setBusy(false);
    }
  }

  const list = kind === "leagues" ? leagues : teams;
  const items: { id: string; name?: string }[] =
    kind === "leagues" ? leagues.rows : teams.rows;

  return (
    <Modal
      open={kind !== null}
      title={kind === "leagues" ? "联赛管理" : "球队管理"}
      onClose={onClose}
    >
      <div className="space-y-4">
        <div className="flex gap-2">
          <input
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={kind === "leagues" ? "联赛名称" : "球队名称"}
            className="flex-1 rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog outline-none placeholder:text-muted/60 focus:border-brand"
          />
          <button
            type="button"
            onClick={() => void create()}
            disabled={busy}
            className="rounded-lg bg-brand px-4 py-2 text-sm font-medium text-white disabled:opacity-60"
          >
            添加
          </button>
        </div>
        {list.loading ? (
          <p className="text-sm text-muted">加载中…</p>
        ) : list.error ? (
          <p className="text-sm text-[#F87171]">{list.error}</p>
        ) : items.length === 0 ? (
          <p className="text-sm text-muted">暂无数据</p>
        ) : (
          <ul className="space-y-2">
            {items.map((it) => (
              <li
                key={it.id}
                className="rounded-lg border border-line bg-page px-3 py-2 text-sm text-fog"
              >
                {it.name ?? it.id}
              </li>
            ))}
          </ul>
        )}
      </div>
    </Modal>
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
