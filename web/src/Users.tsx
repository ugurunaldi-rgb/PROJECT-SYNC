import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, type Role, type User } from "./api";

const ROLES: { value: Role; label: string }[] = [
  { value: "admin", label: "Yönetici" },
  { value: "operator", label: "Operatör" },
  { value: "viewer", label: "Görüntüleyici" },
];
export const roleLabel = (r: Role) => ROLES.find((x) => x.value === r)?.label ?? r;

export default function Users({ myEmail, onError }: { myEmail: string; onError: (e: unknown) => void }) {
  const [users, setUsers] = useState<User[]>([]);
  const [form, setForm] = useState({ email: "", password: "", role: "viewer" as Role });
  const [notice, setNotice] = useState("");
  const load = useCallback(() => api.users().then(setUsers, onError), [onError]);
  useEffect(() => { load(); }, [load]);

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
        <h2>Kullanıcılar</h2>
        <table>
          <thead><tr><th>E-posta</th><th>Rol</th><th>MFA</th><th>Durum</th><th /></tr></thead>
          <tbody>
            {users.map((u) => {
              const self = u.email === myEmail;
              return (
                <tr key={u.id} className={u.disabled ? "paused" : ""}>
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
        <p className="hint">Görüntüleyici yalnızca izler. Operatör çift ekler, düzenler ve çalıştırır. Yönetici ayrıca çift siler ve kullanıcıları yönetir.</p>
        <button type="submit">Ekle</button>
      </form>
    </>
  );
}
