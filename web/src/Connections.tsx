import { useCallback, useEffect, useState, type FormEvent } from "react";
import { useLive } from "./live";
import ServerForm from "./ServerForm";
import { api, can, checkable, signInKind, type Connection, type ConnKind, type ConnSecret, type Role } from "./api";

export const kindLabel: Record<ConnKind, string> = {
  onedrive_app: "OneDrive / SharePoint (uygulama izni)",
  onedrive_oauth: "OneDrive (Microsoft oturumu)",
  s3_keys: "Amazon S3 (erişim anahtarı)",
  azblob_connstr: "Azure Blob (bağlantı dizesi)",
  gdrive_oauth: "Google Drive (Google oturumu)",
  dropbox_oauth: "Dropbox (Dropbox oturumu)",
  ftp_login: "FTP / FTPS sunucusu",
  sftp_login: "SFTP sunucusu (SSH)",
  box_oauth: "Box (Box oturumu)",
  encryption_key: "Şifreleme anahtarı (uçtan uca)",
  s3_role: "Amazon S3 (IAM rolü, önerilen)",
  gcs_service_account: "Google Cloud Storage (hizmet hesabı)",
};

// leastPrivilege: the minimum permissions to grant, shown while adding a connection (docs/PERMISSIONS.md).
const leastPrivilege: Partial<Record<string, string>> = {
  s3_keys: `IAM politikası (BUCKET ve ONEK/ değiştirin; yalnızca kaynaksa Put/Delete'i kaldırın):
{"Version":"2012-10-17","Statement":[
 {"Effect":"Allow","Action":"s3:ListBucket","Resource":"arn:aws:s3:::BUCKET","Condition":{"StringLike":{"s3:prefix":["ONEK/*"]}}},
 {"Effect":"Allow","Action":["s3:GetObject","s3:PutObject","s3:DeleteObject"],"Resource":"arn:aws:s3:::BUCKET/ONEK/*"}]}
SSE-KMS için (s3://BUCKET/ONEK?sse=aws:kms&kms_key=ARN) anahtara kms:GenerateDataKey ve kms:Decrypt ekleyin.`,
  s3_role: `Müşteri hesabında bir IAM rolü oluşturun. Güven ilişkisi (PLATFORM_HESABI = bu sunucunun AWS hesabı, EXTERNAL_ID = yukarıdaki değer):
{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Principal":{"AWS":"arn:aws:iam::PLATFORM_HESABI:root"},
 "Action":"sts:AssumeRole","Condition":{"StringEquals":{"sts:ExternalId":"EXTERNAL_ID"}}}]}
Role izin olarak S3 erişim anahtarı şablonundaki politikayı ekleyin. Sunucu rolü kendi AWS kimliğiyle üstlenir.`,
  gcs_service_account: `Bucket üzerinde hizmet hesabına rol verin: kaynak için roles/storage.objectViewer, hedef için roles/storage.objectAdmin
(gsutil iam ch serviceAccount:HESAP@PROJE.iam.gserviceaccount.com:roles/storage.objectAdmin gs://BUCKET).
Önerilen: anahtar dosyası yerine "taklit edilecek hesap" girin ve bu sunucunun hizmet hesabına o hesap üzerinde
roles/iam.serviceAccountTokenCreator verin; böylece müşteri tarafında uzun ömürlü anahtar oluşmaz.`,
  azblob_connstr: "Hesap anahtarı yerine kapsayıcıya özel SAS kullanın: kaynak için r,l; hedef için r,l,w,c,d.",
  onedrive_app: "Graph Application izinleri (yönetici onayı): yedek kaynağı için Files.Read.All (+ Sites.Read.All); hedefse Files.ReadWrite.All. Mümkünse Sites.Selected.",
};

// newKey makes a random 256-bit key in the browser (base64).
const newKey = () => btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(32))));

type FormKind = Exclude<ConnKind, "onedrive_oauth" | "gdrive_oauth" | "dropbox_oauth" | "box_oauth" | "ftp_login" | "sftp_login"> | "microsoft_sign_in" | "google_sign_in";
const signInLabel = { microsoft_sign_in: "Microsoft ile oturum aç", google_sign_in: "Google ile oturum aç" };

function details(c: Connection) {
  const m = c.meta;
  const parts = [m.account, m.tenant_id && `kiracı ${m.tenant_id}`, m.client_id && `uygulama ${m.client_id}`, m.region];
  return parts.filter(Boolean).join(" · ") || "—";
}

function Health({ c }: { c: Connection }) {
  const when = c.health_at ? new Date(c.health_at).toLocaleString("tr-TR") : "";
  switch (c.health) {
    case "ok": return <><span className="badge ok">çalışıyor</span><div className="muted small">{when}</div></>;
    case "reauth": return <><span className="badge reauth" title={c.health_error}>yeniden bağlanmalı</span><div className="muted small">{when}</div></>;
    case "error": return <><span className="badge error" title={c.health_error}>hata</span><div className="err-short" title={c.health_error}>{c.health_error}</div></>;
    default: return <span className="muted">{checkable(c.kind) ? "denetlenmedi" : "çalıştırmada denetlenir"}</span>;
  }
}

function AddConnection({ signIn, google, onAdded }: { signIn: boolean; google: boolean; onAdded: (name: string) => void }) {
  const [kind, setKind] = useState<FormKind>(signIn ? "microsoft_sign_in" : google ? "google_sign_in" : "onedrive_app");
  const redirect = kind === "microsoft_sign_in" || kind === "google_sign_in";
  const [name, setName] = useState("");
  const [f, setF] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const field = (k: string, label: string, secret = false, placeholder = "") => (
    <label key={k}>
      {label}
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
      if (kind === "microsoft_sign_in" || kind === "google_sign_in") {
        const { url } = await api.startSignIn(n, kind === "google_sign_in" ? "google" : "microsoft");
        window.location.assign(url); // back to ?tab=connections after sign-in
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
    <form className="card add" onSubmit={submit}>
      <h2>Yeni bağlantı</h2>
      <div className="grid">
        <label>
          Tür
          <select value={kind} onChange={(e) => { setKind(e.target.value as FormKind); setF({}); }}>
            {signIn && <option value="microsoft_sign_in">{kindLabel.onedrive_oauth}</option>}
            {google && <option value="google_sign_in">{kindLabel.gdrive_oauth}</option>}
            <option value="onedrive_app">{kindLabel.onedrive_app}</option>
            <option value="s3_role">{kindLabel.s3_role}</option>
            <option value="s3_keys">{kindLabel.s3_keys}</option>
            <option value="gcs_service_account">{kindLabel.gcs_service_account}</option>
            <option value="azblob_connstr">{kindLabel.azblob_connstr}</option>
            <option value="encryption_key">{kindLabel.encryption_key}</option>
          </select>
        </label>
        <label>
          Ad
          <input value={name} onChange={(e) => setName(e.target.value)} required placeholder="musteri-m365" />
        </label>
        {kind === "onedrive_app" && [
          field("tenant_id", "Kiracı (tenant) ID", false, "00000000-0000-…"),
          field("client_id", "Uygulama (client) ID", false, "00000000-0000-…"),
          field("client_secret", "İstemci gizli anahtarı", true),
        ]}
        {kind === "s3_keys" && [
          field("access_key_id", "Erişim anahtarı ID", false, "AKIA…"),
          field("secret_access_key", "Gizli erişim anahtarı", true),
          field("region", "Bölge (isteğe bağlı)", false, "eu-central-1"),
        ]}
        {kind === "s3_role" && [
          field("role_arn", "Rol ARN", false, "arn:aws:iam::123456789012:role/project-sync"),
          <label key="external_id">
            Harici kimlik (external ID)
            <input value={f.external_id ?? ""} required onChange={(e) => setF({ ...f, external_id: e.target.value })} />
            <button type="button" className="secondary" onClick={() => setF({ ...f, external_id: "ps-" + crypto.randomUUID() })}>Oluştur</button>
          </label>,
          field("region", "Bölge (isteğe bağlı)", false, "eu-central-1"),
        ]}
        {kind === "gcs_service_account" && [
          <label key="service_account_json">
            Hizmet hesabı anahtarı (JSON, taklit kullanılıyorsa isteğe bağlı)
            <textarea rows={4} autoComplete="off" className="mono" value={f.service_account_json ?? ""}
              onChange={(e) => setF({ ...f, service_account_json: e.target.value })} />
            <input type="file" accept=".json,application/json"
              onChange={async (e) => { const file = e.target.files?.[0]; if (file) setF({ ...f, service_account_json: await file.text() }); }} />
          </label>,
          field("impersonate", "Taklit edilecek hizmet hesabı (isteğe bağlı)", false, "sync@musteri.iam.gserviceaccount.com"),
          field("project_id", "Proje ID (anahtar yoksa gerekli)", false, "musteri-proje"),
        ]}
        {kind === "azblob_connstr" && field("connection_string", "Bağlantı dizesi veya SAS", true)}
        {kind === "encryption_key" && (
          <label>
            Anahtarın yeri
            <select value={f.kms ?? ""} onChange={(e) => setF({ kms: e.target.value })}>
              <option value="">Anahtar bu sunucuda (şifreli saklanır)</option>
              <option value="1">Müşterinin AWS KMS anahtarı (anahtar bize hiç gelmez)</option>
            </select>
          </label>
        )}
        {kind === "encryption_key" && f.kms === "1" && [
          field("kms_key_arn", "KMS anahtar ARN", false, "arn:aws:kms:eu-central-1:123456789012:key/…"),
          field("role_arn", "Üstlenilecek rol ARN (isteğe bağlı)", false, "arn:aws:iam::123456789012:role/project-sync-kms"),
          field("external_id", "Harici kimlik (rol için)", false),
        ]}
        {kind === "encryption_key" && f.kms !== "1" && (
          <label>
            Anahtar (base64, 32 bayt)
            <input type="text" autoComplete="off" value={f.encryption_key ?? ""} required className="mono"
              onChange={(e) => setF({ ...f, encryption_key: e.target.value })} />
            <button type="button" className="secondary" onClick={() => setF({ ...f, encryption_key: newKey() })}>Rastgele anahtar oluştur</button>
          </label>
        )}
      </div>
      {leastPrivilege[kind] && <details className="hint"><summary>Gerekli en az yetki</summary><pre className="mono">{leastPrivilege[kind]}</pre></details>}
      {kind === "encryption_key" && f.kms === "1" && <p className="hint">KMS anahtar politikasında bu sunucunun AWS kimliğine (veya yukarıdaki role) kms:Encrypt ve kms:Decrypt izni verin; şifreleme bağlamı app=project-sync. Her çalıştırmada tek bir KMS çağrısı yapılır; anahtar KMS dışına çıkmaz.</p>}
      {kind === "encryption_key" && f.kms !== "1" && <p className="warn">Bu anahtarı kaydetmeden önce kopyalayıp güvenli bir yere (parola yöneticisi, kasadaki çıktı) saklayın. Anahtar olmadan şifreli yedekler hiçbir şekilde açılamaz; kaydedildikten sonra panelde bir daha gösterilmez.</p>}
      <p className="hint">
        {redirect
          ? `${kind === "google_sign_in" ? "Google" : "Microsoft"} oturum sayfasına yönlendirilirsiniz; izin verdiğinizde bağlantı kaydedilir. Parolanız bize gelmez.`
          : "Gizli bilgiler sunucuda şifrelenerek saklanır, bir daha gösterilmez ve kayıtlara yazılmaz."}
      </p>
      {error && <p className="error">{error}</p>}
      <button type="submit" disabled={busy}>{redirect ? signInLabel[kind] : "Kaydet"}</button>
    </form>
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
    if (q.get("connected")) setNotice(`"${q.get("connected")}" bağlandı; bu bağlantıyı kullanan çiftler çalışmaya devam eder`);
    if (q.get("conn_error")) onError(new Error(`Oturum açma başarısız: ${q.get("conn_error")}`));
    if (q.has("tab")) window.history.replaceState(null, "", window.location.pathname);
  }, [load, onError]);
  const remove = async (c: Connection) => {
    if (!window.confirm(`"${c.name}" bağlantısı silinsin mi?`)) return;
    try {
      await api.deleteConnection(c.name);
      setNotice(`"${c.name}" silindi`);
      load();
    } catch (err) {
      onError(err);
    }
  };
  const check = async (c: Connection) => {
    try {
      const r = await api.checkConnection(c.name);
      setNotice(r.health === "ok" ? `"${c.name}" çalışıyor` : `"${c.name}": ${r.health === "reauth" ? "oturum sona ermiş, yeniden bağlanın" : r.health_error}`);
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
      {manage && list && <AddConnection key={`${signIn}-${google}`} signIn={signIn} google={google} onAdded={(n) => { setNotice(`"${n}" kaydedildi`); load(); }} />}
      {manage && list && (
        <section className="card add">
          <h2>FTP / SFTP sunucusu</h2>
          <ServerForm taken={list.map((c) => c.name)} onAdded={(n) => { setNotice(`"${n}" kaydedildi`); load(); }} />
        </section>
      )}
      <section className="card">
        <h2>Bağlantılar</h2>
        {notice && <p className="notice">{notice}</p>}
        {!list ? <p className="muted">Yükleniyor…</p> : list.length === 0 ? (
          <p className="muted">Henüz bağlantı yok. Bağlantısı seçilmeyen çiftler worker ortamındaki kimlik bilgilerini kullanır.</p>
        ) : (
          <table>
            <thead><tr><th>Ad</th><th>Tür</th><th>Ayrıntı</th><th>Durum</th><th>Kullanan çiftler</th><th>Ekleyen</th>{operate && <th />}</tr></thead>
            <tbody>
              {list.map((c) => (
                <tr key={c.name}>
                  <td>{c.name}</td>
                  <td>{kindLabel[c.kind] ?? c.kind}</td>
                  <td className="uri">{details(c)}</td>
                  <td><Health c={c} /></td>
                  <td>{c.used_by.length ? c.used_by.join(", ") : <span className="muted">—</span>}</td>
                  <td>{c.created_by || "—"}<div className="muted small">{new Date(c.created_at).toLocaleString("tr-TR")}</div></td>
                  {operate && (
                    <td className="actions">
                      {checkable(c.kind) && <button className="secondary" onClick={() => check(c)}>Test et</button>}
                      {manage && signInKind[c.kind] && (
                        <button className={c.health === "reauth" ? "" : "secondary"} onClick={() => reconnect(c)}>Yeniden bağlan</button>
                      )}
                      {manage && <button className="danger" disabled={c.used_by.length > 0} title={c.used_by.length ? "Önce çiftleri değiştirin" : ""}
                        onClick={() => remove(c)}>Sil</button>}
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
