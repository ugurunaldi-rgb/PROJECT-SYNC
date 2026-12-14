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

// Two panels: the user panel (/) is the simple file transfer screen; the
// admin panel (/yonetim) holds pairs, connections, usage, users and rights.
type Panel = "user" | "admin";
const adminPath = "/yonetim";

export default function App() {
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = checking
  const params = new URLSearchParams(window.location.search);
  // Microsoft/Google sign-in returns to /?tab=connections (admin panel).
  const [panel, setPanelState] = useState<Panel>(() =>
    window.location.pathname.startsWith(adminPath) || params.get("tab") === "connections" ? "admin" : "user");
  const [tab, setTab] = useState<Tab>(() => params.get("tab") === "connections" ? "connections" : panel === "admin" ? "pairs" : "files");
  const [error, setError] = useState("");

  useEffect(() => {
    api.me().then(setMe, () => setMe(null));
  }, []);

  const handle = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) setMe(null);
    else setError((e as Error).message);
  }, []);

  const setPanel = (p: Panel) => {
    window.history.pushState(null, "", p === "admin" ? adminPath : "/");
    setPanelState(p);
    setTab(p === "admin" ? "pairs" : "files");
    setError("");
  };

  const logout = async () => {
    await api.logout().catch(() => undefined);
    setMe(null);
    setPanel("user");
  };

  if (me === undefined) return <p className="muted center">Yükleniyor…</p>;
  if (me === null) return <Login onDone={setMe} />;
  if (!me.mfa_ok) return <MFA me={me} onDone={setMe} onCancel={logout} />;

  // The admin panel is for admins and operators; everyone uses the user panel.
  const adminOK = can.operate(me.role);
  const inAdmin = panel === "admin" && adminOK;
  const tabs: [Tab, string][] = inAdmin
    ? [["pairs", "Senkron çiftleri"], ["connections", "Bağlantılar"], ["usage", "Kullanım"]]
    : [["files", "Dosyalar"], ["account", "Hesabım"]];
  if (inAdmin && can.manage(me.role)) tabs.push(["users", "Kullanıcılar ve yetkiler"], ["audit", "Denetim kaydı"]);
  const shown = tabs.some(([t]) => t === tab) ? tab : tabs[0][0];

  return (
    <main className={inAdmin ? "admin" : "user"}>
      <header>
        <h1>PROJECT SYNC{inAdmin && <span className="panel-tag">Yönetim paneli</span>}</h1>
        <div className="who">
          {adminOK && (inAdmin
            ? <button className="secondary" onClick={() => setPanel("user")}>Kullanıcı paneline geç</button>
            : <button className="secondary" onClick={() => setPanel("admin")}>Yönetim paneli</button>)}
          <span>{me.email} · {roleLabel(me.role)}</span>
          <button className="link" onClick={logout}>Çıkış</button>
        </div>
      </header>
      <nav>
        {tabs.map(([t, label]) => (
          <button key={t} className={shown === t ? "tab active" : "tab"} onClick={() => { setTab(t); setError(""); }}>{label}</button>
        ))}
      </nav>
      {error && <p className="error" onClick={() => setError("")}>{error}</p>}
      {shown === "files" && <Files role={me.role} onError={handle} />}
      {shown === "pairs" && <Pairs role={me.role} onError={handle} />}
      {shown === "connections" && <Connections role={me.role} onError={handle} />}
      {shown === "usage" && <UsageView onError={handle} />}
      {shown === "users" && <Users myEmail={me.email} onError={handle} />}
      {shown === "audit" && <Audit onError={handle} />}
      {shown === "account" && <Account onError={handle} />}
    </main>
  );
}
