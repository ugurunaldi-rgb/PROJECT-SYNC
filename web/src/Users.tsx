import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, browsable, type Access, type Connection, type Role, type User } from "./api";
import { connLabel } from "./Connections";
import { t, type Key } from "./i18n";

const ROLES: { value: Role; label: Key }[] = [
  { value: "admin", label: "Admin" },
  { value: "operator", label: "Operator" },
  { value: "viewer", label: "Viewer" },
];
export const roleLabel = (r: Role) => { const x = ROLES.find((x) => x.value === r); return x ? t(x.label) : r; };

// AccessEditor sets which connections (and which folder inside each) a user
// may browse ("read") or also copy into ("write"). Admins reach everything.
function AccessEditor({ user, conns, onSaved, onError }: { user: User; conns: Connection[]; onSaved: () => void; onError: (e: unknown) => void }) {
  const [rows, setRows] = useState<Record<string, Access> | null>(null);
  useEffect(() => {
    api.userAccess(user.id).then((r) => setRows(Object.fromEntries(r.access.map((a) => [a.connection, a]))), onError);
  }, [user.id, onError]);
  if (!rows) return <p className="muted">{t("Loading…")}</p>;
  const set = (name: string, a: Access | null) => {
    const next = { ...rows };
    if (a) next[name] = a; else delete next[name];
    setRows(next);
  };
  const save = () => api.setUserAccess(user.id, Object.values(rows)).then(onSaved, onError);
  return (
    <div className="access">
      <p className="hint">{t("Which clouds can {email} see, and which can they send files to? If you enter a folder, they only see what is inside it.", { email: user.email })}</p>
      <table>
        <thead><tr><th>{t("Connection")}</th><th>{t("Permission")}</th><th>{t("Only this folder (empty = all)")}</th></tr></thead>
        <tbody>
          {conns.map((c) => {
            const a = rows[c.name];
            return (
              <tr key={c.name}>
                <td>{c.name}<div className="muted small">{connLabel(c)}</div></td>
                <td>
                  <select value={a?.level ?? ""} onChange={(e) => set(c.name, e.target.value ? { connection: c.name, level: e.target.value as Access["level"], root: a?.root ?? "" } : null)}>
                    <option value="">{t("No access")}</option>
                    <option value="read">{t("Can view and copy")}</option>
                    <option value="write">{t("Can view and send files")}</option>
                  </select>
                </td>
                <td>
                  <input value={a?.root ?? ""} disabled={!a} placeholder={c.kind === "s3_keys" || c.kind === "s3_role" || c.kind === "gcs_service_account" || c.kind === "azblob_connstr" ? t("bucket/folder") : t("Folder/Subfolder")}
                    onChange={(e) => a && set(c.name, { ...a, root: e.target.value })} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="form-actions"><button onClick={save}>{t("Save permissions")}</button></div>
    </div>
  );
}

export default function Users({ myEmail, onError }: { myEmail: string; onError: (e: unknown) => void }) {
  const [users, setUsers] = useState<User[]>([]);
  const [form, setForm] = useState({ email: "", password: "", role: "viewer" as Role });
  const [notice, setNotice] = useState("");
  const [conns, setConns] = useState<Connection[]>([]);
  const [editing, setEditing] = useState<number | null>(null);
  const load = useCallback(() => api.users().then(setUsers, onError), [onError]);
  useEffect(() => { load(); }, [load]);
  useLive(["users"], load);
  useEffect(() => { api.connections().then((r) => setConns(r.connections.filter((c) => browsable(c.kind))), onError); }, [onError]);

  const act = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      setNotice(msg);
      load();
    } catch (e) {
      onError(e);
    }
  };
  const add = (e: FormEvent) => {
    e.preventDefault();
    act(() => api.createUser(form.email, form.password, form.role), t("{email} added; they will set up MFA at first sign-in", { email: form.email }))
      .then(() => setForm({ email: "", password: "", role: "viewer" }));
  };

  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>{t("Users and permissions")}</h2>
        <table>
          <thead><tr><th>{t("Email")}</th><th>{t("Role")}</th><th>{t("MFA")}</th><th>{t("Status")}</th><th /></tr></thead>
          <tbody>
            {users.map((u) => {
              const self = u.email === myEmail;
              return (
                <Fragment key={u.id}>
                <tr className={u.disabled ? "paused" : ""}>
                  <td>{u.email}{self && <span className="tag">{t("you")}</span>}</td>
                  <td>
                    <select value={u.role} disabled={self}
                      onChange={(e) => act(() => api.updateUser(u.id, e.target.value as Role, u.disabled), t("Role updated"))}>
                      {ROLES.map((r) => <option key={r.value} value={r.value}>{t(r.label)}</option>)}
                    </select>
                  </td>
                  <td>{u.mfa_enrolled ? <span className="badge ok">{t("on")}</span> : <span className="badge">{t("not set up")}</span>}</td>
                  <td>{u.blocked ? t("blocked by FlingSync") : u.disabled ? t("disabled") : t("active")}</td>
                  <td className="actions">
                    {!self && (
                      <>
                        {u.role !== "admin" && (
                          <button className={editing === u.id ? "" : "secondary"} onClick={() => setEditing(editing === u.id ? null : u.id)}>{t("Permissions")}</button>
                        )}
                        {!u.blocked && <button className="secondary" onClick={() => act(() => api.updateUser(u.id, u.role, !u.disabled), u.disabled ? t("Account enabled") : t("Account disabled"))}>
                          {u.disabled ? t("Enable") : t("Disable")}
                        </button>}
                        <button className="secondary" onClick={() => confirm(t("Reset MFA for {email}? They will set it up again at next sign-in.", { email: u.email })) && act(() => api.resetMFA(u.id), t("MFA reset"))}>
                          {t("Reset MFA")}
                        </button>
                        <button className="danger" onClick={() => confirm(t("Delete {email}?", { email: u.email })) && act(() => api.deleteUser(u.id), t("User deleted"))}>{t("Delete")}</button>
                      </>
                    )}
                  </td>
                </tr>
                {editing === u.id && (
                  <tr className="editing"><td colSpan={5}>
                    <AccessEditor user={u} conns={conns} onError={onError} onSaved={() => { setEditing(null); setNotice(t("Permissions saved for {email}", { email: u.email })); }} />
                  </td></tr>
                )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </section>
      <form className="card add" onSubmit={add}>
        <h2>{t("New user")}</h2>
        <div className="grid">
          <label>{t("Email")}<input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required /></label>
          <label>{t("Temporary password (at least 12 characters)")}<input type="password" autoComplete="new-password" minLength={12} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required /></label>
          <label>{t("Role")}
            <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value as Role })}>
              {ROLES.map((r) => <option key={r.value} value={r.value}>{t(r.label)}</option>)}
            </select>
          </label>
        </div>
        <p className="hint">{t("Viewers can only watch. Operators send files and add and run pairs. Admins manage everything. Non-admins only see the clouds and folders you grant under \"Permissions\".")}</p>
        <button type="submit">{t("Add")}</button>
      </form>
    </>
  );
}
