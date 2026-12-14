import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, can, Unauthorized, type Me } from "./api";
import { Login, MFA } from "./Login";
import Pairs from "./Pairs";
import Users, { roleLabel } from "./Users";
import Audit from "./Audit";
import UsageView from "./Usage";
import Connections from "./Connections";
import Files from "./Files";

type Tab = "files" | "pairs" | "connections" | "usage" | "users" | "audit" | "account";

function Account({ onError }: { onError: (e: unknown) => void }) {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [done, setDone] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.changePassword(cur, next);
      setDone(true);
      setCur("");
      setNext("");
    } catch (err) {
      onError(err);
    }
  };
  return (
    <form className="card add" onSubmit={submit}>
      <h2>Parola değiştir</h2>
      <div className="grid">
        <label>Mevcut parola<input type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} required /></label>
        <label>Yeni parola (en az 12 karakter)<input type="password" autoComplete="new-password" minLength={12} value={next} onChange={(e) => setNext(e.target.value)} required /></label>
      </div>
      {done && <p className="notice">Parola değişti</p>}
      <button type="submit">Kaydet</button>
    </form>
  );
}

export default function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = checking
  // Microsoft sign-in returns to /?tab=connections.
  const [tab, setTab] = useState<Tab>(() =>
    new URLSearchParams(window.location.search).get("tab") === "connections" ? "connections" : "files");
  const [error, setError] = useState("");

  useEffect(() => {
    api.me().then(setMe, () => setMe(null));
  }, []);

  const handle = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) setMe(null);
    else setError((e as Error).message);
  }, []);

  const logout = async () => {
    await api.logout().catch(() => undefined);
    setMe(null);
    setTab("files");
  };

  if (me === undefined) return <p className="muted center">Yükleniyor…</p>;
  if (me === null) return <Login onDone={setMe} />;
  if (!me.mfa_ok) return <MFA me={me} onDone={setMe} onCancel={logout} />;

  const tabs: [Tab, string][] = [["files", "Dosyalar"], ["pairs", "Senkron çiftleri"], ["connections", "Bağlantılar"], ["usage", "Kullanım"]];
  if (can.manage(me.role)) tabs.push(["users", "Kullanıcılar"], ["audit", "Denetim kaydı"]);
  tabs.push(["account", "Hesabım"]);

  return (
    <main>
      <header>
        <h1>PROJECT SYNC</h1>
        <div className="who">
          <span>{me.email} · {roleLabel(me.role)}</span>
          <button className="link" onClick={logout}>Çıkış</button>
        </div>
      </header>
      <nav>
        {tabs.map(([t, label]) => (
          <button key={t} className={tab === t ? "tab active" : "tab"} onClick={() => { setTab(t); setError(""); }}>{label}</button>
        ))}
      </nav>
      {error && <p className="error" onClick={() => setError("")}>{error}</p>}
      {tab === "files" && <Files role={me.role} onError={handle} />}
      {tab === "pairs" && <Pairs role={me.role} onError={handle} />}
      {tab === "connections" && <Connections role={me.role} onError={handle} />}
      {tab === "usage" && <UsageView onError={handle} />}
      {tab === "users" && <Users myEmail={me.email} onError={handle} />}
      {tab === "audit" && <Audit onError={handle} />}
      {tab === "account" && <Account onError={handle} />}
    </main>
  );
}
