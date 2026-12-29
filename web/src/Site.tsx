import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { api, type AuditEntry, type ConnKind, type Me, type SiteCard, type SiteUser, type Staff } from "./api";
import { AuditTable } from "./Audit";
import History, { ref } from "./History";
import { stateLabel } from "./Transfers";
import { roleLabel } from "./Users";
import { kindLabel } from "./Connections";
import { formatBytes } from "./Usage";
import { locale, t, type Key } from "./i18n";

// The site's own panel, for the owner and the people the owner appoints:
// every user, and who moved how much. The server checks each right again.

const rankLabel: Record<Staff, Key> = { operator: "Operator", admin: "Admin", owner: "Owner" };
const day = (s: string) => new Date(s).toLocaleDateString(locale(), { day: "numeric", month: "short", year: "numeric" });

type Act = (fn: () => Promise<unknown>, done: string) => Promise<void>;

function UserLine({ u, me, act, onTransfers }: { u: SiteUser; me: Me; act: Act; onTransfers: (email: string) => void }) {
  const [open, setOpen] = useState(false);
  const [signIns, setSignIns] = useState<AuditEntry[] | null>(null);
  const [card, setCard] = useState<SiteCard | null>(null);
  const toggle = () => {
    setOpen(!open);
    if (!open) api.siteCard(u.id).then(setCard, () => setCard(null));
  };
  const owner = me.staff === "owner";
  const mine = u.staff !== "owner" && (owner || !u.staff); // may be changed by this member of the team
  const remove = () => window.confirm(t("Delete {email}? If they are the last user of their account, its syncs and cloud connections are deleted too. Files in their clouds are not touched. This can't be undone.", { email: u.email }))
    && act(() => api.siteDelete(u.id), t("User deleted"));
  return (
    <li className={u.blocked || u.disabled ? "off" : ""}>
      <div className="log-main">
        <strong>{u.email}</strong>
        <span className="muted">{u.kind === "company" ? `${u.account}, ${roleLabel(u.role)}` : t("Personal account")}</span>
      </div>
      <span className="log-tags">
        {u.staff && <span className="badge staff">{t("Team: {role}", { role: t(rankLabel[u.staff]) })}</span>}
        {u.blocked && <span className="badge error">{t("blocked")}</span>}
        {u.disabled && <span className="badge">{t("disabled by their admin")}</span>}
      </span>
      <span className="log-size">{t("{n} transfers", { n: u.transfers.toLocaleString(locale()) })}<small>{formatBytes(u.bytes)}</small></span>
      <button type="button" className="secondary" aria-expanded={open} onClick={toggle}>{open ? t("Close") : t("Manage")}</button>
      {open && (
        <div className="log-open">
          <p className="muted">{t("Joined {date}", { date: day(u.created_at) })} · {u.last_seen ? t("last signed in {date}", { date: day(u.last_seen) }) : t("has not signed in yet")} · {u.mfa_enrolled ? t("two-step verification on") : t("two-step verification off")}</p>
          {card && (
            <>
              <p>{u.kind === "company" ? t("Clouds of the company") : t("Connected clouds")}: {card.clouds?.length ? card.clouds.map((c) => `${c.name} (${kindLabel[c.kind as ConnKind] ? t(kindLabel[c.kind as ConnKind]) : c.kind})`).join(", ") : t("none")}</p>
              <p>{t("Copied this month: {month} · in all: {total}", { month: formatBytes(card.month_bytes), total: formatBytes(card.total_bytes) })}</p>
              {card.transfers.length > 0 && (
                <ul className="muted small">{card.transfers.map((x) => (
                  <li key={x.id}>{new Date(x.started).toLocaleString(locale(), { dateStyle: "short", timeStyle: "short" })} · {t("Operation {ref}", { ref: ref(x) })} · {x.request.source_connection} → {x.request.destination_connection} · {t("{n} files", { n: x.files_done.toLocaleString(locale()) })} · {formatBytes(x.bytes_done)} · {t(stateLabel[x.state])}{x.shared_until && x.request.items.length > 0 && " · " + x.request.items.map((i) => i.path.split("/").pop()).join(", ")}</li>
                ))}</ul>
              )}
            </>
          )}
          <div className="log-acts">
            <button type="button" className="secondary" onClick={() => onTransfers(u.email)}>{t("See their transfers")}</button>
            <button type="button" className="secondary" onClick={() => (signIns ? setSignIns(null) : api.siteSignIns(u.id).then((r) => setSignIns(r.entries), () => setSignIns([])))}>{t("Sign-ins")}</button>
            {mine && <button type="button" className="secondary" onClick={() => (u.blocked || window.confirm(t("Block {email}? They are signed out at once, their running transfers stop, and they can't sign in until you unblock them.", { email: u.email }))) && act(() => api.siteBlock(u.id, !u.blocked), u.blocked ? t("{email} can sign in again", { email: u.email }) : t("{email} is blocked", { email: u.email }))}>{u.blocked ? t("Unblock") : t("Block")}</button>}
            {mine && me.staff !== "operator" && u.mfa_enrolled && <button type="button" className="secondary" onClick={() => window.confirm(t("Reset MFA for {email}? They will set it up again at next sign-in.", { email: u.email })) && act(() => api.siteResetMFA(u.id), t("MFA reset"))}>{t("Reset MFA")}</button>}
            {mine && me.staff !== "operator" && <button type="button" className="secondary" onClick={() => { const email = window.prompt(t("New email for {email}. Change it only when they asked you to; they are signed out.", { email: u.email }))?.trim().toLowerCase(); if (email && email !== u.email) act(() => api.siteEmail(u.id, email), t("Email changed")); }}>{t("Change email")}</button>}
            {mine && me.staff !== "operator" && <button type="button" className="secondary" onClick={() => window.confirm(t("Send {email} a link to choose a new password?", { email: u.email })) && act(() => api.siteSendReset(u.id), t("Link sent"))}>{t("Send password link")}</button>}
            {mine && me.staff !== "operator" && <button type="button" className="danger" onClick={remove}>{t("Delete")}</button>}
            {!mine && u.email !== me.email && <span className="muted">{t("Only the owner can change members of the team.")}</span>}
          </div>
          {signIns && (signIns.length === 0
            ? <p className="muted">{t("No sign-ins on record.")}</p>
            : <ul className="muted">{signIns.map((e) => <li key={e.id}>{new Date(e.at).toLocaleString(locale())} · {e.action === "login.fail" ? t("Failed try") : t("Signed in")} · {e.ip}</li>)}</ul>)}
        </div>
      )}
    </li>
  );
}

function SiteUsers({ me, onTransfers, onError }: { me: Me; onTransfers: (email: string) => void; onError: (e: unknown) => void }) {
  const [page, setPage] = useState<{ users: SiteUser[]; more: boolean; total: number } | null>(null);
  const [typed, setTyped] = useState("");
  const [q, setQ] = useState("");
  const [notice, setNotice] = useState("");
  const latest = useRef(0);
  const load = useCallback(() => {
    const n = ++latest.current;
    api.siteUsers({ q }).then((r) => { if (n === latest.current) setPage(r); }, onError);
  }, [q, onError]);
  useEffect(load, [load]);
  const more = () => {
    const n = latest.current;
    api.siteUsers({ q, before: page!.users[page!.users.length - 1].id }).then((r) => { if (n === latest.current) setPage((p) => ({ ...r, users: [...p!.users, ...r.users] })); }, onError);
  };
  const act: Act = async (fn, done) => { try { await fn(); setNotice(done); load(); } catch (e) { onError(e); } };
  return (
    <>
      {notice && <p className="notice" role="status" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>{page ? t("All users ({n})", { n: page.total.toLocaleString(locale()) }) : t("All users")}</h2>
        <p className="muted">{t("The numbers are transfers of the last 30 days.")}</p>
        <form className="log-search" role="search" onSubmit={(e) => { e.preventDefault(); setQ(typed.trim()); }}>
          <input type="search" value={typed} onChange={(e) => { setTyped(e.target.value); if (!e.target.value) setQ(""); }} placeholder={t("Email or company")} aria-label={t("Email or company")} />
          <button type="submit">{t("Search")}</button>
        </form>
        {!page ? <p className="muted">{t("Loading…")}</p> : page.users.length === 0 ? <p className="muted">{t("Nothing found for {q}.", { q })}</p>
          : <ul className="log users">{page.users.map((u) => <UserLine key={u.id} u={u} me={me} act={act} onTransfers={onTransfers} />)}</ul>}
        {page?.more && <button type="button" className="secondary log-older" onClick={more}>{t("Show more")}</button>}
      </section>
    </>
  );
}

// Team: who may use this panel (the owner decides) and what they did.
function Team({ me, onError }: { me: Me; onError: (e: unknown) => void }) {
  const [team, setTeam] = useState<SiteUser[] | null>(null);
  const [log, setLog] = useState<AuditEntry[] | null>(null);
  const [form, setForm] = useState({ email: "", password: "", role: "operator" as "operator" | "admin" });
  const [notice, setNotice] = useState("");
  const load = useCallback(() => {
    api.siteUsers({ team: true }).then((r) => setTeam(r.users), onError);
    api.siteLog().then((r) => setLog(r.entries), onError);
  }, [onError]);
  useEffect(load, [load]);
  const act: Act = async (fn, done) => { try { await fn(); setNotice(done); load(); } catch (e) { onError(e); } };
  const add = async (e: FormEvent) => {
    e.preventDefault();
    const email = form.email.trim().toLowerCase();
    try {
      await api.siteAdd(email, form.password, form.role);
      setForm({ email: "", password: "", role: "operator" });
      setNotice(t("{email} is on the team. Give them the password; they set up two-step verification and can then open this panel.", { email }));
      load();
    } catch (err) {
      onError(err);
    }
  };
  const roles = (extra?: ReactNode) => <><option value="operator">{t("Operator")}</option><option value="admin">{t("Admin")}</option>{extra}</>;
  return (
    <>
      {notice && <p className="notice" role="status" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>{t("Who can use this panel")}</h2>
        <p className="muted">{t("Operators see all users and transfers and can block a user. Admins can also delete users and reset their two-step verification. Only you decide who is on the team.")}</p>
        {!team ? <p className="muted">{t("Loading…")}</p> : (
          <ul className="log users">
            {team.map((u) => (
              <li key={u.id}>
                <div className="log-main"><strong>{u.email}{u.email === me.email && <span className="tag">{t("you")}</span>}</strong><span className="muted">{u.mfa_enrolled ? t("two-step verification on") : t("has not set up two-step verification yet")}</span></div>
                {u.staff === "owner" ? <span className="badge staff">{t("Owner")}</span> : (
                  <select value={u.staff} aria-label={t("Role of {email}", { email: u.email })} onChange={(e) => {
                    const role = e.target.value as "" | "operator" | "admin";
                    if (role || window.confirm(t("Take {email} off the team? Their own account stays.", { email: u.email }))) act(() => api.siteTeam(u.id, role), role ? t("Role updated") : t("{email} is no longer on the team", { email: u.email }));
                  }}>{roles(<option value="">{t("Take off the team")}</option>)}</select>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
      <form className="card add" onSubmit={add}>
        <h2>{t("Add someone to the team")}</h2>
        <div className="grid">
          <label>{t("Email")}<input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required /></label>
          <label>{t("Temporary password (at least 12 characters)")}<input type="password" autoComplete="new-password" minLength={12} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required /></label>
          <label>{t("Role")}<select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value as "operator" | "admin" })}>{roles()}</select></label>
        </div>
        <p className="hint">{t("They get a new account with this email. They see every user's email, clouds and transfers, so add only people who need it.")}</p>
        <button type="submit">{t("Add")}</button>
      </form>
      <section className="card">
        <h2>{t("What the team did")}</h2>
        <AuditTable entries={log} />
      </section>
    </>
  );
}

export type SiteTab = "site-users" | "site-transfers" | "site-team";

export default function Site({ tab, me, user, onUser, onError }: { tab: SiteTab; me: Me; user: string; onUser: (email: string) => void; onError: (e: unknown) => void }) {
  if (tab === "site-transfers") return <History site={{ user, onUser }} onError={onError} />;
  if (tab === "site-team") return <Team me={me} onError={onError} />;
  return <SiteUsers me={me} onTransfers={onUser} onError={onError} />;
}
