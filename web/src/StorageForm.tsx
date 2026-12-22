import { useRef, useState, type FormEvent } from "react";
import { api, type ConnSecret } from "./api";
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
  const set = (k: string) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const base = (f.name ?? "").trim() || s.name.replace(/[^\p{L}\p{N} ._-]+/gu, "").replace(/ +/g, " ");
      let name = base;
      for (let i = 2; taken.includes(name); i++) name = `${base} ${i}`;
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
  return (
    <form onSubmit={submit} className="service-form">
      <h3>{t("Connect {name}", { name: s.name })}</h3>
      {s.hint && <p className="muted">{t(s.hint)}</p>}
      <div className="grid">
        {s.regions && (
          <label>
            {t("Region")}
            <select value={f.region} onChange={set("region")}>
              {Object.entries(s.regions).map(([r, place]) => <option key={r} value={r}>{s.kind === "webdav_login" ? t(place as "Europe" | "USA") : `${place} (${r})`}</option>)}
            </select>
          </label>
        )}
        {s.ask && <label>{t(s.ask.label)}<input value={f.ask ?? ""} onChange={set("ask")} required placeholder={s.ask.placeholder} autoComplete="off" spellCheck={false} /></label>}
        {s.kind === "webdav_login" && (
          <>
            <label>{t("Username or email")}<input value={f.username ?? ""} onChange={set("username")} required autoComplete="off" /></label>
            <label>{t("Password or app password")}<input type="password" value={f.password ?? ""} onChange={set("password")} required autoComplete="new-password" /></label>
            <label>{t("Start folder")}<input value={f.folder ?? ""} onChange={set("folder")} placeholder={t("empty = everything")} /></label>
          </>
        )}
        {s.kind === "s3_keys" && (
          <>
            <label>{t("Access key ID")}<input value={f.key ?? ""} onChange={set("key")} required autoComplete="off" spellCheck={false} /></label>
            <label>{t("Secret access key")}<input type="password" value={f.secret ?? ""} onChange={set("secret")} required autoComplete="new-password" /></label>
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
        {s.kind !== "webdav_login" && <label>{s.kind === "azblob_connstr" ? t("Container (optional)") : t("Bucket (optional)")}<input value={f.bucket ?? ""} onChange={set("bucket")} placeholder={t("needed if the key is limited to one")} autoComplete="off" spellCheck={false} /></label>}
        <label>{t("Name")}<input value={f.name ?? ""} onChange={set("name")} placeholder={s.name} /></label>
      </div>
      <p className="hint">{t("We try the connection once before saving. Your key or password is stored encrypted on our servers and never shown again.")}</p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{busy ? t("Connecting…") : t("Connect and save")}</button>
    </form>
  );
}
