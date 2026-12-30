import { signUpPage } from "./signUp";
import { useEffect, useRef, useState } from "react";
import { api, type ConnSecret } from "./api";
import { useCloudTerms } from "./extras";
import { t } from "./i18n";
import { address, services, type Service } from "./services";
import { ServiceMark } from "./CloudLogo";

// Connect storage that has no sign-in page: pick the service, then enter its
// key or app password. The server tries it once before saving.
export default function StorageForm({ taken, onAdded }: { taken: string[]; onAdded: (name: string) => void }) {
  const [s, setS] = useState<Service | null>(null);
  const form = useRef<HTMLDivElement>(null);
  const pick = (x: Service) => {
    setS(x);
    requestAnimationFrame(() => form.current?.scrollIntoView({ behavior: "smooth", block: "nearest" }));
  };
  const grid = (list: Service[]) => (
    <div className="service-grid">
      {list.map((x) => (
        <button key={x.id} type="button" className={"service-btn" + (s?.id === x.id ? " on" : "")} aria-pressed={s?.id === x.id} onClick={() => pick(x)}>
          <svg width="26" height="26" viewBox="0 0 24 24" aria-hidden="true"><ServiceMark service={x} /></svg>
          <span>{x.name}</span>
        </button>
      ))}
    </div>
  );
  return (
    <>
      <h3>{t("Personal clouds and NAS")}</h3>
      {grid(services.filter((x) => x.kind === "webdav_login"))}
      <h3>{t("Business storage")}</h3>
      {grid(services.filter((x) => x.kind !== "webdav_login"))}
      <div ref={form}>
        {s && <Fields key={s.id} s={s} taken={taken} onAdded={(n) => { setS(null); onAdded(n); }} />}
      </div>
    </>
  );
}

function Fields({ s, taken, onAdded }: { s: Service; taken: string[]; onAdded: (name: string) => void }) {
  const [f, setF] = useState<Record<string, string>>({ region: Object.keys(s.regions ?? {})[0] ?? "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [waiting, setWaiting] = useState(""); // the sign-in page's address
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => { live.current = false; };
  }, []);
  const freeName = () => {
    const base = (f.name ?? "").trim() || s.name.replace(/[^\p{L}\p{N} ._-]+/gu, "").replace(/ +/g, " ");
    let name = base;
    for (let i = 2; taken.includes(name); i++) name = `${base} ${i}`;
    return name;
  };
  // The service's own sign-in page, in a new tab; this one waits for it.
  const signIn = async () => {
    setError("");
    if (!(f.ask ?? "").trim()) return setError(t("Enter the address first."));
    const tab = window.open("", "_blank"); // opened on the click, or it is blocked
    if (tab) tab.opener = null;
    setBusy(true);
    try {
      const name = freeName();
      const { url, handle } = await api.nextcloudStart(name, f.ask.trim());
      if (tab) tab.location.href = url;
      setWaiting(url);
      while (live.current) {
        await new Promise((r) => setTimeout(r, 2500));
        if (live.current && (await api.nextcloudPoll(handle)).done) return onAdded(name);
      }
    } catch (err) {
      tab?.close();
      setError((err as Error).message);
      setWaiting("");
      setBusy(false);
    }
  };
  const set = (k: string) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const { askTerms, termsDialog } = useCloudTerms((e) => setError((e as Error).message));
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      const name = freeName();
      const meta: Record<string, string> = { service: s.id, ...address(s, f.region, f.ask ?? "") };
      const secret: ConnSecret = {};
      if (f.bucket?.trim()) meta.bucket = f.bucket.trim();
      if (s.kind === "webdav_login") {
        meta.username = (f.username ?? "").trim();
        if (f.folder?.trim()) meta.folder = "/" + f.folder.trim().replace(/^\/+/, "");
        secret.password = f.password;
      } else if (s.kind === "s3_keys") {
        secret.access_key_id = f.key?.trim();
        secret.secret_access_key = f.secret?.trim();
      } else if (s.kind === "azblob_connstr") {
        secret.connection_string = f.connection?.trim();
      } else {
        secret.service_account_json = f.json?.trim();
      }
      await api.createConnection(name, s.kind, meta, secret);
      onAdded(name); // unmounts the form, and the secrets with it
    } catch (err) {
      setError(err instanceof TypeError ? t("Check the address and try again.") : (err as Error).message);
      setBusy(false);
    }
  };
  // Nextcloud signs in on its own page; typing an app password is the fallback.
  const [manual, setManual] = useState(!s.signIn);
  const askField = s.ask && <label>{t(s.ask.label)}<input value={f.ask ?? ""} onChange={set("ask")} required placeholder={s.ask.placeholder} autoComplete="off" spellCheck={false} /></label>;
  return (
    <>
    {termsDialog}
    <form onSubmit={(e) => { e.preventDefault(); if (manual) askTerms(s.name, submit); else if (!busy) askTerms(s.name, signIn, true); }} className="service-form">
      <h3>{t("Sign in to {name}", { name: s.name })}</h3>
      {!manual ? (
        <>
          <p className="muted">{t("You sign in on your own Nextcloud page and allow access there. Your password is never typed here.")}</p>
          <div className="grid">{askField}</div>
          {waiting && <p>{t("Waiting for you to sign in…")} <a href={waiting} target="_blank" rel="noopener noreferrer">{t("Open the sign-in page")}</a></p>}
          {error && <p className="error">{error}</p>}
          <button type="button" disabled={busy} onClick={signIn}>{t("Sign in with {name}", { name: s.name })}</button>{" "}
          <button type="button" className="link" disabled={busy} onClick={() => { setError(""); setManual(true); }}>{t("Use an app password instead")}</button>
        </>
      ) : (<>
      {s.hint && <p className="muted">{t(s.hint)}</p>}
      {s.keyUrl && <p><a href={s.keyUrl} target="_blank" rel="noopener noreferrer">{t(s.pass === "App password" && s.id !== "nextcloud" ? "Open the {name} app password page" : "Open {name} to get it", { name: s.name })} ↗</a></p>}
      {signUpPage(s.name) && <p><a href={signUpPage(s.name)} target="_blank" rel="noopener noreferrer">{t("No account yet? Create one on the {name} website", { name: s.name })} ↗</a></p>}
      <div className="grid">
        {s.regions && (
          <label>
            {t("Region")}
            <select value={f.region} onChange={set("region")}>
              {Object.entries(s.regions).map(([r, place]) => <option key={r} value={r}>{s.kind === "webdav_login" ? t(place as "Europe" | "USA") : `${place} (${r})`}</option>)}
            </select>
          </label>
        )}
        {askField}
        {s.kind === "webdav_login" && (
          <>
            <label>{t(s.user ?? "Username or email")}<input value={f.username ?? ""} onChange={set("username")} required autoComplete="off" /></label>
            <label>{t(s.pass ?? "Password or app password")}<input type="password" value={f.password ?? ""} onChange={set("password")} required autoComplete="new-password" /></label>
          </>
        )}
        {s.kind === "s3_keys" && (
          <>
            <label>{s.keys?.[0] ?? t("Access key ID")}<input value={f.key ?? ""} onChange={set("key")} required autoComplete="off" spellCheck={false} /></label>
            <label>{s.keys?.[1] ?? t("Secret access key")}<input type="password" value={f.secret ?? ""} onChange={set("secret")} required autoComplete="new-password" /></label>
          </>
        )}
        {s.id === "s3_other" && <label>{t("Region (optional)")}<input value={f.region} onChange={set("region")} placeholder="us-east-1" autoComplete="off" /></label>}
        {s.kind === "azblob_connstr" && <label>{t("Connection string or SAS")}<input type="password" value={f.connection ?? ""} onChange={set("connection")} required autoComplete="new-password" /></label>}
        {s.kind === "gcs_service_account" && (
          <label>
            {t("Service account key (JSON)")}
            <textarea rows={4} className="mono" value={f.json ?? ""} onChange={set("json")} required autoComplete="off" spellCheck={false} />
            <input type="file" accept=".json,application/json" onChange={async (e) => { const file = e.target.files?.[0]; if (file) { const json = await file.text(); setF((was) => ({ ...was, json })); } }} />
          </label>
        )}
      </div>
      <details>
        <summary>{t("More options")}</summary>
        <div className="grid">
          {s.kind === "webdav_login"
            ? <label>{t("Start folder")}<input value={f.folder ?? ""} onChange={set("folder")} placeholder={t("empty = everything")} /></label>
            : <label>{s.kind === "azblob_connstr" ? t("Container (optional)") : t("Bucket (optional)")}<input value={f.bucket ?? ""} onChange={set("bucket")} placeholder={t("needed if the key is limited to one")} autoComplete="off" spellCheck={false} /></label>}
          <label>{t("Name")}<input value={f.name ?? ""} onChange={set("name")} placeholder={s.name} /></label>
        </div>
      </details>
      <p className="hint">{t("We try the connection once before saving. Your key or password is stored encrypted on our servers and never shown again.")}</p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{busy ? t("Connecting…") : t("Connect and save")}</button>
      </>)}
    </form>
    </>
  );
}
