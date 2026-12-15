import { Fragment, useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import { api, browsable, type Access, type Connection, type Role, type User } from "./api";
import { kindLabel } from "./Connections";

const ROLES: { value: Role; label: string }[] = [
  { value: "admin", label: "Yönetici" },
  { value: "operator", label: "Operatör" },
  { value: "viewer", label: "Görüntüleyici" },
];
export const roleLabel = (r: Role) => ROLES.find((x) => x.value === r)?.label ?? r;

// AccessEditor sets which connections (and which folder inside each) a user
// may browse ("read") or also copy into ("write"). Admins reach everything.
function AccessEditor({ user, conns, onSaved, onError }: { user: User; conns: Connection[]; onSaved: () => void; onError: (e: unknown) => void }) {
  const [rows, setRows] = useState<Record<string, Access> | null>(null);
  useEffect(() => {
    api.userAccess(user.id).then((r) => setRows(Object.fromEntries(r.access.map((a) => [a.connection, a]))), onError);
  }, [user.id, onError]);
  if (!rows) return <p className="muted">Yükleniyor…</p>;
  const set = (name: string, a: Access | null) => {
    const next = { ...rows };
    if (a) next[name] = a; else delete next[name];
    setRows(next);
  };
  const save = () => api.setUserAccess(user.id, Object.values(rows)).then(onSaved, onError);
  return (
    <div className="access">
      <p className="hint">{user.email} hangi bulutları görebilir ve hangilerine dosya gönderebilir? Klasör yazarsanız yalnızca o klasörün içini görür.</p>
      <table>
        <thead><tr><th>Bağlantı</th><th>Yetki</th><th>Sadece bu klasör (boş = tamamı)</th></tr></thead>
        <tbody>
          {conns.map((c) => {
            const a = rows[c.name];
            return (
              <tr key={c.name}>
                <td>{c.name}<div className="muted small">{kindLabel[c.kind]}</div></td>
                <td>
                  <select value={a?.level ?? ""} onChange={(e) => set(c.name, e.target.value ? { connection: c.name, level: e.target.value as Access["level"], root: a?.root ?? "" } : null)}>
                    <option value="">Erişim yok</option>
                    <option value="read">Görebilir, kopyalayabilir</option>
                    <option value="write">Görebilir ve dosya gönderebilir</option>
                  </select>
                </td>
                <td>
                  <input value={a?.root ?? ""} disabled={!a} placeholder={c.kind === "s3_keys" || c.kind === "s3_role" || c.kind === "gcs_service_account" || c.kind === "azblob_connstr" ? "bucket/klasör" : "Klasör/Alt klasör"}
                    onChange={(e) => a && set(c.name, { ...a, root: e.target.value })} />
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <div className="form-actions"><button onClick={save}>Yetkileri kaydet</button></div>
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
    act(() => api.createUser(form.email, form.password, form.role), `${form.email} eklendi; ilk girişte MFA kuracak`)
      .then(() => setForm({ email: "", password: "", role: "viewer" }));
  };

  return (
    <>
      {notice && <p className="notice" onClick={() => setNotice("")}>{notice}</p>}
      <section className="card">
        <h2>Kullanıcılar ve yetkiler</h2>
        <table>
          <thead><tr><th>E-posta</th><th>Rol</th><th>MFA</th><th>Durum</th><th /></tr></thead>
          <tbody>
            {users.map((u) => {
              const self = u.email === myEmail;
              return (
                <Fragment key={u.id}>
                <tr className={u.disabled ? "paused" : ""}>
                  <td>{u.email}{self && <span className="tag">siz</span>}</td>
                  <td>
                    <select value={u.role} disabled={self}
                      onChange={(e) => act(() => api.updateUser(u.id, e.target.value as Role, u.disabled), "Rol güncellendi")}>
                      {ROLES.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
                    </select>
                  </td>
                  <td>{u.mfa_enrolled ? <span className="badge ok">açık</span> : <span className="badge">kurulmadı</span>}</td>
                  <td>{u.disabled ? "kapalı" : "aktif"}</td>
                  <td className="actions">
                    {!self && (
                      <>
                        {u.role !== "admin" && (
                          <button className={editing === u.id ? "" : "secondary"} onClick={() => setEditing(editing === u.id ? null : u.id)}>Yetkiler</button>
                        )}
                        <button className="secondary" onClick={() => act(() => api.updateUser(u.id, u.role, !u.disabled), u.disabled ? "Hesap açıldı" : "Hesap kapatıldı")}>
                          {u.disabled ? "Aç" : "Kapat"}
                        </button>
                        <button className="secondary" onClick={() => confirm(`${u.email} için MFA sıfırlansın mı? Bir sonraki girişte yeniden kuracak.`) && act(() => api.resetMFA(u.id), "MFA sıfırlandı")}>
                          MFA sıfırla
                        </button>
                        <button className="danger" onClick={() => confirm(`${u.email} silinsin mi?`) && act(() => api.deleteUser(u.id), "Kullanıcı silindi")}>Sil</button>
                      </>
                    )}
                  </td>
                </tr>
                {editing === u.id && (
                  <tr className="editing"><td colSpan={5}>
                    <AccessEditor user={u} conns={conns} onError={onError} onSaved={() => { setEditing(null); setNotice(`${u.email} yetkileri kaydedildi`); }} />
                  </td></tr>
                )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </section>
      <form className="card add" onSubmit={add}>
        <h2>Yeni kullanıcı</h2>
        <div className="grid">
          <label>E-posta<input type="email" value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} required /></label>
          <label>Geçici parola (en az 12 karakter)<input type="password" autoComplete="new-password" minLength={12} value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} required /></label>
          <label>Rol
            <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value as Role })}>
              {ROLES.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
            </select>
          </label>
        </div>
        <p className="hint">Görüntüleyici yalnızca izler. Operatör dosya gönderir, çift ekler ve çalıştırır. Yönetici her şeyi yönetir. Yönetici olmayanlar yalnızca "Yetkiler"de verdiğiniz bulutları ve klasörleri görür.</p>
        <button type="submit">Ekle</button>
      </form>
    </>
  );
}
