import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api, can, Unauthorized, type Me, type Org, type Found } from "./api";
import { AuthPage, MFA } from "./Login";
import Brand from "./Brand";
import Landing from "./Landing";
import SubPage from "./SubPage";
import { subPageOf } from "./subPages";
import RoutePage from "./RoutePage";
import { routeOf } from "./routesText";
import Privacy from "./Privacy";
import { TermsGate, useCloudTerms } from "./extras";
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
import Guide from "./Guide";
import History from "./History";
import { Search } from "./Search";
import Site, { type SiteTab } from "./Site";
import AllowanceBar from "./Allowance";
import Invite from "./Invite";
import { appLang, rich, t, type Key } from "./i18n";
import LangSwitch from "./LangSwitch";
import { unprefixed } from "./landingText";

type Tab = "files" | "search" | "clouds" | "syncs" | "history" | SiteTab | "org" | "pairs" | "connections" | "usage" | "users" | "audit" | "account";

function Account({ me, onChanged, onError }: { me: Me; onChanged: () => void; onError: (e: unknown) => void }) {
  const [cur, setCur] = useState("");
  const [next, setNext] = useState("");
  const [done, setDone] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    try {
      await api.changePassword(cur, next);
      setDone(true);
      onChanged();
      setCur("");
      setNext("");
    } catch (err) {
      onError(err);
    }
  };
  return (
    <form className="card add" onSubmit={submit}>
      <h2>{me.no_password ? t("Set a password") : t("Change password")}</h2>
      {me.no_password && <p className="muted">{t("You sign in with Google or Microsoft. With a password you can also sign in with your email, for example in the phone app.")}</p>}
      <div className="grid">
        {!me.no_password && <label>{t("Current password")}<input type="password" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} required /></label>}
        <label>{t("New password (at least 12 characters)")}<input type="password" autoComplete="new-password" minLength={12} value={next} onChange={(e) => setNext(e.target.value)} required /></label>
      </div>
      {done && <p className="notice">{t("Password saved")}</p>}
      <button type="submit">{t("Save")}</button>
    </form>
  );
}

function DeleteAccount({ me, onDeleted, onError }: { me: Me; onDeleted: () => void; onError: (e: unknown) => void }) {
  const [pw, setPw] = useState("");
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (!window.confirm(t("Delete your account? If you are its last user, all its syncs and cloud connections are deleted too. Files in your clouds are not touched. This can't be undone."))) return;
    try {
      await api.deleteAccount(pw);
      onDeleted();
    } catch (err) {
      onError(err);
    }
  };
  return (
    <form className="card add" onSubmit={submit}>
      <h2>{t("Delete account")}</h2>
      <p className="muted">{me.no_password ? t("Permanently delete your FlingSync account. Enter your email address to confirm.") : t("Permanently delete your FlingSync account. Enter your password to confirm.")}</p>
      <div className="grid">
        <label>{me.no_password ? t("Email") : t("Password")}<input type={me.no_password ? "email" : "password"} autoComplete={me.no_password ? "email" : "current-password"} value={pw} onChange={(e) => setPw(e.target.value)} required /></label>
      </div>
      <button type="submit" className="danger">{t("Delete my account")}</button>
    </form>
  );
}

// Two-step verification, for those who are not made to have it.
// Which transfers are reported by mail.
function MailChoice({ me, onChanged, onError }: { me: Me; onChanged: () => void; onError: (e: unknown) => void }) {
  const [tell, setTell] = useState(me.mail_tell ?? "never");
  const choices: [string, Key][] = [["all", "Everything"], ["stopped", "Only what stopped"], ["finished", "Only what finished"], ["daily", "One summary a day"], ["never", "No email"]];
  return (
    <section className="card">
      <h2>{t("Email notifications")}</h2>
      <label>{t("Email, for transfers that run for more than a minute:")}
        <select value={tell} onChange={(e) => { setTell(e.target.value); api.setMail(e.target.value, appLang()).then(onChanged, onError); }}>
          {choices.map(([v, l]) => <option key={v} value={v}>{t(l)}</option>)}
        </select>
      </label>
    </section>
  );
}

// Delete your own account (the last user takes the whole account along).
function TwoStep({ me, onStart, onOff }: { me: Me; onStart: () => void; onOff: (me: Me) => void }) {
  const [asking, setAsking] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const off = async (e: FormEvent) => {
    e.preventDefault();
    setError("");
    try {
      onOff(await api.mfaDisable(code));
      setAsking(false);
    } catch (err) {
      setError((err as Error).message);
    }
    setCode("");
  };
  return (
    <section className="card">
      <h2>{t("Two-factor authentication")}</h2>
      <p className="muted">{me.mfa_enrolled ? t("On: signing in also asks for a code from your phone.") : t("Off. Turn it on so that your password alone is not enough to get into your account.")}</p>
      {me.mfa_enrolled && me.org?.require_mfa && <p className="muted">{t("Your account settings require it, so it can't be turned off here. An admin can change that under Account settings.")}</p>}
      {!me.mfa_enrolled && <button type="button" onClick={onStart}>{t("Turn on")}</button>}
      {me.mfa_enrolled && !me.org?.require_mfa && !asking && <button type="button" className="secondary" onClick={() => setAsking(true)}>{t("Turn off")}</button>}
      {me.mfa_enrolled && asking && (
        <form onSubmit={off}>
          <label>{t("Code from your authenticator app")}<input inputMode="numeric" autoComplete="one-time-code" maxLength={6} value={code} onChange={(e) => setCode(e.target.value.trim())} required autoFocus /></label>
          {error && <p className="error" role="alert">{error}</p>}
          <button type="submit">{t("Turn off")}</button>
        </form>
      )}
    </section>
  );
}

// "Install the app" card: Android/desktop Chrome offer a prompt; iOS needs
// Share -> Add to Home Screen.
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
  const ios = /iphone|ipad|ipod/i.test(navigator.userAgent);
  return (
    <section className="card">
      <h2>{t("📱 Install the app on your phone")}</h2>
      {can ? (
        <button onClick={() => installEvent?.prompt().then(() => setCan(false))}>{t("Add to Home Screen")}</button>
      ) : ios ? (
        <p className="muted">{rich("In Safari, tap **Share**, then **Add to Home Screen**.")}</p>
      ) : (
        <p className="muted">{rich("Open this page on your phone, then choose **Install app** or **Add to Home screen** from the browser menu.")}</p>
      )}
    </section>
  );
}

// Company or personal account settings (admins).
function OrgSettings({ onError }: { onError: (e: unknown) => void }) {
  const [org, setOrg] = useState<Org | null>(null);
  const [saved, setSaved] = useState(false);
  useEffect(() => { api.org().then(setOrg, onError); }, [onError]);
  if (!org) return <p className="muted">{t("Loading…")}</p>;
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
      <h2>{org.kind === "company" ? t("Company account") : t("Personal account")}</h2>
      <div className="grid">
        <label>{org.kind === "company" ? t("Company name") : t("Account name")}<input value={org.name} maxLength={100} onChange={(e) => { setOrg({ ...org, name: e.target.value }); setSaved(false); }} required /></label>
      </div>
      <label className="check"><input type="checkbox" checked={org.require_mfa} onChange={(e) => { setOrg({ ...org, require_mfa: e.target.checked }); setSaved(false); }} />
        {t("Require two-factor authentication for all users (they set it up at their next sign-in)")}</label>
      {saved && <p className="notice">{t("Saved")}</p>}
      <button type="submit">{t("Save")}</button>
    </form>
  );
}

// Routes: "/" and "/tr", "/es", "/it", "/de" public website, "/move/..." a page per pair of clouds, "/login" and "/signup" sign-in and sign-up,
// "/app" the customer app (files, clouds), "/admin" the admin panel (pairs,
// connections, usage, users and rights, account settings).
// "/site" is the panel of the site's own team (Site.tsx).
// The old Turkish paths ("/giris", "/kayit", "/yonetim") still work as aliases.
const sitePath = "/site";
const adminPath = "/admin";
const legacyAdminPath = "/yonetim";

// Icons for the customer app's tabs (a bottom bar on phones).
const tabIcon: Partial<Record<Tab, string>> = { files: "📂", search: "🔎", clouds: "☁️", syncs: "🔄", history: "🕘", account: "👤" };

export default function App() {
  const path = usePath();
  const [me, setMe] = useState<Me | null | undefined>(undefined); // undefined = checking
  const [tab, setTab] = useState<Tab | "">(() => (new URLSearchParams(window.location.search).get("tab") as Tab) ?? "");
  const [error, setError] = useState("");
  const [enrolling, setEnrolling] = useState(false); // setting up two-step verification
  const { askTerms, termsDialog } = useCloudTerms((e) => handle(e));
  const [looked, setLooked] = useState(""); // whose transfers the site panel shows
  const [found, setFound] = useState<Found | null>(null); // picked on the Search tab, to show in Files

  useEffect(() => {
    api.me().then(setMe, () => setMe(null));
  }, []);
  useEffect(() => {
    setError("");
    const wanted = new URLSearchParams(window.location.search).get("tab");
    if (wanted) setTab(wanted as Tab);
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

  // From an empty side of the Files screen: straight to the cloud's own sign-in, or to the list of clouds.
  const connect = (provider?: "microsoft" | "google" | "google_photos" | "dropbox") => {
    if (!provider) { setTab("clouds"); return; }
    const name = { microsoft: "OneDrive", google: "Google Drive", google_photos: "Google Photos", dropbox: "Dropbox" }[provider];
    askTerms(name, () => api.startSignIn(name, provider).then((r) => window.location.assign(r.url), (e) => { handle(e); setTab("clouds"); }));
  };

  const route = routeOf(path);
  if (route) return <RoutePage route={route} path={path.replace(/\/$/, "")} signedIn={!!me?.mfa_ok} />;
  if (path === "" || unprefixed(path.replace(/(.)\/$/, "$1")) === "/") return <Landing path={path.replace(/\/$/, "") || "/"} signedIn={!!me?.mfa_ok} />;
  const sub = subPageOf(path);
  if (sub) return <SubPage page={sub} path={path.replace(/\/$/, "")} signedIn={!!me?.mfa_ok} />;
  if (path === "/privacy" || path === "/tr/privacy") return <Privacy path={path} signedIn={!!me?.mfa_ok} />;
  if (me === undefined) return <p className="muted center">{t("Loading…")}</p>;
  const isSignup = path === "/signup" || path === "/kayit";
  const isLogin = path === "/login" || path === "/giris";
  if (me === null || isLogin || isSignup) {
    if (me?.mfa_ok) { go("/app"); return null; }
    if (me && !me.mfa_ok) return <MFA me={me} onDone={signedIn} onCancel={logout} />;
    return <AuthPage mode={isSignup ? "signup" : "login"} onDone={signedIn} />;
  }
  if (!me.mfa_ok) return <MFA me={me} onDone={signedIn} onCancel={logout} />;
  if (me.terms_due) return <TermsGate onDone={setMe} onCancel={logout} onError={handle} />;

  // The admin panel is for admins and operators; everyone uses the customer app.
  // A personal account has one person, so it gets no button to it, only a link
  // under "My account", and nothing about users there.
  const adminOK = can.operate(me.role);
  const company = me.org?.kind === "company";
  const inSite = path === sitePath && !!me.staff;
  const inAdmin = !inSite && (path.startsWith(adminPath) || path.startsWith(legacyAdminPath)) && adminOK;
  const enrolled = (m: Me) => { setEnrolling(false); setMe(m); };
  if (enrolling && !me.mfa_enrolled) {
    return <MFA me={me} onDone={enrolled} onCancel={() => setEnrolling(false)} cancelLabel={t("Not now")} intro={t("Scan this code with Google Authenticator, Microsoft Authenticator, or a similar app:")} />;
  }
  if (inSite && !me.mfa_enrolled) {
    return <MFA me={me} onDone={enrolled} onCancel={() => go("/app")} cancelLabel={t("Back to app")} intro={t("The site panel needs two-step verification. Scan this code with Google Authenticator, Microsoft Authenticator, or a similar app:")} />;
  }
  const tabs: [Tab, Key][] = inSite ? [["site-users", "Users"], ["site-transfers", "Transfers"]]
    : inAdmin ? [["pairs", "Sync pairs"], ["connections", "Connections"], ["usage", "Usage"]]
    : [["files", "Files"], ["search", "Search"], ["clouds", "My clouds"], ["syncs", "Syncs"], ["history", "History"], ["account", "My account"]];
  if (inSite && me.staff === "owner") tabs.push(["site-team", "Team"]);
  if (inAdmin && can.manage(me.role) && company) tabs.push(["users", "Users and permissions"], ["audit", "Audit log"], ["org", "Account settings"]);
  const shown = tabs.some(([id]) => id === tab) ? (tab as Tab) : tabs[0][0];

  return (
    <div className="app-shell">
      <header className="app-top">
        <Brand href={inSite ? sitePath : inAdmin ? adminPath : "/app"} />
        {inAdmin && <span className="panel-tag">{t("Admin panel")}</span>}
        {inSite && <span className="panel-tag">{t("Site panel")}</span>}
        <span className="spacer" />
        <div className="who">
          {me.staff && !inSite && <button className="secondary" onClick={() => { setTab(""); go(sitePath); }}>{t("Site panel")}</button>}
          {inAdmin || inSite
            ? <button className="secondary" onClick={() => { setTab(""); go("/app"); }}>{t("Back to app")}</button>
            : adminOK && company && <button className="secondary" onClick={() => { setTab(""); go(adminPath); }}>{t("Admin panel")}</button>}
          <span className="who-name">{me.org?.name ?? me.email} · {roleLabel(me.role)}</span>
          <LangSwitch />
          <button className="link" onClick={logout}>{t("Sign out")}</button>
        </div>
      </header>
      <main className={(inAdmin || inSite ? "admin" : "user") + (shown === "files" ? " wide" : "")}>
        <nav>
          {tabs.map(([id, label]) => (
            <button key={id} className={shown === id ? "tab active" : "tab"} onClick={() => { setTab(id); setError(""); }}>
              {tabIcon[id] && <span className="tab-ic" aria-hidden>{tabIcon[id]}</span>}<span className="tab-label">{t(label)}</span>
            </button>
          ))}
        </nav>
        {error && <p className="error" onClick={() => setError("")}>{error}</p>}
        {shown === "clouds" && adminOK && <Guide onTab={setTab} />}
        {shown === "files" && can.manage(me.role) && <AllowanceBar warn onError={handle} />}
        {(shown === "usage" || shown === "account") && can.manage(me.role) && <AllowanceBar onError={handle} />}
        {(shown === "usage" || shown === "account") && can.manage(me.role) && <Invite onError={handle} />}
        {termsDialog}
        {shown === "files" && <Files role={me.role} onError={handle} onConnect={connect} found={found} onShown={() => setFound(null)} />}
        {shown === "search" && <Search onShow={(f) => { setFound(f); setTab("files"); }} onError={handle} />}
        {shown === "clouds" && <Clouds role={me.role} onError={handle} />}
        {shown === "syncs" && <Syncs role={me.role} onError={handle} />}
        {shown === "history" && <History onError={handle} />}
        {(shown === "site-users" || shown === "site-transfers" || shown === "site-team") && (
          <Site tab={shown} me={me} user={looked} onUser={(email) => { setLooked(email); setTab("site-transfers"); setError(""); }} onError={handle} />
        )}
        {shown === "pairs" && <Pairs role={me.role} onError={handle} />}
        {shown === "connections" && <Connections role={me.role} onError={handle} />}
        {shown === "usage" && <UsageView onError={handle} />}
        {shown === "users" && <Users myEmail={me.email} onError={handle} />}
        {shown === "audit" && <Audit onError={handle} />}
        {shown === "org" && <OrgSettings onError={handle} />}
        {shown === "account" && <><InstallApp /><Account me={me} onChanged={() => { api.me().then(setMe, handle); }} onError={handle} /><MailChoice me={me} onChanged={() => { api.me().then(setMe, handle); }} onError={handle} /><TwoStep me={me} onStart={() => setEnrolling(true)} onOff={setMe} /><DeleteAccount me={me} onDeleted={() => { setMe(null); go("/"); }} onError={handle} />{adminOK && !company && <p className="advanced"><a {...link(adminPath)}>{t("Advanced: sync pairs, connections and usage")}</a></p>}</>}
      </main>
    </div>
  );
}
