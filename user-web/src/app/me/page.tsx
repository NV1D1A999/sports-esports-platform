"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Header } from "../../components/Header";
import { useLanguage } from "../../i18n/provider";
import { locales } from "../../i18n/dict";
import { Icon, ICONS } from "../../components/icons";
import {
  changeMyPassword,
  clearTokens,
  fetchMe,
  fetchMyDevices,
  fetchMyFavorites,
  forgotPassword,
  isLoggedIn,
  loginUser,
  logoutUser,
  registerUser,
  updateMe,
  type DeviceItem,
  type EventItem,
  type UserProfile,
} from "../../lib/api";
import { formatTime } from "../../lib/format";

/** 我的页：注册/登录/退出/改密/找回密码、头像、昵称、语言设置、收藏、登录设备。 */
export default function MePage() {
  const { t, locale, setLocale } = useLanguage();
  const [profile, setProfile] = useState<UserProfile | null>(null);
  const [loggedIn, setLoggedIn] = useState(false);
  const [mode, setMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [nickname, setNickname] = useState("");
  const [avatarUrl, setAvatarUrl] = useState("");
  const [msg, setMsg] = useState<string | null>(null);
  const [devices, setDevices] = useState<DeviceItem[]>([]);
  const [favorites, setFavorites] = useState<EventItem[]>([]);
  const [oldPw, setOldPw] = useState("");
  const [newPw, setNewPw] = useState("");

  const refresh = async () => {
    setLoggedIn(isLoggedIn());
    if (!isLoggedIn()) {
      setProfile(null);
      return;
    }
    const me = await fetchMe();
    setProfile(me.profile);
    if (me.profile) {
      setNickname(me.profile.nickname ?? "");
      setAvatarUrl(me.profile.avatarUrl ?? "");
      setDevices(await fetchMyDevices());
      setFavorites(await fetchMyFavorites());
    }
  };

  useEffect(() => {
    void refresh();
  }, []);

  async function onAuth() {
    setMsg(null);
    const res =
      mode === "login"
        ? await loginUser(email, password)
        : await registerUser(email, password, nickname);
    if (res.ok) {
      setPassword("");
      await refresh();
    } else {
      setMsg(res.message);
    }
  }

  async function onSaveProfile() {
    const res = await updateMe({ nickname, avatarUrl });
    setMsg(res.ok ? t("me.saved") : res.message);
    if (res.ok) await refresh();
  }

  async function onChangePassword() {
    const res = await changeMyPassword(oldPw, newPw);
    setMsg(res.ok ? t("me.saved") : res.message);
    if (res.ok) {
      setOldPw("");
      setNewPw("");
    }
  }

  async function onLogout() {
    await logoutUser();
    clearTokens();
    setProfile(null);
    setLoggedIn(false);
    setDevices([]);
    setFavorites([]);
  }

  const inputCls =
    "w-full rounded-lg border border-line bg-card2 px-3 py-2.5 text-sm text-fog outline-none placeholder:text-muted";

  return (
    <main>
      <Header />
      <h2 className="mb-3 text-lg font-bold text-fog">{t("me.title")}</h2>

      {!loggedIn ? (
        <section className="space-y-3 rounded-card border border-line bg-card p-4">
          <p className="text-sm font-semibold text-fog">
            {mode === "login" ? t("me.login") : t("me.register")}
          </p>
          {mode === "register" ? (
            <p className="text-xs leading-relaxed text-muted">{t("me.registerHint")}</p>
          ) : null}
          <input
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder={t("me.email")}
            className={inputCls}
          />
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder={t("me.password")}
            className={inputCls}
          />
          {mode === "register" ? (
            <input
              value={nickname}
              onChange={(e) => setNickname(e.target.value)}
              placeholder={t("me.nickname")}
              className={inputCls}
            />
          ) : null}
          {msg ? <p className="text-sm text-danger">{msg}</p> : null}
          <button
            type="button"
            onClick={() => void onAuth()}
            className="w-full rounded-lg bg-brand py-2.5 text-sm font-semibold text-white transition-all duration-base hover:opacity-90"
          >
            {mode === "login" ? t("me.login") : t("me.register")}
          </button>
          <button
            type="button"
            onClick={() => {
              setMode(mode === "login" ? "register" : "login");
              setMsg(null);
            }}
            className="w-full text-center text-sm text-oddblue"
          >
            {mode === "login" ? t("me.noAccount") : t("me.hasAccount")}
          </button>
          <button
            type="button"
            onClick={async () => {
              const res = await forgotPassword(email);
              setMsg(res.message ?? t("me.forgotHint"));
            }}
            className="w-full text-center text-xs text-muted"
          >
            {t("me.forgot")}
          </button>
          <p className="text-center text-xs text-muted">{t("me.forgotHint")}</p>
        </section>
      ) : (
        <>
          <section className="flex items-center gap-3 rounded-card border border-line bg-card p-4">
            <span className="flex h-14 w-14 items-center justify-center rounded-full bg-card2 text-xl font-bold text-oddblue">
              {(profile?.nickname ?? profile?.email ?? "?").trim().charAt(0) || "?"}
            </span>
            <div>
              <p className="text-base font-semibold text-fog">
                {profile?.nickname ?? profile?.email ?? "—"}
              </p>
              <p className="mt-0.5 text-xs leading-relaxed text-muted">
                {profile?.email ?? ""}
                {profile?.createdAt
                  ? ` · ${t("me.registeredAt")} ${formatTime(profile.createdAt, locale)}`
                  : ""}
              </p>
            </div>
          </section>

          <section className="mt-3 space-y-3 rounded-card border border-line bg-card p-4">
            <div>
              <label className="mb-1 block text-xs text-muted">{t("me.nickname")}</label>
              <input
                value={nickname}
                onChange={(e) => setNickname(e.target.value)}
                className={inputCls}
              />
            </div>
            <div>
              <label className="mb-1 block text-xs text-muted">{t("me.avatar")}</label>
              <input
                value={avatarUrl}
                onChange={(e) => setAvatarUrl(e.target.value)}
                placeholder="https://…"
                className={inputCls}
              />
              <p className="mt-1 text-[11px] text-muted">{t("me.avatarHint")}</p>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-sm text-fog">{t("me.language")}</span>
              <div className="flex rounded-lg border border-line bg-card2 p-0.5">
                {locales.map((l) => (
                  <button
                    key={l.code}
                    type="button"
                    onClick={() => setLocale(l.code)}
                    aria-pressed={locale === l.code}
                    className={`rounded-md px-2.5 py-1 text-xs transition-all duration-base ${
                      locale === l.code ? "bg-brand font-semibold text-white" : "text-muted"
                    }`}
                  >
                    {l.label}
                  </button>
                ))}
              </div>
            </div>
            <button
              type="button"
              onClick={() => void onSaveProfile()}
              className="w-full rounded-lg bg-brand py-2.5 text-sm font-semibold text-white"
            >
              {t("me.save")}
            </button>
            {msg ? <p className="text-sm text-oddblue">{msg}</p> : null}
          </section>

          <section className="mt-3 rounded-card border border-line bg-card p-4">
            <p className="mb-2 text-sm font-semibold text-fog">{t("me.changePassword")}</p>
            <div className="space-y-2">
              <input
                type="password"
                value={oldPw}
                onChange={(e) => setOldPw(e.target.value)}
                placeholder={t("me.oldPassword")}
                className={inputCls}
              />
              <input
                type="password"
                value={newPw}
                onChange={(e) => setNewPw(e.target.value)}
                placeholder={t("me.newPassword")}
                className={inputCls}
              />
              <button
                type="button"
                onClick={() => void onChangePassword()}
                className="w-full rounded-lg border border-line bg-card2 py-2.5 text-sm font-semibold text-fog"
              >
                {t("me.changePassword")}
              </button>
            </div>
          </section>

          <section className="mt-3 rounded-card border border-line bg-card p-4">
            <p className="mb-2 text-sm font-semibold text-fog">
              {t("me.favorites")}（{favorites.length}）
            </p>
            {favorites.length === 0 ? (
              <p className="text-sm text-muted">{t("me.favoritesEmpty")}</p>
            ) : (
              <div className="space-y-2">
                {favorites.map((f) => (
                  <Link
                    key={f.id}
                    href={`/events/${f.id}`}
                    className="block text-sm text-oddblue"
                  >
                    {f.homeTeam.name ?? "—"} vs {f.awayTeam.name ?? "—"}
                    <span className="text-muted">
                      {" "}
                      · {f.startsAt ? formatTime(f.startsAt, locale) : ""}
                    </span>
                  </Link>
                ))}
              </div>
            )}
          </section>

          <section className="mt-3 rounded-card border border-line bg-card p-4">
            <p className="mb-2 text-sm font-semibold text-fog">
              {t("me.devices")}（{devices.length}）
            </p>
            {devices.length === 0 ? (
              <p className="text-sm text-muted">—</p>
            ) : (
              <div className="space-y-2">
                {devices.map((d) => (
                  <div key={d.id} className="flex justify-between text-sm">
                    <span className="text-fog">{d.device ?? "—"}</span>
                    <span className="text-xs text-muted">
                      {d.revoked ? "已撤销" : ""}
                      {d.lastSeenAt ? ` · ${formatTime(d.lastSeenAt, locale)}` : ""}
                      {d.ip ? ` · ${d.ip}` : ""}
                    </span>
                  </div>
                ))}
              </div>
            )}
          </section>

          <button
            type="button"
            onClick={() => void onLogout()}
            className="mt-4 flex w-full items-center justify-center gap-2 rounded-lg border border-danger/40 bg-danger/10 py-3 text-sm font-semibold text-danger transition-all duration-base hover:bg-danger/20"
          >
            <Icon d={ICONS.logout} className="h-4 w-4" />
            {t("me.logout")}
          </button>
        </>
      )}
    </main>
  );
}
