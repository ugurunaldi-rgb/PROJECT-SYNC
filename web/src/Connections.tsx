import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import ServerForm from "./ServerForm";
import StorageForm from "./StorageForm";
import { serviceOf } from "./services";
import { api, can, checkable, signInKind, type Connection, type ConnKind, type ConnSecret, type Role } from "./api";
import { useCloudTerms } from "./extras";
import { locale, t, type Key } from "./i18n";

export const kindLabel: Record<ConnKind, Key> = {
  onedrive_app: "OneDrive / SharePoint (app permission)",
  onedrive_oauth: "OneDrive (Microsoft sign-in)",
  s3_keys: "Amazon S3 (access key)",
  azblob_connstr: "Azure Blob (connection string)",
  gdrive_oauth: "Google Drive (Google sign-in)",
  gphotos_oauth: "Google Photos (Google sign-in)",
  dropbox_oauth: "Dropbox (Dropbox sign-in)",
  ftp_login: "FTP / FTPS server",
  sftp_login: "SFTP server (SSH)",
  webdav_login: "WebDAV server",
  box_oauth: "Box (Box sign-in)",
  encryption_key: "Encryption key (end-to-end)",
  s3_role: "Amazon S3 (IAM role, recommended)",
  gcs_service_account: "Google Cloud Storage (service account)",
};

// connLabel names a connection's service: "Cloudflare R2" rather than "Amazon S3 (access key)".
export const connLabel = (c: Connection) => serviceOf(c)?.name ?? (kindLabel[c.kind] ? t(kindLabel[c.kind]) : c.kind);

// leastPrivilege: the minimum permissions to grant, shown while adding a connection (docs/PERMISSIONS.md).
const leastPrivilege: Partial<Record<string, string>> = {
  s3_keys: `IAM policy (replace BUCKET and PREFIX/; remove Put/Delete if it is only a source):
{"Version":"2012-10-17","Statement":[
 {"Effect":"Allow","Action":"s3:ListBucket","Resource":"arn:aws:s3:::BUCKET","Condition":{"StringLike":{"s3:prefix":["PREFIX/*"]}}},
 {"Effect":"Allow","Action":["s3:GetObject","s3:PutObject","s3:DeleteObject"],"Resource":"arn:aws:s3:::BUCKET/PREFIX/*"}]}
For SSE-KMS (s3://BUCKET/PREFIX?sse=aws:kms&kms_key=ARN), add kms:GenerateDataKey and kms:Decrypt on the key.`,
  s3_role: `Create an IAM role in the customer account. Trust relationship (PLATFORM_ACCOUNT = this server's AWS account, EXTERNAL_ID = the value above):
{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":"arn:aws:iam::PLATFORM_ACCOUNT:root"},
 "Action":"sts:AssumeRole","Condition":{"StringEquals":{"sts:ExternalId":"EXTERNAL_ID"}}}]}
Attach the policy from the S3 access key template to the role as its permissions. The server assumes the role with its own AWS identity.`,
  gcs_service_account: `Grant the service account a role on the bucket: roles/storage.objectViewer for a source, roles/storage.objectAdmin for a destination
(gsutil iam ch serviceAccount:ACCOUNT@PROJECT.iam.gserviceaccount.com:roles/storage.objectAdmin gs://BUCKET).
Recommended: instead of a key file, enter an "account to impersonate" and grant this server's service account
roles/iam.serviceAccountTokenCreator on it; this way no long-lived key is created on the customer side.`,
  azblob_connstr: "Use a container-scoped SAS instead of the account key: r,l for a source; r,l,w,c,d for a destination.",
  onedrive_app: "Graph application permissions (admin consent): Files.Read.All (+ Sites.Read.All) for a backup source; Files.ReadWrite.All for a destination. Use Sites.Selected where possible.",
};

// newKey makes a random 256-bit key in the browser (base64).
const newKey = () => btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));

type FormKind = Exclude<ConnKind, "onedrive_oauth" | "gdrive_oauth" | "gphotos_oauth" | "dropbox_oauth" | "box_oauth" | "ftp_login" | "sftp_login" | "webdav_login"> | "microsoft_sign_in" | "google_sign_in" | "google_photos_sign_in";
const signInLabel: Record<string, Key> = { microsoft_sign_in: "Sign in with Microsoft", google_sign_in: "Sign in with Google", google_photos_sign_in: "Sign in with Google" };

function details(c: Connection) {
  const m = c.meta;
  const parts = [m.account, m.tenant_id && `tenant ${m.tenant_id}`, m.client_id && `app ${m.client_id}`, m.region, m.bucket, m.endpoint?.replace(/^https:\/\//, "")];
  return parts.filter(Boolean).join(" · ") || "—";
}

function Health({ c }: { c: Connection }) {
  const when = c.health_at ? new Date(c.health_at).toLocaleString(locale()) : "";
  switch (c.health) {
    case "ok": return <><span className="badge ok">{t("working")}</span><div className="muted small">{when}</div></>;
    case "reauth": return <><span className="badge reauth" title={c.health_error}>{t("needs reconnect")}</span><div className="muted small">{when}</div></>;
    case "error": return <><span className="badge error" title={c.health_error}>{t("error")}</span><div className="err-short" title={c.health_error}>{c.health_error}</div></>;
    default: return <span className="muted">{checkable(c) ? t("not checked") : t("checked at run time")}</span>;
  }
}

function AddConnection({ signIn, google, onAdded }: { signIn: boolean; google: boolean; onAdded: (name: string) => void }) {
  const { askTerms, termsDialog } = useCloudTerms((e) => setError((e as Error).message));
  const [kind, setKind] = useState<FormKind>(signIn ? "microsoft_sign_in" : google ? "google_sign_in" : "onedrive_app");
  const redirect = kind === "microsoft_sign_in" || kind === "google_sign_in" || kind === "google_photos_sign_in";
  const [name, setName] = useState("");
  const [f, setF] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const field = (k: string, label: Key, secret = false, placeholder = "") => (
    <label key={k}>
      {t(label)}
      <input type={secret ? "password" : "text"} autoComplete="off" value={f[k] ?? ""} placeholder={placeholder}
        onChange={(e) => setF({ ...f, [k]: e.target.value })} required={k !== "region"} />
    </label>
  );
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const n = name.trim();
      if (kind === "microsoft_sign_in" || kind === "google_sign_in" || kind === "google_photos_sign_in") {
        askTerms(n, () => api.startSignIn(n, kind === "google_sign_in" ? "google" : kind === "google_photos_sign_in" ? "google_photos" : "microsoft").then((r) => window.location.assign(r.url), (e) => setError((e as Error).message))); // back to ?tab=connections after sign-in
        setBusy(false);
        return;
      }
      const meta: Record<string, string> = {};
      const secret: ConnSecret = {};
      if (kind === "onedrive_app") {
        meta.tenant_id = f.tenant_id?.trim() ?? "";
        meta.client_id = f.client_id?.trim() ?? "";
        secret.client_secret = f.client_secret;
      } else if (kind === "s3_keys") {
        if (f.region?.trim()) meta.region = f.region.trim();
        secret.access_key_id = f.access_key_id?.trim();
        secret.secret_access_key = f.secret_access_key;
      } else if (kind === "s3_role") {
        meta.role_arn = f.role_arn?.trim() ?? "";
        meta.external_id = f.external_id?.trim() ?? "";
        if (f.region?.trim()) meta.region = f.region.trim();
      } else if (kind === "encryption_key" && f.kms === "1") {
        meta.kms_key_arn = f.kms_key_arn?.trim() ?? "";
        if (f.role_arn?.trim()) meta.role_arn = f.role_arn.trim();
        if (f.external_id?.trim()) meta.external_id = f.external_id.trim();
      } else if (kind === "encryption_key") {
        secret.encryption_key = f.encryption_key?.trim();
      } else if (kind === "gcs_service_account") {
        if (f.impersonate?.trim()) meta.impersonate = f.impersonate.trim();
        if (f.project_id?.trim()) meta.project_id = f.project_id.trim();
        if (f.service_account_json?.trim()) secret.service_account_json = f.service_account_json.trim();
      } else {
        secret.connection_string = f.connection_string;
      }
      await api.createConnection(n, kind, meta, secret);
      setName("");
      setF({}); // secrets leave the page as soon as they are saved
      onAdded(n);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
    {termsDialog}
    <form className="card add" onSubmit={submit}>
      <h2>{t("New connection")}</h2>
      <div className="grid">
        <label>
          {t("Type")}
          <select value={kind} onChange={(e) => { setKind(e.target.value as FormKind); setF({}); }}>
            {signIn && <option value="microsoft_sign_in">{t(kindLabel.onedrive_oauth)}</option>}
            {google && <option value="google_sign_in">{t(kindLabel.gdrive_oauth)}</option>}
            {google && <option value="google_photos_sign_in">{t(kindLabel.gphotos_oauth)}</option>}
            <option value="onedrive_app">{t(kindLabel.onedrive_app)}</option>
            <option value="s3_role">{t(kindLabel.s3_role)}</option>
            <option value="s3_keys">{t(kindLabel.s3_keys)}</option>
            <option value="gcs_service_account">{t(kindLabel.gcs_service_account)}</option>
            <option value="azblob_connstr">{t(kindLabel.azblob_connstr)}</option>
            <option value="encryption_key">{t(kindLabel.encryption_key)}</option>
          </select>
        </label>
        <label>
          {t("Name")}
          <input value={name} onChange={(e) => setName(e.target.value)} required placeholder={t("customer-m365")} />
        </label>
        {kind === "onedrive_app" && [
          field("tenant_id", "Tenant ID", false, "00000000-0000-…"),
          field("client_id", "Application (client) ID", false, "00000000-0000-…"),
          field("client_secret", "Client secret", true),
        ]}
        {kind === "s3_keys" && [
          field("access_key_id", "Access key ID", false, "AKIA…"),
          field("secret_access_key", "Secret access key", true),
          field("region", "Region (optional)", false, "eu-central-1"),
        ]}
        {kind === "s3_role" && [
          field("role_arn", "Role ARN", false, "arn:aws:iam::123456789012:role/project-sync"),
          <label key="external_id">
            {t("External ID")}
            <input value={f.external_id ?? ""} required onChange={(e) => setF({ ...f, external_id: e.target.value })} />
            <button type="button" className="secondary" onClick={() => setF({ ...f, external_id: "ps-" + crypto.randomUUID() })}>{t("Generate")}</button>
          </label>,
          field("region", "Region (optional)", false, "eu-central-1"),
        ]}
        {kind === "gcs_service_account" && [
          <label key="service_account_json">
            {t("Service account key (JSON; optional when using impersonation)")}
            <textarea rows={4} autoComplete="off" className="mono" value={f.service_account_json ?? ""}
              onChange={(e) => setF({ ...f, service_account_json: e.target.value })} />
            <input type="file" accept=".json,application/json"
              onChange={async (e) => { const file = e.target.files?.[0]; if (file) setF({ ...f, service_account_json: await file.text() }); }} />
          </label>,
          field("impersonate", "Service account to impersonate (optional)", false, "sync@customer.iam.gserviceaccount.com"),
          field("project_id", "Project ID (required without a key)", false, "customer-project"),
        ]}
        {kind === "azblob_connstr" && field("connection_string", "Connection string or SAS", true)}
        {kind === "encryption_key" && (
          <label>
            {t("Key location")}
            <select value={f.kms ?? ""} onChange={(e) => setF({ kms: e.target.value })}>
              <option value="">{t("Key on this server (stored encrypted)")}</option>
              <option value="1">{t("Customer's AWS KMS key (the key never reaches us)")}</option>
            </select>
          </label>
        )}
        {kind === "encryption_key" && f.kms === "1" && [
          field("kms_key_arn", "KMS key ARN", false, "arn:aws:kms:eu-central-1:123456789012:key/…"),
          field("role_arn", "Role ARN to assume (optional)", false, "arn:aws:iam::123456789012:role/project-sync-kms"),
          field("external_id", "External ID (for the role)", false),
        ]}
        {kind === "encryption_key" && f.kms !== "1" && (
          <label>
            {t("Key (base64, 32 bytes)")}
            <input type="text" autoComplete="off" value={f.encryption_key ?? ""} required className="mono"
              onChange={(e) => setF({ ...f, encryption_key: e.target.value })} />
            <button type="button" className="secondary" onClick={() => setF({ ...f, encryption_key: newKey() })}>{t("Generate random key")}</button>
          </label>
        )}
      </div>
      {leastPrivilege[kind] && <details className="hint"><summary>{t("Minimum required permissions")}</summary><pre className="mono">{leastPrivilege[kind]}</pre></details>}
      {kind === "encryption_key" && f.kms === "1" && <p className="hint">{t("In the KMS key policy, grant kms:Encrypt and kms:Decrypt to this server's AWS identity (or the role above); the encryption context is app=project-sync. Each run makes a single KMS call; the key never leaves KMS.")}</p>}
      {kind === "encryption_key" && f.kms !== "1" && <p className="warn">{t("Before saving, copy this key and store it somewhere safe (a password manager, a printout in a safe). Encrypted backups cannot be opened without it, and it is never shown in the panel again after saving.")}</p>}
      <p className="hint">
        {redirect
          ? t("You will be redirected to the {provider} sign-in page. Once you grant access, the connection is saved. Your password never reaches us.", { provider: kind === "microsoft_sign_in" ? "Microsoft" : "Google" })
          : t("Secrets are stored encrypted on the server, never shown again and never written to logs.")}
      </p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{redirect ? t(signInLabel[kind]) : t("Save")}</button>
    </form>
    </>
  );
}

export default function Connections({ role, onError }: { role: Role; onError: (e: unknown) => void }) {
  const [list, setList] = useState<Connection[] | null>(null);
  const [signIn, setSignIn] = useState(false);
  const [google, setGoogle] = useState(false);
  const [notice, setNotice] = useState("");
  const load = useCallback(() => {
    api.connections().then((r) => { setList(r.connections); setSignIn(r.microsoft_sign_in); setGoogle(r.google_sign_in); }, onError);
  }, [onError]);
  useLive(["connections"], load);
  useEffect(() => {
    load();
    const q = new URLSearchParams(window.location.search);
    if (q.get("connected")) setNotice(t("\"{name}\" connected; pairs using this connection will keep running", { name: q.get("connected")! }));
    if (q.get("conn_error")) onError(new Error(t("Sign-in failed: {error}", { error: q.get("conn_error")! })));
    if (q.has("tab")) window.history.replaceState(null, "", window.location.pathname);
  }, [load, onError]);
  const remove = async (c: Connection) => {
    if (!window.confirm(t("Delete connection \"{name}\"?", { name: c.name }))) return;
    try {
      await api.deleteConnection(c.name);
      setNotice(t("\"{name}\" deleted", { name: c.name }));
      load();
    } catch (err) {
      onError(err);
    }
  };
  const check = async (c: Connection) => {
    try {
      const r = await api.checkConnection(c.name);
      setNotice(r.health === "ok" ? t("\"{name}\" is working", { name: c.name }) : `"${c.name}": ${r.health === "reauth" ? "session expired, please reconnect" : r.health_error}`);
      load();
    } catch (err) {
      onError(err);
    }
  };
  const reconnect = async (c: Connection) => {
    try {
      const { url } = await api.reconnect(c.name);
      window.location.assign(url); // back to ?tab=connections after sign-in
    } catch (err) {
      onError(err);
    }
  };
  const manage = can.manage(role);
  const operate = can.operate(role);
  return (
    <>
      {manage && list && <AddConnection key={`${signIn}-${google}`} signIn={signIn} google={google} onAdded={(n) => { setNotice(t("\"{name}\" saved", { name: n })); load(); }} />}
      {manage && list && (
        <section className="card add">
          <h2>{t("More clouds and storage")}</h2>
          <StorageForm taken={list.map((c) => c.name)} onAdded={(n) => { setNotice(t("\"{name}\" saved", { name: n })); load(); }} />
        </section>
      )}
      {manage && list && (
        <section className="card add">
          <h2>{t("FTP / SFTP server")}</h2>
          <ServerForm taken={list.map((c) => c.name)} onAdded={(n) => { setNotice(t("\"{name}\" saved", { name: n })); load(); }} />
        </section>
      )}
      <section className="card">
        <h2>{t("Connections")}</h2>
        {notice && <p className="notice">{notice}</p>}
        {!list ? <p className="muted">{t("Loading…")}</p> : list.length === 0 ? (
          <p className="muted">{t("No connections yet. Pairs without a connection use the credentials in the worker environment.")}</p>
        ) : (
          <table>
            <thead><tr><th>{t("Name")}</th><th>{t("Type")}</th><th>{t("Details")}</th><th>{t("Status")}</th><th>{t("Used by pairs")}</th><th>{t("Added by")}</th>{operate && <th />}</tr></thead>
            <tbody>
              {list.map((c) => (
                <tr key={c.name}>
                  <td>{c.name}</td>
                  <td>{connLabel(c)}</td>
                  <td className="uri">{details(c)}</td>
                  <td><Health c={c} /></td>
                  <td>{c.used_by.length ? c.used_by.join(", ") : <span className="muted">—</span>}</td>
                  <td>{c.created_by || "—"}<div className="muted small">{new Date(c.created_at).toLocaleString(locale())}</div></td>
                  {operate && (
                    <td className="actions">
                      {checkable(c) && <button className="secondary" onClick={() => check(c)}>{t("Test")}</button>}
                      {manage && signInKind[c.kind] && (
                        <button className={c.health === "reauth" ? "" : "secondary"} onClick={() => reconnect(c)}>{t("Reconnect")}</button>
                      )}
                      {manage && <button className="danger" disabled={c.used_by.length > 0} title={c.used_by.length ? t("Change the pairs that use it first") : ""}
                        onClick={() => remove(c)}>{t("Delete")}</button>}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
    </>
  );
}
