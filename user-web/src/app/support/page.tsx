"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { Header } from "../../components/Header";
import { EmptyState } from "../../components/EmptyState";
import { useLanguage } from "../../i18n/provider";
import {
  createTicket,
  fetchMyTicket,
  fetchMyTickets,
  getUserToken,
  replyTicket,
  ticketStatusLabel,
  type SupportTicket,
} from "../../lib/api";

/**
 * 客服页：工单真实创建 + 我的工单（含管理员回复与状态）。
 * 鉴权规则：创建工单必须登录（用户 JWT）；未登录提交会被后端拒绝
 * （401），没有游客创建流程。用户只能看到自己的工单。
 */
export default function SupportPage() {
  const { t } = useLanguage();
  const [loggedIn, setLoggedIn] = useState(false);
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  const [contact, setContact] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [tickets, setTickets] = useState<SupportTicket[]>([]);
  const [listError, setListError] = useState(false);
  const [selected, setSelected] = useState<SupportTicket | null>(null);
  const [replyText, setReplyText] = useState("");
  const [replyMsg, setReplyMsg] = useState<string | null>(null);
  const [replyBusy, setReplyBusy] = useState(false);

  const loadTickets = useCallback(async () => {
    if (!getUserToken()) return;
    const { tickets: list, status } = await fetchMyTickets();
    if (status === "connected") {
      setTickets(list);
      setListError(false);
    } else {
      setListError(true);
    }
  }, []);

  useEffect(() => {
    setLoggedIn(getUserToken() !== null);
    void loadTickets();
  }, [loadTickets]);

  async function submit() {
    if (!title.trim() || !text.trim()) return;
    setBusy(true);
    setMsg(null);
    const res = await createTicket(title.trim(), text.trim(), contact.trim());
    setBusy(false);
    if (res.ok) {
      setMsg(t("support.submitted"));
      setTitle("");
      setText("");
      setContact("");
      await loadTickets();
    } else {
      setMsg(res.message ?? t("support.loadError"));
    }
  }

  async function openDetail(id: string) {
    const { ticket } = await fetchMyTicket(id);
    if (ticket) {
      setSelected(ticket);
      setReplyText("");
      setReplyMsg(null);
    }
  }

  async function submitReply() {
    if (!selected || !replyText.trim()) return;
    setReplyBusy(true);
    setReplyMsg(null);
    const res = await replyTicket(selected.id, replyText.trim());
    setReplyBusy(false);
    if (res.ok) {
      setReplyMsg(t("support.replySubmitted"));
      setReplyText("");
      await openDetail(selected.id);
      await loadTickets();
    } else {
      setReplyMsg(res.message ?? t("support.loadError"));
    }
  }

  return (
    <main>
      <Header />
      <h2 className="mb-3 text-lg font-bold text-fog">{t("support.title")}</h2>

      <section className="rounded-card border border-line bg-card p-4">
        <label htmlFor="ticket-title" className="text-sm font-medium text-fog">
          {t("support.titleLabel")}
        </label>
        <input
          id="ticket-title"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          maxLength={100}
          className="mt-2 w-full rounded-lg border border-line bg-card2 px-3 py-2 text-sm text-fog outline-none placeholder:text-muted focus:border-brand"
          placeholder={t("support.titlePlaceholder")}
        />
        <label htmlFor="feedback" className="mt-3 block text-sm font-medium text-fog">
          {t("support.contentLabel")}
        </label>
        <p className="mt-1 text-xs leading-relaxed text-muted">{t("support.hint")}</p>
        <textarea
          id="feedback"
          value={text}
          onChange={(e) => setText(e.target.value)}
          rows={4}
          maxLength={2000}
          className="mt-3 w-full rounded-lg border border-line bg-card2 px-3 py-2 text-sm text-fog outline-none placeholder:text-muted focus:border-brand"
          placeholder={t("support.hint")}
        />
        <label htmlFor="ticket-contact" className="mt-3 block text-sm font-medium text-fog">
          {t("support.contactLabel")}
        </label>
        <input
          id="ticket-contact"
          value={contact}
          onChange={(e) => setContact(e.target.value)}
          maxLength={100}
          className="mt-2 w-full rounded-lg border border-line bg-card2 px-3 py-2 text-sm text-fog outline-none placeholder:text-muted focus:border-brand"
          placeholder={t("support.contactPlaceholder")}
        />
        {!loggedIn ? (
          <p className="mt-3 rounded-lg bg-violet2/10 px-3 py-2 text-xs leading-relaxed text-muted">
            {t("support.needLogin")}{" "}
            <Link href="/me" className="font-medium text-brand underline">
              {t("support.goLogin")}
            </Link>
          </p>
        ) : null}
        <button
          type="button"
          disabled={busy || !loggedIn || title.trim() === "" || text.trim() === ""}
          onClick={() => void submit()}
          className="mt-3 w-full rounded-lg bg-brand py-2.5 text-sm font-semibold text-white transition-all duration-base hover:bg-brand2 disabled:opacity-40"
        >
          {t("support.submit")}
        </button>
        {msg ? (
          <p className="mt-3 rounded-lg bg-violet2/10 px-3 py-2 text-xs leading-relaxed text-muted">
            {msg}
          </p>
        ) : null}
      </section>

      <div className="mb-2 mt-5 flex items-center justify-between">
        <h3 className="text-base font-semibold text-fog">{t("support.myTickets")}</h3>
        <button
          type="button"
          onClick={() => void loadTickets()}
          className="rounded-lg border border-line px-3 py-1 text-xs text-muted hover:text-fog"
        >
          {t("support.refresh")}
        </button>
      </div>
      {!loggedIn ? (
        <EmptyState title={t("support.needLogin")} />
      ) : listError ? (
        <EmptyState title={t("support.loadError")} />
      ) : tickets.length === 0 ? (
        <EmptyState title={t("support.empty")} />
      ) : (
        <ul className="space-y-3">
          {tickets.map((tk) => (
            <li key={tk.id}>
              <button
                type="button"
                onClick={() => void openDetail(tk.id)}
                className="w-full rounded-card border border-line bg-card p-4 text-left"
              >
                <span className="flex items-center justify-between gap-2">
                  <span className="text-sm font-semibold text-fog">{tk.title ?? "—"}</span>
                  <span className="shrink-0 rounded-full bg-brand/15 px-2 py-0.5 text-xs text-oddblue">
                    {tk.statusLabel ?? ticketStatusLabel(tk.status)}
                  </span>
                </span>
                <span className="mt-1 block text-xs text-muted">
                  {t("support.createdAt")}：{tk.createdAt ?? "—"}
                  {tk.replyCount ? ` · ${t("support.replies")} ${tk.replyCount}` : ""}
                </span>
                <span className="mt-2 block whitespace-pre-wrap text-sm leading-relaxed text-fog">
                  {tk.content ?? "—"}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}

      {selected ? (
        <section className="mt-5 rounded-card border border-line bg-card p-4">
          <h3 className="text-base font-semibold text-fog">{t("support.detail")}</h3>
          <p className="mt-2 text-sm font-medium text-fog">{selected.title ?? "—"}</p>
          <p className="mt-1 text-xs text-muted">
            {ticketStatusLabel(selected.status)} · {t("support.createdAt")}：
            {selected.createdAt ?? "—"}
            {selected.contact ? ` · ${selected.contact}` : ""}
          </p>
          <p className="mt-3 whitespace-pre-wrap rounded-lg border border-line bg-card2 px-3 py-2 text-sm text-fog">
            {selected.content ?? "—"}
          </p>
          <h4 className="mb-2 mt-4 text-sm font-medium text-fog">{t("support.replies")}</h4>
          {selected.replies.length === 0 ? (
            <p className="text-xs text-muted">{t("support.noReplies")}</p>
          ) : (
            <ul className="space-y-2">
              {selected.replies.map((rp) => (
                <li
                  key={rp.id}
                  className="rounded-lg border border-line bg-card2 px-3 py-2"
                >
                  <p className="whitespace-pre-wrap text-sm leading-relaxed text-fog">
                    {rp.content ?? "—"}
                  </p>
                  <p className="mt-1 text-xs text-muted">
                    {rp.authorKind === "admin" ? t("support.replies") : rp.authorKind} ·{" "}
                    {rp.createdAt ?? "—"}
                  </p>
                </li>
              ))}
            </ul>
          )}
          {selected.status === "closed" ? (
            <p className="mt-4 rounded-lg bg-violet2/10 px-3 py-2 text-xs leading-relaxed text-muted">
              {t("support.replyClosed")}
            </p>
          ) : (
            <>
              <label
                htmlFor="ticket-reply"
                className="mt-4 block text-sm font-medium text-fog"
              >
                {t("support.replyLabel")}
              </label>
              <textarea
                id="ticket-reply"
                value={replyText}
                onChange={(e) => setReplyText(e.target.value)}
                rows={3}
                maxLength={2000}
                className="mt-2 w-full rounded-lg border border-line bg-card2 px-3 py-2 text-sm text-fog outline-none placeholder:text-muted focus:border-brand"
                placeholder={t("support.replyPlaceholder")}
              />
              <button
                type="button"
                disabled={replyBusy || replyText.trim() === ""}
                onClick={() => void submitReply()}
                className="mt-2 rounded-lg bg-brand px-4 py-2 text-sm font-semibold text-white transition-all duration-base hover:bg-brand2 disabled:opacity-40"
              >
                {t("support.replySubmit")}
              </button>
              {replyMsg ? (
                <p className="mt-2 rounded-lg bg-violet2/10 px-3 py-2 text-xs leading-relaxed text-muted">
                  {replyMsg}
                </p>
              ) : null}
            </>
          )}
          <button
            type="button"
            onClick={() => setSelected(null)}
            className="mt-4 rounded-lg border border-line px-3 py-1.5 text-xs text-muted hover:text-fog"
          >
            {t("common.back")}
          </button>
        </section>
      ) : null}
    </main>
  );
}
