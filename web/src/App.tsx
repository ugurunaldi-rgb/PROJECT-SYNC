import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, can, Unauthorized, type Me, type Org } from "./api";
import { AuthPage, MFA } from "./Login";
import Landing from "./Landing";
import Clouds from "./Clouds";
import { go, link, usePath } from "./nav";
import { startLive, stopLive, useLive } from "./live";
import Pairs from "./Pairs";
import Users, { roleLabel } from "./Users";
import Audit from "./Audit";
import UsageView from "./Usage";
import Connections from "./Connections";
import Files from "./Files";
import Syncs from "./Syncs";

type Tab = "files" | "clouds" | "syncs" | "org" | "pairs" | "connections" | "usage" | "users" | "audit" | "account";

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

// "Install the app" card: Android/desktop Chrome offer a prompt; iOS needs
// Share -> Add to Home Screen.
// window.PSApp: present inside the Android app (android/).
const psApp = (window as unknown as { PSApp?: { info: () => string; changeServer: () => void } }).PSApp;
type InstallEvent = Event & { prompt: () => Promise<void> };
let installEvent: InstallEvent | null = null;
window.addEventListener("beforeinstallprompt", (e) => { e.preventDefault(); installEvent = e as InstallEvent; });

function InstallApp() {
  const [can, setCan] = useState(!!installEvent);
  useEffect(() => {
    const on = () => setCan(true);
    window.addEventListener("beforeinstallprompt", on);
    return () => window.removeEventListener("beforeinstallprompt", on);
  }, []);
  if (window.matchMedia("(display-mode: standalone)").matches) return null;
  if (psApp) return (
    <section className="card">
      <h2>📱 PROJECT SYNC uygulaması</h2>
      <p className="muted">Bağlı sunucu: <code>{(JSON.parse(psApp.info()) as { server?: string }).server}</code></p>
      <button className="secondary" onClick={() => psApp?.changeServer()}>Sunucu adresini değiştir</button>
    </section>
  );
  const ios = /iphone|ipad|ipod/i.test(navigator.userAgent);
  return (
    <section className="card">
      <h2>📱 Uygulamayı telefona yükle</h2>
      {can ? (
        <button onClick={() => installEvent?.prompt().then(() => setCan(false))}>Ana ekrana ekle</button>
      ) : ios ? (
        <p className="muted">Safari'de <strong>Paylaş</strong> düğmesine, sonra <strong>Ana Ekrana Ekle</strong>'ye dokunun.</p>
      ) : (
        <p className="muted">Telefonunuzda bu sayfayı açın; tarayıcı menüsünden <strong>Uygulamayı yükle</strong> ya da <strong>Ana ekrana ekle</strong>'yi seçin.</p>
      )}
    </section>
  );
}

// Company or personal account settings (admins).
function OrgSettings({ onError }: { onError: (e: unknown) => void }) {
  const [org, setOrg] = useState<Org | null>(null);
  const [saved, setSaved] = useState(false);
  useEffect(() => { api.org().then(setOrg, onError); }, [onError]);
  if (!org) return <p className="muted">Yükleniyor…</p>;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    try {
      setOrg(await api.setOrg(org.name, org.require_mfa));
      setSaved(true);
    } catch (err) {
      onError(err);
    }
  };
  return (
    <form className="card add" onSubmit={submit}>
      <h2>{org.kind === "company" ? "Şirket hesabı" : "Kişisel hesap"}</h2>
      <div className="grid">
        <label>{org.kind === "company" ? "Şirket adı" : "Hesap adı"}<input value={org.name} maxLength={100} onChange={(e) => { setOrg({ ...org, name: e.target.value }); setSaved(false); }} required /></label>
      </div>
      <label className="check"><input type="checkbox" checked={org.require_mfa} onChange={(e) => { setOrg({ ...org, require_mfa: e.target.checked }); setSaved(false); }} />
        Tüm kullanıcılar için iki adımlı doğrulama zorunlu olsun (bir sonraki girişte kurarlar)</label>
      {saved && <p className="notice">Kaydedildi</p>}
      <button type="submit">Kaydet</button>
    </form>
  );
}

// Routes: "/" public website, "/giris" and "/kayit" sign-in and sign-up,
// "/app" the customer app (files, clouds), "/yonetim" the admin panel (pairs,
// connections, usage, users and rights, account settings).
const adminPath = "/yonetim";

// Icons for the customer app's tabs (a bottom bar on phones).
const tabIcon: Partial<Record<Tab, string>> = { files: "📂", clouds: "☁️", syncs: "🔄", account: "👤" };

export default function App() {
  const path = usePath();
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = checking
  const [tab, setTab] = useState<Tab | "">(() => (new URLSearchParams(window.location.search).get("tab") as Tab) ?? "");
  const [error, setError] = useState("");

  useEffect(() => {
    api.me().then(setMe, () => setMe(null));
  }, []);
  useEffect(() => {
    setError("");
    const t = new URLSearchParams(window.location.search).get("tab");
    if (t) setTab(t as Tab);
  }, [path]);

  useEffect(() => {
    if (me?.mfa_ok) startLive(); else stopLive();
  }, [me?.mfa_ok]);
  useLive(["org", "users"], () => { if (me?.mfa_ok) api.me().then(setMe, () => undefined); });

  const handle = useCallback((e: unknown) => {
    if (e instanceof Unauthorized) setMe(null);
    else setError((e as Error).message);
  }, []);

  const logout = async () => {
    await api.logout().catch(() => undefined);
    setMe(null);
    go("/");
  };
  const signedIn = (m: Me) => {
    setMe(m);
    if (m.mfa_ok) go("/app");
  };

  if (path === "/" || path === "") return <Landing signedIn={!!me?.mfa_ok} />;
  if (me === undefined) return <p className="muted center">Yükleniyor…</p>;
  if (me === null || path === "/giris" || path === "/kayit") {
    if (me?.mfa_ok) { go("/app"); return null; }
    if (me && !me.mfa_ok) return <MFA me={me} onDone={signedIn} onCancel={logout} />;
    return <AuthPage mode={path === "/kayit" ? "signup" : "login"} onDone={signedIn} />;
  }
  if (!me.mfa_ok) return <MFA me={me} onDone={signedIn} onCancel={logout} />;

  // The admin panel is for admins and operators; everyone uses the customer app.
  const adminOK = can.operate(me.role);
  const inAdmin = path.startsWith(adminPath) && adminOK;
  const tabs: [Tab, string][] = inAdmin
    ? [["pairs", "Senkron çiftleri"], ["connections", "Bağlantılar"], ["usage", "Kullanım"]]
    : [["files", "Dosyalar"], ["clouds", "Bulutlarım"], ["syncs", "Senkronlar"], ["account", "Hesabım"]];
  if (inAdmin && can.manage(me.role)) tabs.push(["users", "Kullanıcılar ve yetkiler"], ["audit", "Denetim kaydı"], ["org", "Hesap ayarları"]);
  const shown = tabs.some(([t]) => t === tab) ? (tab as Tab) : tabs[0][0];

  return (
    <div className="app-shell">
      <header className="app-top">
        <a className="brand" {...link(inAdmin ? adminPath : "/app")}><span className="brand-mark" aria-hidden>⇄</span> PROJECT SYNC</a>
        {inAdmin && <span className="panel-tag">Yönetim paneli</span>}
        <span className="spacer" />
        <div className="who">
          {adminOK && (inAdmin
            ? <button className="secondary" onClick={() => { setTab(""); go("/app"); }}>Uygulamaya dön</button>
            : <button className="secondary" onClick={() => { setTab(""); go(adminPath); }}>Yönetim paneli</button>)}
          <span className="who-name">{me.org?.name ?? me.email} · {roleLabel(me.role)}</span>
          <button className="link" onClick={logout}>Çıkış</button>
        </div>
      </header>
      <main className={inAdmin ? "admin" : "user"}>
        <nav>
          {tabs.map(([t, label]) => (
            <button key={t} className={shown === t ? "tab active" : "tab"} onClick={() => { setTab(t); setError(""); }}>
              {tabIcon[t] && <span className="tab-ic" aria-hidden>{tabIcon[t]}</span>}<span className="tab-label">{label}</span>
            </button>
          ))}
        </nav>
        {error && <p className="error" onClick={() => setError("")}>{error}</p>}
        {shown === "files" && <Files role={me.role} onError={handle} />}
        {shown === "clouds" && <Clouds role={me.role} onError={handle} />}
        {shown === "syncs" && <Syncs role={me.role} onError={handle} />}
        {shown === "pairs" && <Pairs role={me.role} onError={handle} />}
        {shown === "connections" && <Connections role={me.role} onError={handle} />}
        {shown === "usage" && <UsageView onError={handle} />}
        {shown === "users" && <Users myEmail={me.email} onError={handle} />}
        {shown === "audit" && <Audit onError={handle} />}
        {shown === "org" && <OrgSettings onError={handle} />}
        {shown === "account" && <><InstallApp /><Account onError={handle} /></>}
      </main>
    </div>
  );
}
